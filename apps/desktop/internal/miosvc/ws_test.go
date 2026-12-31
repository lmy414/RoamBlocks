package miosvc

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func acceptWS(t *testing.T, r *http.Request, w http.ResponseWriter) (net.Conn, *bufio.ReadWriter) {
	t.Helper()
	hj, ok := w.(http.Hijacker)
	if !ok {
		t.Fatal("ResponseWriter does not implement Hijacker")
	}
	conn, brw, err := hj.Hijack()
	if err != nil {
		t.Fatalf("hijack: %v", err)
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	_, _ = fmt.Fprintf(brw, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", acceptKey(key))
	_ = brw.Flush()
	return conn, brw
}

func readServerWSFrame(r *bufio.Reader) (byte, []byte, error) {
	var h [8]byte
	if _, err := io.ReadFull(r, h[:2]); err != nil {
		return 0, nil, err
	}
	op := h[0] & 0x0f
	if h[1]&0x80 == 0 {
		return 0, nil, errors.New("client frame not masked")
	}
	n := uint64(h[1] & 0x7f)
	switch n {
	case 126:
		if _, err := io.ReadFull(r, h[:2]); err != nil {
			return 0, nil, err
		}
		n = uint64(binary.BigEndian.Uint16(h[:2]))
	case 127:
		if _, err := io.ReadFull(r, h[:8]); err != nil {
			return 0, nil, err
		}
		n = binary.BigEndian.Uint64(h[:8])
	}
	var mask [4]byte
	if _, err := io.ReadFull(r, mask[:]); err != nil {
		return 0, nil, err
	}
	payload := make([]byte, n)
	if _, err := io.ReadFull(r, payload); err != nil {
		return 0, nil, err
	}
	for i := range payload {
		payload[i] ^= mask[i%4]
	}
	return op, payload, nil
}

func writeServerWSFrame(w io.Writer, op byte, payload []byte) error {
	b := make([]byte, 0, 10+len(payload))
	b = append(b, 0x80|op)
	switch n := len(payload); {
	case n <= 125:
		b = append(b, byte(n))
	case n <= 0xffff:
		b = append(b, 126)
		b = binary.BigEndian.AppendUint16(b, uint16(n))
	default:
		b = append(b, 127)
		b = binary.BigEndian.AppendUint64(b, uint64(n))
	}
	b = append(b, payload...)
	_, err := w.Write(b)
	return err
}

func TestEventsSuccessPingAndDisconnect(t *testing.T) {
	const token = "example-ws-token-0123456789abcdef0123"
	var port int
	_, port = startLocalTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/events" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Fatalf("missing bearer token")
		}
		if r.Host != fmt.Sprintf("127.0.0.1:%d", port) {
			t.Fatalf("Host = %q", r.Host)
		}
		if r.Header.Get("Origin") != "" {
			t.Fatalf("unexpected Origin %q", r.Header.Get("Origin"))
		}
		conn, brw := acceptWS(t, r, w)
		defer conn.Close()

		op, initBytes, err := readServerWSFrame(brw.Reader)
		if err != nil || op != wsOpText {
			t.Fatalf("read init frame: op=%d err=%v", op, err)
		}
		var init struct {
			After int64 `json:"after"`
		}
		if err := json.Unmarshal(initBytes, &init); err != nil || init.After != 12 {
			t.Fatalf("unexpected init payload: %s", initBytes)
		}

		_ = writeServerWSFrame(conn, wsOpText, []byte(`{"ready":true,"cursor":12}`))
		_ = writeServerWSFrame(conn, wsOpPing, []byte("hi"))
		pongOp, pongData, err := readServerWSFrame(brw.Reader)
		if err != nil || pongOp != wsOpPong || string(pongData) != "hi" {
			t.Fatalf("expected pong, got op=%d data=%q err=%v", pongOp, pongData, err)
		}

		_ = writeServerWSFrame(conn, wsOpText, []byte(`{"event":{"seq":13,"type":"message.created","data":{"id":"m1"}}}`))
		// Disconnect immediately after sending one event.
	}))

	c, err := New(port, token)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	var events []json.RawMessage
	err = c.Events(context.Background(), 12, func(ev json.RawMessage) error {
		events = append(events, append([]byte(nil), ev...))
		return nil
	})
	if err == nil {
		t.Fatalf("expected error on disconnect")
	}
	if len(events) != 1 || string(events[0]) != `{"seq":13,"type":"message.created","data":{"id":"m1"}}` {
		t.Fatalf("unexpected unwrapped events: %q", events)
	}
}

func TestStreamAndServerErrorAndCancelAndOversize(t *testing.T) {
	const token = "example-ws-token-0123456789abcdef0123"
	mode := "stream"
	_, port := startLocalTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if mode == "redirect" {
			http.Redirect(w, r, "http://127.0.0.1:1/other", http.StatusFound)
			return
		}
		conn, brw := acceptWS(t, r, w)
		defer conn.Close()

		_, initBytes, err := readServerWSFrame(brw.Reader)
		if err != nil {
			return
		}
		switch mode {
		case "stream":
			var req map[string]any
			_ = json.Unmarshal(initBytes, &req)
			if req["method"] != "workspace.terminal.output" || req["projectId"] != "proj-1" {
				t.Fatalf("unexpected stream init: %s", initBytes)
			}
			_ = writeServerWSFrame(conn, wsOpText, []byte(`{"event":{"id":"term-1","seq":1,"data":"hello"}}`))
			_ = writeServerWSFrame(conn, wsOpText, []byte(`{"error":{"code":"FORBIDDEN","message":"revoked"}}`))
		case "oversize":
			huge := make([]byte, MaxWSFrameBytes+10)
			for i := range huge {
				huge[i] = 'a'
			}
			_ = writeServerWSFrame(conn, wsOpText, huge)
		case "hang":
			time.Sleep(2 * time.Second)
		}
	}))

	c, err := New(port, token)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	// Stream delivers unwrapped event then returns structured FORBIDDEN error.
	var got []string
	err = c.Stream(context.Background(), "workspace.terminal.output", "proj-1", map[string]any{"id": "term-1", "after": 0}, func(ev json.RawMessage) error {
		got = append(got, string(ev))
		return nil
	})
	if Code(err) != "FORBIDDEN" {
		t.Fatalf("expected FORBIDDEN, got %v", err)
	}
	if len(got) != 1 || got[0] != `{"id":"term-1","seq":1,"data":"hello"}` {
		t.Fatalf("unexpected stream events: %v", got)
	}

	// Oversized WS frame returns LIMIT.
	mode = "oversize"
	err = c.Events(context.Background(), 0, func(json.RawMessage) error { return nil })
	if Code(err) != "LIMIT" {
		t.Fatalf("expected LIMIT on oversize frame, got %v", err)
	}

	// Redirect on WS upgrade is rejected.
	mode = "redirect"
	err = c.Events(context.Background(), 0, func(json.RawMessage) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("expected redirect error, got %v", err)
	}

	// Context cancellation unblocks active subscription.
	mode = "hang"
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	err = c.Events(ctx, 0, func(json.RawMessage) error { return nil })
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded, got %v", err)
	}
}

func TestEventsRejectsUnreadyEventAndRedactsToken(t *testing.T) {
	const token = "example-ws-secret-0123456789abcdef012"
	mode := "unready"
	_, port := startLocalTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, brw := acceptWS(t, r, w)
		defer conn.Close()
		_, _, err := readServerWSFrame(brw.Reader)
		if err != nil {
			return
		}
		if mode == "unready" {
			_ = writeServerWSFrame(conn, wsOpText, []byte(`{"event":{"seq":1,"type":"message.created"}}`))
			return
		}
		_ = writeServerWSFrame(conn, wsOpText, []byte(`{"ready":true,"cursor":0}`))
		_ = writeServerWSFrame(conn, wsOpText, fmt.Appendf(nil, `{"error":{"code":"FORBIDDEN","message":"denied %s"}}`, token))
	}))

	c, err := New(port, token)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	called := false
	err = c.Events(context.Background(), 0, func(json.RawMessage) error {
		called = true
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "ready") {
		t.Fatalf("expected ready error, got %v", err)
	}
	if called {
		t.Fatalf("onEvent should not be called before ready")
	}

	mode = "error-echo"
	err = c.Events(context.Background(), 0, func(json.RawMessage) error { return nil })
	if Code(err) != "FORBIDDEN" {
		t.Fatalf("expected FORBIDDEN, got %v", err)
	}
	if strings.Contains(err.Error(), token) {
		t.Fatalf("WS error leaked token: %v", err)
	}
}

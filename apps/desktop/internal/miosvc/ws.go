package miosvc

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

const (
	wsOpContinuation = 0x0
	wsOpText         = 0x1
	wsOpBinary       = 0x2
	wsOpClose        = 0x8
	wsOpPing         = 0x9
	wsOpPong         = 0xa

	wsCloseNormal      = 1000
	wsCloseNoStatus    = 1005
	wsCloseInvalidData = 1007
	wsCloseTooBig      = 1009

	wsHandshakeTimeout = 10 * time.Second
)

type wsConn struct {
	rwc       io.ReadWriteCloser
	br        *bufio.Reader
	max       int64
	wmu       sync.Mutex
	closeSent atomic.Bool
	once      sync.Once
}

func acceptKey(key string) string {
	h := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	return base64.StdEncoding.EncodeToString(h[:])
}

func hasHeaderToken(headers []string, token string) bool {
	for _, header := range headers {
		for t := range strings.SplitSeq(header, ",") {
			if strings.EqualFold(strings.TrimSpace(t), token) {
				return true
			}
		}
	}
	return false
}

// dialWS opens a WebSocket connection strictly to 127.0.0.1:<port> with no
// Origin, no proxy, and no redirects.
func (c *Client) dialWS(ctx context.Context, path string) (*wsConn, error) {
	// Use a short-lived dial/handshake context so the upgrade cannot hang
	// indefinitely, while allowing the upgraded connection to outlive it.
	dialCtx, dialCancel := context.WithTimeout(ctx, wsHandshakeTimeout)
	defer dialCancel()

	req, err := c.newRequest(dialCtx, http.MethodGet, path, nil, "")
	if err != nil {
		return nil, err
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, fmt.Errorf("miosvc: ws key: %w", err)
	}
	key := base64.StdEncoding.EncodeToString(nonce[:])
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Sec-WebSocket-Key", key)
	req.Header.Set("Sec-WebSocket-Version", "13")
	req.Header.Del("Sec-WebSocket-Extensions")

	res, err := c.http.Do(req)
	if err != nil {
		return nil, sanitizeNetError(err, c.token)
	}
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		res.Body.Close()
		return nil, fmt.Errorf("miosvc: websocket redirect rejected (status %d)", res.StatusCode)
	}
	if res.StatusCode != http.StatusSwitchingProtocols {
		data, _ := readLimited(res.Body, MaxHTTPBodyBytes)
		res.Body.Close()
		var env envelope
		if len(data) > 0 && json.Unmarshal(data, &env) == nil && env.Error != nil {
			return nil, sanitizeAPIError(env.Error, c.token)
		}
		if res.StatusCode == http.StatusUnauthorized {
			return nil, &Error{Code: "UNAUTHENTICATED", Message: "websocket authentication failed"}
		}
		if res.StatusCode == http.StatusForbidden {
			return nil, &Error{Code: "FORBIDDEN", Message: "websocket forbidden"}
		}
		return nil, fmt.Errorf("miosvc: websocket handshake failed: %s", res.Status)
	}
	if !hasHeaderToken(res.Header.Values("Upgrade"), "websocket") ||
		!hasHeaderToken(res.Header.Values("Connection"), "upgrade") {
		res.Body.Close()
		return nil, errors.New("miosvc: server did not upgrade to websocket")
	}
	if accepts := res.Header.Values("Sec-WebSocket-Accept"); len(accepts) != 1 || accepts[0] != acceptKey(key) {
		res.Body.Close()
		return nil, errors.New("miosvc: invalid Sec-WebSocket-Accept")
	}
	rwc, ok := res.Body.(io.ReadWriteCloser)
	if !ok {
		res.Body.Close()
		return nil, errors.New("miosvc: http client does not support connection upgrade")
	}
	return &wsConn{
		rwc: rwc,
		br:  bufio.NewReader(rwc),
		max: MaxWSFrameBytes,
	}, nil
}

func (w *wsConn) terminate() {
	w.once.Do(func() {
		_ = w.rwc.Close()
	})
}

func (w *wsConn) closeGraceful() {
	_ = w.writeFrame(wsOpClose, binary.BigEndian.AppendUint16(nil, wsCloseNormal))
	w.terminate()
}

func (w *wsConn) writeText(p []byte) error {
	if int64(len(p)) > w.max {
		return &Error{Code: "LIMIT", Message: fmt.Sprintf("websocket message exceeds %d bytes", w.max)}
	}
	return w.writeFrame(wsOpText, p)
}

func (w *wsConn) writeFrame(op byte, p []byte) error {
	w.wmu.Lock()
	defer w.wmu.Unlock()
	if w.closeSent.Load() {
		return ErrClosed
	}
	if op == wsOpClose {
		w.closeSent.Store(true)
	}
	b := make([]byte, 0, 14+len(p))
	b = append(b, 0x80|op)
	const maskBit = 0x80
	switch n := len(p); {
	case n <= 125:
		b = append(b, maskBit|byte(n))
	case n <= 0xffff:
		b = append(b, maskBit|126)
		b = binary.BigEndian.AppendUint16(b, uint16(n))
	default:
		b = append(b, maskBit|127)
		b = binary.BigEndian.AppendUint64(b, uint64(n))
	}
	var mask [4]byte
	_, _ = rand.Read(mask[:])
	b = append(b, mask[:]...)
	for i, x := range p {
		b = append(b, x^mask[i%4])
	}
	_, err := w.rwc.Write(b)
	return err
}

func (w *wsConn) readFrame() (fin bool, op byte, payload []byte, err error) {
	var h [8]byte
	if _, err := io.ReadFull(w.br, h[:2]); err != nil {
		return false, 0, nil, err
	}
	fin, op = h[0]&0x80 != 0, h[0]&0x0f
	if h[0]&0x70 != 0 {
		return false, 0, nil, errors.New("miosvc: reserved websocket bits set")
	}
	if h[1]&0x80 != 0 {
		return false, 0, nil, errors.New("miosvc: server sent masked frame")
	}
	n := uint64(h[1] & 0x7f)
	switch n {
	case 126:
		if _, err := io.ReadFull(w.br, h[:2]); err != nil {
			return false, 0, nil, err
		}
		n = uint64(binary.BigEndian.Uint16(h[:2]))
	case 127:
		if _, err := io.ReadFull(w.br, h[:8]); err != nil {
			return false, 0, nil, err
		}
		n = binary.BigEndian.Uint64(h[:8])
		if n>>63 != 0 {
			return false, 0, nil, errors.New("miosvc: invalid websocket frame length")
		}
	}
	if op >= wsOpClose && (!fin || n > 125) {
		return false, 0, nil, errors.New("miosvc: invalid websocket control frame")
	}
	if n > uint64(w.max) {
		return false, 0, nil, &Error{Code: "LIMIT", Message: fmt.Sprintf("websocket frame exceeds %d bytes", w.max)}
	}
	if n <= 64<<10 {
		payload = make([]byte, n)
		_, err = io.ReadFull(w.br, payload)
	} else if payload, err = io.ReadAll(io.LimitReader(w.br, int64(n))); err == nil && uint64(len(payload)) < n {
		err = io.ErrUnexpectedEOF
	}
	if err != nil {
		return false, 0, nil, err
	}
	return fin, op, payload, nil
}

func (w *wsConn) readMessage() (byte, []byte, error) {
	var msgOp byte
	var data []byte
	for {
		fin, op, p, err := w.readFrame()
		if err != nil {
			return 0, nil, err
		}
		switch op {
		case wsOpPing:
			_ = w.writeFrame(wsOpPong, p)
			continue
		case wsOpPong:
			continue
		case wsOpClose:
			return wsOpClose, p, nil
		case wsOpContinuation:
			if msgOp == 0 {
				return 0, nil, errors.New("miosvc: unexpected continuation frame")
			}
		case wsOpText, wsOpBinary:
			if msgOp != 0 {
				return 0, nil, errors.New("miosvc: interleaved websocket message")
			}
			msgOp = op
		default:
			return 0, nil, fmt.Errorf("miosvc: unknown websocket opcode %d", op)
		}
		if int64(len(p)) > w.max-int64(len(data)) {
			return 0, nil, &Error{Code: "LIMIT", Message: fmt.Sprintf("websocket message exceeds %d bytes", w.max)}
		}
		data = append(data, p...)
		if fin {
			if msgOp == wsOpText && !utf8.Valid(data) {
				return 0, nil, errors.New("miosvc: websocket text frame is not valid UTF-8")
			}
			if data == nil {
				data = []byte{}
			}
			return msgOp, data, nil
		}
	}
}

type wsFrame struct {
	Ready  bool            `json:"ready"`
	Cursor int64           `json:"cursor"`
	Event  json.RawMessage `json:"event"`
	Error  *Error          `json:"error"`
}

// Events subscribes to WS /v1/events starting after the given global sequence
// number, invoking onEvent with each unwrapped event JSON payload. It returns
// an error when the connection drops, the server sends an error, onEvent fails,
// or ctx / Client is cancelled.
func (c *Client) Events(ctx context.Context, after int64, onEvent func(json.RawMessage) error) error {
	if c == nil {
		return ErrClosed
	}
	if onEvent == nil {
		return errors.New("miosvc: onEvent callback is required")
	}
	initPayload, err := json.Marshal(struct {
		After int64 `json:"after"`
	}{After: after})
	if err != nil {
		return err
	}
	return c.runSubscription(ctx, "/v1/events", initPayload, true, onEvent)
}

// Stream subscribes to WS /v1/stream for a single workspace resource, invoking
// onEvent with each unwrapped event JSON payload. It returns an error when the
// connection drops, the server sends an error, onEvent fails, or ctx / Client is cancelled.
func (c *Client) Stream(ctx context.Context, method, projectID string, params any, onEvent func(json.RawMessage) error) error {
	if c == nil {
		return ErrClosed
	}
	if method == "" {
		return &Error{Code: "INVALID_ARGUMENT", Message: "method is required"}
	}
	if onEvent == nil {
		return errors.New("miosvc: onEvent callback is required")
	}
	if params == nil {
		params = struct{}{}
	}
	initPayload, err := json.Marshal(rpcRequest{
		Method:    method,
		ProjectID: projectID,
		Params:    params,
	})
	if err != nil {
		return err
	}
	return c.runSubscription(ctx, "/v1/stream", initPayload, false, onEvent)
}

func (c *Client) runSubscription(ctx context.Context, path string, initPayload []byte, expectReady bool, onEvent func(json.RawMessage) error) error {
	subCtx, cleanup, err := c.bindContext(ctx)
	if err != nil {
		return err
	}
	defer cleanup()

	ws, err := c.dialWS(subCtx, path)
	if err != nil {
		return err
	}

	stopWatch := context.AfterFunc(subCtx, ws.terminate)
	defer func() {
		stopWatch()
		ws.terminate()
	}()

	if err := ws.writeText(initPayload); err != nil {
		if subCtx.Err() != nil {
			return subCtx.Err()
		}
		return err
	}

	ready := !expectReady
	for {
		op, data, err := ws.readMessage()
		if err != nil {
			if subCtx.Err() != nil {
				return subCtx.Err()
			}
			return fmt.Errorf("miosvc: subscription disconnected: %w", err)
		}
		if op == wsOpClose {
			if subCtx.Err() != nil {
				return subCtx.Err()
			}
			return errors.New("miosvc: subscription closed by server")
		}
		if op != wsOpText {
			ws.closeGraceful()
			return errors.New("miosvc: unexpected binary websocket frame")
		}

		var frame wsFrame
		if err := json.Unmarshal(data, &frame); err != nil {
			ws.closeGraceful()
			return fmt.Errorf("miosvc: invalid subscription frame: %w", err)
		}
		if frame.Error != nil {
			ws.closeGraceful()
			return sanitizeAPIError(frame.Error, c.token)
		}
		if !ready {
			if !frame.Ready {
				ws.closeGraceful()
				return errors.New("miosvc: expected ready frame")
			}
			ready = true
			continue
		}
		if len(frame.Event) == 0 {
			continue
		}
		if err := onEvent(frame.Event); err != nil {
			ws.closeGraceful()
			return err
		}
	}
}

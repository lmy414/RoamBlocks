package miosvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

func startLocalTestServer(t *testing.T, handler http.Handler) (*httptest.Server, int) {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen 127.0.0.1: %v", err)
	}
	srv := &httptest.Server{
		Listener: ln,
		Config:   &http.Server{Handler: handler},
	}
	srv.Start()
	t.Cleanup(srv.Close)
	port := ln.Addr().(*net.TCPAddr).Port
	return srv, port
}

func TestNewValidation(t *testing.T) {
	for _, port := range []int{0, -1, 65536} {
		if _, err := New(port, "valid-token-0123456789abcdef0123456789"); err == nil {
			t.Fatalf("expected error for port %d", port)
		}
	}
	for _, tok := range []string{
		"",
		"short-token",
		strings.Repeat("a", 31),
		strings.Repeat("a", 129),
		"invalid!token_0123456789abcdef01",
		"invalid token_0123456789abcdef01",
		"bad\ntoken_0123456789abcdef012345",
	} {
		if _, err := New(8080, tok); err == nil {
			t.Fatalf("expected error for invalid token %q", tok)
		}
	}
	for _, tok := range []string{
		strings.Repeat("a", 32),
		strings.Repeat("A9_-", 32), // 128 chars
	} {
		c, err := New(8080, tok)
		if err != nil {
			t.Fatalf("New valid len=%d: %v", len(tok), err)
		}
		_ = c.Close()
	}
}

func TestNewKeyFormatAndUniqueness(t *testing.T) {
	re := regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)
	seen := make(map[string]struct{}, 64)
	for i := 0; i < 64; i++ {
		k := NewKey()
		if !re.MatchString(k) {
			t.Fatalf("NewKey %q does not match id schema", k)
		}
		if _, dup := seen[k]; dup {
			t.Fatalf("duplicate NewKey %q", k)
		}
		seen[k] = struct{}{}
	}
}

func TestContractAndHeaders(t *testing.T) {
	const token = "example-token-0123456789abcdef012345"
	var port int
	_, port = startLocalTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/contract" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+token {
			t.Fatalf("Authorization = %q", got)
		}
		if got := r.Host; got != fmt.Sprintf("127.0.0.1:%d", port) {
			t.Fatalf("Host = %q", got)
		}
		if got := r.Header.Get("Origin"); got != "" {
			t.Fatalf("unexpected Origin %q", got)
		}
		if got := r.Header.Get("X-Forwarded-For"); got != "" {
			t.Fatalf("unexpected X-Forwarded-For %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":{"version":1,"methods":{"service.status":{}}}}`))
	}))

	c, err := New(port, token)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer c.Close()

	raw, err := c.Contract(context.Background())
	if err != nil {
		t.Fatalf("Contract: %v", err)
	}
	var parsed struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("unmarshal contract result: %v", err)
	}
	if parsed.Version != 1 {
		t.Fatalf("version = %d, want 1", parsed.Version)
	}
}

func TestCallModesAndProjectScope(t *testing.T) {
	const token = "example-token-0123456789abcdef012345"
	_, port := startLocalTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/rpc" {
			t.Fatalf("unexpected %s %s", r.Method, r.URL.Path)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Fatalf("Content-Type = %q", ct)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		var req map[string]any
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatal(err)
		}
		switch req["method"] {
		case "service.status":
			if _, hasPID := req["projectId"]; hasPID {
				t.Fatalf("projectId should be omitted when empty: %s", body)
			}
			if r.Header.Get("Idempotency-Key") != "" {
				t.Fatalf("unexpected Idempotency-Key on read")
			}
			params, ok := req["params"].(map[string]any)
			if !ok || len(params) != 0 {
				t.Fatalf("nil params should encode as {}: %s", body)
			}
			_, _ = w.Write([]byte(`{"result":{"available":false,"workspace":false,"cursor":7}}`))
		case "message.send":
			if req["projectId"] != "proj-1" {
				t.Fatalf("projectId = %v, want proj-1", req["projectId"])
			}
			if r.Header.Get("Idempotency-Key") != "idem-123" {
				t.Fatalf("Idempotency-Key = %q", r.Header.Get("Idempotency-Key"))
			}
			_, _ = w.Write([]byte(`{"result":{"id":"msg-1","state":"queued"}}`))
		default:
			t.Fatalf("unexpected method %v", req["method"])
		}
	}))

	c, err := New(port, token)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	var status struct {
		Available bool  `json:"available"`
		Cursor    int64 `json:"cursor"`
	}
	if err := c.Call(context.Background(), "service.status", "", nil, "", &status); err != nil {
		t.Fatalf("Call struct: %v", err)
	}
	if status.Cursor != 7 {
		t.Fatalf("cursor = %d, want 7", status.Cursor)
	}

	var raw json.RawMessage
	if err := c.Call(context.Background(), "message.send", "proj-1", map[string]any{"sessionId": "main", "text": "hi"}, "idem-123", &raw); err != nil {
		t.Fatalf("Call RawMessage: %v", err)
	}
	if string(raw) != `{"id":"msg-1","state":"queued"}` {
		t.Fatalf("raw = %s", raw)
	}

	if err := c.Call(context.Background(), "service.status", "", nil, "", nil); err != nil {
		t.Fatalf("Call nil out: %v", err)
	}
}

func TestStructuredErrorAndCode(t *testing.T) {
	const token = "example-token-0123456789abcdef012345"
	codes := []struct {
		code   string
		status int
	}{
		{"INVALID_ARGUMENT", 400},
		{"UNAUTHENTICATED", 401},
		{"FORBIDDEN", 403},
		{"NOT_FOUND", 404},
		{"CONFLICT", 409},
		{"LIMIT", 413},
		{"CANCELLED", 409},
		{"UNAVAILABLE", 503},
		{"INTERNAL", 500},
	}

	idx := 0
	_, port := startLocalTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tc := codes[idx]
		w.WriteHeader(tc.status)
		_, _ = fmt.Fprintf(w, `{"error":{"code":%q,"message":"boom %s"}}`, tc.code, tc.code)
	}))

	c, err := New(port, token)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	for i, tc := range codes {
		idx = i
		err := c.Call(context.Background(), "service.status", "", nil, "", nil)
		if err == nil {
			t.Fatalf("expected error for %s", tc.code)
		}
		if got := Code(err); got != tc.code {
			t.Fatalf("Code(err) = %q, want %q", got, tc.code)
		}
	}

	if Code(nil) != "" {
		t.Fatalf("Code(nil) should be empty")
	}
	if Code(errors.New("plain error")) != "" {
		t.Fatalf("Code(plain) should be empty")
	}
}

func TestMissingResultAndEchoedTokenRedaction(t *testing.T) {
	const token = "example-secret-token-0123456789abcdef"
	_, port := startLocalTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/contract":
			_, _ = w.Write([]byte(`{}`))
		case "/v1/rpc":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = fmt.Fprintf(w, `{"error":{"code":"UNAUTHENTICATED","message":"bad %s","details":{"token":%q}}}`, token, token)
		}
	}))

	c, err := New(port, token)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	if _, err := c.Contract(context.Background()); err == nil || !strings.Contains(err.Error(), "missing result") {
		t.Fatalf("expected missing result error, got %v", err)
	}

	err = c.Call(context.Background(), "service.status", "", nil, "", nil)
	if Code(err) != "UNAUTHENTICATED" {
		t.Fatalf("expected UNAUTHENTICATED, got %v", err)
	}
	if strings.Contains(err.Error(), token) {
		t.Fatalf("structured error leaked token: %v", err)
	}
	var apiErr *Error
	if errors.As(err, &apiErr) && strings.Contains(string(apiErr.Details), token) {
		t.Fatalf("structured error details leaked token: %s", apiErr.Details)
	}
}

func TestLimitsAndRedirectAndProxyAndOutOfBounds(t *testing.T) {
	const token = "example-limit-token-0123456789abcdef0"

	// Out-of-bounds address check.
	for _, bad := range []string{"localhost:8080", "192.168.1.10:8080", "[::1]:8080", "127.0.0.1:9999", "not-an-addr"} {
		if err := validateLocalAddr(bad, "127.0.0.1:8080"); err == nil {
			t.Fatalf("expected out-of-bounds error for %q", bad)
		}
	}

	// Poison proxy env vars: client must still connect directly to 127.0.0.1.
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	t.Setenv("ALL_PROXY", "http://127.0.0.1:1")

	_, port := startLocalTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/contract":
			// Redirect must not be followed.
			http.Redirect(w, r, "http://127.0.0.1:1/steal", http.StatusFound)
		case "/v1/rpc":
			body, _ := io.ReadAll(r.Body)
			if strings.Contains(string(body), "oversize-resp") {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"result":"` + strings.Repeat("a", MaxHTTPBodyBytes+64) + `"}`))
				return
			}
			_, _ = w.Write([]byte(`{"result":{"ok":true}}`))
		}
	}))

	c, err := New(port, token)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	// Redirect rejected.
	if _, err := c.Contract(context.Background()); err == nil {
		t.Fatalf("expected redirect error")
	}

	// Oversized request rejected before sending.
	big := map[string]string{"blob": strings.Repeat("x", MaxHTTPBodyBytes+100)}
	if err := c.Call(context.Background(), "message.send", "", big, NewKey(), nil); Code(err) != "LIMIT" {
		t.Fatalf("expected LIMIT for oversized request, got %v", err)
	}

	// Oversized response rejected.
	if err := c.Call(context.Background(), "oversize-resp", "", nil, "", nil); Code(err) != "LIMIT" {
		t.Fatalf("expected LIMIT for oversized response, got %v", err)
	}

	// Normal call succeeds despite poisoned HTTP_PROXY.
	var out map[string]bool
	if err := c.Call(context.Background(), "service.status", "", nil, "", &out); err != nil || !out["ok"] {
		t.Fatalf("expected direct call to succeed, got out=%v err=%v", out, err)
	}
}

func TestCancelCloseAndCredentialProtection(t *testing.T) {
	const token = "example-cancel-token-0123456789abcdef"
	_, port := startLocalTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))

	c, err := New(port, token)
	if err != nil {
		t.Fatal(err)
	}

	// Token must never appear in String / GoString.
	if strings.Contains(fmt.Sprint(c), token) || strings.Contains(fmt.Sprintf("%#v", c), token) {
		t.Fatalf("Client leaked token in string representation")
	}

	// Context cancellation.
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	_, err = c.Contract(ctx)
	if err == nil {
		t.Fatalf("expected cancellation error")
	}
	if strings.Contains(err.Error(), token) {
		t.Fatalf("error leaked token: %v", err)
	}

	// Close prevents subsequent calls.
	if err := c.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := c.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if err := c.Call(context.Background(), "service.status", "", nil, "", nil); !errors.Is(err, ErrClosed) {
		t.Fatalf("expected ErrClosed, got %v", err)
	}
}

func TestReadEnvAndFromEnv(t *testing.T) {
	t.Setenv("MIO_PORT", "43123")
	t.Setenv("MIO_TOKEN", "env-token-0123456789abcdef0123456789ab")
	t.Setenv("MIO_CLIENT_DIR", "/tmp/mio-client-test")

	cfg, err := ReadEnv()
	if err != nil {
		t.Fatalf("ReadEnv: %v", err)
	}
	if cfg.Port != 43123 || cfg.ClientDir != "/tmp/mio-client-test" {
		t.Fatalf("unexpected cfg: %+v", cfg)
	}
	if strings.Contains(fmt.Sprint(cfg), cfg.Token) || strings.Contains(fmt.Sprintf("%#v", cfg), cfg.Token) {
		t.Fatalf("EnvConfig leaked token in fmt output")
	}
	c, err := FromEnv()
	if err != nil {
		t.Fatalf("FromEnv: %v", err)
	}
	_ = c.Close()

	t.Setenv("MIO_PORT", "0")
	if _, err := FromEnv(); err == nil {
		t.Fatalf("expected error for invalid MIO_PORT")
	}
}

func TestPickRootWaitsBeyondOrdinaryHeadersAndStillCancels(t *testing.T) {
	var release = make(chan struct{})
	started := make(chan string, 4)
	_, port := startLocalTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req rpcRequest
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			return
		}
		started <- req.Method
		select {
		case <-release:
			io.WriteString(w, `{"result":{"path":null}}`)
		case <-r.Context().Done():
		}
	}))
	c, err := New(port, strings.Repeat("a", 32))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.http.Transport.(*http.Transport).ResponseHeaderTimeout = 25 * time.Millisecond

	done := make(chan error, 1)
	go func() { done <- c.Call(context.Background(), methodPickRoot, "", nil, "", nil) }()
	select {
	case got := <-started:
		if got != methodPickRoot {
			t.Fatalf("request method = %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("picker request never arrived")
	}
	if err := c.Call(context.Background(), "project.list", "", nil, "", nil); err == nil || !strings.Contains(err.Error(), "timeout awaiting response headers") {
		t.Fatalf("ordinary header timeout = %v", err)
	}
	select {
	case err := <-done:
		t.Fatalf("picker stopped waiting before user response: %v", err)
	default:
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	if err := c.Call(ctx, methodPickRoot, "", nil, "", nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("picker missed caller deadline: %v", err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatalf("picker could not read delayed response: %v", err)
	}
}

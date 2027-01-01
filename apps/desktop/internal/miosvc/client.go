// Package miosvc implements the native Go client for the local Mio v1 service.
package miosvc

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// MaxHTTPBodyBytes is the maximum HTTP request and response body size (8 MiB),
	// matching services/mio/server.mjs.
	MaxHTTPBodyBytes = 8 * 1024 * 1024

	// MaxWSFrameBytes is the maximum WebSocket frame/message size (4 MiB),
	// matching services/mio/server.mjs.
	MaxWSFrameBytes = 4 * 1024 * 1024

	defaultRPCTimeout  = 30 * time.Second
	pickRootRPCTimeout = 5 * time.Minute
	methodPickRoot     = "project.pickRoot"
)

// ErrClosed is returned when an operation is attempted on a closed Client.
var ErrClosed = errors.New("miosvc: client closed")

// Error represents a structured error returned by the Mio v1 service.
type Error struct {
	Code    string          `json:"code"`
	Message string          `json:"message"`
	Details json.RawMessage `json:"details,omitempty"`
}

// Error implements the error interface without exposing any credentials.
func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Message == "" {
		return e.Code
	}
	if e.Code == "" {
		return e.Message
	}
	return e.Code + ": " + e.Message
}

// Code extracts the structured Mio error code from err, or returns "" if err
// is nil or not a structured *miosvc.Error.
func Code(err error) string {
	var apiErr *Error
	if errors.As(err, &apiErr) && apiErr != nil {
		return apiErr.Code
	}
	return ""
}

// NewKey generates a random idempotency key matching the Mio v1 id schema
// (^[a-zA-Z0-9_-]+$, maxLength 80).
func NewKey() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// Fallback to timestamp + counter only if crypto/rand fails unexpectedly.
		return fmt.Sprintf("k-%d", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// EnvConfig holds launcher-provided environment settings for the GUI client.
type EnvConfig struct {
	Port      int
	Token     string
	ClientDir string
}

// String redacts Token so EnvConfig cannot leak credentials via fmt.
func (e EnvConfig) String() string {
	return fmt.Sprintf("miosvc.EnvConfig{Port:%d, ClientDir:%q}", e.Port, e.ClientDir)
}

// GoString redacts Token for %#v formatting.
func (e EnvConfig) GoString() string {
	return e.String()
}

// ReadEnv reads MIO_PORT, MIO_TOKEN, and MIO_CLIENT_DIR from the process environment.
func ReadEnv() (EnvConfig, error) {
	portStr := strings.TrimSpace(os.Getenv("MIO_PORT"))
	if portStr == "" {
		return EnvConfig{}, errors.New("miosvc: MIO_PORT is not set")
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return EnvConfig{}, fmt.Errorf("miosvc: invalid MIO_PORT %q", portStr)
	}
	token := os.Getenv("MIO_TOKEN")
	if err := validateToken(token); err != nil {
		return EnvConfig{}, err
	}
	return EnvConfig{
		Port:      port,
		Token:     token,
		ClientDir: strings.TrimSpace(os.Getenv("MIO_CLIENT_DIR")),
	}, nil
}

// FromEnv constructs a Client using MIO_PORT and MIO_TOKEN from the process environment.
func FromEnv() (*Client, error) {
	cfg, err := ReadEnv()
	if err != nil {
		return nil, err
	}
	return New(cfg.Port, cfg.Token)
}

// Client communicates with a local Mio v1 service bound exclusively to 127.0.0.1.
type Client struct {
	port       int
	host       string
	token      string
	http       *http.Client
	pickerHTTP *http.Client
	dialer     *net.Dialer

	mu     sync.Mutex
	closed bool
	nextID uint64
	cancel map[uint64]context.CancelFunc
}

// String redacts credentials so Client cannot accidentally leak the token via fmt.
func (c *Client) String() string {
	if c == nil {
		return "<nil>"
	}
	return fmt.Sprintf("miosvc.Client{host:%s}", c.host)
}

// GoString redacts credentials for %#v formatting.
func (c *Client) GoString() string {
	return c.String()
}

// New creates a Client connected to 127.0.0.1:<port> with the given bearer token.
// System proxies and HTTP redirects are disabled.
func New(port int, token string) (*Client, error) {
	if port < 1 || port > 65535 {
		return nil, fmt.Errorf("miosvc: port %d out of range 1..65535", port)
	}
	if err := validateToken(token); err != nil {
		return nil, err
	}
	host := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	transport := &http.Transport{
		Proxy: nil, // Never use HTTP_PROXY / HTTPS_PROXY / ALL_PROXY.
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if err := validateLocalAddr(addr, host); err != nil {
				return nil, err
			}
			return dialer.DialContext(ctx, "tcp4", host)
		},
		ResponseHeaderTimeout: 15 * time.Second,
		DisableCompression:    false,
		MaxIdleConns:          16,
		IdleConnTimeout:       30 * time.Second,
	}
	httpClient := &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	// The picker waits for a human before it can return headers. Use the same
	// loopback-only transport policy, but let the bounded request context
	// govern its wait instead of the ordinary 15-second header timeout.
	pickerTransport := transport.Clone()
	pickerTransport.ResponseHeaderTimeout = 0
	pickerHTTP := *httpClient
	pickerHTTP.Transport = pickerTransport
	return &Client{
		pickerHTTP: &pickerHTTP,
		port:       port,
		host:       host,
		token:      token,
		http:       httpClient,
		dialer:     dialer,
		cancel:     make(map[uint64]context.CancelFunc),
	}, nil
}

func validateToken(token string) error {
	if len(token) < 32 || len(token) > 128 {
		return errors.New("miosvc: token length must be 32..128 characters")
	}
	for i := 0; i < len(token); i++ {
		b := token[i]
		isWord := (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '-'
		if !isWord {
			return errors.New("miosvc: token must match ^[A-Za-z0-9_-]{32,128}$")
		}
	}
	return nil
}

func validateLocalAddr(addr, expectedHost string) error {
	h, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("miosvc: invalid target address %q", addr)
	}
	if h != "127.0.0.1" || addr != expectedHost {
		return fmt.Errorf("miosvc: address %q is outside 127.0.0.1", addr)
	}
	return nil
}

// Close closes the client, cancels active streams/subscriptions, and releases idle connections.
func (c *Client) Close() error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	cancels := make([]context.CancelFunc, 0, len(c.cancel))
	for _, fn := range c.cancel {
		cancels = append(cancels, fn)
	}
	c.cancel = nil
	c.mu.Unlock()

	for _, fn := range cancels {
		fn()
	}
	if c.http != nil {
		c.http.CloseIdleConnections()
	}
	if c.pickerHTTP != nil {
		c.pickerHTTP.CloseIdleConnections()
	}
	return nil
}

func (c *Client) bindContext(ctx context.Context) (context.Context, func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, nil, ErrClosed
	}
	subCtx, cancel := context.WithCancel(ctx)
	c.nextID++
	id := c.nextID
	c.cancel[id] = cancel
	c.mu.Unlock()

	cleanup := func() {
		c.mu.Lock()
		if c.cancel != nil {
			delete(c.cancel, id)
		}
		c.mu.Unlock()
		cancel()
	}
	return subCtx, cleanup, nil
}

type rpcRequest struct {
	Method    string `json:"method"`
	ProjectID string `json:"projectId,omitempty"`
	Params    any    `json:"params"`
}

type envelope struct {
	Result json.RawMessage `json:"result"`
	Error  *Error          `json:"error"`
}

// Contract fetches GET /v1/contract and returns the raw result JSON.
func (c *Client) Contract(ctx context.Context) (json.RawMessage, error) {
	if c == nil {
		return nil, ErrClosed
	}
	subCtx, cleanup, err := c.bindContext(ctx)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	if _, hasDeadline := subCtx.Deadline(); !hasDeadline {
		var timeoutCancel context.CancelFunc
		subCtx, timeoutCancel = context.WithTimeout(subCtx, defaultRPCTimeout)
		defer timeoutCancel()
	}

	req, err := c.newRequest(subCtx, http.MethodGet, "/v1/contract", nil, "")
	if err != nil {
		return nil, err
	}
	return c.doEnvelope(c.http, req)
}

// Call invokes POST /v1/rpc for the given method, optional projectID, params, and
// optional idempotency key. It decodes the response result into out (supporting
// *json.RawMessage, or discarding result when out is nil).
func (c *Client) Call(ctx context.Context, method, projectID string, params any, key string, out any) error {
	if c == nil {
		return ErrClosed
	}
	if method == "" {
		return &Error{Code: "INVALID_ARGUMENT", Message: "method is required"}
	}
	subCtx, cleanup, err := c.bindContext(ctx)
	if err != nil {
		return err
	}
	defer cleanup()
	httpClient := c.http
	if method == methodPickRoot {
		var timeoutCancel context.CancelFunc
		subCtx, timeoutCancel = context.WithTimeout(subCtx, pickRootRPCTimeout)
		defer timeoutCancel()
		httpClient = c.pickerHTTP
	} else if _, hasDeadline := subCtx.Deadline(); !hasDeadline {
		var timeoutCancel context.CancelFunc
		subCtx, timeoutCancel = context.WithTimeout(subCtx, defaultRPCTimeout)
		defer timeoutCancel()
	}

	if params == nil {
		params = struct{}{}
	}
	payload, err := json.Marshal(rpcRequest{
		Method:    method,
		ProjectID: projectID,
		Params:    params,
	})
	if err != nil {
		return fmt.Errorf("miosvc: encode request: %w", err)
	}
	if len(payload) > MaxHTTPBodyBytes {
		return &Error{Code: "LIMIT", Message: fmt.Sprintf("request body exceeds %d bytes", MaxHTTPBodyBytes)}
	}

	req, err := c.newRequest(subCtx, http.MethodPost, "/v1/rpc", bytes.NewReader(payload), key)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	result, err := c.doEnvelope(httpClient, req)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if rawOut, ok := out.(*json.RawMessage); ok {
		*rawOut = append((*rawOut)[:0], result...)
		return nil
	}
	if err := json.Unmarshal(result, out); err != nil {
		return fmt.Errorf("miosvc: decode result: %w", err)
	}
	return nil
}

func (c *Client) newRequest(ctx context.Context, method, path string, body io.Reader, key string) (*http.Request, error) {
	urlStr := "http://" + c.host + path
	req, err := http.NewRequestWithContext(ctx, method, urlStr, body)
	if err != nil {
		return nil, fmt.Errorf("miosvc: build request: %w", err)
	}
	req.Host = c.host
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Del("Origin")
	req.Header.Del("X-Forwarded-For")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	return req, nil
}

func (c *Client) doEnvelope(client *http.Client, req *http.Request) (json.RawMessage, error) {
	resp, err := client.Do(req)
	if err != nil {
		return nil, sanitizeNetError(err, c.token)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, fmt.Errorf("miosvc: unexpected redirect status %d", resp.StatusCode)
	}

	data, err := readLimited(resp.Body, MaxHTTPBodyBytes)
	if err != nil {
		return nil, err
	}

	var env envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("miosvc: invalid JSON response (status %d): %w", resp.StatusCode, err)
	}
	if env.Error != nil {
		return nil, sanitizeAPIError(env.Error, c.token)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("miosvc: unexpected status %d", resp.StatusCode)
	}
	if len(bytes.TrimSpace(env.Result)) == 0 {
		return nil, errors.New("miosvc: missing result in 2xx response")
	}
	return env.Result, nil
}

func readLimited(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, &Error{Code: "LIMIT", Message: fmt.Sprintf("response exceeds %d bytes", limit)}
	}
	return data, nil
}

func sanitizeNetError(err error, token string) error {
	if err == nil || token == "" {
		return err
	}
	msg := err.Error()
	if strings.Contains(msg, token) {
		return errors.New(strings.ReplaceAll(msg, token, "[REDACTED]"))
	}
	return err
}

func sanitizeAPIError(apiErr *Error, token string) *Error {
	if apiErr == nil || token == "" {
		return apiErr
	}
	out := *apiErr
	if strings.Contains(out.Message, token) {
		out.Message = strings.ReplaceAll(out.Message, token, "[REDACTED]")
	}
	if len(out.Details) > 0 && bytes.Contains(out.Details, []byte(token)) {
		out.Details = json.RawMessage(strings.ReplaceAll(string(out.Details), token, "[REDACTED]"))
	}
	return &out
}

// FILE SPECIFICATION — L2 STANDARD
// Path: internal/provider/provider.go
// Milestone: M1
// Owner: M1-T02
//
// Purpose / responsibilities:
// Define canonical one-attempt provider and stream contracts, separate embeddings when supported.
//
// Boundaries / invariants:
// No retry/fallback ownership; capabilities resolved per target.
//
// Dependency boundary:
// Canonical request/response and normalized provider contracts; approved HTTP/SDK transport; no routing or billing implementation.
//
// Contract:
// Context + registered target + canonical request -> normalized response or stream/outcome; one external attempt.
//
// Verification expectations:
// Test adapter contract compatibility and cancellation semantics.
//
// Task requirement context: GW-M1-T02-R01, GW-M1-T02-R02
// Task prerequisites: M1-T01
// References: tasks/M1-PROVIDER-INFERENCE/M1-T02-PROVIDER-ADAPTERS/TASK.md, docs/API_CONTRACTS.md, docs/DATA_CONTRACTS.md, docs/FAILURE_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package provider

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"mime"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	sdk "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/packages/ssestream"

	"hybrid-ai-gateway/internal/inference"
)

type Completion interface {
	Complete(context.Context, inference.ChatRequest, int64) (inference.ChatResponse, error)
	Stream(context.Context, inference.ChatRequest, int64, func(inference.StreamEvent) error) error
}
type Embeddings interface {
	Embed(context.Context, inference.EmbeddingRequest) (inference.EmbeddingResponse, error)
}

// Codec contains wire translation only. Each stream gets a fresh decoder state.
type Codec interface {
	Chat(inference.ChatRequest) (string, any, error)
	Response([]byte) (inference.ChatResponse, error)
	Events() EventDecoder
	Embedding(inference.EmbeddingRequest) (string, any, error)
	EmbeddingResponse([]byte) (inference.EmbeddingResponse, error)
	Headers(string) http.Header
}
type EventDecoder interface {
	Decode(string, []byte) ([]inference.StreamEvent, bool, error)
}

// Config is supplied by trusted composition, never decoded from a client request.
// BaseURL includes the API version prefix. Target identifies exactly one model version.
type EndpointPolicy interface {
	ValidateURL(*url.URL) error
	DialContext(context.Context, string, string) (net.Conn, error)
	TLSConfig() *tls.Config
}

type Config struct {
	EndpointPolicy    EndpointPolicy
	UpstreamModel     string
	BaseURL           string
	Target            inference.Target
	APIKey            string
	Timeout           time.Duration
	MaxResponseBytes  int64
	AllowLoopbackHTTP bool
}
type Client struct {
	config    Config
	codec     Codec
	transport *http.Transport
	sdk       sdk.Client
}

func New(c Config, codec Codec) (*Client, error) {
	u, e := url.Parse(c.BaseURL)
	if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || codec == nil {
		return nil, Failure("invalid_endpoint", 400, inference.NotSent)
	}
	ip := net.ParseIP(u.Hostname())
	if c.EndpointPolicy == nil && !(u.Scheme == "http" && c.AllowLoopbackHTTP && ip != nil && ip.IsLoopback()) {
		return nil, Failure("invalid_endpoint", 400, inference.NotSent)
	}
	id := c.Target.Identity
	if id.ProviderID == "" || id.ModelID == "" || id.Version == "" || id.EndpointID == "" {
		return nil, Failure("invalid_identity", 400, inference.NotSent)
	}
	if c.Timeout <= 0 || c.MaxResponseBytes <= 0 || c.MaxResponseBytes > 16<<20 {
		return nil, Failure("invalid_limits", 400, inference.NotSent)
	}
	tr := &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext, MaxIdleConns: 32, MaxIdleConnsPerHost: 8, MaxConnsPerHost: 32, IdleConnTimeout: 60 * time.Second, TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: c.Timeout, DisableCompression: true}
	if c.EndpointPolicy != nil {
		if c.EndpointPolicy.ValidateURL(u) != nil {
			return nil, Failure("endpoint_policy_denied", 403, inference.NotSent)
		}
		tlsConfig := c.EndpointPolicy.TLSConfig()
		if tlsConfig == nil || tlsConfig.InsecureSkipVerify || tlsConfig.ServerName != u.Hostname() || tlsConfig.MinVersion < tls.VersionTLS12 {
			return nil, Failure("invalid_tls_policy", 400, inference.NotSent)
		}
		tr.DialContext = c.EndpointPolicy.DialContext
		tr.TLSClientConfig = tlsConfig.Clone()
		tr.DisableKeepAlives = true
		tr.ForceAttemptHTTP2 = false
		tr.Protocols = new(http.Protocols)
		tr.Protocols.SetHTTP1(true)
	}
	// A non-replayable POST body prevents Transport's retry on reused connections.
	h := &http.Client{Transport: tr, Timeout: c.Timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	client := &Client{config: c, codec: codec, transport: tr}
	h.Transport = &singleAttemptTransport{base: tr, config: c, headers: codec.Headers(c.APIKey)}
	// Only the SDK's documented generic Post API is used. Explicit Options remove
	// ambient API keys, organizations, projects and custom-header environment defaults.
	client.sdk = sdk.NewClient()
	client.sdk.Options = []option.RequestOption{option.WithBaseURL(strings.TrimRight(c.BaseURL, "/") + "/"), option.WithHTTPClient(h), option.WithMaxRetries(0)}
	return client, nil
}
func (c *Client) Close()                   { c.transport.CloseIdleConnections() }
func (c *Client) Target() inference.Target { return c.config.Target }
func (c *Client) capabilities() inference.Capabilities {
	return inference.EffectiveCapabilities(c.config.Target.ModelCapabilities, c.config.Target.EndpointCapabilities)
}
func (c *Client) check(r inference.ChatRequest, n int64) error {
	if r.Model != c.config.Target.Identity.ModelID {
		return Failure("model_mismatch", 400, inference.NotSent)
	}
	if e := inference.ValidateChat(r, c.capabilities(), n); e != nil {
		return Failure("unsupported_request", 400, inference.NotSent)
	}
	return nil
}
func (c *Client) call(ctx context.Context, path string, payload any) (*http.Response, error) {
	if ctx.Err() != nil {
		return nil, Failure("cancelled", 499, inference.NotSent)
	}
	state := &attemptState{}
	ctx = context.WithValue(ctx, attemptKey{}, state)
	trace := &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { state.connected.Store(true) }}
	ctx = httptrace.WithClientTrace(ctx, trace)
	var response *http.Response
	err := c.sdk.Post(ctx, path, payload, &response)
	if response != nil && (response.StatusCode < 200 || response.StatusCode >= 300) {
		_ = response.Body.Close()
		return nil, HTTPError(response.StatusCode, response.Header.Get("Retry-After"))
	}
	if err != nil {
		if response != nil && response.Body != nil {
			_ = response.Body.Close()
		}
		certainty := inference.NotSent
		if state.connected.Load() {
			certainty = inference.PossiblySent
		}
		if state.responded.Load() {
			certainty = inference.Confirmed
		}
		code := "transport_error"
		if errors.Is(ctx.Err(), context.Canceled) {
			code = "cancelled"
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			code = "deadline_exceeded"
		}
		return nil, Failure(code, 502, certainty)
	}
	if response == nil {
		return nil, Failure("malformed_response", 502, inference.PossiblySent)
	}
	return response, nil
}

func (c *Client) read(resp *http.Response) ([]byte, error) {
	defer resp.Body.Close()
	b, e := io.ReadAll(io.LimitReader(resp.Body, c.config.MaxResponseBytes+1))
	if e != nil || int64(len(b)) > c.config.MaxResponseBytes {
		return nil, Failure("invalid_response", 502, inference.Confirmed)
	}
	return b, nil
}
func (c *Client) Complete(ctx context.Context, r inference.ChatRequest, n int64) (inference.ChatResponse, error) {
	var zero inference.ChatResponse
	if r.Stream {
		return zero, Failure("stream_flag_mismatch", 400, inference.NotSent)
	}
	if e := c.check(r, n); e != nil {
		return zero, e
	}
	ctx, cancel := context.WithDeadline(ctx, r.Deadline)
	defer cancel()
	wire := r
	if c.config.UpstreamModel != "" {
		wire.Model = c.config.UpstreamModel
	}
	path, payload, e := c.codec.Chat(wire)
	if e != nil {
		return zero, e
	}
	resp, e := c.call(ctx, path, payload)
	if e != nil {
		return zero, e
	}
	b, e := c.read(resp)
	if e != nil {
		return zero, e
	}
	out, e := c.codec.Response(b)
	if e != nil {
		return zero, Failure("malformed_response", 502, inference.Confirmed)
	}
	if len(out.Choices) == 0 || inference.ValidateUsage(out.Usage) != nil {
		return zero, Failure("malformed_response", 502, inference.Confirmed)
	}
	out.Target = c.config.Target.Identity
	return out, nil
}
func (c *Client) Embed(ctx context.Context, r inference.EmbeddingRequest) (inference.EmbeddingResponse, error) {
	var zero inference.EmbeddingResponse
	if r.Model != c.config.Target.Identity.ModelID || inference.ValidateEmbedding(r, c.capabilities()) != nil {
		return zero, Failure("unsupported_embedding", 400, inference.NotSent)
	}
	wire := r
	if c.config.UpstreamModel != "" {
		wire.Model = c.config.UpstreamModel
	}
	path, payload, e := c.codec.Embedding(wire)
	if e != nil {
		return zero, e
	}
	resp, e := c.call(ctx, path, payload)
	if e != nil {
		return zero, e
	}
	b, e := c.read(resp)
	if e != nil {
		return zero, e
	}
	out, e := c.codec.EmbeddingResponse(b)
	if e != nil || len(out.Data) != len(r.Input) || inference.ValidateUsage(out.Usage) != nil {
		return zero, Failure("malformed_response", 502, inference.Confirmed)
	}
	for i, v := range out.Data {
		for _, value := range v.Vector {
			if math.IsNaN(value) || math.IsInf(value, 0) {
				return zero, Failure("malformed_response", 502, inference.Confirmed)
			}
		}
		if v.Index != i || len(v.Vector) == 0 {
			return zero, Failure("malformed_response", 502, inference.Confirmed)
		}
	}
	out.Target = c.config.Target.Identity
	return out, nil
}

// Stream delivers canonical events to its consumer. It never writes downstream HTTP.
// The consumer owns response commitment, buffering and downstream cancellation.
func (c *Client) Stream(ctx context.Context, r inference.ChatRequest, n int64, emit func(inference.StreamEvent) error) error {
	if emit == nil || !r.Stream {
		return Failure("invalid_stream", 400, inference.NotSent)
	}
	if e := c.check(r, n); e != nil {
		return e
	}
	ctx, cancel := context.WithDeadline(ctx, r.Deadline)
	defer cancel()
	wire := r
	if c.config.UpstreamModel != "" {
		wire.Model = c.config.UpstreamModel
	}
	path, payload, e := c.codec.Chat(wire)
	if e != nil {
		return e
	}
	resp, e := c.call(ctx, path, payload)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	media, _, parseErr := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if parseErr != nil || media != "text/event-stream" {
		return Failure("invalid_stream_type", 502, inference.Confirmed)
	}
	decoder := c.codec.Events()
	body := &streamBody{ReadCloser: resp.Body}
	resp.Body = body
	frames := ssestream.NewDecoder(resp)
	if frames == nil {
		return Failure("invalid_stream", 502, inference.Confirmed)
	}
	defer frames.Close()
	fail := func() error {
		err := Failure("incomplete_stream", 502, inference.Confirmed)
		if callbackErr := emit(inference.StreamEvent{Kind: inference.TerminalFailure, Error: err}); callbackErr != nil {
			return callbackErr
		}
		return err
	}
	for frames.Next() {
		frame := frames.Event()
		data := []byte(strings.TrimSuffix(string(frame.Data), "\n"))
		if int64(len(data)) > c.config.MaxResponseBytes || !utf8.Valid(data) {
			return fail()
		}
		events, done, err := decoder.Decode(frame.Type, data)
		if err != nil {
			return fail()
		}
		for _, event := range events {
			if inference.ValidateEvent(event) != nil {
				return fail()
			}
			if err := emit(event); err != nil {
				return err
			}
		}
		if done {
			return emit(inference.StreamEvent{Kind: inference.TerminalSuccess})
		}
	}

	if frames.Err() != nil || !body.completeFrame() {
		return fail()
	}
	_, done, err := decoder.Decode("", nil)
	if err == nil && done {
		return emit(inference.StreamEvent{Kind: inference.TerminalSuccess})
	}
	return fail()
}

type attemptKey struct{}
type attemptState struct {
	calls     atomic.Int32
	connected atomic.Bool
	responded atomic.Bool
}

type singleAttemptTransport struct {
	base    *http.Transport
	config  Config
	headers http.Header
}

func (t *singleAttemptTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	state, ok := request.Context().Value(attemptKey{}).(*attemptState)
	if !ok || state.calls.Add(1) != 1 {
		return nil, errors.New("multiple upstream attempts denied")
	}
	base, err := url.Parse(t.config.BaseURL)
	if err != nil || request.Method != http.MethodPost || request.URL.Scheme != base.Scheme || request.URL.Host != base.Host {
		return nil, errors.New("upstream target denied")
	}
	if t.config.EndpointPolicy != nil && t.config.EndpointPolicy.ValidateURL(request.URL) != nil {
		return nil, errors.New("upstream policy denied")
	}
	copy := request.Clone(request.Context())
	copy.Header = t.headers.Clone()
	copy.Header.Set("Content-Type", "application/json")
	copy.GetBody = nil
	response, err := t.base.RoundTrip(copy)
	if response != nil {
		state.responded.Store(true)
		response.Body = &boundedBody{ReadCloser: response.Body, remaining: t.config.MaxResponseBytes}
	}
	return response, err
}

type boundedBody struct {
	io.ReadCloser
	remaining int64
}

func (b *boundedBody) Read(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	if b.remaining <= 0 {
		// Probe one byte to distinguish a body exactly at the limit from overflow.
		var probe [1]byte
		count, err := b.ReadCloser.Read(probe[:])
		if count > 0 {
			return 0, errors.New("upstream response budget exceeded")
		}
		return 0, err
	}
	if int64(len(data)) > b.remaining {
		data = data[:b.remaining]
	}
	count, err := b.ReadCloser.Read(data)
	b.remaining -= int64(count)
	return count, err
}

// The SDK decoder discards an unfinished SSE frame at EOF. Preserve the trailing
// boundary so Gemini EOF cannot turn a truncated final frame into success.
type streamBody struct {
	io.ReadCloser
	tail []byte
}

func (b *streamBody) Read(data []byte) (int, error) {
	count, err := b.ReadCloser.Read(data)
	if count >= 4 {
		b.tail = append(b.tail[:0], data[count-4:count]...)
	} else if count > 0 {
		b.tail = append(b.tail, data[:count]...)
		if len(b.tail) > 4 {
			b.tail = append(b.tail[:0], b.tail[len(b.tail)-4:]...)
		}
	}
	return count, err
}
func (b *streamBody) completeFrame() bool {
	return strings.HasSuffix(string(b.tail), "\n\n") || strings.HasSuffix(string(b.tail), "\r\n\r\n")
}

// Configuration and clients can contain recoverable provider credentials.
func (Config) String() string                { return "provider config [REDACTED]" }
func (c Config) GoString() string            { return c.String() }
func (Config) LogValue() slog.Value          { return slog.StringValue("provider config [REDACTED]") }
func (Config) MarshalJSON() ([]byte, error)  { return json.Marshal("[REDACTED]") }
func (*Client) String() string               { return "provider client [REDACTED]" }
func (c *Client) GoString() string           { return c.String() }
func (*Client) LogValue() slog.Value         { return slog.StringValue("provider client [REDACTED]") }
func (*Client) MarshalJSON() ([]byte, error) { return json.Marshal("[REDACTED]") }

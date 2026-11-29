# Local API Gateway MVP Implementation Plan

> **For agentic workers:** Execute the tasks in order in this session. Each task follows a test-first cycle and ends with a focused verification.

**Goal:** Implement a localhost-only Go reverse proxy that distributes ordinary requests across user-provided API keys, streams upstream responses, and handles only safe, pre-send network retries.

**Architecture:** A small executable loads and validates environment configuration, constructs a thread-safe in-memory key manager and a `httputil.ReverseProxy` handler, then serves only on a loopback address. The proxy observes upstream results through the `KeyManager` callback; a retrying transport retries only classified dial errors and never changes keys because of an HTTP status.

**Tech Stack:** Go 1.22+, standard library (`net/http`, `net/http/httputil`, `sync`, `log/slog`, `testing`); no frontend or Wails dependencies in this MVP.

**Spec:** `docs/superpowers/specs/2026-11-29-local-api-gateway-mvp-design.md`

## Global Constraints

- Go HTTP server, defaulting to `127.0.0.1:3000`; any configurable listen address must remain loopback-only.
- Configurable HTTP(S) upstream base URL and a pool of user-provided API keys, loaded from environment variables into memory.
- `httputil.ReverseProxy` for OpenAI-compatible paths, streaming responses, and WebSocket upgrades supported by Go's reverse proxy.
- Thread-safe, in-memory round-robin key manager.
- On upstream `401`, mark the selected key invalid and exclude it from future selection. Do not retry that request.
- On upstream `429`, return the upstream status and body unchanged; do not rotate keys or retry.
- Bounded retries only for positively identified connection-establishment failures that happen before a connection/request is sent. Reuse the same key. Small requests with a known content length may be buffered up to 8 MiB to make them replayable; larger or unknown-length bodies are forwarded once and are not retried. Do not retry ambiguous write/read failures, context cancellation, or any upstream HTTP response.
- Structured request, response, and key-state logs using Go `log/slog`; never log credentials, authorization headers, or request bodies.
- Graceful shutdown, strict configuration validation, and unit/integration tests using Go's standard test tools.
- `UPSTREAM_BASE_URL` is required; `UPSTREAM_API_KEYS_JSON` is a required JSON array; `LISTEN_ADDR` defaults to `127.0.0.1:3000`; `LOG_LEVEL` defaults to `info`; `NETWORK_RETRY_ATTEMPTS` defaults to `2` total attempts.
- The Wails window, React UI, tray support, frontend event bridge, persistent credential storage, egress rotation, and local TLS are deferred.

## File Structure

- Create `go.mod` for `github.com/itzsepanta/OpenCodeBypass`.
- Create `.gitignore` for local environment files and Go build outputs.
- Create `cmd/opencode-hub/main.go` for startup, dependency wiring, signal handling, and shutdown.
- Create `internal/config/config.go` and `internal/config/config_test.go` for environment parsing and fail-closed validation.
- Create `internal/keys/manager.go` and `internal/keys/manager_test.go` for the manager contract and in-memory round-robin pool.
- Create `internal/proxy/handler.go`, `internal/proxy/retry.go`, and focused test files for proxy behavior, retries, and safe logging.
- Replace the two-line inaccurate `README.md` with setup, run, test, and security documentation.
- Create `.env.example` with placeholder-only configuration; never create or commit a real `.env` file.

## Review Focus

- Invalid URLs, malformed key JSON, and non-loopback bind addresses must fail startup without echoing secrets — pin with `TestLoadFromEnvRejectsInvalidConfig` in Task 1.
- Concurrent key selection/removal and repeated credentials must not corrupt the pool or race the round-robin cursor; removed/invalid keys must not be selected for new requests — pin with `TestManagerConcurrentOperations` and `TestManagerRejectsDuplicateKeys` in Task 2.
- Caller-supplied `Authorization`, hop-by-hop headers, path prefixes, and query strings must not accidentally override the configured upstream credential or be corrupted — pin with `TestHandlerRewritesAuthorizationAndPreservesRequest` and `TestHandlerRemovesHopByHopHeaders` in Task 3.
- A dial failure may be retried, but a write/read timeout, cancellation, unknown-length body, or body larger than 8 MiB must not be replayed — pin with retry tests in Task 4.
- SSE/WebSocket responses must remain usable and structured logs must not contain configured secrets or query/body data — pin with streaming/upgrade tests and `TestHandlerLogsDoNotContainSecrets` in Tasks 3–4.

---

### Task 1: Go module and strict environment configuration (complete)

**Files:**
- Create: `go.mod`
- Create: `.gitignore`
- Create: `internal/config/config.go`
- Test: `internal/config/config_test.go`
- Create: `.env.example`

**Interfaces:**
- Produces `config.Config` with `UpstreamBaseURL string`, `ListenAddr string`, `APIKeys []string`, `LogLevel slog.Level`, and `NetworkRetryAttempts int`.
- Produces `config.LoadFromEnv(getenv func(string) string) (Config, error)` so tests can supply isolated environment values.

- [x] **Step 1: Write configuration tests first**

Test the valid defaults and each required validation path: missing upstream URL, non-HTTP(S) URL, URL userinfo, malformed/empty key array, empty keys, non-loopback address, invalid log level, and retry attempts outside `1..3`. Assert returned errors name the setting but never include the supplied secret.

```go
func TestLoadFromEnvRejectsNonLoopbackAndDoesNotLeakSecret(t *testing.T) {
    secret := "secret-must-not-appear"
    env := map[string]string{
        "UPSTREAM_BASE_URL":     "https://api.example.test",
        "UPSTREAM_API_KEYS_JSON": `[` + `"` + secret + `"` + `]`,
        "LISTEN_ADDR":           "0.0.0.0:3000",
    }
    _, err := LoadFromEnv(func(name string) string { return env[name] })
    if err == nil || strings.Contains(err.Error(), secret) {
        t.Fatalf("expected safe non-loopback validation error, got %v", err)
    }
}
```

- [x] **Step 2: Run config tests and verify the expected failure**

Run: `go test ./internal/config -run TestLoadFromEnv -count=1`

Expected: FAIL because the module and config loader do not exist yet.

- [x] **Step 3: Add module metadata and minimal config implementation**

Declare module `github.com/itzsepanta/OpenCodeBypass` and Go `1.22`. Implement environment parsing with defaults `127.0.0.1:3000`, `info`, and `2`; parse keys with `encoding/json`; require at least one non-empty key; accept only absolute `http`/`https` URLs without userinfo/query/fragment; require `net.SplitHostPort` and a loopback IP; parse supported slog levels; bound retry attempts to `1..3`. Return setting-specific errors without interpolating environment values.

```go
func isLoopbackAddress(addr string) bool {
    host, _, err := net.SplitHostPort(addr)
    if err != nil {
        return false
    }
    ip := net.ParseIP(host)
    return ip != nil && ip.IsLoopback()
}
```

- [x] **Step 4: Run config tests and add placeholder-only local setup**

Create `.env.example` using a fake hostname and a clearly invalid placeholder key. Add `.env`, `.env.*.local`, and Go build outputs to `.gitignore`; do not add a real `.env` file.

Run: `go test ./internal/config -count=1`

Expected: PASS for valid defaults, valid explicit configuration, and all invalid configuration cases.

### Task 2: Thread-safe round-robin key manager (complete)

**Files:**
- Create: `internal/keys/manager.go`
- Test: `internal/keys/manager_test.go`

**Interfaces:**
- Produces `Key{ID string, Secret string}` for internal proxy use and `KeyInfo{ID string, Masked string, Status Status}` for safe snapshots.
- Produces `NewMemoryManager() *MemoryManager`, plus `KeyManager` methods `Add(secret string) (KeyInfo, error)`, `Remove(id string) error`, `Next() (Key, error)`, `ObserveResult(keyID string, statusCode int)`, and `Snapshot() []KeyInfo`.
- `Status` has `StatusActive` and `StatusInvalid`; `ErrNoActiveKeys` is returned by `Next` when no selectable key remains.
- `ObserveResult` marks the identified key invalid only for `401`; other status codes do not change key eligibility.

- [x] **Step 1: Write manager behavior tests first**

Cover round-robin order, empty and duplicate-key rejection, removal, invalid-key exclusion after `401`, no invalidation after `429`, snapshots without raw secrets, and concurrent add/remove/select/observe calls.

```go
func TestObserveResultDoesNotInvalidateOn429(t *testing.T) {
    manager := NewMemoryManager()
    added, err := manager.Add("test-key-one")
    if err != nil {
        t.Fatal(err)
    }
    manager.ObserveResult(added.ID, http.StatusTooManyRequests)
    got, err := manager.Next()
    if err != nil || got.ID != added.ID {
        t.Fatalf("429 must not invalidate a key: got=%+v err=%v", got, err)
    }
}
```

- [x] **Step 2: Run manager tests and verify the expected failure**

Run: `go test ./internal/keys -count=1`

Expected: FAIL because the manager contract and implementation do not exist yet.

- [x] **Step 3: Implement the interface and in-memory manager**

Protect the key collection and round-robin cursor with `sync.RWMutex`; use a write lock when selecting because selection advances the cursor. Generate opaque IDs with `crypto/rand`; reject duplicate secrets; mask all but a short suffix in `KeyInfo`; return a typed `ErrNoActiveKeys` when no active key exists. `Snapshot` must copy metadata and never expose the secret.

```go
type KeyManager interface {
    Add(secret string) (KeyInfo, error)
    Remove(id string) error
    Next() (Key, error)
    ObserveResult(keyID string, statusCode int)
    Snapshot() []KeyInfo
}
```

- [x] **Step 4: Run manager tests, then run the package under the race detector when available**

Run: `go test ./internal/keys -count=1`

Expected: PASS for deterministic behavior and concurrent-operation tests.

Optional: `go test -race ./internal/keys -count=1` where the local Go toolchain supports the race detector.

### Task 3: Reverse proxy, credential replacement, and upstream result observation (complete)

**Files:**
- Create: `internal/proxy/handler.go`
- Test: `internal/proxy/handler_test.go`

**Interfaces:**
- Consumes `keys.KeyManager` and `http.RoundTripper`.
- Produces `proxy.NewHandler(target *url.URL, manager keys.KeyManager, transport http.RoundTripper, logger *slog.Logger) http.Handler`.

- [x] **Step 1: Write reverse-proxy integration tests first**

Use `httptest.NewServer` as an upstream. Verify target path and query behavior, ordinary request header preservation, configured `Authorization: Bearer ...` replacement, hop-by-hop header removal, response status/body/header transparency, `401` invalidation, `429` unchanged with no second upstream call, and `503` when no active keys remain. Capture logs and assert they contain neither raw keys nor request query/body values.

```go
func TestHandlerRewritesAuthorizationAndPreservesRequest(t *testing.T) {
    const upstreamKey = "upstream-secret"
    upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        if got := r.Header.Get("Authorization"); got != "Bearer "+upstreamKey {
            t.Errorf("upstream authorization = %q", got)
        }
        if r.URL.Path != "/v1/models" || r.URL.RawQuery != "limit=2" {
            t.Errorf("upstream URL = %s?%s", r.URL.Path, r.URL.RawQuery)
        }
        if got := r.Header.Get("X-Client-Test"); got != "preserved" {
            t.Errorf("ordinary header = %q", got)
        }
        w.WriteHeader(http.StatusOK)
        _, _ = io.WriteString(w, `{"ok":true}`)
    }))
    defer upstream.Close()
    target, err := url.Parse(upstream.URL)
    if err != nil {
        t.Fatal(err)
    }
    manager := keys.NewMemoryManager()
    if _, err := manager.Add(upstreamKey); err != nil {
        t.Fatal(err)
    }
    handler := NewHandler(target, manager, http.DefaultTransport, slog.New(slog.NewTextHandler(io.Discard, nil)))
    req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3000/v1/models?limit=2", nil)
    req.Header.Set("Authorization", "Bearer client-side-value")
    req.Header.Set("X-Client-Test", "preserved")
    recorder := httptest.NewRecorder()
    handler.ServeHTTP(recorder, req)
    if recorder.Code != http.StatusOK || recorder.Body.String() != `{"ok":true}` {
        t.Fatalf("response = %d %q", recorder.Code, recorder.Body.String())
    }
}
```

- [x] **Step 2: Run handler tests and verify the expected failure**

Run: `go test ./internal/proxy -run TestHandler -count=1`

Expected: FAIL because the handler does not exist yet.

- [x] **Step 3: Implement the `httputil.ReverseProxy` handler**

Select one key once per inbound request. Create a private `requestState` containing that key, a random request ID, start time, and an atomic retry counter; attach it to context with a private context-key type. The `requestStateFrom(context.Context) (*requestState, bool)` helper must be used by the shared proxy director and response observer. Rely on `ReverseProxy` for standard hop-by-hop header handling; do not spoof user-agent, client identity, or forwarded headers. Set `FlushInterval` to `-1` for immediate response flushing. In `ModifyResponse`, call `ObserveResult` with the same key ID and status before response writing. Return a JSON local `503` if `Next` reports no active keys. Use `ErrorHandler` for sanitized `502` responses.

```go
type requestState struct {
    key          keys.Key
    requestID    string
    started      time.Time
    retryAttempts atomic.Int32
}

type requestStateContextKey struct{}

func requestStateFrom(ctx context.Context) (*requestState, bool) {
    state, ok := ctx.Value(requestStateContextKey{}).(*requestState)
    return state, ok
}

proxy := httputil.NewSingleHostReverseProxy(target)
proxy.Transport = transport
proxy.FlushInterval = -1
director := proxy.Director
proxy.Director = func(req *http.Request) {
    director(req)
    if state, ok := requestStateFrom(req.Context()); ok {
        req.Header.Set("Authorization", "Bearer "+state.key.Secret)
    }
}
proxy.ModifyResponse = func(resp *http.Response) error {
    state, ok := requestStateFrom(resp.Request.Context())
    if !ok {
        return errors.New("request state missing from proxy context")
    }
    manager.ObserveResult(state.key.ID, resp.StatusCode)
    logger.Info("upstream response", "request_id", state.requestID, "method", resp.Request.Method,
        "path", resp.Request.URL.Path, "key_id", state.key.ID, "status", resp.StatusCode,
        "upstream_headers_ms", time.Since(state.started).Milliseconds(), "retry_attempts", state.retryAttempts.Load())
    return nil
}
```

- [x] **Step 4: Run handler tests and verify upstream behavior**

Run: `go test ./internal/proxy -run TestHandler -count=1`

Expected: PASS for key replacement, path/query forwarding, status/body transparency, 401 observation, 429 no-retry, empty-pool handling, and secret-safe logs.

### Task 4: Safe dial retry, streaming, WebSocket, and structured request logs (complete)

**Files:**
- Create: `internal/proxy/retry.go`
- Create: `internal/proxy/retry_test.go`
- Modify: `internal/proxy/handler.go`
- Modify: `internal/proxy/handler_test.go`

**Interfaces:**
- Produces `proxy.NewRetryingTransport(base http.RoundTripper, attempts int, maxReplayBodyBytes int64, logger *slog.Logger) http.RoundTripper`.
- Produces `prepareReplayableBody(req *http.Request, maxBytes int64) (bool, error)`; it buffers only known-length bodies within the bound and leaves all other bodies unchanged and non-replayable.
- `maxReplayBodyBytes` is fixed to `8 << 20`; the default total attempts are `2`.
- Retry classification requires an error chain containing `*net.OpError` with `Op == "dial"`; do not retry context cancellation or errors while writing/reading.

- [x] **Step 1: Write retry and streaming regression tests first**

Use a deterministic fake `RoundTripper` that fails with a dial `net.OpError` once and then returns a response. Assert two attempts maximum, same Authorization key on all attempts, request-body replay for known bodies at or below 8 MiB, and one attempt for unknown-length or oversized bodies. Also assert no retry for timeout/read/write/cancellation errors or HTTP `401`/`429`. Verify an SSE event flushes through the handler and a WebSocket upgrade reaches the upstream.

```go
type roundTripResult struct {
    status int
    err    error
}

type sequenceTransport struct {
    mu          sync.Mutex
    results     []roundTripResult
    calls       int
    authValues  []string
    requestBody [][]byte
}

func (s *sequenceTransport) RoundTrip(req *http.Request) (*http.Response, error) {
    s.mu.Lock()
    s.calls++
    s.authValues = append(s.authValues, req.Header.Get("Authorization"))
    result := s.results[s.calls-1]
    s.mu.Unlock()
    if result.err != nil {
        _ = req.Body.Close()
        s.mu.Lock()
        s.requestBody = append(s.requestBody, nil)
        s.mu.Unlock()
        return nil, result.err
    }
    body, err := io.ReadAll(req.Body)
    if err != nil {
        return nil, err
    }
    s.mu.Lock()
    s.requestBody = append(s.requestBody, body)
    s.mu.Unlock()
    return &http.Response{
        StatusCode: result.status,
        Header:     make(http.Header),
        Body:       io.NopCloser(strings.NewReader("ok")),
        Request:    req,
    }, nil
}

func TestRetryingTransportRetriesDialFailureOnly(t *testing.T) {
    base := &sequenceTransport{results: []roundTripResult{
        {err: &url.Error{Op: "Post", URL: "https://upstream.test", Err: &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("unreachable")}}},
        {status: http.StatusOK},
    }}
    transport := NewRetryingTransport(base, 2, 8<<20, slog.New(slog.NewTextHandler(io.Discard, nil)))
    req, err := http.NewRequest(http.MethodPost, "https://upstream.test/v1/chat/completions", strings.NewReader("payload"))
    if err != nil {
        t.Fatal(err)
    }
    req.Header.Set("Authorization", "Bearer same-key")
    resp, err := transport.RoundTrip(req)
    if err != nil {
        t.Fatal(err)
    }
    defer resp.Body.Close()
    if base.calls != 2 || string(base.requestBody[1]) != "payload" || base.authValues[0] != base.authValues[1] {
        t.Fatalf("retry mismatch: calls=%d bodies=%q auth=%q", base.calls, base.requestBody, base.authValues)
    }
}
```

- [x] **Step 2: Run retry/stream tests and verify the expected failure**

Run: `go test ./internal/proxy -run 'TestRetryingTransport|TestHandler(SSE|WebSocket)' -count=1`

Expected: FAIL because the retry transport and regression coverage are not implemented yet.

- [x] **Step 3: Implement bounded, context-aware retry**

For known request bodies no larger than 8 MiB, read the body once before proxying, restore it, and provide `GetBody` for retry clones. Leave unknown-length and larger bodies streaming and non-replayable. Retry only typed dial errors, only while attempts remain and request context is active; reuse the selected key and wait a short fixed backoff that is interruptible by context cancellation. Never retry an ambiguous transport error or any HTTP response.

```go
func isDialFailure(err error) bool {
    var opErr *net.OpError
    return errors.As(err, &opErr) && opErr.Op == "dial"
}
```

- [x] **Step 4: Complete structured lifecycle logging and preserve upgrades**

Use `slog` records with request ID, method, path (without query), selected opaque key ID, upstream status, time-to-upstream-headers in milliseconds, and retry count. Log the upstream response from `ModifyResponse` after headers arrive so it does not need a response-writer wrapper that could break `http.Flusher` or `http.Hijacker`. The retry transport increments the request state's atomic counter and logs each retry using the request ID in that same context. Log neither request/response bodies nor authorization values.

- [x] **Step 5: Run proxy regression tests**

Run: `go test ./internal/proxy -count=1`

Expected: PASS for dial-only retries, body replay bounds, cancellation, no status-based retries, streaming flush, WebSocket upgrade, and secret/query/body omission from logs.

### Task 5: Executable wiring, README, and full verification (complete)

**Files:**
- Create: `cmd/opencode-hub/main.go`
- Modify: `README.md`
- Modify: `.env.example`

**Interfaces:**
- Executable loads `config.LoadFromEnv(os.Getenv)`, adds startup keys to `keys.NewMemoryManager()`, wires the retrying transport and proxy handler, and serves using the validated loopback address. Clone `http.DefaultTransport` and set `ForceAttemptHTTP2 = true` for HTTPS upstreams.
- Shutdown uses `signal.NotifyContext` and `http.Server.Shutdown` with a bounded deadline.

- [x] **Step 1: Implement startup composition and graceful shutdown**

Clone `http.DefaultTransport` and set `ForceAttemptHTTP2 = true`; wrap it in `NewRetryingTransport` using the configured attempt limit and an 8 MiB replay cap. Construct `slog` with a JSON handler and the configured level. Configure `ReadHeaderTimeout` to 10 seconds, `IdleTimeout` to 90 seconds, `MaxHeaderBytes` to `1 << 20`, and leave `WriteTimeout` unset so SSE streams are not cut off. Send startup errors to stderr without printing key values. On shutdown, stop accepting new requests and allow active proxy requests to finish within a fixed deadline.

- [x] **Step 2: Replace README with accurate setup and security guidance**

Document Go 1.22+ installation, PowerShell environment setup using a JSON array, `go run ./cmd/opencode-hub`, `go build ./cmd/opencode-hub`, `go test ./...`, and `go vet ./...`. Explain that clients use the local endpoint, upstream credentials remain in process memory, the listener is loopback-only, 401 invalidates a key, 429 is returned unchanged, and large/unknown-length request bodies are not retried. Remove claims of unlimited quota, dynamic IP rotation, or header spoofing.

- [x] **Step 3: Run formatting, complete tests, vet, and build**

Run: `gofmt -w cmd internal`

Run: `go test ./...`

Run: `go vet ./...`

Run: `go build ./cmd/opencode-hub`

Expected: all commands exit successfully; the build creates only an ignored local binary if the Go toolchain emits one in the workspace.

- [x] **Step 4: Inspect the final diff and check for accidental secrets**

Run `git status --short` and `git diff --check` separately. Search source/docs for provider-shaped credential strings, inspect `.env.example`, and confirm no real `.env` or generated executable is tracked. The test sentinel belongs only in `config_test.go`; README claims must match the spec.

## Verification Checklist

- `go test ./...` passes.
- `go vet ./...` passes.
- `go build ./cmd/opencode-hub` passes.
- All configured bind addresses are loopback addresses.
- `401` marks only the producing key invalid; `429` is returned unchanged and does not cause a retry.
- Retry uses the same key and occurs only for a classified dial failure before delivery; ambiguous failures are not retried.
- SSE and WebSocket pass-through are covered by tests.
- No logs, snapshots, documentation examples, or committed files contain real credentials.

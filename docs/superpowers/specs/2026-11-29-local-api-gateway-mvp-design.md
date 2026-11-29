# OpenCode Hub — Local API Gateway MVP Design

**Status:** Design and implementation plan approved; implementation in progress

**Date:** 2026-11-29

**Repository:** https://github.com/itzsepanta/OpenCodeBypass

## Goal

Build the first, headless Go slice of OpenCode Hub: a localhost-only, OpenAI-compatible reverse proxy that uses user-provided upstream credentials, distributes ordinary requests across active keys, and forwards upstream responses transparently. Keep the design modular so a later Wails desktop app can manage keys and display gateway activity without replacing the proxy core.

## Scope

### Included

- Go HTTP server, defaulting to `127.0.0.1:3000`; any configurable listen address must remain loopback-only.
- Configurable HTTP(S) upstream base URL and a pool of user-provided API keys, loaded from environment variables into memory.
- `httputil.ReverseProxy` for OpenAI-compatible paths, streaming responses, and WebSocket upgrades supported by Go's reverse proxy.
- Thread-safe, in-memory round-robin key manager.
- On upstream `401`, mark the selected key invalid and exclude it from future selection. Do not retry that request.
- On upstream `429`, return the upstream status and body unchanged; do not rotate keys or retry.
- Bounded retries only for positively identified connection-establishment failures that happen before a connection/request is sent. Reuse the same key. Small requests with a known content length may be buffered up to 8 MiB to make them replayable; larger or unknown-length bodies are forwarded once and are not retried. Do not retry ambiguous write/read failures, context cancellation, or any upstream HTTP response.
- Structured request, response, and key-state logs using Go `log/slog`; never log credentials, authorization headers, or request bodies.
- Graceful shutdown, strict configuration validation, and unit/integration tests using Go's standard test tools.

### Deferred

- Wails window, React UI, tray support, and frontend event bridge.
- Persistent credential storage or UI-based key CRUD; this MVP only loads keys at startup.
- Automatic quota reset/cooldown or retry behavior for `401`, `403`, `429`, or other upstream HTTP status codes.
- Egress IP/proxy rotation, fingerprint/header spoofing, and provider-specific entitlement workarounds.
- Local TLS / inbound HTTP/2 configuration. HTTPS upstream connections may negotiate HTTP/2; local HTTP clients use the protocol supported by the localhost listener.

## Architecture

```text
OpenAI-compatible client
        |
        | HTTP to 127.0.0.1:3000
        v
internal/proxy (ReverseProxy + request/response observation)
        |                  \
        |                   +--> internal/keys (KeyManager interface)
        |                         in-memory round-robin implementation
        v
Configured HTTPS upstream
```

- `cmd/opencode-hub`: process startup, environment parsing, signal handling, and graceful shutdown.
- `internal/config`: validates upstream URL, loopback bind address, retry limits, and configured keys.
- `internal/keys`: `KeyManager` interface and in-memory round-robin implementation. Public snapshots contain IDs and masked values only; plaintext keys are returned only to the proxy internally.
- `internal/proxy`: reverse-proxy construction, per-request key selection, upstream status observation, safe dial retry, and structured access logging.
- `internal/metrics` (if needed by the core implementation): bounded in-memory counters/snapshots with no credential material; a future Wails binding can consume this interface.

## Key manager contract

The manager must separate selection from response observation to avoid races between concurrent requests. A status code alone cannot identify which key produced a response, so the response callback also receives the selected key ID:

```go
type KeyManager interface {
    Add(secret string) (KeyInfo, error)
    Remove(id string) error
    Next() (Key, error)
    ObserveResult(keyID string, statusCode int)
    Snapshot() []KeyInfo
}
```

`ObserveResult` marks only a `401` key invalid. A `429` is recorded for logs/metrics but does not change key eligibility or trigger a second upstream request. The interface allows later policies to be introduced behind the manager without coupling the proxy handler to a concrete pool implementation.

## Request and error behavior

1. Validate the request path and select the next active key.
2. Forward the request to the configured upstream using the request path/query and ordinary client headers. Remove only hop-by-hop headers as required by HTTP proxying, and set upstream `Authorization: Bearer <selected key>`; do not forward the client's authorization value upstream.
3. Stream upstream response bytes to the client without buffering the response. Preserve status, relevant headers, SSE behavior, and WebSocket upgrades supported by `httputil.ReverseProxy`.
4. Observe the upstream status before writing it: `401` marks that key invalid; `429` is logged and returned unchanged; other responses are returned unchanged.
5. Retry only a bounded number of clearly classified dial/connection-establishment failures. Reuse the selected key and retry only where the transport establishes that the request could not have reached the upstream. Requests with known bodies up to 8 MiB can be replayed; larger or unknown-length request bodies are sent once without retry. Once delivery is uncertain, return a gateway error instead of risking duplicate upstream work.
6. If no active key remains, return a clear local `503` response without contacting the upstream.

## Configuration and secret handling

- `UPSTREAM_BASE_URL`: required HTTP(S) base URL for the authorized upstream.
- `UPSTREAM_API_KEYS_JSON`: required JSON array of keys, parsed once at startup and held in memory.
- `LISTEN_ADDR`: optional loopback address; defaults to `127.0.0.1:3000`. Non-loopback values are rejected.
- `LOG_LEVEL`: optional `debug`, `info`, `warn`, or `error`; defaults to `info`.
- `NETWORK_RETRY_ATTEMPTS`: optional small bounded dial-retry limit; defaults to `2` total attempts.

The repository must not contain real credentials. Document that environment variables may be visible to same-user processes and recommend a dedicated local account for sensitive deployments. Structured logs use a non-secret key ID, not the key itself; query strings and bodies are omitted by default to avoid leaking user data.

## Verification

- Key manager tests: round-robin order, concurrent safety, add/remove, invalid-key exclusion, 401 observation, and no 429 cooldown.
- Proxy tests with `httptest`: path/query and safe headers, upstream bearer replacement, status/body transparency for 401 and 429, no status-based retry, bounded dial retry, no retry after ambiguous delivery, SSE flush/stream behavior, WebSocket upgrade, and no secret material in logs.
- Run `gofmt`, `go test ./...`, and `go vet ./...` before calling the MVP complete.

## Risks and decisions

- Retrying a POST after an ambiguous network error can duplicate billable work; therefore retries are restricted to known pre-send connection failures.
- Invalidating a key on `401` is an operational signal, not a claim that all providers use identical key semantics. The user can replace the key and restart the process.
- A loopback listener is not an authentication boundary between processes running under the same account. It must never default to a network-accessible interface.
- Transparent HTTP proxying can expose sensitive request paths and upstream errors in logs if carelessly configured; logs must omit credentials, query strings, and bodies.

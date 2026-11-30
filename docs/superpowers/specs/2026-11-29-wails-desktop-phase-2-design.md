# OpenCode Hub — Wails Desktop Phase 2

**Status:** Implementation approved
**Date:** 2026-11-29

## Goal

Add a Windows desktop operations console around the existing localhost-only Go gateway without changing the phase-one CLI or its key-selection/retry guarantees.

## User-facing scope

- Dashboard: listener state/address, request count, recent request rate, upstream TCP reachability/latency, key health, and recent traffic.
- Key Manager: add/remove in-memory API keys; show only generated ID, masked suffix and active/invalid state. Never return or log a plaintext secret.
- Settings: set upstream HTTP(S) base URL, loopback listen address, log level, and bounded network retry attempts; validate before applying. Values live for the desktop process only.
- Live Logs: bounded in-memory structured request records with method, path (without query), status, duration, request ID and opaque key ID, plus client-side status/method filtering.
- Windows tray: hide on close, reopen the window, start/stop the gateway, and quit.
- First run opens the desktop app even if no gateway configuration exists; the user configures it in Settings.

## Architecture

```text
Wails root main.go
  ├─ desktop.App (typed bindings; lifecycle, settings, keys, snapshots)
  ├─ frontend/dist (embedded React + Vite)
  └─ Windows tray adapter (systray)

desktop.App ──> internal/gateway.Runtime ──> existing proxy + memory key manager
                         │
                         ├─ metrics Recorder (bounded traffic history)
                         └─ structured slog handler (bounded redacted log history)
Wails runtime.EventsEmit(snapshot) ──> React event subscription
```

The root Wails executable owns the desktop lifecycle. `cmd/opencode-hub` remains the independent CLI. Both use the same `internal/config`, `internal/keys`, and `internal/proxy` packages. The proxy exposes an optional observer callback; its events omit query strings, headers, bodies, and secrets. The desktop recorder is concurrency-safe and bounded. The configured upstream health probe is TCP-only with a timeout and runs on a five-second cadence; it never sends an API request or consumes a key.

Settings updates are transactional: validate the complete candidate, bind the replacement listener, then swap and gracefully stop the prior server. Invalid settings or bind failures leave the prior runtime unchanged. The listener is always an explicit loopback IP and nonzero port. Gateway start requires a configured upstream and at least one eligible key.

Keys and settings are memory-only. The UI receives only safe key snapshots. Logs have bounded retention and redact sensitive values; HTTP query strings, authorization, request/response bodies and upstream error bodies are never recorded.

## UI direction

- Dark technical operations console; nearly-black navy background, layered slate panels, high-contrast neutral type, green healthy/primary indicators, amber caution, red failures.
- IBM Plex Sans for UI text and JetBrains Mono for addresses, identifiers, metrics, and log rows.
- Dense desktop sidebar navigation and responsive content grids; no decorative gradients, excessive glow, or emoji icons.
- Semantic controls, keyboard navigation, visible focus, aria-live only for concise state changes, and `prefers-reduced-motion` support.

## Verification

- Unit/integration tests: config validation, recorder bounds/rate, observer payload and privacy, runtime start/stop/reconfigure transaction, safe bindings, and tray adapter compilation.
- Commands: `go test ./...`, `go test -race ./...`, `go vet ./...`, `go build ./cmd/opencode-hub`, frontend typecheck/tests/build, and `wails build`.
- Review rendered app with the Wails desktop build and validate dashboard, key CRUD, settings, logs filtering, tray lifecycle, and no-config startup.

## Delivery

Update README with GUI/CLI instructions and memory-only settings behavior. Commit on `feat/wails-react-ui`, fast-forward merge to `main`, push `origin/main`, and verify remote synchronization.

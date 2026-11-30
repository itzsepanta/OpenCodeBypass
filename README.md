# OpenCode Hub

OpenCode Hub is a local, OpenAI-compatible HTTP reverse proxy written in Go. It forwards requests to an upstream endpoint you configure and distributes requests across your own API keys. It includes both a headless CLI and a Wails desktop console with in-memory key management, gateway settings, live metrics, sanitized logs, and a Windows system tray.

## Requirements

- Go 1.25 or newer; `go.mod` selects the patched Go 1.27.4 toolchain
- An HTTP(S) OpenAI-compatible upstream endpoint and API keys you are authorized to use
- Node.js and npm to build the desktop frontend
- Windows WebView2 Runtime to run the desktop application
- Wails v2 CLI for desktop development and production builds

## Configure and run (PowerShell)

Set the upstream URL and a JSON array containing your keys. These values are read at startup and kept in process memory.

```powershell
$env:UPSTREAM_BASE_URL = "https://api.example.com/v1"
$env:UPSTREAM_API_KEYS_JSON = ConvertTo-Json -Compress -InputObject @("your-key-one", "your-key-two")
# Optional; these are the defaults:
$env:LISTEN_ADDR = "127.0.0.1:3000"
$env:LOG_LEVEL = "info"
$env:NETWORK_RETRY_ATTEMPTS = "2"

go run ./cmd/opencode-hub
```

## Desktop application (PowerShell)

The desktop application opens without requiring environment variables. Configure the upstream URL and add API keys in the UI; the gateway remains stopped until you start it. Settings and keys are held only in memory and are lost when the application exits.

```powershell
go install github.com/wailsapp/wails/v2/cmd/wails@v2.15.0
wails dev
```

Wails installs the frontend dependencies, generates the Go bindings, and starts the Vite development server. For a standalone Windows executable, run `wails build`; the result is `build/bin/opencode-hub-desktop.exe`.

Closing the window hides the application to the Windows system tray. Use the tray menu to reopen the window, start or stop the gateway, or quit the application. The gateway binds only to a validated loopback IP address.

The gateway listens only on an explicit loopback IP address. It rejects wildcard, hostname, and non-loopback bind addresses. Connect your client to `http://127.0.0.1:3000/v1`; the client can send any placeholder local bearer value because the gateway replaces `Authorization` with the selected upstream key.

You can copy `.env.example` as a reference, but the executable reads environment variables directly and does not load `.env` files.

## Behavior

- Active keys are selected in round-robin order once per inbound request.
- An upstream `401` marks only the producing key invalid for subsequent requests; the failed request is not retried.
- An upstream `429` status, headers, and body are returned unchanged. It does not invalidate a key or trigger a retry.
- Network retries are limited to classified connection-dial failures before the request is sent, use the same selected key, and are bounded by `NETWORK_RETRY_ATTEMPTS` (1–3 total attempts).
- A known request body up to 8 MiB may be buffered for a safe dial retry. Unknown-length or larger bodies are forwarded without retry. Ambiguous read/write errors and canceled requests are not retried.
- Upstream responses, including server-sent events and WebSocket upgrades supported by Go's reverse proxy, are streamed rather than buffered.

## Configuration

| Variable | Required | Default | Description |
| --- | --- | --- | --- |
| `UPSTREAM_BASE_URL` | Yes | — | Absolute HTTP(S) upstream URL, optionally with a path prefix; userinfo, query, and fragment are rejected. |
| `UPSTREAM_API_KEYS_JSON` | Yes | — | JSON array of non-empty, unique API key strings. |
| `LISTEN_ADDR` | No | `127.0.0.1:3000` | Explicit loopback IP and port, such as `127.0.0.1:3000` or `[::1]:3000`. |
| `LOG_LEVEL` | No | `info` | One of `debug`, `info`, `warn`, or `error`. |
| `NETWORK_RETRY_ATTEMPTS` | No | `2` | Total dial attempts, from 1 to 3. |

## Build and verify

```powershell
npm ci --prefix frontend
npm test --prefix frontend
npm run build --prefix frontend
go test ./...
go test -race ./...
go vet ./...
go build ./cmd/opencode-hub
wails build
```

The root Go package embeds `frontend/dist`, so build the frontend before running the full Go checks. Wails supplies the desktop runtime build tags and generated resources; use its CLI to build or launch the desktop app.

## Security notes

- Use only upstream credentials and endpoints you are authorized to access. This gateway does not rotate network identities, spoof client fingerprints, or bypass provider access controls.
- API keys are held in memory and are not persisted by this MVP. Environment variables can be visible to other processes running as the same user; use a dedicated local account when that matters.
- The listener is loopback-only, but this does not isolate the gateway from other processes under the same account. Do not expose it through a network bind or an unauthenticated tunnel.
- Logs include request metadata, opaque key IDs, response statuses, retry counts, and timings. They omit authorization values, keys, query strings, and request/response bodies.

## Current scope

The CLI and desktop application share the same loopback-only proxy and in-memory key manager. The desktop interface provides Dashboard, Key Manager, Settings, and Live Logs views. Request telemetry omits authorization values, API keys, query strings, and request/response bodies. The Windows tray provides window and gateway controls; other platforms build without the Windows tray adapter.

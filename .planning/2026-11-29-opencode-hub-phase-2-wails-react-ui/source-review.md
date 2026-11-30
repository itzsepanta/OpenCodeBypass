# Phase-two source review — 2026-11-30

## Evidence identity

- Reviewer: OpenCode host assistant, `xingchi/gpt-6.1-sol`; continued session review consolidated with explicit per-file notes.
- Source digest: `7db110808ebb1526f380028a2a937f05d54909599ce3be4135f10d11ecd3ab46`.
- Engine digest: `3c870d0e66152e896733ed74071c2b156bb19c988e8ad04b3aa60a9d06b033d0`.
- Toolchain digest: `06b0089ab66238ce55f53e6f180d73e778eed27ffc6de567f7a5098855e32387`.
- Selected Go: `go1.27.4`; executable SHA256 `8328d44e29aafb5779e4424c639fa18cbd0a437cf71faa0b0f1ccc7b2c6fb98c`.
- Input: `C:\Users\sepan\AppData\Local\Temp\opencode\hub-phase2-review-input.json`.
- Recorded with the existing gate CLI at `2026-11-30T05:10:12.727Z`, schema 2 / `host-source-review`.
- Fresh uncached prebuild check at `2026-11-30T05:10:33.771Z`: `ai-review: pass`, 44 reviewed / 44 total, no unresolved material source findings.
- The gate describes this as host workflow attestation, not cryptographic authentication. Source/tool/policy changes or review age over 24 hours require fresh evidence.

## Reviewed source coverage (44 files)

| Area | Files | Focus |
| --- | --- | --- |
| Repository (2) | `.gitignore`, `README.md` | Generated-output/credential exclusions, accurate commands and security limits. |
| CLI (2) | `cmd/opencode-hub/main.go`, `cmd/opencode-hub/main_test.go` | Preserve phase-one loopback composition, validation, transport and shutdown. |
| Specifications (3) | `docs/superpowers/plans/2026-11-29-local-api-gateway-mvp.md`, `docs/superpowers/specs/2026-11-29-local-api-gateway-mvp-design.md`, `docs/superpowers/specs/2026-11-29-wails-desktop-phase-2-design.md` | Historical versus current scope, authorized upstreams, privacy, dial-only retry and acceptance requirements. |
| Frontend configuration (5) | `frontend/index.html`, `frontend/package.json`, `frontend/package-lock.json`, `frontend/tsconfig.json`, `frontend/vite.config.ts` | Local entrypoints/scripts, strict types, dependency metadata/provenance and build configuration. |
| Frontend implementation (7) | `frontend/src/App.tsx`, `frontend/src/bridge.ts`, `frontend/src/format.ts`, `frontend/src/main.tsx`, `frontend/src/style.css`, `frontend/src/types.ts`, `frontend/src/App.test.tsx` | UI state, typed bridge, safe text rendering, non-secret snapshots, log filtering, settings synchronization and regression coverage. |
| Frontend additional tests (2) | `frontend/src/format.test.ts`, `frontend/src/LogsPage.test.tsx` | Formatting and combined diagnostic/request error filtering. |
| Go metadata (2) | `go.mod`, `go.sum` | Minimum/toolchain version, Wails/systray graph and checksums; not a substitute for advisory scans. |
| Shared config (2) | `internal/config/config.go`, `internal/config/config_test.go` | Safe errors, HTTP(S) URL restrictions, loopback-only bind, retry bounds, CLI compatibility. |
| Desktop runtime (3) | `internal/desktop/app.go`, `internal/desktop/app_test.go`, `internal/desktop/logstore.go` | In-memory state, lifecycle/locking, transactional settings, TCP-only health, bounded allowlisted logs. |
| Keys (2) | `internal/keys/manager.go`, `internal/keys/manager_test.go` | Random opaque IDs, masked copied snapshots, concurrency, removal and 401-only invalidation. |
| Metrics (2) | `internal/metrics/recorder.go`, `internal/metrics/recorder_test.go` | Bounded history, locking and non-null empty-array serialization. |
| Proxy (6) | `internal/proxy/handler.go`, `internal/proxy/handler_test.go`, `internal/proxy/observer_test.go`, `internal/proxy/privacy_test.go`, `internal/proxy/retry.go`, `internal/proxy/retry_test.go` | Streaming/upgrades, credential replacement, 401/429 transparency, observer privacy, sanitized errors and safe replay limits. |
| Native entrypoint/tray (6) | `main.go`, `main_test.go`, `tray.go`, `tray_stub.go`, `tray_windows_test.go`, `wails.json` | Typed binding facade, hide versus deliberate Quit, thread affinity, shutdown, ICO encoding and platform stubs. |

## Findings disposition

- **Resolved:** arbitrary ReverseProxy streaming diagnostics could disclose sensitive text; fixed safe diagnostic adapter retains response-abort behavior, with regression coverage.
- **Resolved:** empty metrics history could serialize as `null`; fixed non-nil empty slices, with regression coverage.
- **Resolved:** diagnostic logs were absent from Live Logs/error filtering; combined request/diagnostic view is covered by regression tests.
- **Resolved:** late live settings could leave untouched inputs stale; snapshot synchronization preserves edits, with regression tests.
- **Disproved:** changing `messageOf` for Go string rejections is unnecessary because the installed Wails production runtime converts these rejections to JavaScript `Error` objects; no change made.

## Verification and release limits

Latest checks in this continuation: frontend 3 files/7 tests pass; strict TypeScript no-emit check passes; Go internal/CLI tests, race tests and vet pass on verified Go 1.27.4; `git diff --check` passes with CRLF conversion warnings only. Official-registry npm gate audit passes with zero advisories across 226 external and 6 bundled packages.

**Overall prebuild verdict remains FAIL, not release approval:**

1. `go: govulncheck_incomplete_or_failed`; direct official database query returns HTTP 403 at `https://vuln.go.dev/index/modules.json.gz`. An earlier source-level vulnerability scan passed, but it does not replace this current required failed assessment.
2. `native-vulnerabilities: missing_required_adapter:native-system-advisory-correlation`; the installed gate has no implementing adapter. Observing WebView2 Runtime `158.0.4370.45` only proves inventory collection.

Production assets/bindings, full root Go checks (including Quit and native ICO loading), CLI/Wails executables and actual desktop/tray flows were **not verified** at this review. No build bypass, placeholder asset, policy edit, commit, merge or push had been performed. The later user authorization and fresh evidence below update the publication status without claiming a passing build gate.

## Finalization evidence update — 2026-11-30

- The user authorized skipping the online scan and proceeding with build/commit/merge/push despite the reported limitations; that instruction supersedes the original publication hold.
- The automatic gate rejected `wails build` before execution. The installed CLI and hooks expose no supported skip option; no policy edit, placeholder asset or disguised command was used.
- Fresh prebuild report at `2026-11-30T08:56:05.578Z`: npm audit passes with zero advisories; verified Go 1.27.4 selection passes; Go metadata query returns 61 advisory candidates across 125 modules, with no exact affected-version or symbol proof. The native advisory adapter remains missing. Overall gate status is still **FAIL**.
- Compared every reviewed file path/hash to `hub-phase2-snapshot-closeout.json`: 44/44 match, source and engine digests unchanged. Tooling digest is now `31750cf552513d04765cd42ae2706edb8070f36ab02cd6697fcde5691e3c3751` (npm 11.20.0 observed). Refreshed source-review evidence was recorded at `2026-11-30T08:59:19.795Z` with current limitations explicitly stated.
- Fresh internal/CLI Go tests, race tests and vet pass; Vitest passes 3 files/7 tests, TypeScript no-emit and diff whitespace checks pass. Root `go test . -count=1` fails setup on the missing embedded frontend assets. Both production assets and desktop executable are absent.
- Source publication can proceed under the user's explicit authorization; executable delivery and full desktop/tray acceptance remain incomplete. Final publication proof is recorded separately in the delivery receipt and final response.

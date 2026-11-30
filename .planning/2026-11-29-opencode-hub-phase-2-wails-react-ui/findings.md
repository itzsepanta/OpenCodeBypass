# Findings & Decisions

## Current Wails v3 migration findings — 2026-11-30

- The desktop now uses Wails v3.1.0 and pinned `@wailsio/runtime` 3.1.0; `go.mod` declares Go 1.26.0 and selects Go 1.27.4. Root `Taskfile.yml` sequences generated bindings, frontend production assets and the Windows executable.
- App is an `application.NewService` service. `internal/desktop` accepts a sanitized snapshot emitter, and React uses generated service methods plus typed `gateway:snapshot` payloads. Nullable generated collections are normalized before rendering.
- `wails3 build`, full Go tests/race tests/vet, 4 frontend files/10 tests, strict TypeScript and whitespace checks pass. The real executable's settings/key editing, live sanitized events, requests, close-to-tray, reopen/start/stop/Quit, and memory-only state after relaunch were exercised successfully.
- Notification-icon clicking remains unverified: UI Automation cannot expose the notification icons here. The actual native popup and its menu commands were verified through the owned systray callback and mouse clicks.
- The standalone dependency report still fails on five transitive module advisory candidates; build success does not establish vulnerability clearance. See `source-review.md` and the migration entry in `progress.md` for current evidence. Earlier v2 findings below describe the historical implementation and build blockers.

## Requirements
- Preserve the phase-one local OpenAI-compatible proxy and headless command.
- Use Wails v3 generated bindings for key management, live settings, gateway lifecycle, metrics, and logs.
- Publish live dashboard/health/key/log state from Go to React through Wails events.
- Build Dashboard, Key Manager, Gateway Settings, and filtered Live Logs views in React + TypeScript + Tailwind.
- Add Windows system tray controls with hide-on-close and show/start/stop/quit actions.
- Keep delivery test-driven, verify Go and frontend/Wails builds, then commit, merge, and push `main`.

## Research Findings
- The phase-one baseline was a Go 1.22 module with a loopback-only reverse proxy, in-memory key manager, dial-only retries, and a headless CLI in `cmd/opencode-hub`; phase two now declares Go 1.25.0 minimum and selects `go1.27.4`.
- The original branch baseline was clean and `go test ./... -count=1` passed before desktop changes. Current phase-two work remains uncommitted and root-package checks require verified `frontend/dist` assets.
- Wails CLI v2.15.0, Go, Node.js v26.13.0, npm v11.19.1, Python 3.11.5, and WebView2 are available; `wails doctor` reports the system ready.
- Official Wails v2 documentation supports embedded `embed.FS` assets, Go struct bindings, generated TypeScript modules, runtime events, `HideWindowOnClose`, and `OnBeforeClose`.
- Wails v2 has no built-in system tray; use a Windows-specific adapter backed by `github.com/getlantern/systray`, with its hidden window and message loop locked to one OS thread.
- Verified registry versions: Wails v2.17.1, systray v1.2.2; React v19.3.1, Vite v8.4.0, Tailwind v4.3.5, TypeScript v7.0.2, Recharts v3.11.2, lucide-react v1.84.0, Vitest v5.1.2, and Testing Library React v16.3.3. Vite supports Node `^20.19.0 || >=22.12.0`.
- The UI direction is a dark technical operations console: deep navy surfaces, restrained green for healthy/primary states, amber cooling, red invalid/error, dense but readable cards/tables, and clear focus/reduced-motion behavior.

## Technical Decisions
| Decision | Rationale |
|----------|-----------|
| Keep keys in memory only | The phase-one security contract explicitly avoids persisting credentials; never bind or log full secrets. |
| Keep CLI and desktop entrypoints separate | Root `main.go` is required for Wails; `cmd/opencode-hub` remains usable as the existing CLI. |
| Event snapshots every second; TCP health probe every five seconds | Keeps updates responsive while bounding probe work and producing no authenticated HTTP traffic. |
| Desktop launches with a stopped gateway if configuration is incomplete | First-run users must reach Settings instead of the Wails process exiting on missing environment variables. |
| Add bounded log retention and structured filtering | Avoids unbounded memory growth while enabling method/status filtering in the UI. |
| Make live settings apply transactional | Validate the candidate first and leave the active runtime untouched on invalid input or bind failure. |

## Issues Encountered
| Issue | Resolution |
|-------|------------|
- Wails package name is not published on npm | Use the Go module and Wails CLI; only frontend dependencies come from npm. |

## Verification Follow-up
- Empty metrics history previously serialized as `null`, inconsistent with the frontend array contract. `Recorder.Snapshot` now returns a non-nil empty slice, covered by a regression test.
- The configured npm mirror does not implement the audit endpoint; the official npm registry audit reported zero vulnerabilities.
- Go 1.27.3 had a reachable standard-library advisory fixed in Go 1.27.4. The Go 1.27.4 toolchain was verified with `sum.golang.org`; the follow-up vulnerability scan found no vulnerabilities.
- Passing checks: Go internal/CLI tests, Go race tests, `go vet`, frontend unit tests, Go vulnerability scan on Go 1.27.4, npm audit against the official registry, formatting check for the changed metrics files, and `git diff --check`.
- Latest frontend checks pass: `npm test --prefix frontend` reports 3 files/7 tests; `tsc --noEmit` passes. Internal/CLI Go tests, race tests, vet, and `git diff --check` were rerun successfully on 2026-11-30 (Git emits CRLF-conversion warnings, not whitespace errors).
- The streaming error leak was reproduced in `TestHandlerRedactsStreamingErrorsAndAbortsResponse`; the fixed diagnostic writer emits only `proxy transport error`, preserving response abortion and never recording arbitrary upstream error strings.
- Live Logs now combines request records and diagnostics, including statusless error-level diagnostics in the error filter. Settings snapshots update untouched fields without replacing user edits; both behaviors have frontend regression coverage.
- Installed Wails v2.13.0 production runtime wraps rejected Go strings in `Error`; the suspected `messageOf` defect was disproved, so no change was made there.
- `tray.go` now uses a thread-locked message loop and PNG-backed ICO. Deliberate tray Quit is distinguished from ordinary hide-on-close; native ICO loading and Quit predicate regressions are written but root-package execution and real tray Quit remain unverified.
- Reviewed npm lockfile v3 (226 external packages), the esbuild/fsevents lifecycle-script entries, and six optional WASI bundled packages. Official parent tarball SHA512, bundle membership and exact versions were verified without extraction or execution.
- Source review is complete for the unchanged 44-file snapshot and was recorded at `2026-11-30T05:10:12.727Z`. A fresh uncached prebuild check at `2026-11-30T05:10:33.771Z` reports `ai-review: pass`, coverage 44/44, and official npm audit pass with zero advisories.
- The same prebuild gate fails: `go: govulncheck_incomplete_or_failed` (direct query reproduces HTTP 403 at `https://vuln.go.dev/index/modules.json.gz`) and `native-vulnerabilities: missing_required_adapter:native-system-advisory-correlation`. Verified Go toolchain selection passes; WebView2 `158.0.4370.45` inventory is not native vulnerability clearance.
- Still outstanding: a passing prebuild gate, frontend production build, root Wails-package/full Go verification, CLI build, Wails build, generated bindings, and end-to-end desktop/tray checks. The later user waiver below supersedes the original publication hold. See `source-review.md` for the coverage ledger and evidence scope.

## Finalization authorization and current limits
- The user's latest instruction permits the exact-message commit, merge and push despite scan limitations. It also requested a Wails production build; the automatic gate rejected that command before execution and provides no supported skip mechanism.
- The `2026-11-30T08:56:05.578Z` prebuild query now returns 61 Go module advisory candidates instead of HTTP 403; the result is conservative metadata classification, without exact affected-version or symbol proof. npm audit still passes with zero advisories. No dependency-clean claim is justified.
- The 44-file source snapshot and engine are unchanged. Source review was refreshed for the observed tooling at `2026-11-30T08:59:19.795Z`; source review is separate from the unresolved Go/native gate results.
- All executable internal/CLI Go checks and seven frontend tests/type checks pass again. Root `go test .` fails setup for missing `frontend/dist`; no desktop executable exists. No source, global gate or policy edits were made during finalization.

## Resources
- Wails v2 How It Works: https://v2.wails.io/docs/howdoesitwork/
- Wails v2 Events: https://v2.wails.io/docs/reference/runtime/events/
- Wails v2 Options: https://v2.wails.io/docs/reference/options/
- Wails v2 project config and development: https://v2.wails.io/docs/reference/project-config/
- Wails v2 Windows tray discussion: https://github.com/wailsapp/wails/discussions/4514

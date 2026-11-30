# Task Plan: OpenCode Hub Wails v2 Desktop UI

## Goal
Deliver a Wails v2 desktop app with React, TypeScript, Tailwind, live gateway telemetry, key/settings/log management, and a Windows system tray, merged into and pushed on `main`.

## Next Step
Finalize the authorized source publication: commit with `feat(ui): implement Wails desktop GUI with React, TypeScript, and system tray integration`, fast-forward `main`, push `origin/main`, and verify the remote SHA. The user's latest instruction authorizes finalization despite the scan limitations and supersedes the earlier publication hold. The automatic build gate still rejects production builds and has no supported skip option; no desktop artifact or complete runtime acceptance can be claimed. Record the final publication result in `C:/Users/sepan/AppData/Local/Temp/opencode/hub-phase2-delivery-receipt.json` and the final response.

## Current Phase
Phase 4

## Phases

### Phase 1: Requirements & Discovery
- [x] Understand user intent and requested screens
- [x] Inspect the existing Go gateway, security behavior, branch, and toolchain
- [x] Verify Wails v2 APIs and UI dependency versions
- [x] Record findings and constraints
- **Status:** complete

### Phase 2: Planning & Structure
- [x] Select Wails v2 with embedded Vite-built React frontend and retain the headless Go CLI
- [x] Define typed desktop bindings, telemetry events, settings lifecycle, and tray behavior
- [x] Write and review `docs/superpowers/specs/2026-11-29-wails-desktop-phase-2-design.md`
- **Status:** complete

### Phase 3: Implementation
- [x] Add tested runtime lifecycle, key editing, structured logs, metrics, and TCP health probe
- [x] Add Wails v2 bindings, embedded frontend, and Windows tray controls
- [x] Build responsive dashboard, key manager, gateway settings, and filtered live logs
- **Status:** complete

### Phase 4: Testing & Verification
- [x] Run Go tests for internal packages and CLI, race tests, and vet
- [x] Run frontend unit tests and dependency audits
- [x] Run frontend type checks (strict TypeScript, no emit)
- [x] Complete and record source-bound host review (44/44 files, schema 2)
- [ ] Obtain a passing prebuild security gate (latest query returns Go advisory candidates; native adapter remains missing)
- [ ] Run frontend production build, full Go checks including the root package, CLI build, and Wails build
- [ ] Verify LF hygiene, generated bindings, and end-to-end runtime behavior
- **Status:** production_build_blocked; latest user waiver permits source publication

### Phase 5: Delivery
- [ ] Review staged diff and commit with a Conventional Commit message
- [ ] Fast-forward merge feature branch into `main`
- [ ] Push `main` to `origin` and verify clean synchronized state
- **Status:** authorized_for_execution; this ledger records prepublication evidence

## Decisions Made
| Decision | Rationale |
|----------|-----------|
| Keep the existing headless CLI and add the Wails app at the repository root | Preserves phase-one CLI use while Wails embeds the built frontend from the root entry point. |
| Keep API keys in memory; never return secrets through bindings | Preserves the existing non-persistent security model while enabling in-session CRUD. |
| Measure ping by bounded TCP dial and RPS from proxy observations | Avoids extra authenticated HTTP requests or upstream traffic. |
| Use Wails v2 bindings/events and an external Windows tray adapter | Matches the requested Wails v2 runtime and OS tray needs. |
| Apply gateway settings by validate-then-restart | Ensures invalid settings do not interrupt the currently running listener. |

## Errors Encountered
| Error | Resolution |
|-------|------------|
| `npm view wails version` returned npm E404 | Wails is installed as a Go CLI/module, not an npm package; verified with `wails version` and Go module versions. |
| Go advisory metadata query previously failed with HTTP 403 from `https://vuln.go.dev/index/modules.json.gz` | At `2026-11-30T08:56:05.578Z`, the gate received 61 advisory candidates across 125 queried modules; its report explicitly does not establish exact affected versions or reachable symbols. The gate still fails; do not report dependency clearance. |
| `missing_required_adapter:native-system-advisory-correlation` | The installed gate unconditionally blocks native projects until a real adapter is implemented. WebView2 inventory alone is not vulnerability assessment. The user authorized skipping the online scan and finalization; no gate code/policy change or disguised build invocation was performed. |

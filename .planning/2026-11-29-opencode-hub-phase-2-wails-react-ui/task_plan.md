# Task Plan: OpenCode Hub Wails v3 Desktop Migration

## Goal
Deliver the Wails v3.1.0 migration with generated TypeScript bindings, sequential Taskfile builds, verified Windows desktop behavior, and publication on `main`. Preserve the React UI, headless CLI, in-memory keys/settings, sanitized telemetry, and Windows tray.

## Next Step
Commit with `refactor(wails): migrate core and bindings to Wails v3, generate Taskfile, and compile desktop binary`, fast-forward `main`, run `git push origin main`, and verify the remote SHA. Preserve the main worktree's three user-generated binding files, retaining an exact external backup of the overlapping declaration before integration. Record publication proof in `C:/Users/sepan/AppData/Local/Temp/opencode/hub-phase2-delivery-receipt.json`. Production build and runtime checks now pass; the separate dependency assessment still reports five advisory candidates.

## Current Phase
Phase 5 — verified migration ready for authorized publication

## Phases

### Phase 1: Requirements & Discovery
- [x] Understand user intent and requested screens
- [x] Inspect the existing Go gateway, security behavior, branch, and toolchain
- [x] Verify initial Wails v2 APIs, then Wails v3.1.0 lifecycle/binding/event APIs for the migration
- [x] Record findings and constraints
- **Status:** complete

### Phase 2: Planning & Structure
- [x] Migrate to Wails v3 with embedded Vite-built React frontend and retain the headless Go CLI
- [x] Define typed desktop bindings, telemetry events, settings lifecycle, and tray behavior
- [x] Write and review `docs/superpowers/specs/2026-11-29-wails-desktop-phase-2-design.md`
- **Status:** complete

### Phase 3: Implementation
- [x] Add tested runtime lifecycle, key editing, structured logs, metrics, and TCP health probe
- [x] Migrate service lifecycle, generated bindings, events, embedded assets, and Windows tray controls to v3
- [x] Build responsive dashboard, key manager, gateway settings, and filtered live logs
- [x] Add sequential binding/frontend/desktop build tasks and remove obsolete `wails.json`
- **Status:** complete

### Phase 4: Testing & Verification
- [x] Run full `go test ./... -count=1`, full race tests, and `go vet ./...` across seven packages
- [x] Run frontend unit tests (4 files/10 tests); record dependency assessment limitations
- [x] Run frontend type checks (strict TypeScript, no emit)
- [x] Complete and record source-bound host review (56/56 files, schema 2; refreshed after one generated trailing blank line was removed during staging)
- [x] Run `wails3 build` successfully without gate changes or bypass; verify generated bindings, production assets and EXE
- [x] Verify whitespace, actual desktop settings/key management, live events, gateway requests, tray lifecycle, and memory-only state after relaunch
- [ ] Obtain a clear standalone dependency assessment: five module advisory candidates remain; successful builds do not establish scan clearance
- **Status:** build_and_runtime_verified_with_documented_scan_and_notification_icon_limits

### Phase 5: Delivery
- [ ] Review staged diff and commit with a Conventional Commit message
- [ ] Fast-forward merge feature branch into `main`
- [ ] Push `main` to `origin` and verify clean synchronized state
- **Status:** authorized_for_execution; final commit/remote SHA belongs in the external receipt

## Decisions Made
| Decision | Rationale |
|----------|-----------|
| Keep the existing headless CLI and add the Wails app at the repository root | Preserves phase-one CLI use while Wails embeds the built frontend from the root entry point. |
| Keep API keys in memory; never return secrets through bindings | Preserves the existing non-persistent security model while enabling in-session CRUD. |
| Measure ping by bounded TCP dial and RPS from proxy observations | Avoids extra authenticated HTTP requests or upstream traffic. |
| Use Wails v3 generated service/event bindings and retain the external Windows tray adapter | Implements the requested migration while preserving existing tray behavior and UI. |
| Apply gateway settings by validate-then-restart | Ensures invalid settings do not interrupt the currently running listener. |

## Errors Encountered
| Error | Resolution |
|-------|------------|
| `npm view wails version` returned npm E404 | Wails is installed as a Go CLI/module, not an npm package; verified with `wails version` and Go module versions. |
| Go advisory metadata query previously failed with HTTP 403 from `https://vuln.go.dev/index/modules.json.gz` | At `2026-11-30T08:56:05.578Z`, the gate received 61 advisory candidates across 125 queried modules; its report explicitly does not establish exact affected versions or reachable symbols. The gate still fails; do not report dependency clearance. |
| Earlier v2 builds were rejected by the automatic gate | Historical evidence is retained in `progress.md`; the subsequent `wails3 build` completed through the installed gate without policy changes. This does not clear the separate dependency assessment. |
| Notification icons are absent from taskbar UI Automation | Opened the owned `SystrayClass` native menu through its callback and clicked actual menu item rectangles. Reopen/start/stop/Quit pass; a physical notification-icon click remains unverified. |

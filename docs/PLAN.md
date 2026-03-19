# PLAN

Last updated: 2026-03-19
Topic: Headless compatibility implementation path for Ubuntu 24.04.

## Goal

Deliver a headless architecture that preserves command/API behavior compatibility with the current app where practical, while deferring platform-native GUI parity.

## Scope

In scope:
- Headless command contract for `system`, `workspace`, `pane`, `surface`, and browser P0.
- PTY lifecycle, remote daemon integration, notifications, persistence, and CI gates.

Out of scope (initial phases):
- AppKit/SwiftUI/WebKit GUI parity.
- Sparkle-equivalent desktop UX parity.
- AppleScript/AppleEvent direct compatibility.

## Architecture Decisions

1. Runtime shape:
- Build a dedicated headless service process and a compatibility CLI front-end.

2. Browser strategy:
- Use sidecar-based browser automation adapter to satisfy browser P0 API commands.

3. Remote strategy:
- Reuse existing remote daemon protocol and relay behavior where possible.

4. Security strategy:
- Replace keychain assumptions with Linux-friendly secret management and explicit risk controls.

## API Compatibility Contract (T01)

### Contract Priority

1. Behavior compatibility is prioritized over implementation similarity.
2. Headless mode is the canonical Linux target; desktop GUI parity is explicitly out of scope in this contract.
3. When parity is not possible, the response must be explicit and machine-detectable.

### Command Family Coverage (Phase Gate)

Required in baseline:
- `system.*`: `ping`, `capabilities`, `identify`
- `workspace.*`: `list`, `create`, `select`, `current`, `close`
- `pane.*`: `list`, `focus`, `surfaces`, `create`
- `surface.*`: `list`, `focus`, `split`, `create`, `close`, `send_text`, `send_key`, `refresh`, `health`
- browser P0: `open_split`, `navigate`, `back`, `forward`, `reload`, `snapshot`, `eval`, `wait`, `click`, `dblclick`, `type`, `fill`, `press`, `keydown`, `keyup`, `hover`, `focus`, `check`, `uncheck`, `select`, `scroll`, `scroll_into_view`, `screenshot`, `get.*`, `is.*`

### Identity and Reference Rules

1. All public IDs (`window_id`, `workspace_id`, `pane_id`, `surface_id`) are UUID strings.
2. IDs are stable for the lifetime of the referenced object.
3. Move and reorder operations must preserve `surface_id`.
4. API requests may accept IDs and indexes for compatibility, but responses must always return IDs.

### Error Contract

V2 (JSON-RPC style):
- Error responses must include `ok: false` and an `error` object with `code` and `message`.
- Supported canonical codes: `invalid_params`, `not_found`, `not_supported`, `permission_denied`, `internal_error`, `timeout`.

V1 (text contract):
- Error responses must start with `ERROR:`.
- Messages should remain deterministic for script parsing and regression checks.

Cross-contract rule:
- Unsupported but recognized operations must return `not_supported` (or `ERROR: ... not supported` in v1), not `invalid_params`.

### Timeout and Retry Baseline

1. Default command timeout for synchronous calls is 15 seconds unless method-specific override exists.
2. Long-running operations should expose progress or explicit wait semantics.
3. Retry behavior must be opt-in for mutating commands; implicit retries are allowed only for idempotent read operations.

### Feature Gaps and Degradation Policy

1. Platform-specific features (AppKit UI hooks, AppleScript/AppleEvent, Sparkle update UX) are outside Linux headless parity.
2. When requested in Linux headless mode, these features must return explicit `not_supported` errors.
3. The capability response must expose feature flags so clients can branch safely.

### Conformance Gates (Minimum)

The following test subset is the minimum contract gate:
- `tests_v2/test_cli_identify_ref_resolution.py`
- `tests_v2/test_cli_id_format_defaults.py`
- `tests_v2/test_workspace_create_background_starts_terminal.py`
- `tests_v2/test_notifications.py`
- `tests_v2/test_browser_api_p0.py`
- `tests_v2/test_ssh_remote_cli_relay.py`

### Contract Gate Execution Set (Fixed)

Execution policy:
1. Contract gate tests are executed in CI/VM, not on local developer machines.
2. Gate status is pass/fail against the exact file set listed above.
3. Any gate-file change requires PLAN update in the same change set.

Current fixed gate list:
1. `tests_v2/test_cli_identify_ref_resolution.py`
2. `tests_v2/test_cli_id_format_defaults.py`
3. `tests_v2/test_workspace_create_background_starts_terminal.py`
4. `tests_v2/test_notifications.py`
5. `tests_v2/test_browser_api_p0.py`
6. `tests_v2/test_ssh_remote_cli_relay.py`

Execution reference (CI example):
1. `pytest tests_v2/test_cli_identify_ref_resolution.py -v`
2. `pytest tests_v2/test_cli_id_format_defaults.py -v`
3. `pytest tests_v2/test_workspace_create_background_starts_terminal.py -v`
4. `pytest tests_v2/test_notifications.py -v`
5. `pytest tests_v2/test_browser_api_p0.py -v`
6. `pytest tests_v2/test_ssh_remote_cli_relay.py -v`

### Contract Change Policy

1. Any change that affects API fields, command behavior, or error text must update this section.
2. Contract changes require corresponding conformance test updates.
3. Breaking changes require explicit migration notes before implementation merge.

## Phase Roadmap

| Phase | Task IDs | Exit Criteria |
|---|---|---|
| P1 Contract Freeze | T01 | API contract and error behavior documented in PLAN and reviewed |
| P2 Core Baseline | T02-T04 | Core commands, PTY, notifications pass baseline tests |
| P3 Browser Baseline | T05 | Browser P0 test subset is green |
| P4 Remote Baseline | T06 | Remote relay/proxy/resize tests are green |
| P5 Hardening | T07-T10 | Persistence, security, CI, release dry run complete |

## Agent Coding Readiness Thresholds

### R1: Minimum usable (terminal-first agent workflow)

Required tasks:
1. T03 complete (PTY lifecycle, terminal I/O, resize semantics).

Expected capability:
1. Agent can run real shell commands through `surface.send_text` and `surface.send_key` on active sessions.
2. Single-session coding workflow is practically usable.

### R2: Daily operations baseline

Required tasks:
1. T03 complete
2. T04 complete
3. T06 baseline complete
4. T07 minimum recovery complete

Expected capability:
1. Parallel sessions with notifications are manageable.
2. Remote relay/proxy workflows are operational.
3. Restart recovery is sufficient for routine use.

### R3: Near-full compatibility baseline

Required tasks:
1. T05 complete
2. T08 complete
3. T09 complete
4. T10 complete

Expected capability:
1. Browser-assisted agent coding is stable.
2. Security/storage and CI conformance are production-ready.
3. Packaging/update path is operational for ongoing use.

### Practical checkpoint

The first point where agent coding becomes genuinely usable is R1, which is reached at T03 completion.

## Attached Task Matrix (Reference)

| ID | Area | Task | Deliverable | Validation | Status |
|---|---|---|---|---|---|
| T01 | Contract | Freeze compatibility contract for v1/v2 commands and error model | `docs/PLAN.md` API contract section | Contract section documented + reviewed | [x] |
| T02 | Core | Build headless core daemon skeleton (`system.*`, `workspace.*`, `pane.*`, `surface.*`) | Runnable service with RPC endpoints | Build-check + RPC smoke pass | [x] |
| T03 | PTY | Add PTY lifecycle + resize semantics (`smallest screen wins`) | PTY manager module | Resize tests pass | [ ] |
| T04 | Notifications | Implement notification store and CLI hooks parity | `notify/list/clear` parity | Notification tests pass | [ ] |
| T05 | Browser P0 | Implement browser P0 API via sidecar (`open/navigate/click/fill/eval/snapshot/wait`) | Browser adapter module | Browser P0 tests pass | [ ] |
| T06 | Remote | Integrate remote daemon relay/proxy/session flow | Remote connectivity E2E | Remote tests pass | [ ] |
| T07 | Persistence | Persist workspace/surface metadata and recovery path | Recovery module + migration notes | Restart recovery checks pass | [ ] |
| T08 | Security | Replace keychain assumptions with Linux secret storage strategy | Security design + implementation | Threat-model checklist pass | [ ] |
| T09 | CI | Add Ubuntu CI matrix and contract test gates | CI workflows and reports | Green CI on target subset | [ ] |
| T10 | Release | Define Linux package/update strategy and rollback plan | Packaging docs + scripts | Release dry run complete | [ ] |

## Change Control

Update this file only when design decisions change. Day-to-day progress belongs in `docs/TODO.md` and `docs/LOGS/`.

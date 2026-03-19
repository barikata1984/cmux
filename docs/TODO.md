# TODO

Last updated: 2026-03-19
Scope: Headless compatibility implementation plan for Ubuntu 24.04.

## Task Matrix (Attached Reference)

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

## Milestone Checklist

- [x] M00: Create standard docs scaffold under `docs/` (`TODO`, `LOGS`, `ISSUES`, `PLAN`)
- [x] M01: Contract freeze complete (T01)
- [ ] M02: Core command families operational (T02-T04)
- [ ] M03: Browser P0 compatibility baseline reached (T05)
- [ ] M04: Remote parity baseline reached (T06)
- [ ] M05: Production readiness baseline reached (T07-T10)

## Next Actions

- [x] Select minimal `tests_v2` gate set for phase-by-phase progress checks
- [x] Implement headless service skeleton with `system.ping` and `system.capabilities`
- [ ] Implement v2 error envelope with canonical codes (`invalid_params`, `not_supported`, `timeout`)
- [ ] Start T03 PTY lifecycle manager and resize rule implementation

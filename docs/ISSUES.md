# ISSUES

Last updated: 2026-03-19

Only unresolved technical issues should appear in this file. Remove entries once resolved.

## Open Issues

### I01: Browser engine parity gap in Linux headless mode
- Related tasks: T05
- Risk: Command behavior drift for DOM selection, focus, and timing semantics.
- Current status: Open
- Resolution target: Define adapter contract and unsupported behavior matrix.

### I02: PTY resize and scrollback parity under concurrency
- Related tasks: T03, T06
- Risk: Behavior mismatch in split sessions and reconnect paths.
- Current status: Open
- Resolution target: Lock resize contract and validate with stress tests.

### I03: Secret management replacement for keychain-dependent flows
- Related tasks: T08
- Risk: Security regression or weaker UX if secret backend is inconsistent.
- Current status: Open
- Resolution target: Select and implement Linux secret storage strategy with fallback policy.

### I04: Update/distribution strategy without Sparkle equivalent
- Related tasks: T10
- Risk: No reliable auto-update channel for Linux artifacts.
- Current status: Open
- Resolution target: Choose package channel and define rollback-safe upgrade policy.

## Attached Task Matrix (Reference)

| ID | Area | Task | Status |
|---|---|---|---|
| T01 | Contract | Freeze compatibility contract for v1/v2 commands and error model | [x] |
| T03 | PTY | Add PTY lifecycle + resize semantics (`smallest screen wins`) | [ ] |
| T05 | Browser P0 | Implement browser P0 API via sidecar | [ ] |
| T06 | Remote | Integrate remote daemon relay/proxy/session flow | [ ] |
| T08 | Security | Replace keychain assumptions with Linux secret storage strategy | [ ] |
| T10 | Release | Define Linux package/update strategy and rollback plan | [ ] |

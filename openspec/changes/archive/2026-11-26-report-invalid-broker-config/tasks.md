# Tasks

## 1. Configuration diagnostics

- [x] 1.1 Add fixed rule text to the shared validator, offline `config-check`, daemon status, and Work Status. Cover invalid-to-valid recovery, lease preservation, an unlock racing an edit, and input redaction with fixtures. Update troubleshooting with the reachable messages.

## 2. Related diagnostics

- [x] 2.1 Make an unknown named lock fail without affecting another isle. Verify the CLI exit and active, pending, and already-locked cases in Go tests.
- [x] 2.2 Reject non-owner personal grants in both lists and preserve valid exact grants. Verify with Go configuration tests.
- [x] 2.3 Give absent upstream OAuth scopes a classic-token diagnostic. Verify that a stub receives only one actor check, and no POST or fallback.

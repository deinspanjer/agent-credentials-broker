# Report invalid broker configuration

## Why

Work Status treats an invalid file as an empty one and hides the reason when a configuration edit interrupts an unlock. A user needs a safe rule-level diagnostic to repair the file.

## What Changes

- Show the fixed validation diagnostic in Work Status and through an offline `agent-credentials-broker config-check` command. Correcting the file needs no restart.
- Make `lock TYPE/NAME` report an unknown isle instead of succeeding without doing anything.
- Reject `githubIdentity` repository grants whose owner does not match its login.
- Tell the caller that upstream posts require a classic PAT when GitHub does not report OAuth scopes. Preserve the existing scope restrictions, actor check, and no-fallback behavior.

## Capabilities

### New Capabilities

- `config-diagnostics`: Shared validation results in Work Status and the terminal without credentials or config values.

### Modified Capabilities

- `secret-stores`: Configuration failures during unlock and unknown named locks.
- `github-identities`: Validate the owner in both personal identity grant lists.
- `github-comments`: Explain why a fine-grained token cannot serve as the upstream credential.

## Impact

Configuration validation and named locks add no store or provider access. The existing upstream preflight uses only `githubUpstream.credential`, and denial still ends the operation before any write.

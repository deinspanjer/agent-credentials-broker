## Why

Agents can open an issue or pull request upstream but cannot update its description with follow-up information. The daily fine-grained token cannot write to an ungranted public repository where its user is not a member.

## What Changes

- Add `gh-agent upstream issue edit` and `gh-agent upstream pr edit` for complete, inline body replacements on items authored by the configured login.
- Use the existing upstream credential, repository filter, and host approval rule. A failed check stops the operation without a write or another credential. An unconfirmed write tells the caller to check the target before retrying.

## Capabilities

### New Capabilities

- `github-upstream-edits`: Replace the body of an issue or pull request authored by the configured login in an allowed public repository of another owner.

### Modified Capabilities

None.

## Impact

The daemon adds one operation to the existing upstream route. No credential, configuration, or permission rule change is needed. The caller still reviews the complete inline command before allowing it.

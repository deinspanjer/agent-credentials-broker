# Design

## Context

`loadConfig` already validates the same file that supplies unlock methods and routing grants. Status discards its error. The service also hides an unlock error unless the daemon marks it as fixed store text.

## Goals / Non-Goals

Show the first rule that fails without opening a store, adding new configuration, or changing an active lease. Keep the existing provider routing decisions.

## Decisions

- Keep validation in Go. Give publishable diagnostics a private error type; convert raw decoder, file, and unexpected errors to fixed text before they reach the status or command boundary. Never quote an unknown JSON key or an invalid value. Use distinct messages for an unknown field, a missing `stores` object, and unreadable or malformed JSON.
- Add offline `config-check [FILE]`. The default is the broker's account state directory. An explicit file lets a user check an edit before replacing the live file, and lets verification exercise the command without a real state directory. `status` still succeeds and carries a separate `configError` alongside state and active deadlines. No new request to the daemon is needed.
- Forward only the dedicated diagnostic field through the existing service bridge. Work Status renders it as text and clears it on the next valid status check. Keep empty `stores` distinct from invalid configuration. Report a configuration read failure during an unlock without reissuing the request.
- Lock a known isle even when already locked. A named lock first recognizes an active or pending isle so a user can always stop use after editing the file, even if validation now fails. Otherwise check configured isles. A missing isle in a valid file is exit 77; unreadable or invalid configuration is exit 69 when it prevents that lookup. The unconditional lock still requires no config read.
- Validate both personal repository lists with the same exact, case-insensitive owner check as the grant selector. Keep the wildcard-specific diagnostic.
- The upstream preflight treats absent or blank reported OAuth scopes as a credential that is not established as a classic PAT. This does not identify the exact token type. Return a fixed instruction to use a classic PAT and keep the actor and scope checks for all other replies.

## Risks / Trade-offs

Showing raw JSON errors would echo arbitrary property names or values. Rule-level messages identify the area to repair without echoing user input. If multiple rules fail, fix the reported rule and check again.

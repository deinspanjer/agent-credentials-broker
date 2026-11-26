# Proposal

This is a short draft. `design.md` and `tasks.md` are not written yet, and the open questions below are not settled.

## Why

When an agent's operation needs an isle that is locked, the operation stops with exit code 75, and the agent waits until the owner happens to notice. The owner wants the broker to ask instead: the operation leaves a request to unlock, the owner answers it from the Mac or a phone, and the agent continues where it stopped.

## What Changes

- **An unlock request.** An operation that finds its isle locked can leave a request with the daemon and wait a bounded time for the isle to be unlocked.
- **Work Status shows the request.** The pending request names the isle and the operation, next to that isle's existing unlock methods. Unlocking the isle answers the request.
- **The operation continues with the same credential.** If the isle is unlocked in time, the waiting operation runs once, with the credential that its route names. If not, it exits with code 75, as today.
- **Requests are bounded.** One request waits at a time. A decline, or repeated unanswered requests, stops further requests until the next unlock.

Not in this change:

- Any fallback to another credential, another isle, or desktop credentials.
- A macOS dialog started by a request. Any process that runs as the owner can reach the socket, so a request must not be able to raise a Touch ID prompt.
- An approval for a single operation. A lease belongs to an isle.

## Open questions

- How long does a client wait, and is that the same for Git, signing, and `gh-agent`?
- How does the owner learn of a request away from Work Status? Whether the extension can send a notification is not verified.
- How does an agent in a harness shell see that a request is pending rather than hung?
- What counts as "repeated unanswered requests", and what resets the count?
- Does a declined request need its own exit code?

## Capabilities

### New Capabilities

- `unlock-requests`: How an operation asks the owner to unlock a locked isle, how the owner sees and answers the request, and when requests stop.

### Modified Capabilities

None yet.

## Impact

- **Daemon:** a pending-request state beside the leases, and a wait in each store-backed operation.
- **Clients:** the credential helper, `broker-ssh-keygen`, and `gh-agent` wait and report.
- **Work Status:** the service and the panel show a pending request.
- **Credentials:** every operation keeps the credential that it uses today. A request can be left by any process that can reach the socket, and only an unlock through an isle's existing methods answers it.

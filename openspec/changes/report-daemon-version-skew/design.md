# Design

## Context

The broker serves credentials and commands over HTTP on its Unix socket. Earlier daemons returned HTTP 200 with a fixed JSON error for an unknown endpoint or command. Some clients treated that response as a grant refusal, a broken reply, or an unreachable daemon.

## Decisions

- Reserve HTTP 501 on the broker socket for an unsupported endpoint or command. Reject it before any credential operation. Keep bad requests and domain errors distinct.
- Recognize the fixed legacy unknown-endpoint and unknown-command replies at the socket bridge. Use a local diagnostic rather than displaying the reply body. The service and Go clients preserve compatible replies, including replies from older builds. This change keeps the endpoints and response formats that older clients use for supported operations.
- When a known legacy `gh-upstream` parser refuses an invocation, report incompatibility only for valid syntax that the legacy parser did not support. Some older usage replies also cover account denials, so an already-supported form keeps its original refusal.
- Classify the response to the operation itself. A build comparison would reject otherwise compatible operations. A separate probe adds an exchange and cannot establish which daemon receives the operation if the socket changes between requests.
- Credential consumers declare `X-Broker-Credential-Policy` on their request. The daemon rejects unsupported values before dispatch and advertises its own value on the reply. Require an exact match before releasing a Git credential, running a provider or GitHub App command, or using a signing socket. A token's shape cannot establish whether the daemon used the right selection policy. Keep read-only status and fixed domain failures available across builds.

## Risks and trade-offs

Older daemons used the same `invalid broker request` reply for malformed input and unsupported endpoints. The client checks `/command`'s byte limit before sending. The daemon keeps HTTP 200 for oversized requests so older clients still report exit 64. Its response header distinguishes that error from a legacy unsupported endpoint. Other malformed requests get HTTP 400. The daemon checks the command name before applying its argument schema.

The status code detects operations that the daemon explicitly rejects as unsupported. An incompatible change to a supported operation must also use that signal, or introduce a new operation name.

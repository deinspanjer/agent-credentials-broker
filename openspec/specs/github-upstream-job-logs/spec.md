# github-upstream-job-logs Specification

## Purpose
Lets an agent read the log of an Actions job in another owner's public repository, which GitHub does not serve to anonymous callers, without the route's token leaving the daemon.

## Requirements

### Requirement: An Actions job log can be read
`gh-agent upstream run log JOB_ID --repo OWNER/REPO` SHALL print the log of Actions job `JOB_ID` in `OWNER/REPO`. `JOB_ID` SHALL be a positive whole number. The command SHALL accept no other flag than `--route NAME`.

#### Scenario: A short log
- **WHEN** job 4242 of public `OTHER_OWNER/REPO` has a 20 KiB log and an agent runs `gh-agent upstream run log 4242 --repo OTHER_OWNER/REPO`
- **THEN** standard output is the whole log, and the command exits with code 0

#### Scenario: Another flag
- **WHEN** an agent runs `gh-agent upstream run log 4242 --repo OTHER_OWNER/REPO --body 'Text'`
- **THEN** the command exits with code 77 and sends no request

### Requirement: A job log uses the route's daily token in the daemon
The broker SHALL read a job log with the selected route's `credential`, never with its `upstreamCredential`, and SHALL never return the token. It SHALL send the token only to the GitHub API, after GitHub confirms anonymously that the repository is public. The download address that GitHub returns SHALL get no credential. A route without `upstreamCredential` SHALL be able to read logs.

#### Scenario: The download address
- **WHEN** GitHub answers the log request with a redirect to a signed download address
- **THEN** the broker requests that address once, without an `Authorization` header

#### Scenario: A private repository
- **WHEN** GitHub reports `OTHER_OWNER/REPO` as private and an agent runs `gh-agent upstream run log 4242 --repo OTHER_OWNER/REPO`
- **THEN** the command exits with code 69, and no request carries the token

#### Scenario: A repository that the route grants
- **WHEN** the route's `gitCredentialRepositories` grant `LOGIN/REPO` and an agent runs `gh-agent upstream run log 4242 --repo LOGIN/REPO`
- **THEN** the command exits with code 77, sends no request, and says to use `gh` in a routed checkout

#### Scenario: The route's isle is locked
- **WHEN** the isle of the route's `credential` is locked
- **THEN** the command exits with code 75 and sends no request

### Requirement: A long log prints its last 1 MiB
When a log is longer than 1 MiB, the command SHALL print its last 1 MiB, starting at the first whole line, SHALL say on standard error that the output is cut, and SHALL exit with code 0. A log longer than 64 MiB, or a download that fails, SHALL exit with code 69 and a fixed message.

#### Scenario: A 3 MiB log
- **WHEN** job 4242 has a 3 MiB log and an agent runs `gh-agent upstream run log 4242 --repo OTHER_OWNER/REPO`
- **THEN** standard output holds at most the last 1 MiB of the log and starts at a line
- **AND** standard error says that the output starts 1 MiB before the log's end

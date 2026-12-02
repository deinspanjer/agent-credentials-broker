# Tasks

## 1. Authorize one upstream read

- [x] 1.1 In a disposable checkout, reproduce the SSH-origin/granted-fork failure with a recording SSH stub. Keep it as a regression through the agent shell's normal Git entry point.
- [x] 1.2 Implement the lease decision and its Git helper mode. Exercise a current, locked, expired, stale and wrong-route binding with the broker fixtures. Verify success releases no token and that a missing daemon or a grant change fails closed. Document the decision in `docs/design.md`.

## 2. Use the gate for ordinary fetch and pull

- [x] 2.1 Extend the agent-shell route generator and `show` output. Cover duplicate fork remotes, ambiguous routes, SSH and HTTPS upstream URLs, inherited rewrites, explicit and implicit push destinations, and an owner shell. Verify that granted Git, `gh` selection and signing retain their original route. Update `docs/reference.md` and `docs/usage.md`.
- [x] 2.2 Exercise a fast-forward pull and named fetch with real Git, a loopback upstream and fixture-only credentials. Verify the expected commits arrive while unlocked; lock the same shell's route and verify zero upstream requests, unchanged refs, and the unlock diagnostic. Challenge an unlocked read and verify no credential, prompt or retry. Include ambient helper, netrc and header settings in the fixture.

## 3. Verify the resulting change

- [x] 3.1 Run the affected Go, shell-routing and package checks and strict OpenSpec validation. Review the implementation against the lock boundary, credential release, granted fork behavior and desktop isolation; resolve material findings and rerun the relevant checks.

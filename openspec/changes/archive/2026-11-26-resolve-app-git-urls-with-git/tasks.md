# Tasks

## 1. Regression fixtures

- [x] 1.1 Before changing the guard, reproduce the missed refusal with `--no-advice` before `-C` and with a password-bearing granted `my%2Drepo.git` remote. Use real Git, a stub broker, and fixture credentials.

## 2. Launch check and matching

- [x] 2.1 Pass the original global options to Git's offline probes and refuse unknown options or unreadable context. Verify both directions of a checkout switch, unusual option order, separate and joined `--git-dir` and `--work-tree`, `GIT_DIR`, bare repositories, and launch outside a repository.
- [x] 2.2 Replace the launcher's URL list and rewrite logic with Git queries. Verify both legacy file types, probe errors and malformed output, empty-value resets, groups, `remote prune --dry-run`, local `status`, and a push-only rewrite. Check refusal output for credentials and confirm no transport starts.
- [x] 2.3 Share grant normalization across direct App Git, credential requests, and route building. Verify equivalent host, port, suffix, and escape spellings, encoded separator handling, and Git LFS credential paths.
- [x] 2.4 Update `docs/reference.md` and the authentication inventory in `docs/design.md`. Compare every refusal claim with the verified launch inputs and document what can change or appear after the check.

## 3. Release verification

- [x] 3.1 Run the release checks and scratch-installed package smoke test. Measure the launch check alone with real Git in fixture repositories, report its cost per explicit invocation, and rerun the shell-hook and Git-entry measurements.

# Tasks

Run `bun install --frozen-lockfile` once before the first Go or Bun test. Each Go task ends with `go test -race ./...` and `go vet ./...` passing, and each Bun task with `bun run test` passing.

## 1. Direct App Git runs without launch probes

- [x] 1.1 Delete `app_git_probe.go` and `app_git_probe_test.go`, and delete `splitGitArgs`, `probeConfigEnv`, `gitProbeEnvKey`, and `readGit` from `git_guard.go`. In `runAppCLI`, run direct App Git with the environment from `appCommandGitEnv` alone. Verify that the Go suite passes and that `grep -rn 'checkedAppGitEnv\|configHasAppPassword\|splitGitArgs' --include=*.go .` prints nothing.
- [x] 1.2 In `appCommandGitEnv`, remove inherited `GIT_AUTHOR_*` and `GIT_COMMITTER_*` variables only, add settings through `setGitEnv`, and stop setting the askpass and terminal prompt variables. Verify that `TestGitHubAppRunGitPinsURLIdentityAndHelper` passes with its expected environment updated.
- [x] 1.3 In `test/checkout-route.test.js`, delete the subtests whose names start with `direct App Git`, `explicit App refuses an embedded HTTP password`, and `explicit App refuses a direct target rewritten`. Add fixture cases in which `github-app run bot default -- git --version` and `-- git --no-pager log -1` each run Git once, and in which `-- git -C OTHER_CHECKOUT fetch origin` fetches the other checkout's granted remote with the App credential. Verify that the Bun suite passes.
- [x] 1.4 In `docs/reference.md`, under `github-app`, delete the bullet about the direct App Git launch check and its link to the authentication inventory. Verify with `grep -rn 'cannot isolate Git authentication' docs` that no remaining text describes the App launch check.

## 2. Routes and App commands keep Git's HTTP defaults

- [x] 2.1 In `tools/checkout-route.mjs`, stop writing `http.URL.extraHeader`, `http.URL.followRedirects`, and `http.URL.emptyAuth`. Keep `proactiveAuth`, the helper reset, the broker helper, and `useHttpPath`. Verify that a generated route for a fixture checkout contains no `extraHeader`, `followRedirects`, or `emptyAuth` line.
- [x] 2.2 In `appCommandGitEnv`, stop adding `http.extraHeader`, `http.https://github.com/.extraHeader`, `http.followRedirects`, `http.emptyAuth`, and the per-repository `http.*` entries. Keep the generic `http.proactiveAuth`. Delete `appHTTPEnv` and `appHTTPSettings` and their call in the App `gh` path. Verify that the Go suite passes.
- [x] 2.3 In `test/checkout-route.test.js`, delete the three `extraHeader` subtests and the `explicit App resets repository header` loop, and drop the header setup from the remaining App `gh` and CLI child cases. Add a fixture case in which the loopback server answers the first `info/refs` request of a routed fetch with a 301 to another repository path on `github.com`, and verify that the fetch completes with the broker's `Authorization`. Verify that the Bun suite passes.
- [x] 2.4 In `docs/reference.md`, delete the `extraHeader` and `followRedirects` rows of the checkout route table, and say in the `github-app` bullet that App Git uses the same helper and `proactiveAuth` settings as a route. Verify with `node tools/check-doc-links.mjs`.

## 3. gh Git children use the GitHub CLI's helper

- [x] 3.1 Delete `tools/gh-git.sh`, `ghGitEnvironment`, and the `gh-git` steps in `tools/build.mjs`, `tools/check-install.mjs`, and `tools/check-provider-git.mjs`. Delete `tools/measure-git-entry.mjs`, which measures only the shim. Remove the `gh` branch that installs the shim in `runProviderCLI` and in the App `gh` path of `runAppCLI`. Keep the `bkt` helper reset. Verify that `bun run build` succeeds, that the build has no `gh-git` directory, and that `bun run openchamber-guest-check .` passes.
- [x] 3.2 In `test/checkout-route.test.js`, delete `private gh shim replaces only the injected helper pair`. In `provider CLI Git children do not fall back to the system helper outside the route` and `routed CLI Git children retain the route even without the shell hook environment`, expect routed `gh` and App `gh` children to authenticate through the fixture `gh auth git-credential` helper with the selected token, and expect `bkt` children to use the broker helper. Keep the assertion that the fake system keychain helper never runs. Remove the shim setup from `github_app_command_test.go`. Verify that both suites pass.
- [x] 3.3 In `docs/reference.md`, remove `gh-git/git` from the files table and rewrite the `gh and bkt` bullet: `gh` children use the helper that `gh` adds with the selected token, and `bkt` children use only the broker helper. Verify with `node tools/check-doc-links.mjs`.

## 4. The gh wrapper reads only its target and the auth subcommand

- [x] 4.1 In `provider_cli.go`, delete `cliAuthTokenRefused`, the short-flag cluster loop, and `cliValueFlag`. `parseCLIArgs` reads `--repo VALUE`, `--repo=VALUE`, `-R VALUE`, `-RVALUE`, `--workspace VALUE`, `--workspace=VALUE`, and the first two positional words, and stops at `--`. Verify that the existing target and `auth` refusal cases in `provider_cli_test.go` still pass.
- [x] 4.2 Replace `TestGHAuthStatusRefusesTokenDisplay` with a test that `gh auth status --show-token` and `github-app run bot workflows -- gh auth status -t` start the real CLI once, and that `gh auth login` still exits 64 before a credential request. Verify that the Go suite passes.
- [x] 4.3 In `docs/reference.md`, delete the token-display paragraph under `gh and bkt`. In `docs/troubleshooting.md`, delete the `gh auth status cannot display the token.` row. Verify with `node tools/check-doc-links.mjs`.

## 5. gh and bkt skip the Git check

- [x] 5.1 In `prepareProviderCLI`, delete the file-type check of the private `gitconfig`. Keep `GIT_CONFIG_GLOBAL` pointing at it. Verify that `TestProviderCLISelectsAndExecsOnce` still expects the private `GIT_CONFIG_GLOBAL` and that `gh auth setup-git` still exits 64.
- [x] 5.2 In `runProviderCLI`, delete the comparison of the Git on `PATH` with the route's path and stamp, and delete `checkedGit`, `gitStamp`, and the route's `Git` field in `cliRoute`. Delete the fixture cases that expect exit 64 for an older Git from `gh` or `bkt`. Verify that both suites pass.
- [x] 5.3 In `docs/reference.md`, delete the Git check under `gh and bkt`, and in `docs/design.md` say that the private global Git configuration keeps a user's HTTPS-to-SSH rewrite away from the CLI's Git children. Verify with `node tools/check-doc-links.mjs`.

## 6. Route builder and refused checkouts

- [x] 6.1 In `generate` in `tools/checkout-route.mjs`, delete the `remote get-url` confirmation and check only `http.proactiveAuth` in `git help --config`. In `buildRoute`, delete the "Route inputs changed during the build" check and the earlier-build refusal for an invalid `config.json`, so a saved route is reused. Keep the rewritten-URL fallback for ungranted URLs. In `route checks Git on PATH and rebuilds after a Git upgrade or PATH change`, delete the password stub case, the hook-less Git case, and the `remote get-url` marker assertions, and keep the older Git case. Replace `an invalid config does not restore a route from an earlier build` with a test that an earlier build's saved route is reused. Verify that the Bun suite passes.
- [x] 6.2 Remove the refused route's `hook.agent-credentials-broker-refused` entries. In `refused fetch, push, and signed or unsigned commit run no owner credential path`, link the real `broker-ssh-keygen`, expect a signed commit to fail with the refusal message, and expect `--no-gpg-sign` to create a local commit while fetch and push still fail. Verify that the Bun suite passes.
- [x] 6.3 Change the unsupported Git diagnostic in `plugin/index.js` and `git_guard.go` to name Git 2.46. In `docs/setup.md`, state Git 2.46 as the routing requirement and proactive authentication as what the broker checks. Update the `docs/troubleshooting.md` row that names Apple Git 2.54. Verify that `grep -rn '2\.54' --exclude-dir=node_modules --exclude-dir=openspec .` prints nothing.

## 7. Repository matching and the credential helper

- [x] 7.1 Delete `escapedRepositoryPath`. `providerRemote` returns no target for a path that contains `%`. Update the escaped spellings in `git_test.go` and in `equivalent GitHub and Bitbucket remote spellings route to HTTPS` so that an escaped remote is not routed. Verify that both suites pass.
- [x] 7.2 Delete the named-pipe check from `runGitHelperAt` and `runAppGitCommandHelper`. In `docs/reference.md`, delete "Standard input and standard output must be pipes." Verify with a Go test that `credential get`, with standard input from a regular file holding `protocol=https`, `host=github.com`, and `path=OWNER/REPO.git`, returns the fixture credential from a fixture socket.
- [x] 7.3 Delete the username checks in `serveGitCredential` and `runAppGitCommandHelper`, and the `user` result of `gitTarget`. Add a Go test in which real `git credential fill` for `https://USER@bitbucket.org/WORKSPACE/REPO.git` and `https://USER@github.com/OWNER/REPO.git` returns the broker's username and token, and a fixture case in which a routed shell runs `git ls-remote https://USER@bitbucket.org/WORKSPACE/repo.git` and the loopback server receives the broker's `x-bitbucket-api-token-auth` authorization. Verify that both suites pass.

## 8. Design and non-goals documents

- [x] 8.1 In `docs/design.md`, replace "Ambient authentication sources" with "What a route sets" as written in this change's design. In "Agent shells route granted checkouts by default", delete the sentences about header isolation, the `gh` shim, the commit hook, the CLI Git check, and the earlier-build refusal, and say that the builder checks capability. Add the plain `git clone` limit and the non-POSIX Git check limit to "Known limits". Verify that `grep -rn 'ambient-authentication-sources' README.md AGENTS.md docs` prints nothing.
- [x] 8.2 Write `docs/non-goals.md` with one heading, the list in this change's design in plain sentences, and the closing sentence on plain `git clone`. Link it from the README section "What it does not protect against" and from `docs/design.md`, and drop the reference section's sentence about password-bearing literal URLs. Verify with `node tools/check-doc-links.mjs`.
- [x] 8.3 Delete `tools/measure-shell-hook.mjs`. Verify that `grep -rn 'measure-shell-hook' --exclude-dir=node_modules .` prints nothing outside `openspec/changes`.

## 9. Fixtures stay offline

- [x] 9.1 In `test/checkout-route.test.js` and `tools/check-provider-git.mjs`, give every fixture Git environment `GIT_SSH_COMMAND=/usr/bin/false`, and pin `github.com` and `bitbucket.org` to `127.0.0.1` with `http.curloptResolve` in the HTTPS fixture's global and system configuration. In the refused-checkout fixture, record the signer's key with a stub instead of running the installed `broker-ssh-keygen`, which reads the real user's state directory. Verify that `grep -n "GIT_SSH_COMMAND: '/usr/bin/false'" test/checkout-route.test.js tools/check-provider-git.mjs` prints both files and that the Bun suite passes.

## 10. Integration

- [x] 10.1 Verify that `go test -race -count=1 ./...`, `go vet ./...`, `bun run test`, `bun run build`, `bun run openchamber-guest-check .`, `node tools/check-doc-links.mjs`, a scratch install checked with `tools/check-install.mjs`, and `openspec validate --all --strict` pass, and that `grep -rn 'gh-git\|appHTTPSettings\|cliValueFlag\|followRedirects\|emptyAuth\|extraHeader\|checkedGit\|cliAuthTokenRefused' --exclude-dir=node_modules --exclude-dir=openspec .` prints nothing.

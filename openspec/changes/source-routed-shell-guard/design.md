# Design

## Context

The shell hook runs before the shell starts. A startup file can then replace `PATH` or define a `gh` function, as the 1Password shell plugin does, and a function takes precedence over `PATH`. Only code in the command's own shell, after startup, can undo that. The host shows the rewritten command, so that code appears in every routed command.

## Decisions

1. **Source a file in the command's shell.** The command begins with `. FILE || exit 64`. Running the file as a child script cannot remove the parent shell's functions or change its `PATH`. A shell function defined by the hook does not survive startup files either.
2. **Pass values in the environment.** The file reads the `bin/` directory and the checked Git path from `AGENT_CREDENTIALS_BROKER_BIN` and `AGENT_CREDENTIALS_BROKER_GIT`. `dash` ignores arguments to `.`, so positional arguments would leave the Git check without its expected path. Building the paths into the file would tie it to one install prefix. An empty variable fails the check, so a startup file that clears one stops the command.
3. **Install the file under the stable command path.** The line names `BROKER_BIN/routed-shell.sh`, the directory whose `gh` and `bkt` the file checks. A plugin can keep running from an older build after that build is pruned, and the stable path stays present. The plugin's own build directory would pin the file to the plugin's version, but pruning could then remove it while the plugin still runs.
4. **Check that the file exists before the shell starts.** A missing file means an incomplete build. The hook raises the existing route-build error, which the troubleshooting guide maps to an incomplete build. Without the check, `sh`, `dash`, and `ksh` exit with their own status before `|| exit 64` runs, and the message varies by shell. The `|| exit 64` covers a file that disappears after the check.

## Risks and trade-offs

- The file and the plugin can come from different builds. Its interface is the two variable names and the exit code, and an older plugin never reads the file.
- A person who reads the command sees a path, not the checks. The file is short and lives beside the wrappers that it checks.

# Design

## Resolve implicit destinations

Use `git ls-remote --get-url` without a destination for Git's current fetch default. A checkout without a default is valid. Collect destinations from every `branch.NAME.remote`, `branch.NAME.pushRemote`, and `remote.pushDefault` entry that Git reports. Check all candidates instead of duplicating Git's branch and push precedence or changing the checkout's `HEAD` to inspect another branch.

Named remotes and legacy file names already have complete fetch and push probes. For the remaining candidates, ask Git to apply the effective rewrite rules in both directions with the existing disposable-repository probe. This includes destinations left as literal URLs rather than remote names. Keep the requested command and its launch environment unchanged.

## Scan effective configuration by host

After the destination checks, scan keys and values from the same merged `git config` listing. Refuse URLs with embedded HTTP passwords for the App's provider host regardless of the setting name or repository grant. A Git listing can include both an earlier value and its override. A password found in either entry is enough to refuse. Inspect URLs in memory and keep the fixed diagnostic.

The scan does not resolve a URL assembled from a rewrite and a destination, legacy file contents, or arguments. The Git probes still handle those inputs. A configuration change, helper, or child command after launch is outside the snapshot.

# GitHub Apps delta

## ADDED Requirements

### Requirement: Explicit App Git invocations share the same transport guard
For both explicit App Git commands and Git started by the App's `gh` command, the broker SHALL check Git compatibility before requesting the token and use the App's authentication settings. Direct App Git SHALL refuse a selected credential-bearing HTTP URL for a granted repository without printing it. An App change SHALL not mint using an older lease value for a different binding.

#### Scenario: App gh starts Git
- **WHEN** `github-app run NAME SET -- gh` starts Git to fetch a repository
- **THEN** Git honors the App's URL-scoped helper even if `gh` provided its own helper arguments

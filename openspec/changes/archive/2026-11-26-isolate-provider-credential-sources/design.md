# Design

## Context

Checkout routing adds URL-scoped Git settings. Explicit App commands set command-scoped settings instead. Config validation knows which isle supplies a name, but has not compared the underlying locators.

## Goals / Non-Goals

Require the selected credential without changing the user's home directory or Git configuration. Detect locator conflicts offline without resolving or comparing secret values.

## Decisions

- Use Git's URL-scoped `http.proactiveAuth=basic` for routed URLs. [Git's HTTP transport](https://github.com/git/git/blob/v2.54.0/http.c) requests a helper credential before connecting and sets curl's username and password. [Apple's libcurl](https://github.com/apple-oss-distributions/curl/blob/main/curl/lib/url.c) skips netrc when a username is set by the caller. Disable redirects for routed URLs so authentication cannot restart at another endpoint. Unlike changing `HOME` or requiring users to remove a netrc file, this preserves unrelated commands and settings.
- Apply the same settings to both HTTPS spellings of an App repository. A host-wide `http.extraHeader` reset is not a substitute for a repository URL reset: Git gives a matching repository path higher precedence. Clear inherited HTTP authentication selectors from the explicit command's Git configuration so case and username variants do not bypass the reset. Check that the selected Git advertises proactive authentication before requesting an App token.
- Compare typed locator keys. Keeper uses a record UID and exact label. Without a configured UID, only duplicate labels within one isle can be identified offline. 1Password uses the exact configured reference across isles. Keychain uses the isle and exact item name. Do not infer equivalence between different 1Password references or between independent Keeper shares.
- Classify credential uses by role. Personal and named GitHub tokens and Bitbucket Git and read tokens are ordinary provider credentials. Upstream tokens, signer passphrases, and App keys must not be shared with other roles. Two work grants can share the same signer but distinct signers cannot share a passphrase locator.

## Risks / Trade-offs

- A routed endpoint must accept the broker credential using HTTP Basic, as the supported GitHub and Bitbucket HTTPS endpoints do. A failed operation must not retry with another credential.
- Store names and aliases can resolve differently depending on the provider. Static equality does not claim to detect every alias or the same value copied into two fields.

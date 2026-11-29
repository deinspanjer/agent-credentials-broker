# Proposal

This is a short draft. `design.md` and `tasks.md` are not written yet, and the open questions below are not settled.

## Why

A token for agents is only as narrow as the form the user filled in. A provider's token page has a dozen choices, and the instructions for it live in another window. A user who picks one wrong permission gets a token that fails later or allows too much, and a user who copies the token through the clipboard and a password manager's form has handled the secret three times. The broker knows the name, the expiry, and the permissions the token needs, and it knows where the token should end up.

## What Changes

- **A guide window.** The configuration app shows the provider's real token page in a native web view, with a strip of the broker's own above it. The strip names the current step, fills that step's fields when the user asks, and shows what is left.
- **One definition per step.** A guide is a list of steps in one file per provider and credential. Each step says how to recognize it on the page, what to read, what to fill, when it is done, and the sentence that tells the user how to do it by hand. The page script, the host's checks, the strip, the step list in the app, and the tests all come from that one file.
- **The user stays in charge of the page.** The current step is read from the page, so a step the user does by hand counts. **Fill this step** sets values and never presses a button that moves the page on. A button such as **Generate token** is pressed only as the user's own click, relayed once.
- **Stop at any doubt.** A step acts only when the page shows exactly one match for what it needs. Anything else stops the step with its by-hand sentence and a **Retry**.
- **The token goes from the page to the store.** When the page shows the new token, the user presses **Use this token**. The host reads the field once and holds the value. The app's interface learns only that a token is held. The user then saves it to the store or discards it.
- **A separate sign-in, or no guide.** The page runs in its own session, apart from the app's other views and from the user's browser. On a Mac that cannot give the page its own session, which is macOS older than 14, the guide does not open, and the app lists the values to set by hand.
- **The first guide: a GitHub fine-grained personal access token.** Steps: name and expiry, repository access, permissions, generate, use the token. Repository access is **All repositories**. The guide never picks repositories, and the user can narrow access on GitHub's page.

Verification is part of the change. Each step has a page fixture built from a capture of the provider's page. A test fails if any run presses a button that a fill must not press. A canary loads the live page and only observes, so a changed page is found before a user meets it.

Not in this change:

- Guides for a Bitbucket API token, a GitHub App private key, and a GitHub classic token. The step definition is meant to fit them: a wizard page whose step is read from its heading, and a secret that arrives as a downloaded file and is kept in memory.
- A page in a language the guide's definition does not list. The guide then works by hand.

## Depends on

- `add-config-app`: the app hosts the guide window and the step list.
- `add-store-item-access`: saving the held token into the store.

## Rules this change touches

The owner is asked to decide each.

- **A credential outside the daemon.** `AGENTS.md` says that credentials stay in daemon memory. The new token is held in the app's host from **Use this token** until it is saved or discarded. It also exists in the page that shows it. No file, log, clipboard, or reply to the interface holds it.
- **The owner's provider sign-in at rest.** The page's session keeps the owner's sign-in to the provider in the app's own data store between runs, unless the owner signs out or the store is not kept. That sign-in is the owner's full account, which is the kind of credential the broker steers agents away from. See the open question.

## Open questions

- **Keep the sign-in between runs?** The mock keeps it and offers **Sign out there** after a save. A session that is dropped when the window closes leaves nothing at rest and costs a sign-in per token.
- **The page's selectors.** No capture of GitHub's token page has been made. The steps, their order, and what can be read are a guess until one is. GitHub can also ask for the password again before it creates a token, which the guide must treat like a sign-in page.
- **One fill per step, or one for the whole form.** GitHub's page is one form, so a single fill could set every field. The mock fills per step, as a wizard page needs.
- **Is the step file read at run time or at build time?** At run time, a changed page can be fixed without a new build, and a changed file must then be trusted. At build time, the script stays a constant of the build.
- **The canary.** Which account does it sign in with, where does it run, and who sees its result?
- **Does the guide check the token after it is created?** The Unlock step already confirms the account. Permissions and expiry could also be read back from the provider.
- **Defaults.** The mock offers 30 days, 90 days, and 1 year, and a name made from the project. Which is the default expiry, and how is the name formed?

## Capabilities

### New Capabilities

- `token-guide`: How the app guides the owner through a provider's token page, what it may do on that page, and how the new token reaches the store.

### Modified Capabilities

None.

## Impact

- **Configuration app:** the guide window with two views, the host that holds guide state and the token, and the page script.
- **Project files:** one step file per guide, one page capture per provider, and fixtures.
- **Credentials:** the guide creates one new token with the owner's own sign-in to the provider, on the owner's clicks. The broker presses nothing that creates, copies, or revokes a credential by itself.
- **Who can trigger it:** the owner, in the app. The provider's page can call no command of the app, and the strip can call only the guide's.
- **Failure:** a stopped step changes nothing further on the page and names the by-hand step. A token that cannot be read is not guessed at: the user copies it on the page and enters it in the app. A discarded token is cleared from the host. It stays valid at the provider until the user deletes it there, and the app says so.
- **Documentation:** `docs/setup.md` describes the guide and its by-hand path. `docs/design.md` records the decisions above.

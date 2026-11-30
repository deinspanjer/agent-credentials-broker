# Design

## Context

See proposal.md, Why. `add-config-app` provides the app, its Objective-C WebKit layer, and the Token step where a guide starts. `add-store-item-access` provides the save into each store. No capture of GitHub's token pages exists yet, so the selectors and step order below are a design that the capture confirms or corrects.

## Goals / Non-Goals

**Goals:**

- The user creates or repairs a token on the provider's own page, with the broker's values filled in and every page-moving click the user's own.
- The token travels from the page to the store once, through the app's memory only.
- One step engine serves GitHub's single form and a wizard such as Bitbucket's.

**Non-Goals:**

- A kept provider sign-in.
- A canary that loads the live page.
- Guides for other providers or credential kinds.

## Decisions

### A step definition drives everything

A guide is a Go value compiled into the app: a provider, a credential kind, the origin and routes of its pages, the languages it supports, and an ordered list of steps. Each step has:

- **Recognize:** what on the page identifies the step, such as a form section on GitHub's one page or a heading on a wizard page.
- **Read:** the states that the page script may return for the step: whether a field is set, a count, a date, an option's selection. Never a field's text, except the one token field of **Use this token**.
- **Fill:** the fields to set and the app's values for them.
- **Preset:** the fields that the opening URL already sets, which make the step a verify step.
- **Done:** the condition on the read states.
- **Next action:** the label of the page's button that moves on, if the step has one.
- **By hand:** the sentence that says how to finish the step on the page.

The page script, the host's checks of each reply, the strip, the app's step list, and the fixtures are generated from or tested against this value, so a step changes in one place. Building the definitions into the signed app keeps the script a constant of the build; a changed page needs a new build, which the fixtures make cheap to verify.

### The current step is read from the page

After every navigation and every action, the strip reads the page and picks the first step whose Done condition is false. A step the user did by hand counts as done. A sign-in page, GitHub's password confirmation before a sensitive action, and any page outside the guide's routes are states of their own, with no fill.

### One button in a fixed place

The strip's button is always in the same place and changes its label:

| State | Label | Effect |
| --- | --- | --- |
| The step has fields left to fill | **Fill this step** | Sets the step's fields, one at a time, with a count. |
| A fill is running | **Stop** | Sends no further action. |
| The step stopped | **Retry** | Starts again from what the page shows. |
| The step's fields are done and it has a next action | The page button's label, such as **Generate token**, **Use this token**, **Update**, or **Regenerate** | Relays one click to that page button, or, for **Use this token**, reads the token field once. |

Before a relayed click that submits the form, the strip shows how the page's values compare with the app's. The page moves on only on the user's click: either the relayed one or one the user makes on the page.

### A fill acts on exactly one match

A fill or a relayed click acts only when the page shows exactly one control that matches the step's definition, in the state the definition expects. With none, several, a disabled control, or a page that changed during the action, the step stops, shows its by-hand sentence and **Retry**, and does not try a looser match. Values come from the host; the strip cannot choose what is typed.

### A non-persistent data store per guide

Each guide window's web view uses `WKWebsiteDataStore.nonPersistentDataStore`, available since macOS 10.11 ([WKWebsiteDataStore](https://developer.apple.com/documentation/webkit/wkwebsitedatastore)), so its cookies and storage live in memory, apart from the app's other view and the user's browser, and end when the window closes. The earlier draft's kept sign-in needed a persistent per-identifier store, available from macOS 14, and a protected place for its cookies. Without it, the guide opens on every macOS that the app supports, and no provider sign-in is written to disk. The user signs in once per guide.

### The guide acts only on the provider's token pages

The host injects the page script only when the page's origin and route match the guide's definition, and the script checks again in the page. The view loads only HTTPS. The page can call no app command; the strip can call only the guide's. A navigation cancels an action in flight and discards its result. A federated sign-in on another HTTPS origin loads, and the guide runs nothing there.

### Use this token reads once into the app's memory

**Use this token** reads the one token field once, and the host accepts the value only if it has the provider's token form, `github_pat_` for a GitHub fine-grained token. The host holds it in a type that cannot be printed or serialized, and the interface learns only that a token is held. No clipboard, file, or log holds it. The user then saves it to the store, as a new item or into a picked field, or presses **Discard token**, which clears it and says that the token stays valid at GitHub until the user deletes it there. When the field cannot be read, the strip says to press Copy on the page and then **I copied it myself**, and the app offers a field to enter the token.

### The new-token guide opens GitHub's prefill URL

GitHub documents query parameters that open the new fine-grained token form with fields already set ([pre-filling fine-grained token details using URL parameters](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens#pre-filling-fine-grained-personal-access-token-details-using-url-parameters)): `name` (at most 40 characters), `description`, `target_name` (the resource owner, by default the signed-in user), `expires_in` (1 to 366 days, or `none`), and one parameter per permission, such as `contents=write`. No parameter sets repository access. The guide opens

`https://github.com/settings/personal-access-tokens/new?name=NAME&expires_in=DAYS&contents=write&issues=write&pull_requests=write`

with `NAME` URL-encoded and no `target_name`, so the token's owner is the signed-in user.

A step whose fields the URL presets is a **verify step**: its definition marks those fields as preset. The guide reads the page and compares each preset field with the app's value. When all match, the step is done without a fill. When one differs, because GitHub dropped a parameter or the user changed the field, the strip shows the difference and **Fill this step** sets only the differing fields. A verify step is a property of one step's definition, so the same engine drives a wizard step with no preset, such as Bitbucket's.

Steps on GitHub's one form: **Name and expiry** (verify), **Repository access**, **Permissions** (verify), **Generate token**, **Use the token**. Defaults in the app: expiry 90 days, and the name `agent-credentials-broker YYYY-MM-DD` with the local date, because GitHub requires each token's name to be unique for the user. The user can change both before the guide opens; the name is at most 40 characters and the expiry at most 366 days. Repository access is **All repositories**; if the user picks specific repositories on the page, the step counts as done and the guide keeps that choice. The permissions are Contents, Issues, and Pull requests, each read and write. GitHub adds Metadata read by itself, and the strip lists it as added by GitHub.

### The review guide for an existing GitHub token

Steps: **Pick the token** on GitHub's list of fine-grained tokens, where the user opens the token by its name; then, on the token's page, **Repository access**, **Permissions**, and **Expiry**.

- The guide reads the token's repository access, permissions, and expiry from its page and compares them with what the broker needs: the repositories that the route grants, or **All repositories** for a route that grants `LOGIN/*`, and the three permissions above. The strip lists each difference.
- **Fill this step** sets missing permissions and repositories. The relayed **Update** saves them. The token's value does not change, so the store needs no save.
- GitHub cannot change an existing token's expiry. When the token has expired or expires within 7 days, a threshold the owner approved, the strip offers **Regenerate**, which relays the click to GitHub's regenerate action. GitHub then shows a new value; the guide continues to **Use this token**, and the user saves it in place of the old one.

The review never reads the old token's value.

### Captured pages are the fixtures

The first implementation task captures GitHub's new-token form, token list, token page, regenerate page, and the page that shows a new token, in English, with any personal data replaced by placeholders. Each step's fixture is built from a capture, and the tests run the page script against them. No canary loads the live page: when GitHub changes a page, a user meets a stopped step with its by-hand sentence, and the fix is a new capture and build.

### Unsupported languages go by hand

Each guide lists the page languages it supports, English first. On a page in another language, the strip says that it cannot fill this page in that language and shows each step's by-hand sentence in place of **Fill this step**.

## Risks / Trade-offs

- **GitHub changes its page.** → A step stops with its by-hand sentence; the user finishes by hand. The capture and fixtures make the fix one build.
- **A sign-in per guide.** → The cost of keeping no provider session on disk.
- **The token exists in the page.** → The page is the provider's own and closes with the guide; the non-persistent store holds nothing afterwards.

## Migration Plan

None.

## Open Questions

None. The owner approved the prefill URL and the 7-day near-expiry threshold on 2026-11-30.

# Design

## Context

See proposal.md, Why. After `add-studio-scaffold`, `cmd/guide-studio` opens one window whose interface, `cmd/guide-studio/ui`, draws a home screen from one action, `studio.state`, served by `internal/studio`. The interface sends every action through the router of `app`. The Go side does every check and every write. No guide exists yet: the clone has no `guides/` directory.

`design/guide-studio/design-notes.md`, "The store holds the work; the clone holds checked copies", describes the store that later stages fill: drafts, captures, a record of verified steps, a site's profile, and copies in the clone for other programs. This stage builds the part of it that a draft without steps needs. Where this design and the notes disagree, this design holds for this stage.

## Goals / Non-Goals

**Goals:**

- A home screen that lists the guides in `guides/`, the drafts in the store, and their sites.
- A draft that **Explore a site** starts, kept in the store for the user, that is listed and opens after a restart.
- A clone that the studio leaves exactly as it found it.

**Non-Goals:**

- Opening a provider's page, changing a draft, or capturing a page. Stages 3, 7 and later, and 4 add these.
- The work area `.studio/` in the clone, the store's records of sites, captures, and verified steps, and the marker of which studio has a site open. Stages 4, 7, and 12 add these.
- A check of a draft's text for token forms, email addresses, or personal values. Stage 4 rebuilds that check. This stage stores no text that the author typed except a name that the name rule allows.
- Any change in `internal/guide` or `app/webkit`.

## Decisions

### The store is a per-user directory that only the user can read

The store is `~/.local/state/agent-credentials-broker-studio`. It sits beside the broker's own state directory and apart from it, so the studio never touches what the daemon keeps. `GUIDE_STUDIO_STATE` names another directory. The value must be an absolute path. The studio refuses to start when the value is relative, and the program exits with status 1.

Only the user can read the store:

- The studio creates the store's directory on its first write, not at start, with mode `0700`. Missing parents get mode `0755` or stricter permissions under the process umask. A studio that only lists and opens writes nothing.
- Each directory that the studio creates inside the store has mode `0700`. Each file has mode `0600`.
- When the store's directory exists, the studio checks it at start and before each write. If the directory is not owned by the user who runs the studio, or its mode gives any permission to group or others, the studio refuses: at start, the program exits with status 1; before a write, the action is refused and nothing is written. The studio does not change the mode itself, because `GUIDE_STUDIO_STATE` can name a directory that the user shares on purpose, such as a home directory.
- The studio does not check macOS access control lists (ACLs), so the store's ACL must not grant access to other users.

Tests never use the user's store. In a test binary (`testing.Testing()` reports true), resolving the store from the real environment without `GUIDE_STUDIO_STATE` is refused. Tests of `internal/studio` pass the store's directory directly. Tests that run the built program set `GUIDE_STUDIO_STATE` to a temporary directory, which takes precedence over the default.

Alternatives:

- **The broker's own state directory.** Lost: the studio would share a directory with the daemon's lease state, and a bug in either could disturb the other.
- **A store per clone**, keyed by the clone's path, or **drafts in the clone**. Lost: a new worktree has a new path, and a removed worktree would take its drafts with it (design-notes.md, "Alternatives" under the store).
- **Set the mode of an existing store directory to `0700`.** Lost: the studio would change the permissions of a directory that the user named and may share.

### A draft is a recipe file in the store, keyed by site and name

This stage uses one path of the store:

| Path in the store | What it is |
| --- | --- |
| `drafts/SITE/NAME/recipe.json` | The draft, as `guides/NAME.json` would hold it, incomplete. |

`SITE` is the host of the explored address, in lowercase, with its port when the address names one, such as `example.com` or `example.com:8443`. It must match `^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*(:[0-9]{1,5})?$`. An address whose host does not match, such as an IPv6 literal or a host with a character that a directory name cannot safely hold, is refused. `NAME` is the guide's name and follows the recipe check's name rule, `^[a-z0-9]+(-[a-z0-9]+)*$`.

A new draft holds three keys:

```json
{
  "name": "example-new-token",
  "origin": "https://example.com",
  "steps": []
}
```

The draft does not keep the explored address's path or query. A path or a query can hold a personal value, such as a login in `https://example.com/alice/settings`, and the check for personal values arrives in stage 4. Stage 3, which opens a draft's page, decides which address a draft opens on; it can ask for the address again or open the origin.

The draft has no `version`, title, service, or routes yet. Later stages fill them. The recipe check would refuse this file, which is allowed: a draft MAY be incomplete. Stage 7 adds the lenient parse that reads any draft. Until then, `internal/studio` reads a draft with a small decoder that takes `name`, `origin`, and the labels of `steps`, and ignores other keys. A draft is readable when its file decodes, its `name` is its directory's `NAME`, and its `origin` is `https://SITE`. Otherwise the home screen lists it by its directory's names as a draft that cannot be read, and it does not open.

The studio resolves and locks the store directory before it checks for duplicate names. It scans and writes relative to that opened directory, and refuses to publish if the configured path now points somewhere else.

Writes are atomic. The studio writes `recipe.json` in a temporary directory at the store's root, then renames that directory to `drafts/SITE/NAME` without replacing an existing entry. An interruption before the rename leaves no visible draft and does not reserve its name. The studio ignores any temporary directory left by an interruption.

If a site or name differs from the canonical form only by case, its drafts appear as unreadable and still reserve their names across sites. A differently cased directory cannot stand in for the canonical one, even on a volume that treats both spellings as the same path.

Every action that names a site or a name checks it against its pattern before it builds a path, so `../` and similar values never reach the file system.

### Explore a site proposes a name and starts a draft at once

The roadmap's stage 2 has no page to open, so **Explore a site** goes straight to the start of a draft:

1. The author types an address and presses **Start a guide**. The interface sends `studio.explore` with the address.
2. The Go side parses the address. If its scheme is not `https`, it refuses with "The address must be an HTTPS address." If its host is not a site as defined above, it refuses with "The address does not name a site that the studio can keep." Otherwise it answers with the site and a proposed name.
3. The interface shows the site and a name field that holds the proposal. The author finishes the name and presses **Start draft**. The interface sends `studio.draft.start` with the address and the name.
4. The Go side checks the address again, then the name, then whether the name is in use, and makes the draft. It answers with the new state, and the interface draws the home screen with the draft listed.

The proposed name is the site's second-to-last host label, followed by a hyphen: `example-` for `example.com`, `github-` for `api.github.com`, and `localhost-` for a host with one label. Characters other than lowercase letters and digits become hyphens. The proposal always ends with a hyphen, which the name rule refuses, so a confirmed name is always one that the author finished.

A name is in use when `guides/NAME.json` exists in the clone, whatever its content, or when any site in the store has a draft of that name. Names are unique across sites because `guides/` is one flat directory.

Stage 3 makes **Explore a site** open the address in a window. Stage 4 moves the start of a guide to a later action on the explored site and keeps this name proposal and name check.

Alternatives:

- **Keep the explored address in the draft.** Lost: it can hold a personal value, and nothing checks for one until stage 4.
- **The registrable domain from the Public Suffix List** (`golang.org/x/net/publicsuffix`). Lost: a new dependency for a proposal that the author always edits. The second-to-last label is wrong only for hosts such as `example.co.uk`, where the author replaces `co-`.
- **A complete proposal, such as `example-new-token`.** Lost: the author could confirm a name without reading it, and the studio cannot know which credential the guide is for.

### Guides are read with the strict parse; a failing guide is listed and does not open

The studio lists each `*.json` file directly in the clone's `guides/` directory. It does not read subdirectories, because stage 13 puts site profiles in `guides/sites/`. It parses each file with `guide.Parse`, which the configuration app also uses. A file is listed as a guide with its name, title, service, version, step count, and site when the parse succeeds and the recipe's `name` is the file's name. Otherwise the home screen lists the file's name as a guide that does not pass the recipe check, and the guide does not open. Stage 7 makes such a guide open with its failures.

A missing `guides/` directory is an empty list.

### The interface gains a screen for an opened guide or draft

The home screen has three lists and one form:

- **Guides:** each written guide with its service, version, and step count, then each draft with its site, the word "new", and its step count or "no steps yet". Each row that opens has an **Open** button.
- **Sites:** each site that a written guide or a readable draft is on, in order.
- **Explore a site:** the address field, **Start a guide**, and, after a proposal, the name field and **Start draft**.

**Open** shows a second screen in the same window, `ui/screens/outline.js`, with a **Home** button. For a draft it shows the name, the site, and its steps' labels, or "No steps yet." For a written guide it shows the title, service, version, site, the labels of its page states as interruptions, and its steps' labels in order. The screen has no control that changes the guide or the draft. Stage 3 moves an opened draft into its own work window.

The Go side serves these actions:

| Action | Body | Answer |
| --- | --- | --- |
| `studio.state` | none | The clone, the self-check flag, the guides, the drafts, and the sites. |
| `studio.explore` | `{ address }` | `{ site, name }`, the proposed name. |
| `studio.draft.start` | `{ address, name }` | The new state. |
| `studio.guide.open` | `{ name }` | The guide's outline. |
| `studio.draft.open` | `{ site, name }` | The draft's outline. |

Each refusal is a fixed text. Besides those above: "A guide's name has lowercase letters and digits, in parts joined by single hyphens.", "A guide or a draft already has this name.", "No guide or draft has this name.", "This guide does not pass the recipe check.", "This draft cannot be read.", and "The studio's store can be read by other users. Make its directory readable by you alone." A refusal shows beside the action that caused it.

**Typed input.** `ui/state.js` keeps the text of each field that no action has taken yet, by the field's key, in the interface's memory only. Each redraw restores it. A refused action keeps it. A successful action clears the keys that it took. One helper in `ui/elements.js` makes every text field, with `autocapitalize="off"`, `autocorrect="off"`, and `spellcheck="false"`.

### The stage is proven by tests, without a demo

| Claim of the roadmap's stage 2 | Proof |
| --- | --- |
| Home lists the guides in `guides/` and the drafts in the store. | Go tests of `studio.state` in a scratch clone with a scratch store; interface tests with a stub router. |
| An HTTPS address starts a draft with a proposed name; a non-HTTPS address, a name in use, and a name outside the rule are refused. | Go tests of `studio.explore` and `studio.draft.start`; an interface test that a refusal shows beside its action and keeps the typed name. |
| A draft is listed and opens after the studio starts again, with its name, its site, and no steps; a written guide opens with its outline, read only. | A Go test that starts a draft with one set of handlers, then builds new handlers on the same store, which share nothing else, and lists and opens it. An interface test of both outlines. |
| Making a draft changes no file of the clone; the draft is in the store for the user. | A Go test that records every path, mode, and content digest of a scratch clone that is a Git repository, and its `git status --porcelain --ignored`, starts a draft, and finds both unchanged; the draft's directories have mode `0700` and its file `0600`. |
| At most two screenshots, not committed. | The interface test of the opened draft saves `home.png` and `draft.png` when `STUDIO_SCREENSHOTS` names an absolute directory, and saves nothing otherwise. The screenshots go to a temporary directory and are attached to the pull request. |

A test also proves that the studio runs no Git command: `go list` shows that no non-test file of `internal/studio` or `cmd/guide-studio` imports `os/exec`.

The self-check of stage 1 stays as it is.

### Architecture model

No change. The studio is a developer tool that the C4 model in `docs/architecture` does not show.

## Risks / Trade-offs

- **A draft's site is a host that later turns out to be the wrong one**, such as `api.example.com` for a provider whose pages are on `example.com`. → The site is visible on the home screen. The author starts another draft. Removing a draft is not in this stage; the author can delete its directory in the store.
- **The store keeps names that an author typed.** → The name rule allows only lowercase letters, digits, and hyphens, and the name becomes `guides/NAME.json` when the guide is written. The store is readable by the user alone.
- **A test that forgets `GUIDE_STUDIO_STATE` writes into the developer's store.** → A test binary refuses to resolve the default store, and the helper that runs the built program sets `GUIDE_STUDIO_STATE` for every run.
- **The proposed name is poor for a host such as `example.co.uk`.** → The author must edit the proposal in any case, because it ends with a hyphen.

## Migration Plan

None. No store exists before this change.

## Open Questions

None for this stage. Stage 3 decides which address a draft opens on, because this stage keeps only the draft's origin.

## Candidate ADRs

- **An author's work in progress lives in a per-user store outside any checkout, keyed by site and guide name.** Reversing it after drafts and captures exist means migrating every author's work, a store per clone and drafts in the clone both lost, and stages 4, 7, 12, 17, and 18 build on it.

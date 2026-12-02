# Proposal

## Why

After the scaffold of `add-studio-scaffold`, the guide studio opens a window and does nothing else. An author needs a place to see which guides exist and to start a new one, and a started guide must outlast a quit, outside any one checkout, before a later stage can build on it. This is stage 2 of `design/guide-studio/roadmap.md`, "Open or start a guide".

## What Changes

- **The home screen lists guides, drafts, and sites.** It lists each guide in the clone's `guides/` with its service, version, and step count; each draft with its site and step count; and each site that a guide or a draft is on.
- **Explore a site starts a draft.** The author gives an HTTPS address. The studio proposes a guide name from the address's site, such as `example-` for `https://example.com/settings`, for the author to finish. On confirmation the studio makes a draft of that name for that site. It refuses an address that is not HTTPS, and a name that breaks the name rule or that a guide or another draft already has.
- **Drafts live in a store for the user, outside the clone.** The store is `~/.local/state/agent-credentials-broker-studio`, or the absolute directory that `GUIDE_STUDIO_STATE` names. Only the user can read it. A draft is kept by its site and its name, so it outlasts a quit and does not belong to one checkout. The studio writes no file into the clone and runs no Git command.
- **A draft or a guide opens.** An opened draft shows its name, its site, and that it has no steps yet. An opened guide from `guides/` shows its outline, read only.
- **Typed input survives a redraw.** Text that the author typed and that no action has taken yet stays in its field. No text field capitalizes, corrects, or checks spelling.

Not in this change, per the roadmap: no provider page opens, a draft cannot be changed, and nothing is captured. Stage 3 opens the site, and stage 4 captures pages.

## Requirements carried from `design/guide-studio/requirements.md`

Stage 2 files four requirements there. This change carries them as follows. Each part that depends on a later stage is moved to that stage. The table in `requirements.md` under stage 2 records where each part goes, and an entry under each receiving stage holds its wording.

| Requirement | Carried | Changed, and why |
| --- | --- | --- |
| The home screen lists recipes and starts new ones | With changes | **Explore a site** starts a draft instead of opening the address in a window, because no page opens before stage 3; stage 3 adds the opening and the scenario "Exploring a site". The draft's progress ("how much is left") moves to stage 10, which defines what is left. "When it was last verified" and the scenario "A guide with a draft" move to stage 14, which records verification on a written guide. A site's captures move to stage 4, which makes captures. |
| A draft is kept outside the recipe directory as it is made | With changes | "What was verified" moves to stage 12, which adds verification. "The provider's session ends" moves to stage 3, which opens a provider's page. The scenario "Quitting in the middle" moves to stage 10, which adds markers and interruptions. The scenario "A written guide that is changed" moves to stage 9, the first stage that changes a step of a written guide. A new scenario, "Starting again", proves the requirement with what stage 2 can do. |
| The work area stays out of the repository | With changes | Stage 2 writes nothing into the clone, so the requirement states that. The work area that Git ignores moves to stage 7, which first writes a file out. Captures in the store move to stage 4. The scenario "What the clone holds" moves to stage 12, because it needs captures and verified steps. |
| The studio keeps what the developer typed | With changes | "A field of the panel" becomes "a field of the studio's interface", because the panel arrives in stage 3. The scenario "Another section's action" needs by-hand sentences and test values, so it moves to stage 11. A scenario on the address under **Explore a site** replaces it. |
| The studio's text fields take text as typed | As it was | None. |

This change adds three requirements that the roadmap's stage 2 names and that `requirements.md` does not word: the name check for a new guide, the store's place and its permissions, and opening a draft or a guide.

## Rules this change touches

- **No secret at rest** (`AGENTS.md`). Unchanged. A draft holds a name and an origin. The studio does not keep the path or query of the explored address, because those can hold a personal value and no check for personal values exists before stage 4.
- **The signed app links no studio code.** Unchanged. All new code is in `internal/studio` and `cmd/guide-studio`, which the configuration app does not link.

## Depends on

- `add-studio-scaffold`, which removes the old studio's requirements of the same names. That change is archived before this one.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `guide-studio`: the home screen lists guides, drafts, and sites; **Explore a site** starts a draft; drafts are kept in a store for the user outside the clone; a draft or a guide opens read only; typed input survives a redraw.

## Impact

- **Program:** `internal/studio` gains the store, the listing of guides and drafts, the start of a draft, and the opening of a draft or a guide. `cmd/guide-studio/ui` gains the lists, the **Explore a site** form, and a screen for an opened guide or draft.
- **Files:** the studio writes only in its store. The clone gets no new file, and `.gitignore` does not change.
- **Credentials:** none. No provider page opens.
- **Who can trigger it:** a developer who runs the studio from a clone.
- **Failure:** the studio refuses to start when `GUIDE_STUDIO_STATE` is not an absolute path, or when the store's directory exists and another user can read, write, or enter it. A refused action shows its fixed text on the home screen and changes nothing.
- **Documentation:** `docs/reference.md`, section `cmd/guide-studio`, describes the home screen, the store, and `GUIDE_STUDIO_STATE`. `docs/design.md` records the store.

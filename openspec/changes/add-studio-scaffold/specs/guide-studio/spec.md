# Spec Delta

## ADDED Requirements

### Requirement: The studio is built only with its own build tag
The studio's program SHALL be built only with a build tag that the configuration app's build does not set. Built without the tag, the program SHALL print how to run the studio and exit with status 2. The build of the configuration app SHALL choose its own build tags, whatever the environment that it runs in sets.

#### Scenario: Run without the tag
- **WHEN** a developer runs the executable built with `go build ./cmd/guide-studio` without the `studio` tag
- **THEN** it prints that the studio is run with `go run -tags studio ./cmd/guide-studio`, opens no window, and exits with status 2

#### Scenario: Building the whole repository
- **WHEN** a developer builds and tests every package of the repository without the tag, and again with it
- **THEN** both pass

#### Scenario: A build environment that sets the studio's tag
- **WHEN** the configuration app is built and signed in an environment whose Go settings name the studio's tag
- **THEN** the app's executable holds none of the studio's packages and nothing of its interface

### Requirement: The studio opens its window
Started with its tag, the studio SHALL open one window that names the studio and the clone that it runs in. It SHALL refuse to start outside a clone of this project, and SHALL exit with status 2 for an option that it does not have.

#### Scenario: Starting the studio
- **WHEN** a developer runs `go run -tags studio ./cmd/guide-studio` in a clone
- **THEN** a window opens that names the studio and that clone's directory

#### Scenario: The self-check
- **WHEN** the program is started with its tag and `GUIDE_STUDIO_SELF_CHECK=1` in a clone
- **THEN** it opens its window, prints the clone's directory as the window shows it, and exits with status 0, without anyone closing the window

#### Scenario: A self-check whose window shows nothing
- **WHEN** the self-check's window has not shown the clone within 20 seconds
- **THEN** the program says so and exits with status 1

#### Scenario: Outside a clone
- **WHEN** the program is started in a directory whose `go.mod` names another module
- **THEN** it opens no window and says that it runs only in a clone of this project

#### Scenario: An option
- **WHEN** the program is started with an option
- **THEN** it prints that it takes none and exits with status 2

### Requirement: The scaffold submits nothing on the provider
The studio SHALL NOT press any page button, submit a form, or relay a next action. Only a click that the developer makes on a provider's page SHALL move that page on.

#### Scenario: The studio's window
- **WHEN** the studio is started and its window is open
- **THEN** it has loaded no provider's page and has sent nothing to one

## REMOVED Requirements

### Requirement: The studio submits nothing on the provider
**Reason**: The new studio replaces the old one and has no provider page or next-action outline yet.
**Migration**: The scaffold's no-submission requirement replaces the safety constraint. Stage 8 of `design/guide-studio/roadmap.md` restores the next-action outline.

### Requirement: The studio runs the same guide as the configuration app
**Reason**: The new studio replaces the old one and does not do this yet.
**Migration**: It returns in stage 3 of `design/guide-studio/roadmap.md`, as it was. `design/guide-studio/requirements.md` keeps its wording.

### Requirement: The studio runs recipes from the clone's files and reloads them live
**Reason**: The new studio replaces the old one and does not do this yet.
**Migration**: It returns in stage 7 of `design/guide-studio/roadmap.md`, with changed wording. `design/guide-studio/requirements.md` keeps its wording.

### Requirement: A hand edit never drops unsaved work
**Reason**: The new studio replaces the old one, and this behavior is not rebuilt as it was.
**Migration**: Stages 2 and 7 replace it, and stage 17 after them. See `design/guide-studio/roadmap.md`.

### Requirement: The home screen lists recipes and starts new ones
**Reason**: The new studio replaces the old one and does not do this yet.
**Migration**: It returns in stage 2 of `design/guide-studio/roadmap.md`, with changed wording. `design/guide-studio/requirements.md` keeps its wording.

### Requirement: New recipe proposes a name from the starting address
**Reason**: The new studio replaces the old one, and this behavior is not rebuilt as it was.
**Migration**: Stages 2 and 4 replace it. See `design/guide-studio/roadmap.md`.

### Requirement: The developer edits steps while the recipe runs
**Reason**: The new studio replaces the old one, and this behavior is not rebuilt as it was.
**Migration**: Stages 8, 9, and 10 replace it. See `design/guide-studio/roadmap.md`.

### Requirement: Pick mode keeps the click from the page and proposes a matcher
**Reason**: The new studio replaces the old one and does not do this yet.
**Migration**: It returns in stage 9 of `design/guide-studio/roadmap.md`, with changed wording. Stage 4 already keeps a click from the page when a value is marked. `design/guide-studio/requirements.md` keeps its wording.

### Requirement: Pick mode asks what the element is
**Reason**: The new studio replaces the old one and does not do this yet.
**Migration**: It returns in stage 11 of `design/guide-studio/roadmap.md`, with changed wording. `design/guide-studio/requirements.md` keeps its wording.

### Requirement: Pick mode answers for a provider's own controls
**Reason**: The new studio replaces the old one, and this behavior is not rebuilt as it was.
**Migration**: Stage 7 lets the draft's file hold these, and stage 8 shows them. See `design/guide-studio/roadmap.md`.

### Requirement: The studio builds the opening address
**Reason**: The new studio replaces the old one and does not do this yet.
**Migration**: It returns in stage 11 of `design/guide-studio/roadmap.md`, as it was. Stage 21 changes it. `design/guide-studio/requirements.md` keeps its wording.

### Requirement: The developer marks personal values on the page
**Reason**: The new studio replaces the old one and does not do this yet.
**Migration**: It returns in stage 4 of `design/guide-studio/roadmap.md`, with changed wording. Stage 13 changes it. `design/guide-studio/requirements.md` keeps its wording.

### Requirement: A recipe on a site that the studio knows starts with its scrub rules
**Reason**: The new studio replaces the old one and does not do this yet.
**Migration**: It returns in stage 4 of `design/guide-studio/roadmap.md`, with changed wording. Stage 13 replaces it with site profiles. `design/guide-studio/requirements.md` keeps its wording.

### Requirement: The studio keeps what the developer typed
**Reason**: The new studio replaces the old one and does not do this yet.
**Migration**: It returns in stage 2 of `design/guide-studio/roadmap.md`, with changed wording. `design/guide-studio/requirements.md` keeps its wording.

### Requirement: The strip names the studio's next action
**Reason**: The new studio replaces the old one, and this behavior is not rebuilt as it was.
**Migration**: Stages 3 and 10 replace it. See `design/guide-studio/roadmap.md`.

### Requirement: The studio's text fields take text as typed
**Reason**: The new studio replaces the old one and does not do this yet.
**Migration**: It returns in stage 2 of `design/guide-studio/roadmap.md`, as it was. `design/guide-studio/requirements.md` keeps its wording.

### Requirement: A step is saved only when it is complete and exact
**Reason**: The new studio replaces the old one, and this behavior is not rebuilt as it was.
**Migration**: Stages 12 and 14 replace it. See `design/guide-studio/roadmap.md`.

### Requirement: Each saved step saves a scrubbed fixture
**Reason**: The new studio replaces the old one, and this behavior is not rebuilt as it was.
**Migration**: Stages 12 and 14 replace it. See `design/guide-studio/roadmap.md`.

### Requirement: The studio refuses to write a fixture that still holds a secret or a personal value
**Reason**: The new studio replaces the old one and does not do this yet.
**Migration**: It returns in stage 4 of `design/guide-studio/roadmap.md`, with changed wording. `design/guide-studio/requirements.md` keeps its wording.

### Requirement: The studio saves scrubbed snapshots of any page
**Reason**: The new studio replaces the old one, and this behavior is not rebuilt as it was.
**Migration**: Stage 4 replaces it. See `design/guide-studio/roadmap.md`.

### Requirement: No write replaces a file unseen
**Reason**: The new studio replaces the old one and does not do this yet.
**Migration**: It returns in stage 14 of `design/guide-studio/roadmap.md`, with changed wording. `design/guide-studio/requirements.md` keeps its wording.

### Requirement: Snapshots stay out of the repository
**Reason**: The new studio replaces the old one, and this behavior is not rebuilt as it was.
**Migration**: Stage 2 replaces it. See `design/guide-studio/roadmap.md`.

### Requirement: A page state can be saved before the first step
**Reason**: The new studio replaces the old one, and this behavior is not rebuilt as it was.
**Migration**: Stage 10 replaces it. See `design/guide-studio/roadmap.md`.

### Requirement: The studio edits scrub rules and a next action's condition
**Reason**: The new studio replaces the old one, and this behavior is not rebuilt as it was.
**Migration**: Stage 7 lets the draft's file hold these, and stage 13 proposes rules. See `design/guide-studio/roadmap.md`.

### Requirement: The values the app fills in apply to the open page
**Reason**: The new studio replaces the old one and does not do this yet.
**Migration**: It returns in stage 11 of `design/guide-studio/roadmap.md`, with changed wording. `design/guide-studio/requirements.md` keeps its wording.

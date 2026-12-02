# Spec Delta

## ADDED Requirements

### Requirement: The studio is built only with its own build tag
The studio's program SHALL be built only with a build tag that the configuration app's build does not set. Built without the tag, the program SHALL print how to run the studio and exit with status 2. The build of the configuration app SHALL choose its own build tags, whatever the environment that it runs in sets.

#### Scenario: Run without the tag
- **WHEN** a developer runs `go run ./cmd/guide-studio`
- **THEN** it prints that the studio is run with `go run -tags studio ./cmd/guide-studio`, opens no window, and exits with status 2

#### Scenario: Building the whole repository
- **WHEN** a developer builds and tests every package of the repository without the tag, and again with it
- **THEN** both pass

#### Scenario: A build environment that sets the studio's tag
- **WHEN** the configuration app is built and signed in an environment whose Go settings name the studio's tag
- **THEN** the app's executable holds none of the studio's packages and nothing of its interfaces

### Requirement: The studio opens its new window
Started with its tag and no option, the studio SHALL open one window that names the studio and the clone that it runs in and says how to open the classic studio. It SHALL refuse to start outside a clone of this project, and SHALL exit with status 2 for an option that it does not have.

#### Scenario: Starting the studio
- **WHEN** a developer runs `go run -tags studio ./cmd/guide-studio` in a clone
- **THEN** a window opens that names the studio and that clone's directory, and says that `-classic` opens the classic studio

#### Scenario: Outside a clone
- **WHEN** the program is started in a directory whose `go.mod` names another module
- **THEN** it opens no window and says that it runs only in a clone of this project

#### Scenario: An unknown option
- **WHEN** the program is started with an option that it does not have
- **THEN** it prints its options and exits with status 2

### Requirement: The classic studio stays until the new one replaces it
Started with `-classic`, the program SHALL open the studio as it was before this change. Each requirement of this capability about what the studio's interface shows or does SHALL hold for the classic studio until a later change replaces that requirement.

#### Scenario: Opening the classic studio
- **WHEN** a developer runs `go run -tags studio ./cmd/guide-studio -classic`
- **THEN** the studio's home screen lists each recipe in `guides/` and offers **New recipe**, as before

#### Scenario: A recipe in the classic studio
- **WHEN** the developer opens a recipe there
- **THEN** it runs in the guide window with the authoring controls that it had before this change

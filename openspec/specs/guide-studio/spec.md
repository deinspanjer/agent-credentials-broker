# guide-studio Specification

## Purpose

Defines how a developer authors and repairs a guide's recipe on the provider's live page, and saves a scrubbed fixture for each step.

## Requirements

### Requirement: The studio is a developer program outside the signed app
The project SHALL provide the guide studio as a program that a developer builds and runs from a clone. The build that signs and installs the configuration app SHALL NOT build or install the studio, and the configuration app SHALL NOT contain the studio's code or its pick script.

#### Scenario: A signed build
- **WHEN** the configuration app is built and signed
- **THEN** the build output holds no guide studio
- **AND** the configuration app contains none of the studio's packages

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

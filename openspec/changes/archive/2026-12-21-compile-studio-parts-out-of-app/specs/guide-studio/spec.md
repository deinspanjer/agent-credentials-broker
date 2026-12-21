# Spec Delta

## MODIFIED Requirements

### Requirement: The studio is a developer program outside the signed app
The project SHALL provide the guide studio as a program that a developer builds and runs from a clone. The build that signs and installs the configuration app SHALL NOT build or install the studio. The configuration app SHALL NOT contain the studio's code, its pick script, or any part of the guide window or the guide's host that only the studio uses. Such parts include the studio's window, which hosts the guide's views beside the studio's own, the studio's calls into the provider's page, the scripts that it starts in each page, the reload of a running recipe, and the mode in which the strip relays no click and reads no token. The tests of the guide that the configuration app runs SHALL run on the build that ships in the app.

#### Scenario: A signed build
- **WHEN** the configuration app is built and signed
- **THEN** the build output holds no guide studio
- **AND** the configuration app contains none of the studio's packages

#### Scenario: The panel's code
- **WHEN** the configuration app's executable is searched for the names of the studio-only parts, and a studio build is searched for the same names
- **AND** those names cover the code of the studio's window, its left column, the guide's views that it hosts, the studio's page calls and start scripts, and the strip's texts for the studio's mode
- **THEN** the app's executable holds none of them, and the studio build holds each

#### Scenario: A build environment that asks for studio parts
- **WHEN** the configuration app is built in an environment whose Go settings name the studio's tag
- **THEN** the app's executable still holds none of the studio-only parts' names

#### Scenario: The app's own tests
- **WHEN** the project's tests run without the studio's tag
- **THEN** the tests of the guide's engine, host, page script, and window run and pass with no studio part compiled in
- **AND** the same tests pass again when the tests run with the tag

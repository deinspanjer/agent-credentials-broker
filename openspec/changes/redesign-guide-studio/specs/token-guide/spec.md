# Spec Delta

## MODIFIED Requirements

### Requirement: One recipe file drives every part of a guide
Each guide SHALL be defined once, as a recipe file in the repository: an ordered list of steps for one provider and one kind of credential. A step SHALL state how it is recognized, what is read, what a fill sets and from which app value, when it is done, the page's next action, and the by-hand sentence. A one-page form and a wizard SHALL use the same recipe format, and the page script, the host's checks, the strip, the step list, and the fixtures SHALL follow the recipe. The page states that every guide of a site shares, such as its sign-in page, the routes of those pages, and the site's scrub rules SHALL be defined once, in the site's profile file in the repository, and a guide SHALL use the profile of its origin together with its recipe: it SHALL recognize the profile's page states on the profile's routes as on its own, and SHALL show no step and fill nothing on a route that only the profile has.

#### Scenario: A step is renamed
- **WHEN** a step's label changes in the guide's recipe file and the app is rebuilt
- **THEN** the strip and the app's step list both show the new label

#### Scenario: A reply for the wrong step
- **WHEN** the page returns a field that the recipe does not allow in the current step
- **THEN** the host discards the reply and the strip treats the page as not matching

#### Scenario: A sign-in page from the site's profile
- **WHEN** two guides of one site run, the site's profile has a sign-in page state on a route of its own, and neither recipe file has that state or that route
- **THEN** each guide's strip shows the profile's sign-in label and by-hand sentence on the sign-in page

### Requirement: Recipes are checked at build and embedded in the app
Every recipe file, together with its site's profile, SHALL pass the recipe check at build and test time, which accepts a fill only with a value that the host provides or a fixed option label, and a build SHALL NOT produce the configuration app when a recipe or a profile fails it. The configuration app SHALL run only the recipes and profiles embedded in it at build time and SHALL NOT read a recipe or a profile from disk or any other source at run time. A new or changed recipe or profile SHALL reach the app only through a new build.

#### Scenario: A recipe without a by-hand sentence
- **WHEN** a recipe file has a step with no by-hand sentence and the app is built
- **THEN** the build fails and names the step's place in the recipe
- **AND** no configuration app is built

#### Scenario: A recipe file changed after the build
- **WHEN** the app is built, and then a recipe file in the repository or beside the app changes a step's label
- **THEN** the app's guide still shows the label it was built with

#### Scenario: A recipe that names an unknown app value
- **WHEN** a recipe's fill names a value that the app does not provide
- **THEN** the recipe check fails and names the fill's place in the recipe

#### Scenario: A profile and a recipe that share a page state's id
- **WHEN** a recipe has a page state whose id its site's profile also has, and the app is built
- **THEN** the build fails and names the page state's place in the recipe

### Requirement: The guide acts only on the provider's token pages
The guide SHALL run its page script only when the page's address has the exact origin and a route of the guide's recipe or of its site's profile, checked by the host before the script runs and again inside the page. On a route that only the profile has, the script SHALL look for page states only: the guide SHALL show no step, fill nothing, and relay no click there. The page SHALL be able to load only HTTPS addresses. The page SHALL NOT be able to call any command of the app, and the strip SHALL be able to call only the guide's commands. A navigation SHALL cancel any action in flight.

#### Scenario: A federated sign-in
- **WHEN** the provider sends the user to an identity provider on another HTTPS origin
- **THEN** the page loads it and the guide runs no script there

#### Scenario: A navigation during a fill
- **WHEN** the page navigates while a fill's action is in flight
- **THEN** the action's result is discarded and the fill stops

#### Scenario: A step's marker on a profile's route
- **WHEN** a page on a route that only the site's profile has shows no page state of the profile, and shows an element that a step's marker of the recipe would find
- **THEN** the strip shows no step, and the guide offers no fill and no next action there

#### Scenario: Another language on a profile's route
- **WHEN** a page on a route that only the site's profile has is in a language that the recipe does not list
- **THEN** the strip names no step of the recipe and shows no by-hand sentence of one

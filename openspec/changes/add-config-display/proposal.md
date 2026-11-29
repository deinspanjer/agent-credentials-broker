# Proposal

This is a short draft. `design.md` and `tasks.md` are not written yet, and the open questions below are not settled. How much a harness embeds is the owner's current leaning, not a final decision.

## Why

A person who works in a harness wants to see, where they work, what the broker gives their agents: which isles exist and whether they are unlocked, which accounts and repositories are served, and whether the broker is set up at all. They do not need to edit configuration there. An editor inside each harness would have to be built and kept correct for every harness, and it could not do the parts of setup that need a native window.

## What Changes

- **A read-only display.** It shows each isle with its lease state and deadline, and each route with its account, its repository grants, and the isle its credential comes from.
- **One way out: open the configuration app.** The display has no field and no editor. Where something needs to change, or nothing is set up yet, it offers to open the app.
- **Any host.** The display takes its data from the broker's summary operation and asks its host for two things: fetch the summary, and open the app. It names no harness.
- **The first host.** The OpenChamber extension shows the display.

Not in this change:

- Editing, saving, or checking configuration from a harness.
- Unlock, renewal, and lock. In OpenChamber they stay in Work Status.
- The configuration app. `add-config-app` adds it.

## Depends on

- `add-config-api`: the summary operation.
- `add-config-app`: the app that the display opens. Without it, the display shows state and offers no way to change it.

## Open questions

- **A component or only an operation?** The broker can ship a small page that any host frames, or it can publish the summary and let each harness draw it. The draft specifies the page and keeps it to two host operations.
- **How it sits beside Work Status in OpenChamber.** Work Status has a 68 px status section with the unlock controls. Is the display a second contribution, such as a side panel, or does Work Status grow to hold it?
- **Viewed from another device.** A harness can be open on a phone while the broker runs on the Mac. The app can open only on the Mac. Does the display then hide the action, or say that it opens on the Mac?
- **What a harness on a Mac without the app shows.** A link to install it, or the by-hand setup in the documentation.
- **How a host opens the app.** A URL scheme, a command of the broker binary, or a file association. This also decides whether the display can open the app at a given place, such as one isle.

## Capabilities

### New Capabilities

- `config-display`: What a harness shows of the broker's configuration and state, and how its user gets from there to the configuration app.

### Modified Capabilities

None.

## Impact

- **Extension package:** the display's page, a service route that returns the summary, and a manifest contribution for it. The exact contribution waits for the Work Status question.
- **Credentials:** none. The display shows names, states, and deadlines from the summary, which holds no locator and no value.
- **Who can trigger it:** anyone who can see the harness's page. They can read the summary and ask the host to open the app on the Mac.
- **Failure:** when the summary cannot be fetched, the display says that the broker cannot be reached and shows no stale state as current.
- **Documentation:** `docs/usage.md` describes the display, and `docs/reference.md` the two host operations.

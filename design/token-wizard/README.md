# Guided token wizard mock

Mock of the guided GitHub fine-grained token flow that the Token step opens. macOS. Its open questions are listed in [add-token-guide](../../openspec/changes/add-token-guide/proposal.md).

- Mock: https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD
- Artifact id: `e4ac2025-bf44-4985-8bb9-8be414eddeda`
- Canvas title: "Guided token wizard", heading "Guided token wizard · GitHub fine-grained token · macOS". Eleven artboards.
- Source: [source/](source/). `Main.dc.html` holds all copy, colours and state logic. The other artboards import it with a layout (`panel` or `window`) and a start state. `canvas.json` lists the artboards and their sizes.
- OpenSpec: [add-token-guide](../../openspec/changes/add-token-guide/proposal.md), [add-store-item-access](../../openspec/changes/add-store-item-access/proposal.md) for the save screens.

Files 01 to 11 are the eleven artboards as drawn. Files 12 to 25 are further states of the same component, reached by a click or by its store and theme settings. Each entry links the artboard it comes from. The PNGs were rendered in headless Chromium from the mock's own source and runtime, outside the claude.ai canvas, at 1x (one PNG pixel is one CSS pixel) with Inter. They are a check of the source, not a capture of the canvas viewer.

## What did not export cleanly

- Artboard 11, "One definition per step", does not render properly: its text is cut off at the bottom edge. A full-height export is added beside it.
- Every other artboard rendered whole.
- The provider page in the guide window is a labelled stand-in. No capture of GitHub's real token page exists, so nothing here shows GitHub's layout.
- The window layout shows the step count in the header and the rail together (see 07).

## Screens

### 01-panel-setup

![01-panel-setup](screens/01-panel-setup.png)

- **Shows:** Artboard 1, "Panel and GitHub window · start here". The panel at 400 px before the guide opens. The space to its right is empty desk until the guide window opens.
- **State:** Setup. The name is editable and 90 days is selected. "I have a token" skips to the save screen with a paste field.
- **Key copy:** Header "Agent Credentials Broker", "Step 2 of 3". Title "Create the GitHub token". "A fine-grained personal access token for agents." Field "Token name" with "agent-broker-harbor". "Expires": "30 days", "90 days", "1 year"; "Expires 2027-02-26." "Permissions": "Contents Read and write", "Issues Read and write", "Pull requests Read and write", "Metadata Read, added by GitHub". Link "I have a token", button "Open GitHub".
- **Size:** 1200 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-Main (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 02-panel-in-progress

![02-panel-in-progress](screens/02-panel-in-progress.png)

- **Shows:** Artboard 2, "Panel · in progress". Left: the panel with the six-step list. Right: the separate GitHub guide window, with a title bar, the guide strip (step title, action button, progress) and the provider page under it. The page area is a labelled stand-in ("Stand-in for GitHub's page. Not GitHub's design. Click a control to set it by hand."), not GitHub's real page.
- **State:** Signed in, steps 1 and 2 done, step 3 (Permissions) current with one of three permissions set. The strip offers "Fill this step". Set fields on the page have a solid border, open ones a dashed border. Generate token on the page is disabled.
- **Key copy:** Panel: "Signed in to GitHub as octo-dev." Steps "Name and expiry / agent-broker-harbor, expires 2027-02-26", "Repository access / All repositories", "Permissions / Contents, Issues, Pull requests: Read and write", "Generate token", "Use the token", "Save to 1Password". "Or in your own browser: github.com/settings/personal-access-tokens/new". "Cancel", "I have a token". Window title "GitHub token guide · github.com". Strip "3. Permissions", "1 of 3 set", "Contents · Read and write", "Issues · Read and write", "Pull requests · Read and write", "Metadata · Read, added by GitHub", button "Fill this step".
- **Size:** 1200 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-PanelProgress (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 03-panel-step-failed

![03-panel-step-failed](screens/03-panel-step-failed.png)

- **Shows:** Artboard 3, "Panel · step failed, by hand". Same layout as artboard 2 after the fill stopped.
- **State:** Step 3 failed. The panel marks the step with "!" in the warning colour and names what is left to do by hand. The strip swaps "Fill this step" for "Retry".
- **Key copy:** Panel: "Step 3 stopped. Finish it by hand on the page." Step 3 sub-line "By hand on the page: Issues, Pull requests, Read and write". Strip: "The page does not match this step. Set the open permissions on the page yourself." Button "Retry".
- **Size:** 1200 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-PanelFailed (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 04-panel-save

![04-panel-save](screens/04-panel-save.png)

- **Shows:** Artboard 4, "Panel · save to the store". The save screen at panel width, 1Password, new item.
- **State:** Token held (read from the page). New item selected, vault Agents selected.
- **Key copy:** Title "Save the token". "Token held." Toggle "New item" / "Existing item". "Vault": "Agents 3 items", "Private 41 items", "Work 12 items". Field "Item name" with "GitHub agent token". "Saves to" `Agents › GitHub agent token › credential`. Link "Discard token", button "Save to 1Password".
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-PanelSave (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 05-panel-done

![05-panel-done](screens/05-panel-done.png)

- **Shows:** Artboard 5, "Panel · done".
- **State:** Token saved. The GitHub window is still signed in.
- **Key copy:** Title "Token saved". "Saved to 1Password: Agents › GitHub agent token › credential", "Expires 2027-02-26". "The GitHub window stays signed in as octo-dev." Button "Sign out there". Link "Run the guide again", button "Continue to Unlock".
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-PanelDone (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 06-panel-macos-older-than-14

![06-panel-macos-older-than-14](screens/06-panel-macos-older-than-14.png)

- **Shows:** Artboard 6, "Panel · macOS older than 14". The guide cannot open, so the panel gives the by-hand values.
- **State:** Blocked. No guide window. "I have the token" goes to the save screen with a paste field (see 21).
- **Key copy:** Title "The guide can't open on this Mac". "The guide needs macOS 14. This Mac runs macOS 13.6." Section "Create the token in your browser". "1. Open the GitHub token page" "2. Token name" `agent-broker-harbor` "3. Expiration" `2027-02-26` "4. Repository access" `All repositories` "5. Permissions, each Read and write" `Contents, Issues, Pull requests` "6. Press Generate token and copy it." Button "I have the token".
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-PanelBlocked (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 07-window-in-progress

![07-window-in-progress](screens/07-window-in-progress.png)

- **Shows:** Artboard 7, "Full window · in progress". The window layout: a step rail (Store, Token, Unlock), the step list pinned in a narrow column, and the guide window floating at the right.
- **State:** As artboard 2, in the window layout.
- **Key copy:** As artboard 2. Rail "Store" (done), "2 Token", "3 Unlock".
- **Render note:** The header shows "Step 2 of 3" as well as the rail. The first-install mock hides the step count when the rail is shown, so the two mocks differ here.
- **Size:** 1280 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-WindowProgress (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 08-window-step-failed

![08-window-step-failed](screens/08-window-step-failed.png)

- **Shows:** Artboard 8, "Full window · step failed, by hand".
- **State:** As artboard 3, in the window layout.
- **Key copy:** As artboard 3.
- **Size:** 1280 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-WindowFailed (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 09-window-save

![09-window-save](screens/09-window-save.png)

- **Shows:** Artboard 9, "Full window · save to the store".
- **State:** As artboard 4, in the window layout. The content column is at most 600 px wide and centred.
- **Key copy:** As artboard 4.
- **Size:** 1280 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-WindowSave (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 10-window-done

![10-window-done](screens/10-window-done.png)

- **Shows:** Artboard 10, "Full window · done".
- **State:** As artboard 5, in the window layout.
- **Key copy:** As artboard 5.
- **Size:** 1280 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-WindowDone (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 11-one-definition-per-step

![11-one-definition-per-step](screens/11-one-definition-per-step.png)

- **Shows:** Artboard 11, "One definition per step". A reference sheet, not a product screen: the GitHub guide written once as a step file, and what is generated from each step.
- **State:** Static.
- **Key copy:** Left: the step file (provider, page, inputs, secret, states, and steps name, repositories, permissions, generate, token). Right: "Generated from each step" (Page script, Host, Strip, Panel, Tests), "Rules every provider keeps" ("Fill never presses a button that moves the flow on.", "Exactly one match on the page, or the step stops.", "The current step is read from the page, never assumed.", "The secret is read once, on the user's click.", "Every stop ends in a by-hand sentence."), "Bitbucket API token", "GitHub App private key". The full text is in `source/Descriptor.dc.html`.
- **Render note:** This artboard does not render properly. The step file is taller than the 1240 px artboard, so its last lines are cut off at the bottom edge. This file is the artboard as drawn. `11-one-definition-per-step-full-height` shows all of it.
- **Size:** 1200 x 1240 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-Descriptor (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 11-one-definition-per-step-full-height

![11-one-definition-per-step-full-height](screens/11-one-definition-per-step-full-height.png)

- **Shows:** Artboard 11 again with the height limit removed, so the whole step file is visible.
- **State:** Static.
- **Key copy:** The last lines that the artboard cuts off: `take: field value  # secret step: one read, on the user's click, own parser, never in observe` and `by_hand: "Press Copy on the page, then I copied it myself."`
- **Render note:** Not a size the mock has. Exported only so the text is complete.
- **Size:** 1200 x 1316 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-Descriptor (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 12-panel-guide-sign-in

![12-panel-guide-sign-in](screens/12-panel-guide-sign-in.png)

- **Shows:** Artboard 1 after "Open GitHub": the guide window opens on GitHub's sign-in.
- **State:** Not signed in. No step is current in the panel and the strip has no button.
- **Key copy:** Panel: "Sign in in the GitHub window." Window title "GitHub token guide · github.com/login". Strip "Sign in to GitHub on the page". Page stand-in: "Sign in", "GitHub's sign-in form, passkey or two-factor prompt goes here. The strip stays idle until the token page loads.", button "Sign in as octo-dev".
- **Size:** 1200 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-Main (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 13-panel-filling-permissions

![13-panel-filling-permissions](screens/13-panel-filling-permissions.png)

- **Shows:** Artboard 2 while "Fill this step" runs.
- **State:** Filling permission 2 of 3. The strip shows a progress bar and "Stop". The field being set is outlined on the page and its checklist mark is "…". Other steps while filling read "Setting the name and expiry…" and "Choosing All repositories…".
- **Key copy:** Strip "Setting Issues to Read and write · 2 of 3", button "Stop".
- **Render note:** The mock's spinner character "◌" before the progress line renders as a small ring in this export.
- **Size:** 1200 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-PanelProgress (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 14-panel-generate-review

![14-panel-generate-review](screens/14-panel-generate-review.png)

- **Shows:** Step 4, Generate token: the review before the user presses Generate.
- **State:** All fields set. The strip lists what is on the page and offers "Generate token", which relays the user's click. The page's own Generate token is enabled.
- **Key copy:** Strip "4. Generate token", "Name: agent-broker-harbor", "Expires: 2027-02-26", "Repository access: All repositories", "Permissions: Contents, Issues, Pull requests, Metadata", button "Generate token".
- **Size:** 1200 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-PanelProgress (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 15-panel-use-the-token

![15-panel-use-the-token](screens/15-panel-use-the-token.png)

- **Shows:** Step 5, Use the token: GitHub shows the new token once.
- **State:** Token on the page, not yet read. The token value is drawn as dots. Two choices in the strip.
- **Key copy:** Strip "5. Use the token", buttons "I copied it myself", "Use this token". Page stand-in: "Token created", "Copy it now. GitHub does not show it again.", button "Copy".
- **Size:** 1200 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-Main (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 16-panel-token-held

![16-panel-token-held](screens/16-panel-token-held.png)

- **Shows:** Step 5 after "Use this token".
- **State:** Token held by the app. While reading, the strip says "Reading the token…". "Close window" goes to the save screen.
- **Key copy:** Strip "Token held ✓", button "Close window".
- **Size:** 1200 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-Main (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 17-panel-save-existing-item-1password

![17-panel-save-existing-item-1password](screens/17-panel-save-existing-item-1password.png)

- **Shows:** Save screen, 1Password, replacing an existing item.
- **State:** "Existing item" selected, then vault, item and field picked. The reference label changes to "Replaces" and the button to "Replace in 1Password".
- **Key copy:** "Vault", "Item" (search "Search items"), "Field" ("credential concealed"). "Replaces" `Agents › GitHub agent token › credential`. Button "Replace in 1Password".
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-PanelSave (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 18-panel-save-keeper

![18-panel-save-keeper](screens/18-panel-save-keeper.png)

- **Shows:** Save screen with Keeper as the store, new record.
- **State:** Store set to Keeper. No vault level.
- **Key copy:** Field "Record name" with "GitHub agent token". "Saves to" `GitHub agent token › GitHub agent token`. Button "Save to Keeper".
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-PanelSave (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 19-panel-save-keeper-existing-record

![19-panel-save-keeper-existing-record](screens/19-panel-save-keeper-existing-record.png)

- **Shows:** Save screen, Keeper, replacing a field in an existing record.
- **State:** "Existing item" selected, record and field picked. A record with no custom fields shows "No custom fields in this record. Add one in Keeper, or pick another record." (not exported).
- **Key copy:** "Record" (search "Search records"; "Agent credentials 3 custom fields", "Work agents 2 custom fields", "GitHub login No custom fields"), "Field" ("GitHub agent token secret", "Signing passphrase secret", "Bitbucket token secret"). "Replaces" `Agent credentials › GitHub agent token`. Button "Replace in Keeper".
- **Render note:** The mode toggle still reads "Existing item" for Keeper, where the levels are called records.
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-PanelSave (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 20-panel-save-keychain

![20-panel-save-keychain](screens/20-panel-save-keychain.png)

- **Shows:** Save screen with the Keychain as the store.
- **State:** Store set to Keychain. No new or existing toggle and no reference line.
- **Key copy:** Field "Keychain item name" with "GitHub agent token". Button "Save to the Keychain".
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-PanelSave (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 21-panel-save-pasted-token

![21-panel-save-pasted-token](screens/21-panel-save-pasted-token.png)

- **Shows:** Save screen when the app does not hold the token.
- **State:** Reached with "I have a token", "I have the token" or "I copied it myself". A paste field replaces "Token held."
- **Key copy:** Field "Token" (placeholder "github_pat_…"). The rest as artboard 4.
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-PanelBlocked (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 22-panel-saving

![22-panel-saving](screens/22-panel-saving.png)

- **Shows:** Save screen while the save runs.
- **State:** Busy, about a second in the mock. The save button is disabled. For Keeper the line reads "Saving. Keeper Commander asks for Touch ID.", for the Keychain "Saving."
- **Key copy:** "Saving. 1Password asks you to approve."
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-PanelSave (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 23-panel-done-signed-out

![23-panel-done-signed-out](screens/23-panel-done-signed-out.png)

- **Shows:** Done screen after "Sign out there".
- **State:** Signed out of the GitHub window. The button is gone.
- **Key copy:** "Signed out of the GitHub window."
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-PanelDone (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 24-light-panel-in-progress

![24-light-panel-in-progress](screens/24-light-panel-in-progress.png)

- **Shows:** Artboard 2 in the light theme.
- **State:** Theme set to light. The page stand-in keeps its own colours.
- **Key copy:** As artboard 2.
- **Size:** 1200 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-PanelProgress (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

### 25-light-window-save

![25-light-window-save](screens/25-light-window-save.png)

- **Shows:** Artboard 9 in the light theme.
- **State:** Theme set to light.
- **Key copy:** As artboard 4.
- **Size:** 1280 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD#artboard-WindowSave (artifact id `e4ac2025-bf44-4985-8bb9-8be414eddeda`)

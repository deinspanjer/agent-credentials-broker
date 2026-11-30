# First-install setup mock

Approved mock of the first run: Store, Token, Unlock, then the done screen. macOS.

- Mock: https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB
- Artifact id: `6a994f05-bdfd-4b07-bb43-ee2948431260`
- Canvas title: "Broker first-install setup". One interactive artboard, `Main.dc.html`, "First-install setup · macOS", 1360 x 900.
- Source: [source/Main.dc.html](source/Main.dc.html). All copy, colours and state logic are in that one file.
- OpenSpec: [add-config-app](../../openspec/changes/add-config-app/proposal.md), [add-store-item-access](../../openspec/changes/add-store-item-access/proposal.md) for the pickers.

The mock is one artboard that changes with clicks, so each screen below is a state of it. Panel exports are 400 px wide, window exports 1280 px wide. The PNGs were rendered in headless Chromium from the mock's own source and runtime, outside the claude.ai canvas, at 1x (one PNG pixel is one CSS pixel) with Inter. They are a check of the source, not a capture of the canvas viewer.

## What did not export cleanly

- No screen failed to render.
- 04, 12, 21, 23 and 27 are taller than the 900 px artboard. The mock scrolls there. They are exported at full content height.
- The Token step subtitle is out of date (see 08).
- The Unlock step draws no input for an isle password, a One-Time Share link or a service account token (see 15 and 17).
- Not exported: the Keeper store rows on a Mac without Touch ID (step 4 of the Keeper setup is left out), the 1Password partly-set-up unlock ("Paste a service account token"), the Keeper ready unlock ("Unlock with Keeper"), and seven of the eight opened additions on the done screen. Their copy is quoted under the nearest screen.

## Screens

### 00-artboard-with-mock-switches

![00-artboard-with-mock-switches](screens/00-artboard-with-mock-switches.png)

- **Shows:** The whole artboard as the mock draws it: a grey column of mock switches on the left and the setup surface at panel width in the middle.
- **State:** All switches at their defaults. The switches set what setup detects (Keeper, 1Password, macOS Keychain, Touch ID), the theme, and panel or window width. They are not part of the product. Every other export here leaves them out.
- **Key copy:** "Mock switches", "What setup detects on this Mac. Not part of the product."
- **Size:** 1360 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 01-store-keychain-only

![01-store-keychain-only](screens/01-store-keychain-only.png)

- **Shows:** Step 1, Store, when no password manager is installed. One store row: macOS Keychain.
- **State:** Keeper and 1Password not installed, Keychain built in. Use is the primary button because only one store is present. Stores that are not installed sit behind "Other supported credential stores".
- **Key copy:** Header "Agent Credentials Broker", "Step 1 of 3". Title "Set up agent credentials". "The broker hands agents credentials you made for them, and only until a deadline." Section "Credential store". Row "macOS Keychain", chip "Built in", button "Use". Disclosures "Other supported credential stores", "What was checked on this Mac".
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 02-store-managers-ready

![02-store-managers-ready](screens/02-store-managers-ready.png)

- **Shows:** Step 1 with Keeper, 1Password and the Keychain all usable.
- **State:** Keeper Ready, 1Password Ready. No Use button is primary because more than one manager is ready. The "Other supported credential stores" disclosure is gone because nothing is missing.
- **Key copy:** Rows "Keeper" chip "Ready", "1Password" chip "Ready", "macOS Keychain" chip "Built in". Each row has "Use".
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 03-store-managers-partly-set-up

![03-store-managers-partly-set-up](screens/03-store-managers-partly-set-up.png)

- **Shows:** Step 1 with both managers installed but not fully set up.
- **State:** Keeper and 1Password "Partly set up". Each row gains one line that says how it unlocks today, a Use button and a Set up button.
- **Key copy:** Chip "Partly set up" (warning colour). Keeper: "Unlocks with a One-Time Share link each time. Keeper Commander makes it one step." 1Password: "Unlocks with a service account token each time. App integration makes it one step." Buttons "Use", "Set up".
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 04-store-keeper-setup-open

![04-store-keeper-setup-open](screens/04-store-keeper-setup-open.png)

- **Shows:** Step 1 with the Keeper setup steps open inside its row.
- **State:** Keeper partly set up, Set up pressed (the button now reads Close). Step 4 appears only when Touch ID is detected. Check again re-runs detection.
- **Key copy:** "1. Install Keeper Commander." `brew install keeper-commander` "2. Log in once." `keeper shell` "3. At the My Vault prompt, register this Mac so it stays logged in." `this-device register` "4. Let Commander use Touch ID." `biometric register --name "Mac Touch ID"`. Buttons "Check again", link "Keeper docs".
- **Render note:** The content is taller than the 900 px artboard, so the mock scrolls here. This export is the full content height.
- **Size:** 400 x 930 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 05-store-1password-setup-open

![05-store-1password-setup-open](screens/05-store-1password-setup-open.png)

- **Shows:** Step 1 with the 1Password setup steps open inside its row.
- **State:** 1Password partly set up, Set up pressed.
- **Key copy:** "1. In 1Password, open Settings, then Developer." "2. Under Integrate with 1Password SDKs, turn on Integrate with other apps." Buttons "Check again", "Open 1Password", link "1Password docs".
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 06-store-none-usable

![06-store-none-usable](screens/06-store-none-usable.png)

- **Shows:** Step 1 when no store can be used.
- **State:** No manager installed and the Keychain unavailable. The Keychain row has no Use button and a warning line sits under the list.
- **Key copy:** Chip "Unavailable". "This build of the broker is not signed for Keychain access. Install a signed build to use it." Warning "Setup needs one usable credential store."
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 07-store-disclosures-open

![07-store-disclosures-open](screens/07-store-disclosures-open.png)

- **Shows:** Step 1 with both disclosures open.
- **State:** Defaults, then "Other supported credential stores" and "What was checked on this Mac" opened.
- **Key copy:** Other stores: "Keeper" and "1Password", each with chip "Not installed". Checked: "Git 2.47, /opt/homebrew/bin/git", "GitHub CLI /opt/homebrew/bin/gh", "Bitbucket CLI Not found. Only Bitbucket needs it.", "Open project octo-dev/harbor-app on github.com".
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 08-token-keychain

![08-token-keychain](screens/08-token-keychain.png)

- **Shows:** Step 2, Token, with the Keychain as the store.
- **State:** Keychain chosen, Touch ID detected and switched on. The token is pasted here and an isle password is set. Continue is enabled.
- **Key copy:** "Step 2 of 3". Title "Git token for agents". "A GitHub fine-grained personal access token, limited to the repositories agents work in." Button "Create a token with the guide". Disclosure "Create it by hand". Fields "Token" (placeholder "github_pat_…"), "Isle password" (placeholder "New password"), hint "An isle is a set of credentials that unlock and lock together." Toggle "Unlock with Touch ID on this Mac". "Back", "Continue".
- **Render note:** The subtitle still says "limited to the repositories agents work in". The later decision is that the first token covers all repositories, as the by-hand steps and the done screen say. Treat the subtitle as out of date.
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 09-token-keychain-no-touch-id

![09-token-keychain-no-touch-id](screens/09-token-keychain-no-touch-id.png)

- **Shows:** Step 2 with the Keychain on a Mac without Touch ID.
- **State:** Touch ID switch set to None. The Touch ID toggle is drawn disabled, with the tooltip "This Mac has no Touch ID sensor."
- **Key copy:** Same as 08. The toggle "Unlock with Touch ID on this Mac" is dimmed and unchecked.
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 10-token-keychain-by-hand-open

![10-token-keychain-by-hand-open](screens/10-token-keychain-by-hand-open.png)

- **Shows:** Step 2 with the by-hand steps open.
- **State:** Keychain chosen, "Create it by hand" opened. Step 4 changes with the store: for a password manager it reads "Generate the token, save it in <store>, then pick it below."
- **Key copy:** "1. Open the GitHub token page" (link to github.com/settings/personal-access-tokens/new) "2. Repository access: All repositories. Narrow it on that page if you want." "3. Permissions: Contents, Issues and Pull requests, read and write." "4. Generate the token and paste it below."
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 11-token-1password-pick-vault

![11-token-1password-pick-vault](screens/11-token-1password-pick-vault.png)

- **Shows:** Step 2 with 1Password as the store, before anything is picked.
- **State:** 1Password ready and chosen. The user picks a vault, then an item, then a field. Continue is disabled until a field is picked. No token or password field appears for a password manager.
- **Key copy:** Section "Vault". Rows "Agents 3 items", "Private 41 items", "Work 12 items". "Back", "Continue" (disabled).
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 12-token-1password-picked

![12-token-1password-picked](screens/12-token-1password-picked.png)

- **Shows:** Step 2 with a 1Password vault, item and field picked.
- **State:** Agents, then GitHub agent token, then credential. The item level has a search field. The saved reference appears once a field is picked and Continue becomes enabled.
- **Key copy:** Sections "Vault", "Item" (search "Search items"; rows "GitHub agent token API credential", "Agent signing key Password", "Bitbucket agent token API credential"), "Field" ("credential concealed"), "Saved reference" `op://Agents/GitHub agent token/credential`.
- **Render note:** The content is taller than the 900 px artboard, so the mock scrolls here. This export is the full content height.
- **Size:** 400 x 938 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 13-token-keeper-picked

![13-token-keeper-picked](screens/13-token-keeper-picked.png)

- **Shows:** Step 2 with Keeper as the store and a record and field picked.
- **State:** Keeper ready and chosen. Two levels: Record (with search) and Field. A record with no secret field shows "This record has no field that holds a secret. Add one in Keeper, or pick another record." (not exported).
- **Key copy:** Sections "Record" (search "Search records"; rows "Agent credentials 3 fields", "Work agents Login, 3 fields", "GitHub login Login, 1 field"), "Field" ("GitHub agent token custom field", "Signing passphrase custom field", "Bitbucket token custom field"), "Saved reference" `Agent credentials › GitHub agent token`. Note "A share link for this record exposes every field in it. Keep the record for agents only."
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 14-unlock-keychain-touch-id

![14-unlock-keychain-touch-id](screens/14-unlock-keychain-touch-id.png)

- **Shows:** Step 3, Unlock, before unlocking, Keychain with Touch ID.
- **State:** Idle. Finish is disabled until the unlock succeeds.
- **Key copy:** "Step 3 of 3". Title "Unlock and check". Button "Unlock with Touch ID". "Back", "Finish" (disabled).
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 15-unlock-keychain-isle-password

![15-unlock-keychain-isle-password](screens/15-unlock-keychain-isle-password.png)

- **Shows:** Step 3 for the Keychain when Touch ID unlock was switched off in step 2.
- **State:** Idle.
- **Key copy:** Button "Unlock with isle password".
- **Render note:** The mock draws only the button. No field for typing the isle password is designed.
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 16-unlock-1password

![16-unlock-1password](screens/16-unlock-1password.png)

- **Shows:** Step 3 with 1Password ready.
- **State:** Idle. With Keeper ready the same screen reads "Keeper asks you to approve." and "Unlock with Keeper".
- **Key copy:** "1Password asks you to approve." Button "Unlock with 1Password".
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 17-unlock-keeper-share-link

![17-unlock-keeper-share-link](screens/17-unlock-keeper-share-link.png)

- **Shows:** Step 3 with Keeper partly set up (no Commander).
- **State:** Idle. With 1Password partly set up the button reads "Paste a service account token".
- **Key copy:** Button "Paste a One-Time Share link".
- **Render note:** The mock draws only the button. No field for the share link or the service account token is designed.
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 18-unlock-busy

![18-unlock-busy](screens/18-unlock-busy.png)

- **Shows:** Step 3 while the unlock runs.
- **State:** Busy, for about a second in the mock. The unlock button is disabled.
- **Key copy:** Button "Unlocking…" (disabled).
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 19-unlock-checked

![19-unlock-checked](screens/19-unlock-checked.png)

- **Shows:** Step 3 after a successful unlock: the check results.
- **State:** Unlocked. The unlock button is replaced by a status card and Finish is enabled. The first line names the store ("the Keychain", "1Password" or "Keeper").
- **Key copy:** "Token read from the Keychain", "GitHub account: octo-dev", "Locks at 22:15". "Back", "Finish".
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 20-done

![20-done](screens/20-done.png)

- **Shows:** The done screen after Finish.
- **State:** All eight additions closed. The header shows "Set up" in place of the step count.
- **Key copy:** Title "Agents can use every octo-dev repository". "As octo-dev, until 22:15. New agent shells pick it up." Card "To check, run this in a new agent shell in harbor-app:" `git fetch`. Section "Add when needed": "Limit credentials to specific projects", "Sign agent commits", "Add another isle", "Issues and pull requests in other owners’ repositories", "Bitbucket Cloud", "Work as a GitHub App bot", "Unlock when away from this Mac", "Change the lock deadline". Links "Open configuration", "Run setup again".
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 21-done-addition-open

![21-done-addition-open](screens/21-done-addition-open.png)

- **Shows:** The done screen with one addition open.
- **State:** "Limit credentials to specific projects" opened; the chevron turns down. One addition is open at a time. The other seven open the same way, each with one sentence and one button: "Set up signing", "Add an isle", "Add the token", "Add Bitbucket", "Add an App", "Set up remote unlock", "Change". Their sentences are in `source/Main.dc.html` (`extraDefs`).
- **Key copy:** "This token now serves every octo-dev repository it can reach. Assign an isle or a credential to chosen projects instead." Button "Choose projects".
- **Render note:** The content is taller than the 900 px artboard, so the mock scrolls here. This export is the full content height.
- **Size:** 400 x 948 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 22-window-store

![22-window-store](screens/22-window-store.png)

- **Shows:** Step 1 at window width.
- **State:** Width switch set to Window, both managers ready. At 860 px and wider a step rail (Store, Token, Unlock) replaces the "Step 1 of 3" text in the header, and the content column is at most 600 px wide and centred.
- **Key copy:** Rail "1 Store", "2 Token", "3 Unlock". Content as in 02.
- **Size:** 1280 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 23-window-token-1password-picked

![23-window-token-1password-picked](screens/23-window-token-1password-picked.png)

- **Shows:** Step 2 at window width with a 1Password item picked.
- **State:** As 12, at window width. The rail marks Store done and Token current.
- **Key copy:** As 12.
- **Render note:** The content is taller than the 900 px artboard, so the mock scrolls here. This export is the full content height. The subtitle is out of date, as in 08.
- **Size:** 1280 x 938 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 24-window-unlock-checked

![24-window-unlock-checked](screens/24-window-unlock-checked.png)

- **Shows:** Step 3 at window width after the unlock.
- **State:** As 19, at window width.
- **Key copy:** As 19.
- **Size:** 1280 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 25-window-done

![25-window-done](screens/25-window-done.png)

- **Shows:** The done screen at window width.
- **State:** As 20, at window width. All three rail steps are marked done.
- **Key copy:** As 20.
- **Size:** 1280 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 26-light-store

![26-light-store](screens/26-light-store.png)

- **Shows:** Step 1 in the light theme.
- **State:** Theme switch set to Light, both managers ready. Same layout as 02 with the light tokens and the light logo mark.
- **Key copy:** As 02.
- **Size:** 400 x 900 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

### 27-light-token-1password-picked

![27-light-token-1password-picked](screens/27-light-token-1password-picked.png)

- **Shows:** Step 2 in the light theme with a 1Password item picked.
- **State:** As 12, light theme.
- **Key copy:** As 12.
- **Render note:** The content is taller than the 900 px artboard, so the mock scrolls here. This export is the full content height. The subtitle is out of date, as in 08.
- **Size:** 400 x 938 px, 1x
- **Mock:** https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB (artifact id `6a994f05-bdfd-4b07-bb43-ee2948431260`)

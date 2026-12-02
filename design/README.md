# Design reference

Exports of the design mocks for the configuration app, so that an implementation can be compared with them. The mocks live on claude.ai. Each folder holds PNG exports, a description of every screen, and the mock's source.

| Folder | Mock | Artifact id | Screens |
| --- | --- | --- | --- |
| [first-install/](first-install/README.md) | https://claude.ai/artifact/EAUHGRATYdUmzMcHoZBXLB | `6a994f05-bdfd-4b07-bb43-ee2948431260` | 28 |
| [token-wizard/](token-wizard/README.md) | https://claude.ai/artifact/VEmk7ivdPMn8N6kx1mQtAD | `e4ac2025-bf44-4985-8bb9-8be414eddeda` | 26 |
| [logo/](logo/README.md) | https://claude.ai/artifact/K5uusNNBNU2p1NnJnGbkxe | not recorded | 12 files |

The claude.ai links are private to the project owner. If a link does not open, use the PNGs and the source here.

[guide-studio/](guide-studio/roadmap.md) is not a mock. It holds the roadmap by which the guide studio is rebuilt in stages, the requirements kept for each stage, and the design notes that the stages draw on.

## How to use this

- Compare a built screen with the PNG of the same state, then check exact wording against the "Key copy" line and the source file.
- The PNGs are 1x: one PNG pixel is one CSS pixel. Panel width is 400 px. Window width is 1280 px.
- Names, accounts and paths in the mocks are placeholders: `octo-dev`, `harbor-app`, `agent-broker-harbor`.
- Where a mock and an OpenSpec change disagree, the OpenSpec change wins. Each README lists the known differences under "What did not export cleanly".
- The source files are `.dc.html` design components. They need the claude.ai canvas runtime to run, so read them as text: the markup holds the copy, the `<style>` block holds the tokens, and `renderVals()` holds the state logic.

## Tokens

Both mocks share one set of tokens, from the `.acb` rule in each `source/Main.dc.html`.

| Token | Dark | Light | Used for |
| --- | --- | --- | --- |
| `--bg` | `#0d2230` | `#f6f8f7` | Surface background |
| `--sf` | `#14303f` | `#ffffff` | Cards, rows |
| `--sf2` | `#1c3d4e` | `#e9f0ef` | Selected row, tiles |
| `--ln` | `#2e5466` | `#c4d5d9` | Borders |
| `--tx` | `#eef3ee` | `#12303f` | Text |
| `--mu` | `#a6bcc3` | `#4a6672` | Secondary text |
| `--pri` / `--pritx` | `#eef3ee` / `#0d2230` | `#12303f` / `#ffffff` | Primary button |
| `--ok` | `#8ccbd2` | `#2a6672` | Ready, done |
| `--warn` | `#f0a630` | `#8f5800` | Partly set up, stopped, focus ring |
| `--code` | `#091922` | `#eef3f2` | Inputs, code |

Type is Inter, 14 px body with 1.45 line height, 19 px semibold titles, 13 px secondary text, and a 12.5 px monospace for code. Controls are at least 44 px tall. Radii are 8 px for controls and 10 px for cards.

## How the exports were made

Each artboard was loaded in headless Chromium with the mock's own runtime, and each state was reached by clicking the same controls a person would. The exports are not captures of the claude.ai canvas viewer. Every PNG was looked at after export. Screens that did not render whole are named in each README.

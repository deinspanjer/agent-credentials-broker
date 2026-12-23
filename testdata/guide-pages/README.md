# Hand-made guide pages

Pages and test recipes for the token guide's engine, page script, host checks, and guide window. The tests in `app/webkit` serve `sites/HOST/PATH.html` over HTTPS at `guide.test` and `idp.test`, behind a proxy that refuses every other host. No page loads anything from another server.

| Recipe | Pages |
| --- | --- |
| `form.json`: a one-page form, GitHub-like, opened with prefill parameters | `tokens/new`, the form; `tokens/created`, the token page (`?value=bad` shows a value that is not a token, `?fields=2` shows two token fields, `?fields=0` none); `login`, a sign-in state; `cases/two`, two controls with one label; `cases/disabled`, a disabled Issues control; `cases/de`, the form in German; `cases/navigate`, a field whose input leaves the page |
| `wizard.json`: a two-page wizard | `wizard/1` and `wizard/2` |
| `review.json`: a list match and an expiry with a conditional next action | `review/1` (`?repositories=a,b` and `?expires=YYYY-MM-DD` set its content) |
| `menus.json`: custom controls built like GitHub's token pages, as the owner's snapshots show them | `cases/menus`, the form: an expiry menu whose Custom choice shows a date field, permission rows whose level menus the page draws late, Add permissions, a list that chooses several and stays open, Metadata that the page adds, and a modal dialog that repeats Generate token (`?expires_in=N` and the permission parameters preset it); `cases/token`, a token page that edits in place, with two Update buttons |

The `tokens/new` form declares the action `/settings/tokens` so the studio can locate a field by its name within that form. The fixture cancels submission.

The guide studio's page tests also use `cases/shared`, two controls labelled Access in two regions, for scoped matchers, with the page's own capture listeners on the window; and `cases/scrub`, which holds each kind of value that a fixture's scrub replaces or keeps. Its token values are built at run time.

`cases/point` has a form with a stable action, an edit form with a numbered action, a profile link, and buttons with no distinct names. It also has a menu button with a generated ID, two kinds of checkbox, and two kinds of date control. `assets/point.js` records clicks and form submissions in `window.clicks` and `window.submits`.

`cases/selection` has two menus within one region, an expiry menu with nested wrappers and only one usable ID, and a label and hint with their own IDs. It also has a menu with no stable selector and two separate forms.

`settings` is a page of the origin outside every route. `idp.test/sso` is an identity provider on another origin, and `login` links to `http://plain.test/` to show that the guide loads only HTTPS.

The studio’s native walk tests serve local sign-in redirects, slow and failed requests, and a download. They check that Play returns to the opening address without ending the session and that the bar shows the current document or marks a pending address. They also exercise repair on a form whose first step is recognized, a field needs repair, and a later step is passed over.

`cases/tokens` is a list of tokens built like GitHub's, with one token page's edit form, holding a login, a user ID, token IDs inside longer ids and paths, token names, and a description for the studio's own GitHub scrub rules; its avatar loads from `guide.test`, under a path that holds GitHub's avatar address. `assets/menus.js` gives `cases/menus` and `cases/token` their behavior and records clicks in `window.clicks` and what would reach the provider in `window.submits`.

`assets/form.js` gives the form pages their behavior: the prefill from the address, the expiry date, Metadata that the page adds by itself, and `window.clicks`, a record of every button or link click. The token page builds its synthetic token at run time, so no file here holds a token form.

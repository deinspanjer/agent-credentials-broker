# Hand-made guide pages

Pages and test recipes for the token guide's engine, page script, host checks, and guide window. The tests in `app/webkit` serve `sites/HOST/PATH.html` over HTTPS at `guide.test` and `idp.test`, behind a proxy that refuses every other host. No page loads anything from another server.

| Recipe | Pages |
| --- | --- |
| `form.json`: a one-page form, GitHub-like, opened with prefill parameters | `tokens/new`, the form; `tokens/created`, the token page (`?value=bad` shows a value that is not a token, `?fields=2` shows two token fields, `?fields=0` none); `login`, a sign-in state; `cases/two`, two controls with one label; `cases/disabled`, a disabled Issues control; `cases/de`, the form in German; `cases/navigate`, a field whose input leaves the page |
| `wizard.json`: a two-page wizard | `wizard/1` and `wizard/2` |
| `review.json`: a list match and an expiry with a conditional next action | `review/1` (`?repositories=a,b` and `?expires=YYYY-MM-DD` set its content) |

The guide studio's page tests use two more pages: `cases/shared`, two controls labelled Access in two regions, for scoped matchers, with the page's own capture listeners on the window; and `cases/scrub`, which holds each kind of value that a fixture's scrub replaces or keeps. Its token values are built at run time.

`settings` is a page of the origin outside every route. `idp.test/sso` is an identity provider on another origin, and `login` links to `http://plain.test/` to show that the guide loads only HTTPS.

`assets/form.js` gives the form pages their behavior: the prefill from the address, the expiry date, Metadata that the page adds by itself, and `window.clicks`, a record of every button or link click. The token page builds its synthetic token at run time, so no file here holds a token form.

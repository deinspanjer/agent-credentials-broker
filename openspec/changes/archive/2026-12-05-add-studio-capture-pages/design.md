# Design

## Context

See proposal.md, Why. As `add-studio-one-window` left the studio:

- One window. The left column is the studio's own view and its one router, `studio.Handlers` behind `app.NewRouter`. The right side shows the configuration app's guide views, built for each open by `webkit.OpenGuideInStudio` from `app.GuideWindow(recipe, values, onClose)` with `NoRelay` set. [ADR 7](../../../docs/architecture/0007-host-the-guide-studio-and-a-fresh-guide-for-each-open-in-one-window.md) records this.
- `internal/studio` opens work through an `Opener` and sees it as a `Window` with `Address`, `Closed`, and `Close`. The work screen shows the header, **Back to Home**, the message area, **This page** with the address, the outline, and, for an explored site, **Start a guide**, which writes a draft and says to go back to Home to open it.
- `webkit.GuideWindow` already has what page tools need, untagged until stage 5: `Run(body, input, done)` runs an async function in the guide's content world on a committed HTTPS page of the recipe's origin, on any path; `Reload(recipe, values)` runs another recipe on the loaded page without a navigation; and `Guide.StartScripts` run in the content world as each document of the main frame starts, before the page's own scripts.
- The store is `STUDIO` (`GUIDE_STUDIO_STATE` or `~/.local/state/agent-credentials-broker-studio`), private to the user, with `drafts/SITE/NAME/recipe.json`. Writes take the store's `flock`, stage a file, and rename it into place relative to the opened directories ([ADR 6](../../../docs/architecture/0006-keep-guide-drafts-in-a-per-user-store-outside-checkouts.md)).
- `guide.Recipe` has `scrub.collect`, a list of `Collect` rules: a matcher, an optional attribute, and an optional pattern with one group.
- `testdata/guide-pages/` has `cases/scrub`, which holds each kind of value a scrub replaces or keeps, `cases/tokens`, a GitHub-like token list with a login, a user ID, token IDs and names, and an avatar, and `cases/shared`, which has the page's own capture listeners on the window.

Two older implementations are the sources to port from. Neither is merged; this change writes its own code:

- **The old studio, on `archive/guide-studio-classic`.** `internal/guidestudio/pick.js` serializes the rendered page, scrubs it in the page, collects rule values, offers an element's text and attributes for marking, and picks an element without the click reaching the page; `listen.js` registers the pick listeners at document start; `leaks.go` is the Go check; `rules.json` holds the GitHub rules; `snapshot.go` names and writes a page outside any recipe.
- **The capture tool on `feat/token-guide-capture`** (`tools/capture-pages.mjs`, `tools/scrub-pages.mjs`, `tools/capture-recipes/github-token.mjs`). What carries over is listed under "What the older capture tool gives".

## Goals / Non-Goals

**Goals:**

- Capture any page of the open site with one action, with nothing unscrubbed leaving the page's process and nothing written that the Go check refuses.
- A flow per site, in the store, that survives a quit and a removed checkout.
- Personal values that the author never types: marked on the page or collected by rules.
- The studio's GitHub rules, applied to every page of the site.
- A guide started on the open page, still signed in.

**Non-Goals:**

- Showing a capture, searching captures, and scrubbing earlier captures when a value is learned. Stage 6 adds them. Until then a capture is scrubbed with the values that the session knew when it was taken.
- Which steps or interruptions a page showed. Stage 8 adds that record; a capture of this stage decides nothing there.
- Site profiles and rules proposed from a marked value. Stage 13.
- Copies of captures in the clone. Stage 18.
- Moving `Run`, `Reload`, and start scripts behind the tag. Stage 5.

## Decisions

### Two pull requests under one change

1. **The capture engine.** Task groups 1 to 3: the page script, the check and the store, the session's values, and the actions, with page tests and Go tests. No control in the left column calls them yet. A reviewer reads what leaves the page and what reaches the disk on their own.
2. **Capturing in the studio.** Task groups 4 to 6: starting a guide in place, the work screen's tools, the home screen's sites, the documentation, the model, the markers, and the owner's demo.

The change is archived after the second pull request merges, as the first task of the next stage.

Alternative: one pull request. Lost: the scrub and the check are the parts where a fault leaks a personal value, and they should not be read beside the interface.

### The page script scrubs in the page; Go checks before every write

`internal/studio/page/` holds the scripts embedded in `internal/studio`:

- `listen.js` defines `guideStudioListen`, which registers capture-phase listeners on `window` for pointer, mouse, touch, click, and key events. They do nothing until a mark is in progress. The opener passes it as the guide's start script, so it runs in the guide's content world at each document's start, before any script of the page registers its own listeners.
- `capture.js` defines `guideStudioPage(input)`, which answers one call. It uses the matcher's text helpers and `decoded.js` to map matches in decoded text back to their original spans. The page and the Go writer compile the key vocabulary from `credential-key.txt`.

Both run only in the guide's content world, which the page's own scripts cannot read or call ([WKContentWorld](https://developer.apple.com/documentation/webkit/wkcontentworld)). The page sees no studio name, handler, or function.

**What a capture call does,** ported from the old studio's `pick.js`:

1. If the document is still loading, wait for `DOMContentLoaded`.
2. Collect the rules' values on this page (see "Personal values").
3. Serialize the page as rendered: a clone of the document with each control's live value, checked state, and selection written as attributes, no password value, and no `script`, `iframe`, `frame`, inline event handler, or studio outline.
4. Scrub text and attribute **values**, then the address and title. Names in the **actual DOM** are syntax: a token named `class` does not remove `class="guide-panel"`. Inside a field, even a string that looks exactly like a tag is data. An escaped delimiter still delimits a personal value. Replacing a login after `%2F` leaves the encoded slash intact. A run of whitespace or plus signs between words matches a collected name.
5. Return the scrubbed text, address, title, report, and values found by the rules. The title uses the first 80 source characters of the document title or first heading. The scrubber checks the full title and the prefix before replacing values, so a mask at the cutoff stays whole.

**The checks are additive.** WebKit and Go inspect each field as plain data in its original and decoded forms. Each view is checked for personal values, token forms, emails, and credential assignments. A structured interpretation can add findings, never cancel one. For example, parsing `Use <b> … Ada <ada@example.org>` as markup cannot hide the email, and the tag-shaped text `<fixturelogin>` still matches a known login. JSON string boundaries delimit assignments inside JSON. The page merges overlapping replacements against the original source spans.

**Which contexts identify a credential:** both implementations use the same case-insensitive key expression on literal and decoded names, including `account[token]` and `user.api_key`. They look in these places:

- Query and fragment parameters in URL attributes and the page address, including a URL encoded inside a return parameter. In prose, an HTTP(S) URL or a rooted path with a query or fragment supplies URL boundaries. A leading `#`, `?`, or `/` alone does not: `#DB_PASSWORD=ab#cd` is one assignment. A literal `<` in a prose URL does not end its value. A CSS `url(...)` or quoted `@import` ends at its own boundary; the next declaration stays intact.
- Plain `key=value` assignments. Comparison operators (`==`, `===`, `!=`, `!==`, `<=`, `>=`) and `=>` in source text are not assignments, regardless of the preceding delimiter. In a URL, even one enclosed in single or double quotes in prose, the first `=` separates a parameter from its value. The enclosing quote stays outside the URL. An unquoted value runs to whitespace or field end, including punctuation. WebKit and Go use the same ECMAScript whitespace class, including non-breaking spaces. A value starting with a quote runs through its matching close or, if unclosed, the field end. Adjacent non-whitespace residue is still sensitive. A credential edit takes precedence over an overlapping email, IP, or personal-value edit. Go accepts only an exact credential placeholder, optionally in matching quotes. This can remove adjacent punctuation in ambiguous prose.
- Hidden input values, `clipboard-copy` values, and attributes with credential names. Both checks match the whole attribute name, the name without `data-`, and its final hyphen- or underscore-delimited segment against the same credential vocabulary. This protects `data-delete-custom-scopes-csrf` and `data-fetch-nonce`, while `data-code-marker` preserves a diff line's `+` or `-`. A credential-named attribute always protects its own value. On a non-choice input, textarea, or button, that marker also protects the control value, just as a credential `name` or `id` does. A hidden input protects its value regardless of markers such as `data-csrf="true"`. Password values are omitted, including inputs observed switching from password to visible text.
- Choice controls keep their structure, option selection, and checked state. An ID such as `token_expiration` or a scope ID ending in `_key` does not identify the choice as secret. A marker on a select, option, checkbox, or radio protects opaque submitted values. The shared whole-value expression allows 1–8 ASCII digits, or 1–24 ASCII characters starting with a letter and continuing with letters, `_`, or `:`. Other nonempty values are opaque unless already masked. This keeps `30` and `admin:public_key`. Option labels remain readable except where they repeat a protected value or supply it because the option has no `value` attribute. A whole field name such as `name="sid"` still explicitly declares a credential payload. Known sensitive text is still scrubbed wherever it appears in values.
- Meta `content` identified by its name or property, including session and analytics metadata.
- JSON members, including duplicates and members inside arrays or objects. In a JSON object with a credential key in `name`, the sibling `value` is sensitive regardless of member order. Other objects in the array keep their own values. Decoded strings can contain a URL, JSON, or embedded HTML. A sensitive embedded field can cause its enclosing string to be replaced.
- The path segment immediately after `password_reset` or `reset_password`, case-insensitively, with either a hyphen or an underscore between the words. Other path segments have no general credential meaning.
- Bearer credentials in text, with or without `Authorization:`. The value uses the HTTP bearer token alphabet: letters, digits, `-._~+/`, and trailing `=`. The scheme and surrounding text stay intact.

**What reaches disk:** Go tokenizes the HTML and checks each value independently, without trusting a page report. It also checks the decoded flow fields, including the address, and checks the filename against its source path. A slash exposed by decoding ends a login. A literal `-` or `_` does not: `fixturelogin-site/settings` is a valid path when the known login is `fixturelogin`. Slugging does not turn that join into evidence of a leak. A finding refuses both files and reports its kind and original line without its value.

**Limits:** an unprefixed, previously unknown secret is detected by its context. Free text, an unrelated path, and a field with an unrecognized key provide no such signal. Known token forms, email addresses (including full-width `＠`), and marked or collected personal values are matched separately. Ordinary `<wbr>` is transparent; arbitrary element boundaries, opaque base64 or encrypted data, and new provider-specific token formats are not. Only IPv4 addresses are automatically replaced. Shadow content, scripts, frames, and templates are omitted from the page capture.

WebKit inserts `SCRUBBED` after an empty credential assignment so Go can accept that field. The report counts no replacement for the insertion: it removed no value. If a syntax highlighter puts the value in a sibling element, the report makes no claim about that sibling. A real inline event handler is removed with its attribute. In a displayed HTML or JSX example, only the handler value is masked.

The shared key list includes `auth`, `otp`, `passwd`, `pwd`, `privateKey`, `private_key`, `oauth_verifier`, and `SAMLResponse`. Object-member and name/value semantics apply to **JSON**. JavaScript object literals with unquoted or single-quoted keys are not parsed. Neither side executes expressions, expands CSS escapes into credentials, or reconstructs a header or tag split across different diff rows. An ordinary scope or expiry value is not assumed to be a secret just because of its control ID.

An unfinished tag is not itself a finding. When a decoded field ends inside a start tag, each side tries to complete the tag **for inspection only**. A trailing boolean attribute, slash, or unclosed attribute quote need not hide a credential control already present. An apostrophe inside an unquoted HTML value is literal. A tag that lacks the key or marker needed to identify an unknown value supplies no such evidence. The plain checks still apply to all available text. Shell redirection, comparison text, and ordinary partial source lines can therefore be saved.

HTML character references, percent encoding and JSON escapes, including Unicode escapes, can nest. WebKit allows up to eight decoding passes on a value and limits recursive inspection of embedded values. Go refuses a field that would need more than eight layers or more than 64 distinct decoded alternatives. Neither combines the interpretations of separate attributes or text nodes. Exceeding a bound refuses the capture; it never publishes a partially checked page.

The [capture review corpus](../../../testdata/captureprobes/corpus.jsonl) supplies the same examples to the hidden WebKit window and the raw Go writer. Leak rows specify what must disappear or when inspection must refuse. Clean rows specify which text, URL neighbors, and guide controls must survive.

Alternatives:

- **Scrub in Go**, as the older capture tool did in Node. Lost: the unscrubbed page would cross into the studio's process and, in that tool, onto the disk.
- **Trust the page's scrub and skip the Go check.** Lost: the provider supplies the DOM. The independent writer check can catch a value the page missed.

### Personal values belong to the session

`internal/studio` keeps the session's personal values in memory, for the life of the process, across opens and sites. Each has a kind, its text, a placeholder, and where it came from: marked or collected. None is written to a file or sent anywhere but to the page script in the guide's content world.

- **Placeholders.** A login becomes `login-placeholder`, then `login-placeholder-2`, in session order. If `KIND-placeholder` would itself match a credential key, the page and Go use the shared `label-placeholder` sequence instead. A collected `tokenname` can then replace a control name or JSON key without turning its ordinary value into a credential. Numbering by the rendered label prevents collisions across kinds. The report retains the original kind.
- **Kinds.** A marked value is a `login`, `name`, `org`, `id`, or `other`. A rule names its own kind.
- **One at a time.** Calls that can add values, a capture, a collect, and taking a mark, are serialized in Go. Go passes the page script the session's values and the next number of each kind, and the page script numbers the values that its rules find from there. Go then adds those values with exactly the placeholders that the capture used.
- **Values the studio refuses.** A value shorter than two characters, a token form, a value that equals a whole label of the site's host, such as `github` on `github.com`, which would scrub every address of the site, and a value that the session already has, in any case. A marked value that breaks one is refused with fixed text. The page script applies the same rules to the values that its rules find and leaves those values out, so a capture is never scrubbed with a value that Go then refuses.
- **Collected values.** Rules run on each document as it becomes active. A full navigation changes the address before the new document commits, and `goGuideNavigated` clears the page's revision then, so `Run` cannot read the page at that moment. The guide window gains one untagged extension point, `- (void)pageDocumentDidActivate`, which `activateDocument` calls after `goGuideDocument` has recorded the new revision, and which the base class implements as nothing. `StudioGuideWindow` overrides it to evaluate `window.guidePanel?.navigated()` in the left view, as it does on an address change. The column then calls `studio.page.collect`, which runs a collect call; the call waits for `DOMContentLoaded`. A same-document change bumps the revision and activates the document again, so it collects again. A collect whose page call fails answers the values as they were and shows no refusal. Each capture and each mark collects again, so a capture never misses a rule's value. A page off the site's origin, or no page, collects nothing.
- **Values apply on every site.** The owner decided on 2026-12-02 that every value of the session applies on every site: a name marked on `github.com` scrubs a capture of `bitbucket.org` too, and the Go check looks for it there. The one exception is a value that equals a whole label of the open site's host, such as a login `bitbucket` on `bitbucket.org`: scrubbing it would replace the site's own address, and checking for it would refuse every capture of the site. On that site alone, Go leaves it out of the page call and out of the check, and the page script applies the same rule with the open site's host labels. The column lists every value of the session on every site, and marks such a value "not used on this site".
- **Placeholders are checked.** Go knows the next number of each kind that it passed. A capture whose reply gives a new value a placeholder other than the one Go would assign is refused with "The page changed. Try again." and nothing is written.
- **Forget and ignore.** The author can forget a marked value, and ignore a collected value for the rest of the session, so that rules skip it. Captures already written keep its placeholder. A repository named `docs` or `settings` in GitHub's repository list is the case for ignoring: whole-word scrubbing would replace GitHub's own words.

The work screen lists marked values one by one, with their kind, text, placeholder, and **Forget**. Collected values are folded into one line with a count per kind, such as "collected: login 1, id 3, repository 40"; opening it lists each with **Ignore**. They are the author's own values in the studio's own view.

Alternative: values per open site, forgotten on **Back to Home**. Lost: the author would mark the login again after each open, and a draft opened after exploring would capture it unscrubbed until marked.

### Marking keeps the click from the page

**Mark a personal value** sends `studio.mark.start`, which starts a pick call on the page and answers at once. The column then sends `studio.mark.result` outside its one-action-at-a-time lock, so **Cancel**, **Capture this page**, and **Back to Home** stay available; it answers when the pick ends. The listeners of `listen.js` take every pointer, mouse, touch, and click event in the capture phase on `window`, stop it, and prevent its default, so neither the page's own listeners nor a link or a submit control receive it. Hovering outlines the element under the pointer with a box of the studio's, which the serializer removes. The click ends the pick, and Escape on the page, **Cancel** in the column, a navigation, or **Back to Home** cancels it. Go keeps the pending pick and ends it with `cancelled` on **Cancel**, when the work reports `Closed()`, and when a new document activates, whether or not WebKit completes the page call. A second **Mark a personal value** cancels the first. No lock of the values or the store is held while the pick waits for the click.

The element that a click picks is the control of a clicked label, the button or link around the clicked text, or the clicked element. The pick script keeps it in the content world until the author takes a value or cancels, and answers with where it holds a value: its shown text, a control's value, and its readable `alt`, `title`, `aria-label`, `href`, `src`, `value`, `content`, and `datetime`. Session attributes, password and hidden values, and session meta tags are not offered. Each source is scrubbed of token forms, email addresses, session values in a query, IPv4 addresses, and the session's values, which show as their placeholders. A source shorter than two characters or longer than 300 is left out.

The column shows each source, split into parts at spaces and at `/ · @ : , ( ) ? = & #`, for "Signed in as LOGIN · LOGIN/dotfiles" or an avatar's alt text `@LOGIN`. The page script splits each source into parts and answers both, so the column and the page agree on the parts. The author chooses the whole source or a part, and a kind, and presses **Take value**. `studio.mark.take` sends the source's index and the part's index, never text. The page script reads that part from the kept element as the element shows it, so the value reaches Go from the page and the column never sends it back. Go adds it to the session's values. A value that the session already has, or that is a placeholder, is refused with fixed text.

`listen.js` is the old studio's; the start script makes it the first listener on `window`. `cases/shared`, whose own capture listeners are on the window, proves that the page receives nothing.

Alternative: the author types the value. Lost: the requirement is that no value has to be typed, and a typed value can differ from the page's by case or by one character.

### The studio's own rules for a site it knows

`internal/studio/sites/github.com.json` holds the GitHub rules as `guide.Collect` rules, ported from the old studio's `rules.json`: the login from the `user-login` and `octolytics-actor-login` meta tags and avatars' `@LOGIN` alt texts; the user ID from `octolytics-actor-id` and avatar addresses; the name from the settings header; organizations from their links; token IDs from links, form actions, and element ids; token names and descriptions; and repositories in the token form's repository list. A test parses each rule with the recipe check's rules for `Collect`.

Owner demo, step 4: capture 001 on GitHub’s public-profile settings page retained the location and blog URL. The studio treats text inputs and textareas in that form as personal, including new fields. Name uses `name`, company uses `org`, and other editable text uses `other`. A whole-value rule masks the control even when its contents cannot become a session value. Fixed options are not collected; the email scrub still replaces personal email addresses in options. Numeric account, token, and repository IDs use `id`. The credential scrub still takes precedence for protected metadata.

The rules apply by site: to every page and capture of `github.com`, whether a site, a draft, or a guide is open. A written guide's own `scrub.collect` applies beside them. A new draft does not copy them. Stage 13 moves the rules into `guides/sites/github.json`, which every guide of the site uses; a copy in each draft would have to be found and removed then.

Alternative: copy the rules into a new draft, as the old studio did and as `design/guide-studio/requirements.md` worded it for this stage. Lost for the reason above, and a copied rule would make a draft's file differ from what the author made. The spec's requirement is renamed to say what it now does, and the second pull request updates requirements.md.

### What the older capture tool gives

The tool on `feat/token-guide-capture` captured GitHub's token pages in a separate WebKit browser, driven by a recipe of navigations and waits. Most of its scrub is an earlier version of the old studio's `pick.js`, which this change ports instead. Of the rest:

| Part of the tool | In this change |
| --- | --- |
| Token forms, email addresses with encoded `@`, session values, IPv4, value variants, and whole-word matching | Taken from `pick.js`, which has the same rules and adds session values in query strings |
| A refusal that names each file, line, and kind, and writes nothing | Kept, as the Go check |
| Writing all files at once through a staged directory | Kept as staging and a rename in the store |
| GitHub values from avatars, `alt="@LOGIN"`, organization links, token links, and the profile's name | Covered by the ported GitHub rules |
| Logins of other accounts from hovercard links and inline JSON `login` keys | Left out: a rule has no exception, and these would collect `github` and bots, whose scrub would break every address. A missed login is marked on the page; stage 13 proposes rules |
| Numeric placeholders such as `10000001` | Left out: stage 8's page key reduces text placeholders to their kind |
| A separate browser, a recipe that navigates, raw pages in a temporary directory, the scrub after the fact, and writing into `testdata/` | Left out: the author clicks in the guide window; raw pages never leave the page; fixtures wait for stage 14 |

### Captures and the flow in the store

A capture of the site `SITE` is written to `STUDIO/sites/SITE/NNN-NAME.html`, and its entry to `STUDIO/sites/SITE/captures.json`:

```json
{
  "captures": [
    {
      "number": 3,
      "file": "003-settings-personal-access-tokens.html",
      "address": "https://github.com/settings/personal-access-tokens",
      "title": "Fine-grained personal access tokens",
      "captured": "2026-12-02",
      "report": [
        { "kind": "login", "placeholder": "login-placeholder", "count": 23 },
        { "kind": "session", "placeholder": "SCRUBBED", "count": 41 }
      ]
    }
  ]
}
```

- `NNN` is one more than the highest number among the entries and the files of the directory, at least three digits, so a second capture of a page is a new file and an orphaned file is never replaced. `NAME` comes from the scrubbed address's path: its segments joined by hyphens, each all-digit segment as `id`, `home` for the root, at most 60 characters. A login in the path therefore reaches no file name.
- The report holds kinds, placeholders, and counts. It holds no value.
- The store's lock is held from the number to the entry. The capture is staged and linked in with `RENAME_EXCL`, then `captures.json` is staged and renamed over. A failure after the first step leaves a file that no entry lists; it is never listed and never replaced.
- Directories are made `0700` and files `0600`, as the store's requirement says.
- A capture is refused when the page is not on the open work's origin: "This page is not on the open site. Capture a page of the site." It is refused before any page call when no page is loaded.

The home screen lists each site that has a guide, a draft, or a capture, with its number of captures, and **Explore** on each site's row, which explores the root of the site as **Explore a site** does. So the author reaches a site's flow after a restart without typing its address. The work screen's **Flow** lists the open site's captures by number, title, date, and report.

Alternatives:

- **The flow's order from the files' names alone.** Lost: the report and the scrubbed address need a place, and stage 8 adds a record per capture.
- **Captures under the draft.** Lost: captures belong to the site, before any guide exists, and several guides of a site share them.

### Starting a guide on the open page

For an explored site, **Start a guide** in the work screen shows the proposed name and **Start guide**. `studio.draft.start` takes `name` and works only while a site is explored:

1. It checks the name as stage 2 does, and refuses a name in use.
2. It checks the draft's text with the session's values. A name that holds one is refused with the finding, and nothing is written.
3. It writes the draft as stage 2 does.
4. It turns the open work into the draft: it calls `Reload` on the open window with the draft's recipe as **Open** builds it, with the studio's test values. The page does not navigate, so the session stays signed in. The strip shows the draft's name and that it has no steps yet. `studio.work` answers the draft's kind and name from then on.

The home screen's **Explore a site** asks only for an address and keeps no proposal after the author leaves the site. The left column keeps a name that the author typed and did not confirm, per site, in the interface's memory, and shows it the next time that site is explored.

`studio.Window` gains `Run(body string, input []byte, done func([]byte, bool))` and `Reload(*guide.Recipe, guide.Values)`, which `webkit.GuideWindow` has.

Alternatives:

- **Close the site and open the draft on the root of its site**, as **Open** does. Lost: the author would sign in again and find the page again.
- **Keep the proposal on the home screen after leaving the site.** Lost: a guide starts from the site, which is open only in the work screen, and two places to start one is one too many.

### The work screen

From the top, for any open site, draft, or guide, the work screen of stage 3 gains, under **This page**:

1. **Capture this page** and **Mark a personal value**. While a capture runs, both are disabled. While a mark waits for its click, the section says "Click the value on the page. Escape or Cancel stops." with **Cancel**, and **Capture this page** stays available. After the click, it shows the sources and their parts as choices, the kind, **Take value**, and **Cancel**.
2. For an explored site, **Start a guide**, so that it stays near the top while the lists grow.
3. **Personal values**: the marked values, each with **Forget**, and one folded line of collected values by kind, each with **Ignore** when opened.
4. **Flow**, with the site's captures.

The outline follows. A capture's result shows in the message area: "Captured 003-settings-personal-access-tokens.html. Replaced login ×23, session values ×41." A refusal lists each finding, by kind and line, with a fixed next step for its kind: for a token form, "This page shows a token. Leave the page, or capture it once the token no longer shows."; for an email address or a personal value, "The scrub missed it. Mark it on the page if it is personal, or report the page." The line lets a report name the place without the value. The column calls `studio.page.collect` after each `guidePanel.navigated()` and redraws the values.

| Action | Body | Answer |
| --- | --- | --- |
| `studio.work` | none | as in stage 3, plus `captures`, the open site's flow, and `values`, the session's values |
| `studio.page.collect` | none | `values`; nothing is added when no page of the site is loaded |
| `studio.page.capture` | none | `capture`, the new entry; or `findings`, each kind and line, when the check refuses |
| `studio.mark.start` | none | `null`, once the pick is armed |
| `studio.mark.result` | none | when the pick ends: `sources`, each with where it is from, its scrubbed text, and its parts; or `cancelled` |
| `studio.mark.cancel` | none | `null` |
| `studio.mark.take` | `source`, `part` (an index, or none for the whole source), `kind` | `values` |
| `studio.values.forget` | `placeholder` | `values`; forgets a marked value, or ignores a collected one for the session |
| `studio.draft.start` | `name` | `null`; it now works only while a site is explored |

Each refusal is fixed text. A capture or a take whose page call fails, such as during a navigation, is refused with "The page changed. Try again."

### The stage is proven by tests and a demo

| Claim | Proof |
| --- | --- |
| The scrub replaces each kind, and keeps what is not personal. | Tagged page tests on `cases/scrub`: each kind and its count; the serializer drops scripts, frames, handlers, and the password's value, and keeps controls' live values. |
| The GitHub rules collect the login, the user ID, and each token's ID and name. | A tagged page test on `cases/tokens` with the studio's GitHub rules given for `guide.test`. A tagged wiring test: loading `cases/tokens` in the real studio window lists the values with no capture. |
| A mark keeps the click from the page. | A tagged page test on `cases/shared` and on a link of `cases/tokens`: `window.clicks` stays empty and the page does not navigate. |
| A part of a sentence, and an attribute only. | Tagged page tests: "Signed in as LOGIN · LOGIN/dotfiles" offers LOGIN as a part; an avatar offers its alt text. |
| The page finds nothing of the studio. | A tagged page test: after a capture and a mark, the page world has no `guideStudioPage`, `guideStudioListen`, or `window.webkit`. |
| Nothing unchecked is written. | Go tests with a fake window whose page reply holds a token in an attribute, an email address, or a personal value: nothing is written, and each finding is named by kind and line. |
| No value reaches a file. | A Go test: after captures whose reports name a marked and a collected value, no file of the store or of the clone holds either in any of its forms. |
| The flow. | Go tests: numbering, two captures of one page, an orphaned file, a login in the path, the order after a restart and in a second clone, refusal off the origin, file and directory modes. |
| The clone is untouched. | A Go test: `git status --porcelain --ignored` is the same before and after captures. |
| Values and placeholders. | Go tests: numbering across captures, concurrent calls, a host label refused, forgetting. |
| Starting in place. | Go tests: `Reload` with the draft's recipe, the work's kind after it, a name with a personal value refused. A tagged page test: a cookie set before the start is still set after it, and the address did not change. |
| The program wires it. | A tagged page test runs the real router and opener in a hidden studio window: a capture of `cases/scrub` reaches the store. |
| The interface. | Interface tests in Playwright's WebKit with stub routers. |
| The signed app holds none of it. | The signed-build test's markers gain `guideStudioPage` and `guideStudioListen`. |

**The owner's demo** follows `AGENTS.md`: it holds only what tests cannot prove. Every other check is run by an agent. It uses GitHub with the owner's account, creates no token, and types no personal value.

1. Run `go run -tags studio ./cmd/guide-studio`. Explore `https://github.com/` and sign in. *Needs the owner: a live sign-in with the owner's account and password manager.*
2. From the avatar menu, open **Settings**, then **Developer settings**, **Personal access tokens**, and **Fine-grained tokens**, and press **Capture this page** on the profile settings page and on the token list. Check that **Personal values** lists your login and user ID as collected. *Needs the owner: GitHub's current signed-in markup, which no fixture reproduces, decides whether the rules still match.*
3. Press **Mark a personal value** and click something personal that the list lacks, such as your name in a heading or an organization's name; take it and name its kind. Check that the page did not react to the click. Capture the page again. *Needs the owner: GitHub's own scripts on a live page, and only the owner knows which values are personal.*
4. Open each capture of `STUDIO/sites/github.com/` in a code editor, and search for your login, your name, your email address, your organizations, and your tokens' names. Report what remains. *Needs the owner: only the owner can judge what on these pages is personal.*

### Architecture model

The studio container gains a component, `Page tools`: the page script in the guide's content world, which serializes, scrubs, and picks. Relationships: the studio column asks the page tools for a capture or a marked value; the page tools run in the hosted guide's page. The second pull request updates `docs/architecture/broker.c4`.

## Risks / Trade-offs

- **A page holds a personal value that no rule names and the author did not mark.** → It is written. The flow's report shows what was replaced, the owner's demo checks real pages, stage 6 shows captures and looks through earlier ones when a value is learned, and stage 13 proposes rules from marks.
- **A rule or a mark scrubs too much**, such as a repository named `docs`. → A value must be at least two characters and whole; a host label is refused; a marked value can be forgotten and a collected one ignored for later captures.
- **The serializer misses content outside the light DOM**, such as a shadow root. → It is left out of the capture, so nothing in it is written. The owner's demo shows whether GitHub's pages lose something that matters.
- **Collection races a navigation that changes the address before the content.** → Each capture and each mark collects again, so only the values list can lag.
- **The listeners of a page that registers capture listeners before the start script.** → The start script runs before any of the page's scripts.
- **The studio uses untagged studio parts of `app/webkit`.** → As before this change; stage 5 moves them.

## Migration Plan

None. The store gains `sites/`. Drafts are as stage 3 left them.

## Open Questions

None. The owner decided on 2026-12-02:

- **The GitHub rules apply by site** and are not copied into a draft until stage 13 moves them into the site's profile.
- **The repository-list rules stay.** The author ignores a collected value that is a false hit.
- **Personal values last for the whole studio run and apply on every site**, but for a label of the open site's host, as "Values apply on every site" says.
- **The left column shows the raw values**, unmasked, because they are the author's own values in the studio's own view.

## Candidate ADRs

- **A page is scrubbed inside the page's process, and every file is checked in Go before it is written, refused whole when a value remains.** Scrubbing in Go or after the fact lost, and every later stage that writes, from drafts to fixtures, follows it.

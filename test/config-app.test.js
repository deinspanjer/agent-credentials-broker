import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { extname, join } from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { webkit } from 'playwright-core';

// Interface tests load the embedded interface (app/ui, and the setup steps in
// app/setup) in Playwright's WebKit, the engine behind the app's WKWebView. A
// stub router stands in for Go; no test opens a store or reaches a daemon.
const ui = fileURLToPath(new URL('../app/ui/', import.meta.url));
const setup = fileURLToPath(new URL('../app/setup/', import.meta.url));
const origin = 'http://config-app.test';
const types = { '.html': 'text/html', '.css': 'text/css', '.js': 'text/javascript', '.svg': 'image/svg+xml', '.md': 'text/markdown' };

let browser;
test.before(async () => { browser = await webkit.launch(); });
test.after(() => browser.close());

async function openInterface(t) {
  const page = await browser.newPage();
  t.after(() => page.close());
  await page.route(`${origin}/**`, async route => {
    const name = new URL(route.request().url()).pathname.slice(1);
    const file = name.startsWith('setup/') ? join(setup, name.slice('setup/'.length)) : join(ui, name);
    try {
      await route.fulfill({ body: await readFile(file), contentType: types[extname(name)] });
    } catch {
      await route.fulfill({ status: 404 });
    }
  });
  return page;
}

const palette = page => page.evaluate(() => {
  const style = getComputedStyle(document.body);
  return { background: style.backgroundColor, text: style.color };
});

test('the interface follows the system appearance without a reload', async t => {
  const page = await openInterface(t);
  await page.emulateMedia({ colorScheme: 'light' });
  await page.goto(`${origin}/index.html`);
  await page.evaluate(() => { window.loaded = true; });
  assert.deepEqual(await palette(page), { background: 'rgb(246, 248, 247)', text: 'rgb(18, 48, 63)' });

  await page.emulateMedia({ colorScheme: 'dark' });
  assert.deepEqual(await palette(page), { background: 'rgb(13, 34, 48)', text: 'rgb(238, 243, 238)' });

  await page.emulateMedia({ colorScheme: 'light' });
  assert.deepEqual(await palette(page), { background: 'rgb(246, 248, 247)', text: 'rgb(18, 48, 63)' });
  assert.equal(await page.evaluate(() => window.loaded), true);
});

// A stub router answers the interface's actions in order; the last reply
// repeats. An action without replies fails as the Go router does. It records
// each action and its body.
async function stubRouter(page, replies) {
  await page.addInitScript(replies => {
    window.calls = [];
    window.bodies = [];
    window.webkit = { messageHandlers: { broker: { postMessage: async message => {
      const { action, body } = JSON.parse(message);
      window.calls.push(action);
      window.bodies.push([action, body]);
      const queue = replies[action];
      if (!queue) return JSON.stringify({ error: 'The app asked for an action that it does not have.' });
      return JSON.stringify(queue.length > 1 ? queue.shift() : queue[0]);
    } } } };
  }, replies);
}

const calls = page => page.evaluate(() => window.calls);
const bodies = (page, action) => page.evaluate(action => window.bodies.filter(([a]) => a === action).map(([, b]) => b), action);
const app = `${origin}/app.js`;
const show = (page, screen) => page.evaluate(([url, screen]) => import(url).then(m => m.show(screen)), [app, screen]);
const notice = page => page.locator('.note[role="status"]');
const lines = async page => (await notice(page).innerText()).split(/\n+/);
const startButton = page => page.getByRole('button', { name: 'Start' });

// A page whose router answers config.state as given, opened at index.html,
// which starts the app.
async function openApp(t, replies) {
  const page = await openInterface(t);
  await stubRouter(page, replies);
  await page.goto(`${origin}/index.html`);
  return page;
}

const keychain = { usable: true };
const unsigned = { usable: false, reason: "this build is not signed for the broker's Keychain access group" };
const report = (overrides = {}) => ({ keeper: '', onePassword: false, keychain, git: { path: '/usr/bin/git', version: '2.47.0' },
  gh: '/opt/homebrew/bin/gh', bkt: '', touchID: true, configExists: false, ...overrides });

// ---- Daemon starter (3.3) ----

const methods = { store: 'keychain', isle: 'keychain/agents', login: 'octo-dev', methods: ['touchid', 'password'], held: false };
const homeConfig = { exists: true, isles: ['keychain/agents'], logins: ['octo-dev'] };

for (const screen of ['unlock', 'home']) {
  const replies = { 'setup.methods': [{ result: methods }], 'config.state': [{ result: homeConfig }] };
  test(`with a harness starter and no daemon, the ${screen} screen says the harness starts it and offers no Start`, async t => {
    const page = await openApp(t, { ...replies, 'config.state': [{ result: { exists: false } }],
      'setup.begin': [{ result: report() }], 'daemon.state': [{ result: { running: false, starter: 'harness' } }] });
    await page.evaluate(() => { window.calls = []; });
    await show(page, screen);
    assert.equal(await notice(page).innerText(),
      'The broker is not running. Open the harness that you installed it in, such as OpenChamber, to start it.');
    assert.equal(await startButton(page).count(), 0);
    assert.equal((await calls(page))[0], 'daemon.state');
  });

  test(`with a launch-agent starter and no daemon, Start on the ${screen} screen starts it`, async t => {
    const page = await openApp(t, { ...replies, 'config.state': [{ result: { exists: false } }], 'setup.begin': [{ result: report() }],
      'daemon.state': [{ result: { running: false, starter: 'launch-agent' } }, { result: { running: true, starter: 'launch-agent' } }],
      'daemon.start': [{ result: { running: true, starter: 'launch-agent' } }],
      'daemon.status': [{ result: { state: 'locked', methods: [] } }] });
    await show(page, screen);
    assert.deepEqual(await lines(page), ['The broker is not running.', 'Start', 'Start runs the broker now and at each login.']);
    await startButton(page).click();
    await page.waitForFunction(() => window.calls.includes('daemon.start'));
    await notice(page).waitFor({ state: 'hidden' });
  });
}

test('a failed Start shows the fixed text and offers Start again', async t => {
  const page = await openApp(t, {
    'config.state': [{ result: { exists: false } }], 'setup.begin': [{ result: report() }], 'setup.methods': [{ result: methods }],
    'daemon.state': [{ result: { running: false, starter: 'launch-agent' } }],
    'daemon.start': [{ error: 'The broker did not start.' }],
  });
  await show(page, 'unlock');
  await startButton(page).click();
  await page.getByText('The broker did not start.').waitFor();
  assert.equal(await startButton(page).isEnabled(), true);
});

test('a running daemon needs no line, and an install without a starter says to reinstall', async t => {
  const page = await openApp(t, { 'config.state': [{ result: homeConfig }], 'setup.methods': [{ result: methods }],
    'daemon.state': [{ result: { running: true, starter: 'harness' } }, { result: { running: true, starter: 'harness' } },
      { result: { running: false, starter: '' } }],
    'daemon.status': [{ result: { state: 'locked', methods: [] } }] });
  await page.locator('[data-screen="home"]').waitFor();
  await show(page, 'unlock');
  assert.equal(await notice(page).isVisible(), false);
  await show(page, 'home');
  assert.equal(await notice(page).innerText(), 'The broker is not running. Install the broker again to record how it starts.');
  assert.equal(await startButton(page).count(), 0);
});

// ---- First screen (6) ----

test('without config.json the app opens on the Store step, and with one on the home screen', async t => {
  const first = await openApp(t, { 'config.state': [{ result: { exists: false } }], 'setup.begin': [{ result: report() }] });
  await first.locator('[data-screen="store"]').waitFor();
  assert.deepEqual(await calls(first), ['config.state', 'setup.begin']);

  const configured = await openApp(t, { 'config.state': [{ result: homeConfig }],
    'daemon.state': [{ result: { running: true, starter: 'harness' } }], 'daemon.status': [{ result: { state: 'locked', methods: [] } }] });
  await configured.locator('[data-screen="home"]').waitFor();
  assert.equal(await configured.locator('[data-screen="store"]').count(), 0);
  assert.equal((await calls(configured)).includes('setup.begin'), false);
});

// ---- Store step (4.1) ----

async function storeStep(t, detected, extra = {}) {
  const page = await openApp(t, { 'config.state': [{ result: { exists: false } }], 'setup.begin': [{ result: detected }], ...extra });
  await page.locator('[data-screen="store"]').waitFor();
  return page;
}

const row = (page, store) => page.locator(`[data-store="${store}"]`);
const rowText = async (page, store) => (await row(page, store).innerText()).split(/\n+/).map(s => s.trim()).filter(Boolean);
const primaryUse = page => page.evaluate(() =>
  [...document.querySelectorAll('[data-store]')].filter(r => r.querySelector('.btn.pri')).map(r => r.dataset.store));

test('a Mac with no password manager lists three rows, each with Use', async t => {
  const page = await storeStep(t, report());
  assert.deepEqual(await rowText(page, 'keeper'), ['Keeper', 'Link each time',
    'Unlocks with a One-Time Share link each time. Keeper Commander makes it one step.', 'Use', 'Set up']);
  assert.deepEqual(await rowText(page, 'onepassword'), ['1Password', 'Token each time',
    'Unlocks with a service account token each time.', 'Use']);
  assert.deepEqual(await rowText(page, 'keychain'), ['macOS Keychain', 'Built in', 'Use']);
  assert.deepEqual(await page.evaluate(() => [...document.querySelectorAll('[data-store]')].map(r => r.dataset.store)),
    ['keeper', 'onepassword', 'keychain']);
  // The Keychain is the one store that is ready without an each-time input.
  assert.deepEqual(await primaryUse(page), ['keychain']);
});

test('with Keeper Commander only, Keeper\'s Use is primary and the Keychain\'s is not', async t => {
  const page = await storeStep(t, report({ keeper: '/opt/homebrew/bin/keeper' }));
  assert.deepEqual(await rowText(page, 'keeper'), ['Keeper', 'One step on this Mac', 'Use']);
  assert.deepEqual(await primaryUse(page), ['keeper']);
});

test('with both one-step managers no Use is primary', async t => {
  const page = await storeStep(t, report({ keeper: '/opt/homebrew/bin/keeper', onePassword: true }));
  assert.deepEqual(await rowText(page, 'onepassword'), ['1Password', 'One step through the app', 'Use']);
  assert.deepEqual(await primaryUse(page), []);
});

test('an unavailable Keychain stays in the list with its reason and no action', async t => {
  const page = await storeStep(t, report({ keychain: unsigned }));
  assert.deepEqual(await rowText(page, 'keychain'), ['macOS Keychain', 'Unavailable',
    'This build is not signed for the broker\'s Keychain access group.']);
  assert.equal(await row(page, 'keychain').getByRole('button').count(), 0);
  assert.deepEqual(await primaryUse(page), []);
});

test('the closed disclosure lists what detection found', async t => {
  const page = await storeStep(t, report());
  const details = page.locator('details');
  assert.equal(await details.evaluate(d => d.open), false);
  await page.getByText('What was checked on this Mac').click();
  assert.deepEqual((await details.locator('.checked').innerText()).split(/\n+/), ['Git', '2.47.0, /usr/bin/git',
    'GitHub CLI', '/opt/homebrew/bin/gh', 'Bitbucket CLI', 'Not found. Only Bitbucket needs it.']);
});

test('Set up opens Keeper\'s steps, and Check again redraws the row', async t => {
  const page = await storeStep(t, report(), { 'setup.recheck': [{ result: report({ keeper: '/opt/homebrew/bin/keeper' }) }] });
  await row(page, 'keeper').getByRole('button', { name: 'Set up' }).click();
  const steps = row(page, 'keeper').locator('.md');
  await steps.locator('pre').first().waitFor();
  assert.equal(await steps.locator('pre').first().innerText(), 'brew install keeper-commander');
  assert.equal(await steps.locator('a').last().getAttribute('href'), 'https://docs.keeper.io/en/keeperpam/commander-cli/commander-installation-setup');
  await page.getByRole('button', { name: 'Check again' }).click();
  await page.getByText('One step on this Mac').waitFor();
  assert.equal(await row(page, 'keeper').locator('.md').count(), 0);
});

// ---- Ready check (4.2) ----

test('a refused 1Password connection names the cause, shows the steps, and offers the token each time', async t => {
  const declined = '1Password declined. Check its prompt and that Integrate with 1Password SDKs is on.';
  const page = await storeStep(t, report({ onePassword: true }), {
    'setup.store': [{ error: declined }, { result: { store: 'onepassword', oneStep: false } }],
  });
  await row(page, 'onepassword').getByRole('button', { name: 'Use' }).click();
  await page.getByLabel('1Password account').fill('EXAMPLE-ACCOUNT');
  await page.getByRole('button', { name: 'Connect' }).click();
  await page.getByRole('alert').filter({ hasText: declined }).waitFor();
  assert.equal(await row(page, 'onepassword').locator('.md h2').innerText(), 'Set up the 1Password app');
  assert.deepEqual(await bodies(page, 'setup.store'), [{ store: 'onepassword', account: 'EXAMPLE-ACCOUNT' }]);
  assert.equal(await page.locator('[data-screen="store"]').count(), 1);
  await page.getByRole('button', { name: 'Continue with a service account token each time' }).click();
  await page.locator('[data-screen="token"]').waitFor();
  assert.deepEqual(await bodies(page, 'setup.store'),
    [{ store: 'onepassword', account: 'EXAMPLE-ACCOUNT' }, { store: 'onepassword', eachTime: true }]);
});

test('a passed ready check continues to the Token step', async t => {
  const page = await storeStep(t, report({ keeper: '/opt/homebrew/bin/keeper' }), {
    'setup.store': [{ result: { store: 'keeper', oneStep: true, records: [{ uid: 'EXAMPLE-UID', title: 'EXAMPLE-RECORD', type: 'login' }] } }],
  });
  await row(page, 'keeper').getByRole('button', { name: 'Use' }).click();
  await page.locator('[data-screen="token"]').waitFor();
  assert.deepEqual(await bodies(page, 'setup.store'), [{ store: 'keeper' }]);
});

// ---- Markdown (4.3) ----

test('the Markdown renderer draws headings, lists, code blocks, and links as written', async t => {
  const page = await openInterface(t);
  await page.goto(`${origin}/index.html`);
  const html = await page.evaluate(url => import(url).then(m => {
    const box = document.createElement('div');
    box.append(m.render([
      '# Title', '', 'Some `code` and **bold**.', '',
      '1. EXAMPLE STEP', '', '   ```', '   EXAMPLE-COMMAND', '   ```', '',
      '2. Second', '', '- one', '- two', '',
      '```', '<b>not markup</b>', '```', '',
      '[Official docs](https://example.com/docs) and [no](javascript:alert(1))',
    ].join('\n')));
    return box.innerHTML;
  }), `${origin}/markdown.js`);
  assert.equal(html, [
    '<h2>Title</h2>',
    '<p>Some <code>code</code> and <strong>bold</strong>.</p>',
    '<ol><li><p>EXAMPLE STEP</p><pre><code>EXAMPLE-COMMAND</code></pre></li><li><p>Second</p></li></ol>',
    '<ul><li><p>one</p></li><li><p>two</p></li></ul>',
    '<pre><code>&lt;b&gt;not markup&lt;/b&gt;</code></pre>',
    '<p><a href="https://example.com/docs">Official docs</a> and [no](javascript:alert(1))</p>',
  ].join(''));
});

// ---- Token step (5.1) ----

async function tokenStep(t, detected, ready, extra = {}) {
  const page = await storeStep(t, detected, { 'setup.store': [{ result: ready }], 'setup.username': [{ result: {} }], ...extra });
  await row(page, ready.store).getByRole('button', { name: 'Use' }).click();
  if (ready.store === 'onepassword' && ready.oneStep) {
    await page.getByLabel('1Password account').fill('EXAMPLE-ACCOUNT');
    await page.getByRole('button', { name: 'Connect' }).click();
  }
  await page.locator('[data-screen="token"]').waitFor();
  return page;
}

const continueButton = page => page.getByRole('button', { name: 'Continue' });

test('the Keychain path takes the token and a new isle password twice, with Touch ID on', async t => {
  const page = await tokenStep(t, report(), { store: 'keychain', oneStep: false }, {
    'setup.save': [{ result: { isle: 'keychain/agents', login: 'octo-dev' } }], 'setup.methods': [{ result: methods }],
    'daemon.state': [{ result: { running: true, starter: 'harness' } }] });
  const touch = page.getByRole('button', { name: 'Unlock with Touch ID on this Mac' });
  assert.equal(await touch.getAttribute('aria-pressed'), 'true');
  assert.equal(await touch.isEnabled(), true);
  assert.equal(await page.getByText('Touch ID is not available now').count(), 0);
  assert.equal(await page.getByText('An isle is a set of credentials that unlock and lock together.').count(), 1);
  assert.equal(await continueButton(page).isEnabled(), false);
  await page.getByLabel('GitHub username').fill('octo-dev');
  await page.getByLabel('Token', { exact: true }).fill('github_pat_EXAMPLE');
  await page.getByLabel('Isle password', { exact: true }).fill('fixture-pw');
  assert.equal(await continueButton(page).isEnabled(), false);
  await page.getByLabel('Repeat the isle password').fill('fixture-pw');
  await continueButton(page).click();
  await page.locator('[data-screen="unlock"]').waitFor();
  assert.deepEqual(await bodies(page, 'setup.save'), [{ login: 'octo-dev', token: 'github_pat_EXAMPLE', password: 'fixture-pw',
    repeat: 'fixture-pw', touchID: true }]);
});

test('without Touch ID now, the option stays on and enabled with one line under it', async t => {
  const page = await tokenStep(t, report({ touchID: false }), { store: 'keychain', oneStep: false });
  const touch = page.getByRole('button', { name: 'Unlock with Touch ID on this Mac' });
  assert.equal(await touch.getAttribute('aria-pressed'), 'true');
  assert.equal(await touch.isEnabled(), true);
  assert.equal(await page.getByText('Touch ID is not available now. Until it is, macOS asks for the Mac login password or Apple Watch.').count(), 1);
});

test('the by-hand list links to GitHub\'s token page and names the settings', async t => {
  const page = await tokenStep(t, report(), { store: 'keychain', oneStep: false });
  await page.getByText('Create it by hand').click();
  assert.equal(await page.getByRole('link', { name: 'Open the GitHub token page' }).getAttribute('href'),
    'https://github.com/settings/personal-access-tokens/new');
  const text = await page.locator('details ol').innerText();
  for (const setting of ['All repositories', 'Contents', 'Issues', 'Pull requests', 'read and write']) assert.match(text, new RegExp(setting));
});

test('a failed save shows the fixed text and stays on the Token step', async t => {
  const page = await tokenStep(t, report(), { store: 'keychain', oneStep: false }, {
    'setup.save': [{ error: 'The two passwords differ.' }] });
  await page.getByLabel('GitHub username').fill('octo-dev');
  await page.getByLabel('Token', { exact: true }).fill('github_pat_EXAMPLE');
  await page.getByLabel('Isle password', { exact: true }).fill('a');
  await page.getByLabel('Repeat the isle password').fill('b');
  await continueButton(page).click();
  await page.getByRole('alert').filter({ hasText: 'The two passwords differ.' }).waitFor();
  assert.equal(await page.locator('[data-screen="token"]').count(), 1);
  for (const label of ['Token', 'Isle password', 'Repeat the isle password']) {
    assert.equal(await page.getByLabel(label, { exact: true }).inputValue(), '', `${label} kept its secret after the save ended`);
  }
});

test('Back on the Token step shows the Store step', async t => {
  const page = await tokenStep(t, report(), { store: 'keychain', oneStep: false }, { 'setup.recheck': [{ result: report() }] });
  await page.getByRole('button', { name: 'Back' }).click();
  await page.locator('[data-screen="store"]').waitFor();
});

test('a Keeper record and field show the location and the line about share links', async t => {
  const page = await tokenStep(t, report({ keeper: '/opt/homebrew/bin/keeper' }),
    { store: 'keeper', oneStep: true, records: [{ uid: 'EXAMPLE-UID', title: 'EXAMPLE-RECORD', type: 'login' }, { uid: 'OTHER-UID', title: 'Other', type: 'login' }] },
    { 'setup.keeperFields': [{ result: [{ kind: 'custom', type: 'secret', label: 'EXAMPLE LABEL', concealed: true }] }],
      'setup.save': [{ result: { isle: 'keeper/agents', login: 'octo-dev' } }], 'setup.methods': [{ result: { ...methods, store: 'keeper', methods: ['commander'] } }],
      'daemon.state': [{ result: { running: true, starter: 'harness' } }] });
  await page.getByLabel('GitHub username').fill('octo-dev');
  await page.getByLabel('Search records').fill('example');
  assert.equal(await page.locator('[data-level="Record"] .opt:visible').count(), 1);
  await page.getByRole('button', { name: /EXAMPLE-RECORD/ }).click();
  assert.equal(await continueButton(page).isEnabled(), false);
  await page.getByRole('button', { name: /EXAMPLE LABEL/ }).click();
  assert.equal(await page.locator('.saved .code').innerText(), 'EXAMPLE-RECORD › EXAMPLE LABEL');
  await page.getByText('A share link for this record exposes every field in it.').waitFor();
  assert.equal(await continueButton(page).isEnabled(), true);
  await continueButton(page).click();
  await page.locator('[data-screen="unlock"]').waitFor();
  assert.deepEqual(await bodies(page, 'setup.save'), [{ login: 'octo-dev', token: '', record: 'EXAMPLE-UID', field: { custom: 'EXAMPLE LABEL' } }]);
});

test('a held token can be saved as a new Keeper record', async t => {
  const page = await tokenStep(t, report({ keeper: '/opt/homebrew/bin/keeper' }), { store: 'keeper', oneStep: true, records: [] },
    { 'setup.save': [{ result: { isle: 'keeper/agents', login: 'octo-dev' } }], 'setup.methods': [{ result: { ...methods, methods: ['commander'] } }],
      'daemon.state': [{ result: { running: true, starter: 'harness' } }] });
  await page.getByLabel('GitHub username').fill('octo-dev');
  await page.getByLabel('Token to save').fill('github_pat_EXAMPLE');
  await page.getByRole('button', { name: /New record github-octo-dev/ }).click();
  await continueButton(page).click();
  await page.locator('[data-screen="unlock"]').waitFor();
  assert.deepEqual(await bodies(page, 'setup.save'), [{ login: 'octo-dev', token: 'github_pat_EXAMPLE', newRecord: true }]);
});

test('Keeper without Commander takes a typed label and its kind', async t => {
  const page = await tokenStep(t, report(), { store: 'keeper', oneStep: false });
  await page.getByLabel('GitHub username').fill('octo-dev');
  assert.equal(await continueButton(page).isEnabled(), false);
  await page.getByLabel('Field', { exact: true }).fill('EXAMPLE LABEL');
  assert.equal(await continueButton(page).isEnabled(), true);
  assert.equal(await page.getByText('A share link for this record exposes every field in it.').count(), 1);
  assert.equal(await page.locator('[data-level]').count(), 0);
});

test('1Password: a vault and no item keeps Continue disabled; a field enables it', async t => {
  const field = { VaultID: 'v1', ItemID: 'i1', SectionID: '', ID: 'credential', Title: 'credential', Section: '', Concealed: true };
  const page = await tokenStep(t, report({ onePassword: true }), { store: 'onepassword', oneStep: true, vaults: [{ ID: 'v1', Title: 'Agents' }] }, {
    'setup.onePasswordItems': [{ result: [{ VaultID: 'v1', ID: 'i1', Title: 'GitHub agent token', Category: 'ApiCredentials' }] }],
    'setup.onePasswordFields': [{ result: [field] }] });
  await page.getByLabel('GitHub username').fill('octo-dev');
  await page.getByRole('button', { name: /Agents/ }).click();
  await page.locator('[data-level="Item"]').waitFor();
  assert.equal(await continueButton(page).isEnabled(), false);
  await page.getByRole('button', { name: /GitHub agent token/ }).click();
  await page.getByRole('button', { name: /credential/ }).click();
  assert.equal(await page.locator('.saved .code').innerText(), 'Agents › GitHub agent token › credential');
  assert.equal(await continueButton(page).isEnabled(), true);
  assert.deepEqual(await bodies(page, 'setup.onePasswordFields'), [{ vault: 'v1', item: 'i1' }]);
});

test('1Password without the app lists the vaults that the service account token grants', async t => {
  const page = await tokenStep(t, report(), { store: 'onepassword', oneStep: false }, {
    'setup.serviceAccount': [{ result: [{ ID: 'v1', Title: 'EXAMPLE-VAULT' }] }] });
  const token = page.getByLabel('1Password service account token');
  await token.fill('ops_EXAMPLE');
  await page.getByRole('button', { name: 'List vaults' }).click();
  await page.getByRole('button', { name: /EXAMPLE-VAULT/ }).waitFor();
  assert.equal(await token.inputValue(), '');
  assert.deepEqual(await bodies(page, 'setup.serviceAccount'), [{ token: 'ops_EXAMPLE' }]);
});

// ---- Unlock step (5.4, 5.5) ----

const checked = { store: 'keychain', login: 'octo-dev', tokenExpires: '2027-01-31T00:00:00Z', expires: '2026-12-01T08:00:00Z' };

async function unlockStep(t, replies) {
  const page = await openApp(t, { 'config.state': [{ result: { exists: false } }], 'setup.begin': [{ result: report() }],
    'daemon.state': [{ result: { running: true, starter: 'harness' } }], ...replies });
  await page.locator('[data-screen="store"]').waitFor();
  await show(page, 'unlock');
  return page;
}

const finishButton = page => page.getByRole('button', { name: 'Finish' });

test('a successful unlock shows the store, account, expiry, and lock time, and enables Finish', async t => {
  const page = await unlockStep(t, { 'setup.methods': [{ result: methods }], 'setup.unlock': [{ result: checked }] });
  assert.equal(await finishButton(page).isEnabled(), false);
  await page.getByRole('button', { name: 'Unlock with Touch ID' }).click();
  const card = page.locator('.checks');
  await card.waitFor();
  const text = (await card.innerText()).split(/\n+/);
  assert.deepEqual(text.slice(0, 3), ['Token read from the Keychain', 'GitHub account: octo-dev', 'Token expires Jan 31, 2027']);
  assert.match(text[3], /^Locks at /);
  assert.equal(await finishButton(page).isEnabled(), true);
  assert.deepEqual(await bodies(page, 'setup.unlock'), [{ method: 'touchid' }]);
});

for (const [name, error] of [
  ['another account', 'This token belongs to a different GitHub account than the one you entered.'],
  ['a rejected token', 'GitHub rejected the token.'],
]) {
  test(`${name} shows the fixed text, keeps Finish disabled, and offers Back`, async t => {
    const page = await unlockStep(t, { 'setup.methods': [{ result: methods }], 'setup.unlock': [{ error }] });
    await page.getByRole('button', { name: 'Unlock with Touch ID' }).click();
    await page.getByRole('alert').filter({ hasText: error }).waitFor();
    assert.equal(await finishButton(page).isEnabled(), false);
    assert.equal(await page.getByRole('button', { name: 'Back' }).isEnabled(), true);
  });
}

test('the first service account unlock shows no input; after it fails the step asks for the token', async t => {
  const sa = { ...methods, store: 'onepassword', isle: 'onepassword/agents', methods: ['token'] };
  const page = await unlockStep(t, {
    'setup.methods': [{ result: { ...sa, held: true } }, { result: { ...sa, held: false } }],
    'setup.unlock': [{ error: '1Password could not read the configured references.' }, { result: { ...checked, store: 'onepassword' } }],
  });
  assert.equal(await page.locator('input').count(), 0);
  await page.getByRole('button', { name: 'Unlock with the service account token' }).click();
  await page.getByRole('alert').filter({ hasText: '1Password could not read' }).waitFor();
  const input = page.getByLabel('1Password service account token');
  await input.waitFor();
  await input.fill('ops_EXAMPLE');
  await page.getByRole('button', { name: 'Unlock', exact: true }).click();
  await page.getByText('Token read from 1Password').waitFor();
  assert.equal(await page.locator('input').count(), 0);
  assert.deepEqual(await bodies(page, 'setup.unlock'), [{ method: 'token' }, { method: 'token', input: 'ops_EXAMPLE' }]);
});

test('Keeper without Commander asks for a One-Time Share link', async t => {
  const page = await unlockStep(t, { 'setup.methods': [{ result: { ...methods, store: 'keeper', methods: ['share'] } }] });
  await page.getByLabel('Keeper One-Time Share link').waitFor();
});

// ---- Done and home screens (6.1) ----

async function doneScreen(t, extra = {}) {
  const page = await unlockStep(t, { 'setup.methods': [{ result: methods }], 'setup.unlock': [{ result: checked }],
    'setup.leave': [{ result: {} }], ...extra });
  await page.getByRole('button', { name: 'Unlock with Touch ID' }).click();
  await finishButton(page).click();
  await page.locator('[data-screen="done"]').waitFor();
  return page;
}

test('the done screen gives the check and lists the additions, each closed', async t => {
  const page = await doneScreen(t);
  assert.equal(await page.locator('h1').innerText(), 'Agents can use every octo-dev repository');
  assert.equal(await page.locator('.code').innerText(), 'git fetch');
  const additions = page.locator('.addition');
  assert.deepEqual(await additions.locator('[aria-expanded] .grow').allInnerTexts(), [
    'Limit credentials to specific projects', 'Sign agent commits', 'Add another isle',
    'Issues and pull requests in other owners’ repositories', 'Bitbucket Cloud', 'Work as a GitHub App bot',
    'Unlock when away from this Mac', 'Change the lock deadline']);
  assert.equal(await additions.locator('.body:visible').count(), 0);
  await page.getByRole('button', { name: 'Limit credentials to specific projects' }).click();
  assert.equal(await additions.locator('.body:visible').count(), 1);
  assert.match(await additions.locator('.body:visible').innerText(), /This token now serves every octo-dev repository/);
  assert.equal(await additions.locator('.body:visible button').innerText(), 'Choose projects');
  await page.getByRole('button', { name: 'Add another isle' }).click();
  assert.equal(await additions.locator('.body:visible').count(), 1);
  const isle = await additions.locator('.body:visible p').innerText();
  assert.equal(isle, 'A separate set of credentials that unlocks and locks on its own.');
  assert.deepEqual(await bodies(page, 'setup.leave'), [undefined]);
  assert.equal(await page.getByRole('button', { name: 'Go to the home screen' }).count(), 1);
  assert.equal(await page.getByRole('button', { name: 'Run setup again' }).count(), 1);
});

test('the home screen unlocks and locks each isle through its methods', async t => {
  const status = locked => ({ state: locked ? 'locked' : 'unlocked', methods: [
    { isle: 'keychain/agents', id: 'touchid', label: 'Touch ID', input: false, prompt: '' },
    { isle: 'keychain/agents', id: 'password', label: 'Keychain password', input: true, prompt: 'Isle password' }],
    ...(locked ? {} : { isles: [{ isle: 'keychain/agents', expires: '2999-01-01T08:00:00Z' }] }) });
  const page = await openApp(t, { 'config.state': [{ result: homeConfig }],
    'daemon.state': [{ result: { running: true, starter: 'harness' } }],
    'daemon.status': [{ result: status(true) }, { result: status(false) }, { result: status(true) }],
    'daemon.unlock': [{ result: { state: 'unlocked' } }], 'daemon.lock': [{ result: { state: 'locked' } }] });
  const isle = page.locator('[data-isle="keychain/agents"]');
  await isle.waitFor();
  assert.match(await isle.innerText(), /agents\s+Locked\s+macOS Keychain/);
  await isle.getByLabel('Isle password').fill('fixture-pw');
  await isle.getByRole('button', { name: 'Unlock with Keychain password' }).click();
  await page.getByText('Unlocked until').waitFor();
  assert.equal(await page.locator('input').inputValue(), '');
  await page.locator('[data-isle]').getByRole('button', { name: 'Lock' }).click();
  await page.locator('[data-isle]').getByText('Locked', { exact: true }).waitFor();
  assert.deepEqual(await bodies(page, 'daemon.unlock'), [{ isle: 'keychain/agents', method: 'password', input: 'fixture-pw' }]);
  assert.deepEqual(await bodies(page, 'daemon.lock'), [{ isle: 'keychain/agents' }]);
  assert.equal(await page.locator('.addition').count(), 8);
  assert.equal(await page.getByRole('button', { name: 'Run setup again' }).count(), 1);
});

test('with an invalid configuration the home screen shows each failure in place of the isles', async t => {
  const page = await openApp(t, { 'config.state': [{ result: { exists: true, failures: [
    { rule: 'unknown-setting', path: 'stores.keeper.isles.work.extra', text: 'config.json has an unknown setting' },
    { rule: 'lease-hours', path: 'leaseHours', text: 'leaseHours must be a whole number from 1 to 2562047' }] } }],
    'daemon.state': [{ result: { running: true, starter: 'harness' } }] });
  const list = page.getByRole('list', { name: 'Configuration failures' });
  await list.waitFor();
  assert.deepEqual(await list.locator('li').allInnerTexts(), [
    'stores.keeper.isles.work.extra config.json has an unknown setting',
    'leaseHours leaseHours must be a whole number from 1 to 2562047']);
  assert.equal(await page.locator('[data-isle]').count(), 0);
  assert.equal(await calls(page).then(c => c.includes('daemon.status')), false);
});

test('a failed local unlock on the home screen can be tried again', async t => {
  const status = { state: 'locked', methods: [{ isle: 'keychain/agents', id: 'touchid', label: 'Touch ID', input: false, prompt: '' }] };
  const page = await openApp(t, { 'config.state': [{ result: homeConfig }],
    'daemon.state': [{ result: { running: true, starter: 'harness' } }], 'daemon.status': [{ result: status }],
    'daemon.unlock': [{ error: 'Touch ID was cancelled.' }] });
  const unlock = page.getByRole('button', { name: 'Unlock with Touch ID' });
  await unlock.click();
  await page.getByRole('alert').filter({ hasText: 'Touch ID was cancelled.' }).waitFor();
  assert.equal(await unlock.isEnabled(), true);
});

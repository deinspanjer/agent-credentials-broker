import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { once } from 'node:events';
import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { after, before, test } from 'node:test';
import { chromium } from 'playwright-core';
import { parseGuestMessage } from '@openchamber/sdk/schemas';
import { discovery, suggestions } from '../panel/model.js';
import { configurationJSON } from '../panel/json.js';
import { configuration } from '../service/config.js';
import { service } from '../service/main.js';

const root = new URL('..', import.meta.url);
const work = JSON.parse(await readFile(new URL('../testdata/work/config.json', import.meta.url)));
let scratch, schema, browser, broker;
const path = '/fixture/config.json';
const scan = {
  outcome: 'scanned', keychain: false, onepassword: null,
  tools: {
    git: { path: '/usr/bin/git', location: 'standard' },
    keeper: { path: '/opt/homebrew/bin/keeper', location: 'standard' },
    gh: { path: '/usr/local/bin/gh', location: 'standard' },
    bkt: { path: '/fixture/bin/bkt', location: 'path' },
  },
  remotes: [{ host: 'github.com', repo: 'owner/project' }, { host: 'github.com', repo: 'someone-else/ignored' }],
};
before(async () => {
  scratch = await mkdtemp(join(tmpdir(), 'acb-panel-'));
  broker = join(scratch, 'agent-credentials-broker');
  execFileSync('go', ['build', '-o', broker, '.'], { cwd: root });
  schema = JSON.parse(execFileSync(broker, ['config-schema'], { env: { PATH: '/usr/bin:/bin' } }));
  execFileSync('bun', ['tools/build-config.mjs', scratch, 'test/panel-fixture.js'], { cwd: root });
  browser = await chromium.launch({ channel: 'chrome' });
});
after(async () => {
  await browser?.close();
  if (scratch) await rm(scratch, { recursive: true, force: true });
});

async function panel(t, { width = 360, initial, scans = scan, saveOutcome, config = work, lease } = {}) {
  const page = await browser.newPage({ viewport: { width, height: 720 } });
  const errors = [];
  page.setDefaultTimeout(4000);
  page.on('pageerror', error => errors.push(error.message));
  t.after(async () => {
    await page.close();
    assert.deepEqual(errors, []);
  });
  await page.addInitScript(fixture => { window.testFixture = fixture; }, {
    initial: { schema, path, digest: 'first-revision', outcome: 'loaded', config, ...initial },
    scans, saveOutcome, lease,
  });
  await page.goto(pathToFileURL(join(scratch, 'index.html')).href);
  await page.getByRole('heading', { name: 'Broker configuration' }).waitFor();
  await page.getByText('Checking config.json…').waitFor({ state: 'hidden' });
  return page;
}

const button = (page, name) => page.getByRole('button', { name, exact: true });
const back = page => button(page, 'Back to configuration').click();
const review = page => button(page, 'Review changes').click();
const visible = (page, text) => page.getByText(text, { exact: true }).first().waitFor();
const draftCalls = page => page.evaluate(() => window.configCalls.filter(([name]) => name === 'save' || name === 'check'));

async function realConfigService(t, initial) {
  const directory = await mkdtemp(join(scratch, 'service-'));
  const configPath = join(directory, 'config.json');
  await writeFile(configPath, initial, { mode: 0o600 });
  const config = configuration({ directory, home: directory, broker, search: '', toolDirs: [],
    systemApps: directory, systemGit: join(directory, 'git') });
  const server = service('fixture', action => {
    assert.equal(action, 'status');
    return { state: 'locked', methods: [] };
  }, config).listen(0, '127.0.0.1');
  await once(server, 'listening');
  t.after(async () => {
    server.closeAllConnections();
    await new Promise(resolve => server.close(resolve));
  });
  const base = `http://127.0.0.1:${server.address().port}`;
  return {
    configPath,
    call: async ({ path, method = 'GET', body }) => {
      const res = await fetch(base + path, { method, body, headers: { authorization: 'Bearer fixture' } });
      return { status: res.status, body: await res.text() };
    },
  };
}

test('production sandbox bridge checks and saves an App edit without rounding IDs or adding permissions', async t => {
  const fixture = await readFile(new URL('../testdata/github-app/config.json', import.meta.url), 'utf8');
  const original = fixture.replace('7654321', '9007199254740993').replace('"workflows": "write", ', '');
  const expected = configurationJSON(original);
  const { call, configPath } = await realConfigService(t, original);
  const build = join(scratch, 'production');
  await mkdir(build);
  execFileSync('bun', ['tools/build-config.mjs', build], { cwd: root });
  const page = await browser.newPage({ viewport: { width: 480, height: 720 } });
  const requests = [];
  const errors = [];
  t.after(async () => {
    await page.close();
    assert.deepEqual(errors, []);
  });
  page.setDefaultTimeout(5000);
  page.on('pageerror', error => errors.push(error.message));
  page.on('console', message => { if (message.type() === 'error') errors.push(message.text()); });
  const tokens = Object.fromEntries(`background elevated foreground muted subtle border hover selection focus primary
    mutedSurface elevatedForeground active selectionForeground primaryForeground primaryText successText warningText errorText
    infoText success warning error info font mono radius`.split(/\s+/).map(key => [key, '#222']));
  await page.exposeFunction('fixtureRelay', async raw => {
    const message = parseGuestMessage(raw);
    if (!message) {
      errors.push(`Invalid guest message: ${raw.type}`);
      return;
    }
    const envelope = { channel: message.channel, v: message.v };
    if (message.type === 'hello') return { ...envelope, type: 'ready', payload: {
      theme: { mode: 'light', tokens }, locale: 'en', directory: null, session: null, surface: 'panel',
      connection: { connected: true, account: '' }, settings: {}, item: null,
    } };
    if (message.type !== 'service-request') return;
    requests.push(message.payload);
    return { ...envelope, type: 'result', id: message.id, ok: true, payload: await call(message.payload) };
  });
  // No real network target or OpenChamber install; serve the real guest
  // assets to an opaque-origin frame and enforce the pinned SDK protocol.
  const origin = 'http://broker-panel.fixture';
  await page.route('**/*', async route => {
    const url = new URL(route.request().url());
    if (url.origin !== origin) return route.abort();
    if (url.pathname === '/') return route.fulfill({ contentType: 'text/html', body: `
      <script>
        addEventListener('message', async event => {
          if (event.source !== document.querySelector('iframe').contentWindow) return;
          const reply = await fixtureRelay(event.data);
          if (reply) event.source.postMessage(reply, '*');
        });
      </script>
      <iframe sandbox="allow-scripts" src="/index.html" style="width:100%;height:680px;border:0"></iframe>
    ` });
    if (/^\/(?:index\.html|config-[a-f0-9]{16}\.js)$/.test(url.pathname))
      return route.fulfill({ path: join(build, url.pathname.slice(1)) });
    return route.abort();
  });
  await page.goto(`${origin}/`);
  const frame = page.frameLocator('iframe');
  await button(frame, 'Edit githubApps').click();
  const installation = frame.getByLabel(/Installation ID/).first();
  assert.equal(await installation.inputValue(), '9007199254740993');
  await frame.getByLabel('App ID', { exact: false }).first().fill('9007199254740995');
  await frame.getByLabel(/Commit name/).fill('Fixture updated bot');
  await review(frame);
  await button(frame, 'Check draft').click();
  await visible(frame, 'The broker accepted the draft. Save it to apply the changes.');
  await button(frame, 'Save config.json').click();
  await visible(frame, 'Saved config.json.');
  expected.githubApps.bot.appId = 9007199254740995n;
  expected.githubApps.bot.commitIdentity.name = 'Fixture updated bot';
  const saved = await readFile(configPath, 'utf8');
  assert.deepEqual(configurationJSON(saved), expected);
  assert.match(saved, /"installationId": 9007199254740993,/);
  for (const route of ['/config/check', '/config/save']) {
    assert.equal(requests.filter(request => request.path === route).length, 1);
  }
  await button(frame, 'Edit githubApps').click();
  const permissions = frame.locator('[id="cfg·bot·permissionSets·default"]');
  await permissions.getByLabel('Workflows', { exact: true }).selectOption({ label: 'write' });
  await review(frame);
  await button(frame, 'Save config.json').click();
  await visible(frame, 'Saved config.json.');
  expected.githubApps.bot.permissionSets.default.workflows = 'write';
  assert.deepEqual(configurationJSON(await readFile(configPath, 'utf8')), expected);
});

test('service leaves duplicate draft keys for the real broker to reject', async t => {
  const original = '{"stores":{}}';
  const { configPath, call } = await realConfigService(t, original);
  const { digest } = JSON.parse((await call({ path: '/config' })).body);
  for (const operation of ['check', 'save']) {
    const draft = '{"stores":{},"leaseHours":4,"leaseHours":5}';
    const response = await call({ method: 'POST', path: `/config/${operation}`, body: JSON.stringify({ draft, digest }) });
    assert.equal(JSON.parse(response.body).rule, 'duplicate-key');
    assert.equal(await readFile(configPath, 'utf8'), original);
  }
});

async function noOverflow(page) {
  assert.equal(await page.evaluate(() => {
    const width = document.documentElement.clientWidth;
    return document.documentElement.scrollWidth <= width &&
      [...document.querySelectorAll('button,input,select,textarea')].filter(field => field.getClientRects().length).every(field => {
        const r = field.getBoundingClientRect();
        return r.left >= 0 && r.right <= width;
      });
  }), true);
}

test('fixture overview and generated editors fit both panel widths', async t => {
  for (const width of [360, 480]) {
    const page = await panel(t, { width, lease: { state: 'unlocked', isles: [{ isle: 'keeper/work', expires: '2030-02-01T10:00:00Z' }] } });
    await visible(page, 'Your GitHub account');
    await visible(page, 'githubIdentity');
    await visible(page, 'Keeper');
    await visible(page, 'work');
    await visible(page, 'personal');
    await page.getByText(/Unlocked until/).waitFor();
    await noOverflow(page);
    await button(page, 'Edit keeper/work').click();
    await page.getByLabel('Isle name').waitFor();
    await noOverflow(page);
    await back(page);
    for (const route of ['githubIdentity', 'githubIdentities', 'githubUpstream', 'githubApps', 'bitbucketGit', 'bitbucketRead', 'signing', 'tools', 'leaseHours']) {
      await button(page, `Edit ${route}`).click();
      await noOverflow(page);
      if (route === 'githubApps') {
        await button(page, 'Add entry').first().click();
        await page.getByLabel(/Installation ID/).waitFor();
        await noOverflow(page);
      }
      if (route === 'bitbucketRead') await page.getByLabel(/Account email/).waitFor();
      if (route === 'tools') await page.getByLabel('GitHub CLI path').waitFor();
      await back(page);
    }
  }
});

test('first run orders store and tool hints without making an unsigned or planned store editable', async t => {
  const page = await panel(t, { initial: { outcome: 'missing', config: undefined, digest: null } });
  await visible(page, 'No config.json found. The panel creates the file when you save the first isle.');
  await visible(page, 'Keeper Commander found at /opt/homebrew/bin/keeper.');
  assert.deepEqual(await page.locator('h2').allTextContents(), ['On every Mac', 'Found on this Mac', 'Other options']);
  await visible(page, 'Needs the signed build.');
  await visible(page, 'Not available in this build.');
  assert.equal(await button(page, 'Add isle: macOS Keychain').count(), 0);
  assert.equal(await button(page, 'Add isle: KeePass').count(), 0);
  await button(page, 'Set tools.bkt to /fixture/bin/bkt').click();
  await review(page);
  await visible(page, 'tools');
  assert.match(await page.locator('pre').last().textContent(), /\/fixture\/bin\/bkt/);
  await noOverflow(page);

  const installed = { ...scan, keychain: true, onepassword: '/Applications/1Password.app',
    tools: { ...scan.tools, keeper: { location: 'missing' } } };
  const groups = discovery(schema, installed);
  assert.equal(groups[0][1].find(entry => entry.key === 'keychain').add, true);
  assert.match(groups[1][1].find(entry => entry.key === 'onepassword').detail, /Integrate with other apps/);
  assert.match(groups[2][1].find(entry => entry.key === 'keeper').detail, /One-Time Share/);
  assert.match(discovery(schema, scan)[2][1].find(entry => entry.key === 'onepassword').detail, /service account token/);
});

test('an unseen store renders and saves an isle from the fragment alone', async t => {
  const extended = structuredClone(schema);
  const fixtureType = structuredClone(schema.properties.stores.properties.keeper);
  fixtureType.title = 'Fixture store';
  const isle = fixtureType.properties.isles.additionalProperties;
  isle.properties.record = { title: 'Fixture locator', description: 'Name of the fixture entry.', type: 'string', 'x-locator': true };
  extended.properties.stores.properties.fixture = fixtureType;
  const page = await panel(t, { initial: { schema: extended, outcome: 'missing', config: undefined, digest: null } });
  await button(page, 'Add isle: Fixture store').click();
  await page.getByLabel('Isle name').fill('custom');
  await page.getByLabel('Isle name').press('Tab');
  await page.getByLabel('Fixture locator').fill('Fixture record');
  await button(page, 'Add mapping').click();
  const key = page.getByLabel('Credential name');
  await key.fill('github.new');
  await key.press('Tab');
  const input = page.locator('[id="cfg·fields·github.new"]');
  await input.fill('Fixture label');
  await review(page);
  await visible(page, 'Renew fixture/custom in Work Status after you save.');
  assert.deepEqual(await draftCalls(page), []);
  await button(page, 'Save config.json').click();
  await visible(page, 'Renew fixture/custom in Work Status.');
  assert.deepEqual((await draftCalls(page))[0], ['save', {
    stores: { fixture: { isles: { custom: { record: 'Fixture record', fields: { 'github.new': 'Fixture label' } } } } },
  }, null]);
});

test('a first Keeper isle keeps its record and exact mapping and offers it immediately to upstream', async t => {
  const page = await panel(t, { initial: { outcome: 'missing', config: undefined, digest: null } });
  await button(page, 'Add isle: Keeper').click();
  await page.getByLabel('Isle name').fill('work');
  await page.getByLabel('Isle name').press('Tab');
  await page.getByLabel('Record UID').fill('Fixture record UID');
  await button(page, 'Add mapping').click();
  const key = page.getByLabel('Credential name');
  await key.fill('work.github');
  await key.press('Tab');
  await page.locator('[id="cfg·fields·work.github"]').fill('Placeholder work token');
  await back(page);
  await button(page, 'Edit githubUpstream').click();
  const picker = page.locator('[id="cfg·credential"]');
  await picker.locator('option[value="work.github"]').waitFor({ state: 'attached' });
  assert.equal(await picker.locator('option[value="work.github"]').isDisabled(), false);
  await review(page);
  await button(page, 'Check draft').click();
  const [[, draft]] = await draftCalls(page);
  assert.deepEqual(draft.stores.keeper.isles.work, {
    record: 'Fixture record UID', fields: { 'work.github': 'Placeholder work token' },
  });
});

test('the form uses draft mappings and disables cross-provider or signing reuse', async t => {
  const page = await panel(t);
  await button(page, 'Edit keeper/work').click();
  await button(page, 'Add mapping').click();
  const added = page.getByLabel('Credential name').last();
  await added.fill('new-credential');
  await added.press('Tab');
  await page.locator('[id="cfg·fields·new-credential"]').fill('New label');
  await back(page);
  await button(page, 'Edit githubIdentities').click();
  const picker = page.locator('[id="cfg·work·credential"]');
  assert.equal(await picker.locator('option[value="work.bitbucket"]').isDisabled(), true);
  assert.equal(await picker.locator('option[value="git.signing"]').isDisabled(), true);
  assert.equal(await picker.locator('option[value="new-credential"]').isDisabled(), false);
  assert.match(await picker.locator('option[value="new-credential"]').textContent(), /keeper\/work/);
  await page.getByText(/GitHub and Bitbucket routes cannot share a credential/).first().waitFor();
  await picker.selectOption('new-credential');
  await review(page);
  await button(page, 'Check draft').click();
  assert.equal((await draftCalls(page))[0][1].githubIdentities.work.credential, 'new-credential');
});

test('locator inputs retain spaces but never send secret-shaped values', async t => {
  const page = await panel(t);
  await button(page, 'Edit keeper/work').click();
  const locator = page.locator('[id="cfg·fields·work.github"]');
  await locator.fill('Fixture corrected ');
  await visible(page, 'This label ends with a space. Keeper matches labels exactly.');
  for (const [value, hint] of [
    ['ghp_fixture-not-a-secret', /form of a GitHub token/],
    ['ops_fixture-not-a-secret', /form of a 1Password service account token/],
    ['-----BEGIN PRIVATE KEY-----fixture', /form of a private key/],
    ['https://keepersecurity.com/vault/share/#fixture', /form of a Keeper One-Time Share link/],
    ['ATATT3xFfSyntheticFixtureOnly', /form of a Bitbucket credential/],
    [Buffer.from('reader@example.test:fixture-only').toString('base64'), /form of a Bitbucket credential/],
  ]) {
    await locator.fill(value);
    await page.getByText(hint).waitFor();
    assert.equal(await locator.inputValue(), 'Fixture corrected ');
  }
  await review(page);
  await visible(page, 'Renew keeper/work in Work Status after you save.');
  const values = await page.locator('pre').allTextContents();
  assert.ok(values.includes(JSON.stringify(work.stores.keeper.isles.work.fields['work.github'])));
  assert.ok(values.includes('"Fixture corrected "'));
  assert.deepEqual(await draftCalls(page), []);
  await button(page, 'Save config.json').click();
  const calls = await draftCalls(page);
  assert.equal(calls[0][1].stores.keeper.isles.work.fields['work.github'], 'Fixture corrected ');
  assert.doesNotMatch(JSON.stringify(calls), /fixture-not-a-secret|PRIVATE KEY-----|\/vault\/share\/|ATATT3xFfSyntheticFixtureOnly/);
  assert.equal(JSON.stringify(calls).includes(Buffer.from('reader@example.test:fixture-only').toString('base64')), false);
});

test('repository suggestions add no grant until individually accepted, and route-only changes name no isle', async t => {
  assert.deepEqual(suggestions(work, 'githubIdentity', []), []);
  const page = await panel(t);
  await button(page, 'Edit githubIdentity').click();
  await page.getByText('owner/project', { exact: true }).first().waitFor();
  assert.equal(await page.getByText('someone-else/ignored', { exact: true }).count(), 0);
  assert.deepEqual(await draftCalls(page), []);
  await button(page, 'Add to githubIdentity.gitCredentialRepositories: owner/project').click();
  await review(page);
  assert.deepEqual(await draftCalls(page), []);
  await visible(page, 'githubIdentity.gitCredentialRepositories');
  assert.match((await page.locator('pre').last().textContent()), /owner\/project/);
  assert.equal(await page.getByText(/Renew .* in Work Status/).count(), 0);
  await button(page, 'Save config.json').click();
  await visible(page, 'Saved config.json.');
  const config = (await draftCalls(page))[0][1];
  assert.ok(config.githubIdentity.gitCredentialRepositories.includes('owner/project'));
  assert.deepEqual(config.githubIdentity.gitRepositories, work.githubIdentity.gitRepositories);
});

test('rejected route draft shows fixed diagnostic, both conflicting routes and the rule-directed editor', async t => {
  const config = structuredClone(work);
  config.githubUpstream = { credential: config.githubIdentity.credential };
  const diagnostic = 'a credential name cannot be shared between these routes or signing roles';
  const page = await panel(t, { config, saveOutcome: { outcome: 'rejected', rule: 'credential-role-conflict', diagnostic } });
  await button(page, 'Edit leaseHours').click();
  await page.getByLabel('Lease length in hours').fill('4');
  await review(page);
  await button(page, 'Save config.json').click();
  await visible(page, 'The broker rejected the draft. config.json is unchanged.');
  await visible(page, diagnostic);
  assert.match(await page.getByRole('alert').textContent(), /githubUpstream\.credential.*githubIdentity\.credential/);
  await button(page, 'Edit GitHub upstream contributions').click();
  await page.getByLabel(/Credential/).waitFor();
  await page.getByText(diagnostic, { exact: true }).waitFor();
  await page.getByText('1 unsaved change').waitFor();
});

test('an external edit is not overwritten and reload explicitly discards the draft', async t => {
  const page = await panel(t, { saveOutcome: { outcome: 'changed' } });
  await button(page, 'Edit leaseHours').click();
  await page.getByLabel('Lease length in hours').fill('4');
  await review(page);
  await button(page, 'Save config.json').click();
  await visible(page, 'config.json changed outside this panel. Saving would overwrite that change.');
  await visible(page, '1 unsaved change');
  await button(page, 'Load the file and discard the draft').click();
  await visible(page, '0 unsaved changes');
});

test('an invalid file reveals no settings and can be replaced with an explicitly reviewed draft', async t => {
  const page = await panel(t, { initial: { config: undefined, outcome: 'invalid', diagnostic: 'config.json has an unknown setting' } });
  await visible(page, `The broker rejected config.json at ${path}.`);
  await visible(page, 'config.json has an unknown setting');
  assert.equal(await button(page, 'Edit githubIdentity').count(), 0);
  await button(page, 'Check again').click();
  await visible(page, `The broker rejected config.json at ${path}.`);
  await button(page, 'Replace with a new configuration').click();
  await button(page, 'Add isle: Keeper').click();
  assert.deepEqual(await draftCalls(page), []);
});

test('no answer keeps the draft and lets the user copy it or reopen review', async t => {
  const page = await panel(t, { saveOutcome: { outcome: 'unavailable' } });
  await button(page, 'Edit leaseHours').click();
  await page.getByLabel('Lease length in hours').fill('4');
  await review(page);
  await button(page, 'Save config.json').click();
  await visible(page, 'The broker did not answer. The draft is still in this panel.');
  await button(page, 'Copy the draft as JSON').click();
  assert.equal(await page.evaluate(() => window.copiedDraft.leaseHours), 4);
  await button(page, 'Try again').click();
  assert.equal((await draftCalls(page)).length, 1);
  await page.getByText('Checking config.json…').waitFor({ state: 'hidden' });
  assert.equal(await button(page, 'Save config.json').isEnabled(), true);
});

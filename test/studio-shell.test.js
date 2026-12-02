import assert from 'node:assert/strict';
import { mkdir, readFile } from 'node:fs/promises';
import { extname, isAbsolute, join } from 'node:path';
import test from 'node:test';
import { webkit } from 'playwright-core';

const ui = new URL('../cmd/guide-studio/ui/', import.meta.url);
const origin = 'http://guide-studio.test';
const types = { '.html': 'text/html', '.css': 'text/css', '.js': 'text/javascript' };
const clone = '/fixture/clone & <worktree>';
const guide = {
  name: 'example-token', title: 'Example API token', service: 'example', site: 'example.com',
  version: 7, stepCount: 3,
};
const draft = { name: 'example-new-token', site: 'example.com', stepCount: 0 };
const home = { clone, guides: [guide], drafts: [], sites: ['example.com'] };
const homeWithDraft = { ...home, drafts: [draft] };
const guideOutline = {
  title: guide.title, name: guide.name, site: guide.site, service: guide.service, version: guide.version,
  interruptions: ['Sign in'], steps: ['Choose a name', 'Set access', 'Copy the token'],
};

let browser;
test.before(async () => { browser = await webkit.launch(); });
test.after(() => browser.close());

async function openStudio(t, replies = {}, requests = []) {
  const page = await browser.newPage({ viewport: { width: 920, height: 700 } });
  t.after(() => page.close());
  page.on('request', request => requests.push(new URL(request.url()).origin));
  await page.route('**/*', async route => {
    const url = new URL(route.request().url());
    if (url.origin !== origin) return route.abort();
    try {
      await route.fulfill({
        body: await readFile(new URL(url.pathname.slice(1), ui)),
        contentType: types[extname(url.pathname)],
      });
    } catch {
      await route.fulfill({ status: 404 });
    }
  });
  await page.addInitScript(replies => {
    window.studioActions = [];
    window.webkit = { messageHandlers: { broker: { postMessage: async message => {
      const request = JSON.parse(message);
      window.studioActions.push(request);
      const answer = replies[request.action];
      const reply = Array.isArray(answer) ? answer.shift() : answer;
      if (!reply) throw Error(`Unexpected action: ${request.action}`);
      return JSON.stringify(reply);
    } } } };
  }, { 'studio.state': { result: home }, ...replies });
  await page.goto(`${origin}/index.html`);
  return page;
}

test('the home screen names the clone from the state action', async t => {
  const page = await openStudio(t);
  await page.getByRole('heading', { name: 'Guide studio' }).waitFor();
  const path = page.getByText(clone, { exact: true });
  await path.waitFor();
  assert.equal(await path.textContent(), clone);
});

test('a refusal from the state action appears on the home screen', async t => {
  const error = 'The studio could not read the clone.';
  const page = await openStudio(t, { 'studio.state': { error } });
  const alert = page.getByRole('alert');
  await alert.waitFor();
  assert.equal(await alert.textContent(), error);
});

test('the home screen loads no resources from another origin', async t => {
  const requests = [];
  const page = await openStudio(t, {}, requests);
  await page.getByText(clone, { exact: true }).waitFor();
  assert.deepEqual([...new Set(requests)], [origin]);
});

test('the home screen lists guides and drafts, and only opens readable rows', async t => {
  const guideProblem = 'This guide does not pass the recipe check.';
  const draftProblem = 'This draft cannot be read.';
  const page = await openStudio(t, {
    'studio.state': { result: {
      ...homeWithDraft,
      guides: [guide, { name: 'broken-guide', problem: guideProblem }],
      drafts: [draft, { name: 'broken-draft', site: 'other.test', problem: draftProblem }],
    } },
  });
  const rows = page.getByRole('region', { name: 'Guides' }).getByRole('listitem');
  await rows.first().waitFor();
  assert.match(await rows.filter({ hasText: guide.title }).innerText(), /example · Version 7 · 3 steps/);
  assert.match(await rows.filter({ hasText: draft.name }).innerText(), /example\.com · new · no steps yet/);
  for (const [name, problem] of [['broken-guide', guideProblem], ['broken-draft', draftProblem]]) {
    const row = rows.filter({ hasText: name });
    assert.equal(await row.getByRole('alert').textContent(), problem);
    assert.equal(await row.getByRole('button').count(), 0);
  }
  assert.deepEqual(await page.getByRole('region', { name: 'Sites' }).getByRole('listitem').allTextContents(), ['example.com']);
});

test('explore and draft start show refusals beside their fields and keep typed input', async t => {
  const addressError = 'The address must be an HTTPS address.';
  const nameError = "A guide's name has lowercase letters and digits, in parts joined by single hyphens.";
  const acceptedAddress = 'https://example.com/settings';
  const rejectedAddress = 'http://example.com/settings';
  const page = await openStudio(t, {
    'studio.explore': [{ error: addressError }, { result: { site: 'example.com', name: 'example-' } }],
    'studio.draft.start': [{ error: nameError }, { result: homeWithDraft }],
  });
  const address = page.getByRole('textbox', { name: 'HTTPS address' });
  const name = page.getByRole('textbox', { name: 'Guide name' });
  await address.fill(rejectedAddress);
  await page.getByRole('button', { name: 'Start a guide' }).click();
  const addressAlert = page.locator('form').filter({ has: address }).getByRole('alert');
  await addressAlert.waitFor();
  assert.equal(await addressAlert.textContent(), addressError);
  assert.equal(await address.inputValue(), rejectedAddress);
  assert.equal(await name.count(), 0);

  await address.fill(acceptedAddress);
  await page.getByRole('button', { name: 'Start a guide' }).click();
  await name.waitFor();
  assert.equal(await name.inputValue(), 'example-');
  assert.equal(await page.getByText('Site: example.com', { exact: true }).count(), 1);
  for (const field of [address, name]) {
    assert.equal(await field.getAttribute('autocapitalize'), 'off');
    assert.equal(await field.getAttribute('autocorrect'), 'off');
    assert.equal(await field.getAttribute('spellcheck'), 'false');
  }
  await name.fill('');
  await name.pressSequentially('token name');
  assert.equal(await name.inputValue(), 'token name');
  const start = page.getByRole('button', { name: 'Start draft' });
  await start.click();
  const nameAlert = page.locator('form').filter({ has: name }).getByRole('alert');
  await nameAlert.waitFor();
  assert.equal(await nameAlert.textContent(), nameError);
  assert.equal(await name.inputValue(), 'token name');

  await name.fill(draft.name);
  await start.click();
  await page.getByRole('button', { name: `Open ${draft.name}` }).waitFor();
  assert.equal(await address.inputValue(), '');
  assert.equal(await name.count(), 0);
  assert.deepEqual(await page.evaluate(() => window.studioActions), [
    { action: 'studio.state' },
    { action: 'studio.explore', body: { address: rejectedAddress } },
    { action: 'studio.explore', body: { address: acceptedAddress } },
    { action: 'studio.draft.start', body: { address: acceptedAddress, name: 'token name' } },
    { action: 'studio.draft.start', body: { address: acceptedAddress, name: draft.name } },
  ]);
});

test('a written guide opens its read-only outline without taking the typed address', async t => {
  const requests = [];
  const page = await openStudio(t, { 'studio.guide.open': { result: guideOutline } }, requests);
  const address = page.getByRole('textbox', { name: 'HTTPS address' });
  await address.fill('https://other.test/settings');
  await page.getByRole('button', { name: `Open ${guide.title}` }).click();
  await page.getByRole('heading', { name: guide.title }).waitFor();
  assert.equal(await page.getByText('example · Version 7', { exact: true }).count(), 1);
  assert.equal(await page.getByText('Site: example.com', { exact: true }).count(), 1);
  assert.deepEqual(await page.locator('ul li').allTextContents(), ['Sign in']);
  assert.deepEqual(await page.locator('ol li').allTextContents(), ['Choose a name', 'Set access', 'Copy the token']);
  await checkReadOnly(page);

  await page.getByRole('button', { name: 'Home' }).click();
  assert.equal(await address.inputValue(), 'https://other.test/settings');
  assert.deepEqual(await page.evaluate(() => window.studioActions), [
    { action: 'studio.state' }, { action: 'studio.guide.open', body: { name: guide.name } },
  ]);
  assert.deepEqual([...new Set(requests)], [origin]);
});

test('a new draft opens read only, without loading another origin', async t => {
  const requests = [];
  const page = await openStudio(t, {
    'studio.state': { result: homeWithDraft },
    'studio.draft.open': { result: { name: draft.name, site: draft.site, steps: [] } },
  }, requests);
  const open = page.getByRole('button', { name: `Open ${draft.name}` });
  await open.waitFor();
  const directory = process.env.STUDIO_SCREENSHOTS ?? '';
  if (isAbsolute(directory)) {
    await mkdir(directory, { recursive: true });
    await page.screenshot({ path: join(directory, 'home.png') });
  }

  await open.click();
  await page.getByRole('heading', { name: draft.name }).waitFor();
  assert.equal(await page.getByText('Site: example.com', { exact: true }).count(), 1);
  assert.equal(await page.getByText('No steps yet.', { exact: true }).count(), 1);
  await checkReadOnly(page);
  assert.deepEqual(await page.evaluate(() => window.studioActions), [
    { action: 'studio.state' }, { action: 'studio.draft.open', body: { name: draft.name, site: draft.site } },
  ]);
  assert.deepEqual([...new Set(requests)], [origin]);
  if (isAbsolute(directory)) await page.screenshot({ path: join(directory, 'draft.png') });
});

async function checkReadOnly(page) {
  assert.deepEqual(await page.getByRole('button').allTextContents(), ['Home']);
  assert.equal(await page.locator('input, select, textarea, [contenteditable], a[href]').count(), 0);
}

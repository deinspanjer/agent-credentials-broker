import assert from 'node:assert/strict';
import { mkdir } from 'node:fs/promises';
import { isAbsolute, join } from 'node:path';
import test from 'node:test';
import { webkit } from 'playwright-core';
import { studioOrigin, studioPage } from './studio-fixture.js';

const clone = '/fixture/clone & <worktree>';
const guide = {
  name: 'example-token', title: 'Example API token', service: 'example', site: 'example.com',
  version: 7, stepCount: 3,
};
const draft = { name: 'example-new-token', site: 'example.com', stepCount: 0 };
const home = { clone, guides: [guide], drafts: [], sites: ['example.com'] };
const homeWithDraft = { ...home, drafts: [draft] };

let browser;
test.before(async () => { browser = await webkit.launch(); });
test.after(() => browser.close());

function openStudio(t, replies = {}, requests = []) {
  return studioPage(t, browser, { width: 400, height: 600 }, 'index.html', {
    'studio.state': { result: home }, 'studio.work': { result: null }, ...replies,
  }, requests);
}

test('the home screen names the clone from the state action', async t => {
  const longPath = '/fixture/' + 'a'.repeat(120);
  const page = await openStudio(t, { 'studio.state': { result: { ...home, clone: longPath } } });
  await page.getByRole('heading', { name: 'Guide studio' }).waitFor();
  const path = page.getByText(longPath, { exact: true });
  await path.waitFor();
  const checkout = page.getByRole('region', { name: 'Broker checkout' });
  await checkout.getByText('The agent-credentials-broker checkout that the studio runs in. Written guides come from its guides/ folder. The studio writes nothing here. Drafts stay in your studio store.', { exact: true }).waitFor();
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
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
  assert.deepEqual([...new Set(requests)], [studioOrigin]);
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
    'studio.work': [{ result: null }, { result: { kind: 'site', site: 'example.com', address: acceptedAddress } }, { result: null }],
    'studio.work.close': { result: null },
    'studio.state': [{ result: home }, { result: homeWithDraft }],
    'studio.explore': [{ error: addressError }, { result: { site: 'example.com', name: 'example-' } }],
    'studio.draft.start': [{ error: nameError }, { result: homeWithDraft }],
  });
  const address = page.getByRole('textbox', { name: 'HTTPS address' });
  const name = page.getByRole('textbox', { name: 'Guide name' });
  await address.fill(rejectedAddress);
  await page.getByRole('button', { name: 'Explore' }).click();
  const addressAlert = page.locator('form').filter({ has: address }).getByRole('alert');
  await addressAlert.waitFor();
  assert.equal(await addressAlert.textContent(), addressError);
  assert.equal(await address.inputValue(), rejectedAddress);
  assert.equal(await name.count(), 0);

  await address.fill(acceptedAddress);
  await page.getByRole('button', { name: 'Explore' }).click();
  await name.waitFor();
  assert.equal(await name.inputValue(), 'example-');
  assert.equal(await page.getByText('Site: example.com', { exact: true }).count(), 1);
  assert.equal(await name.getAttribute('autocapitalize'), 'off');
  assert.equal(await name.getAttribute('autocorrect'), 'off');
  assert.equal(await name.getAttribute('spellcheck'), 'false');
  await name.fill('');
  await name.pressSequentially('token name');
  assert.equal(await name.inputValue(), 'token name');
  const start = page.getByRole('button', { name: 'Start draft' });
  await start.click();
  await page.getByRole('alert').filter({ hasText: nameError }).waitFor();
  assert.equal(await page.getByRole('alert').textContent(), nameError);
  assert.equal(await name.inputValue(), 'token name');

  await name.fill(draft.name);
  await start.click();
  await page.getByText(`Draft ${draft.name} saved. Go back to Home to open it.`).waitFor();
  assert.equal(await start.count(), 0);
  await page.getByRole('button', { name: 'Leave example.com and go back to Home' }).click();
  await page.getByRole('button', { name: `Open ${draft.name}` }).waitFor();
  assert.equal(await address.inputValue(), '');
  assert.equal(await name.count(), 0);
  assert.deepEqual(await page.evaluate(() => window.studioActions), [
    { action: 'studio.work' }, { action: 'studio.state' },
    { action: 'studio.explore', body: { address: rejectedAddress } },
    { action: 'studio.explore', body: { address: acceptedAddress } },
    { action: 'studio.work' },
    { action: 'studio.draft.start', body: { address: acceptedAddress, name: 'token name' } },
    { action: 'studio.draft.start', body: { address: acceptedAddress, name: draft.name } },
    { action: 'studio.work.close' }, { action: 'studio.work' }, { action: 'studio.state' },
  ]);
});

const site = 'example.com';
const address = 'https://example.com/settings';
const draftWork = { kind: 'draft', name: draft.name, site, address, steps: [] };
const guideWork = {
  kind: 'guide', name: 'example-token', title: 'Example API token', service: 'example', site, address,
  version: 7, interruptions: ['Sign in'], steps: ['Choose a name', 'Set access', 'Copy the token'],
};

function openPanel(t, replies, requests) {
  return studioPage(t, browser, { width: 400, height: 600 }, 'index.html', { 'studio.work': replies }, requests);
}

test('the panel shows a read-only outline for each kind of work', async t => {
  for (const work of [draftWork, guideWork, { kind: 'site', site, address }]) {
    await t.test(work.kind, async t => {
      const page = await openPanel(t, { result: work });
      await page.getByRole('heading', { name: work.title || work.name || site, exact: true }).waitFor();
      assert.equal(await page.getByText(`${work.kind === 'site' ? 'exploring' : work.kind} · ${site}`, { exact: true }).count(), 1);
      const thisPage = page.getByRole('region', { name: 'This page' });
      assert.equal(await thisPage.getByText(address, { exact: true }).count(), 1);
      const outline = page.getByRole('region', { name: 'Outline' });
      if (work.kind === 'guide') {
        assert.match(await outline.innerText(), /example · Version 7/);
        assert.deepEqual(await outline.locator('ul li').allTextContents(), guideWork.interruptions);
        assert.deepEqual(await outline.locator('ol li').allTextContents(), guideWork.steps);
      } else {
        assert.equal(await outline.getByText(work.kind === 'draft' ? 'No steps yet.' : 'No guide yet.', { exact: true }).count(), 1);
      }
      assert.equal(await outline.locator('button, input, select, textarea, [contenteditable], a[href]').count(), 0);
    });
  }
});

test('a page change refreshes the address from studio.work', async t => {
  const page = await openPanel(t, [{ result: { ...draftWork, address: '' } }, { result: draftWork }]);
  await page.getByRole('heading', { name: draftWork.name }).waitFor();
  const thisPage = page.getByRole('region', { name: 'This page' });
  assert.equal(await thisPage.getByText('Loading', { exact: true }).count(), 1);
  await page.evaluate(() => window.guidePanel.navigated());
  assert.equal(await thisPage.getByText(address, { exact: true }).count(), 1);
  assert.deepEqual(await page.evaluate(() => window.studioActions), [{ action: 'studio.work' }, { action: 'studio.work' }]);
});

test('a late reply from an earlier page cannot restore an old address', async t => {
  const page = await openPanel(t, { result: draftWork });
  await page.getByRole('heading', { name: draftWork.name }).waitFor();
  const latest = 'https://example.com/latest';
  await page.evaluate(async ({ draftWork, latest }) => {
    let answerFirst;
    const first = new Promise(resolve => { answerFirst = resolve; });
    let calls = 0;
    window.webkit.messageHandlers.broker.postMessage = async () => JSON.stringify({
      result: { ...draftWork, address: calls++ === 0 ? await first : latest },
    });
    const earlier = window.guidePanel.navigated();
    await window.guidePanel.navigated();
    answerFirst('https://example.com/earlier');
    await earlier;
  }, { draftWork, latest });
  assert.equal(await page.getByRole('region', { name: 'This page' }).getByText(latest, { exact: true }).count(), 1);
});

test('a refusal is visible above a long outline without losing the scroll position', async t => {
  const steps = Array.from({ length: 40 }, (_, index) => `Step ${index + 1}`);
  const error = 'The studio could not read the page.';
  const page = await openPanel(t, [{ result: { ...guideWork, steps } }, { error }]);
  const last = page.getByText('Step 40', { exact: true });
  await last.scrollIntoViewIfNeeded();
  const before = await page.evaluate(() => window.scrollY);
  const heading = await page.getByRole('heading', { name: guideWork.title }).boundingBox();
  assert.ok(heading.y + heading.height < 0, 'the panel heading must be above the viewport');

  await page.evaluate(() => window.guidePanel.navigated());
  const alert = page.getByRole('alert');
  assert.equal(await alert.textContent(), error);
  const bounds = await alert.boundingBox();
  assert.ok(bounds && bounds.y >= 0 && bounds.y + bounds.height <= 600, 'the refusal stays in the viewport');
  assert.ok(await page.evaluate(() => window.scrollY) >= before);
  assert.deepEqual(await page.locator('ol li').allTextContents(), steps);
  assert.equal(await page.getByRole('region', { name: 'This page' }).getByText(address, { exact: true }).count(), 1);
});

test('the panel requests nothing from another origin', async t => {
  const requests = [];
  const page = await openPanel(t, { result: draftWork }, requests);
  await page.getByRole('heading', { name: draftWork.name }).waitFor();
  assert.deepEqual([...new Set(requests)], [studioOrigin]);
});

test('Open changes screen; Back to Home restores the typed address and row focus', async t => {
  const error = 'A site is open. Go back to Home before you open another.';
  const page = await openStudio(t, {
    'studio.state': { result: homeWithDraft },
    'studio.draft.open': [{ error }, { result: null }],
    'studio.work': [{ result: null }, { result: draftWork }, { result: null }],
    'studio.work.close': { result: null },
  });
  const address = page.getByRole('textbox', { name: 'HTTPS address' });
  const open = page.getByRole('button', { name: `Open ${draft.name}` });
  await open.waitFor();
  const directory = process.env.STUDIO_SCREENSHOTS ?? '';
  if (isAbsolute(directory)) {
    await mkdir(directory, { recursive: true });
    await page.screenshot({ path: join(directory, 'home.png') });
  }
  await address.fill('https://other.test/typed');
  await open.click();
  const alert = page.getByRole('listitem').filter({ hasText: draft.name }).getByRole('alert');
  await alert.waitFor();
  assert.equal(await alert.textContent(), error);
  assert.equal(await address.inputValue(), 'https://other.test/typed');
  await open.click();
  const back = page.getByRole('button', { name: `Leave ${draft.name} and go back to Home` });
  await back.waitFor();
  assert.equal(await back.innerText(), 'Back to Home');
  assert.equal(await page.getByRole('button', { name: /^(Open|Explore|Close)\b/ }).count(), 0);
  assert.equal(await page.locator(':focus').textContent(), draft.name);
  assert.equal(await page.getByText("Going back to Home ends this page's session. Drafts are saved as you work.").count(), 1);
  await back.click();
  await open.waitFor();
  assert.equal(await address.inputValue(), 'https://other.test/typed');
  assert.ok(await open.evaluate(button => button === document.activeElement));
  assert.deepEqual(await page.evaluate(() => studioActions.map(r => r.action)), [
    'studio.work', 'studio.state', 'studio.draft.open', 'studio.draft.open',
    'studio.work', 'studio.work.close', 'studio.work', 'studio.state',
  ]);
});

test('a written guide opens by name and focus returns to its titled row', async t => {
  const page = await openStudio(t, {
    'studio.guide.open': { result: null },
    'studio.work': [{ result: null }, { result: guideWork }, { result: null }],
  });
  const row = page.getByRole('button', { name: `Open ${guide.title}` });
  await row.click();
  await page.getByRole('button', { name: `Leave ${guide.title} and go back to Home` }).waitFor();
  assert.deepEqual(await page.evaluate(() => studioActions.find(r => r.action === 'studio.guide.open')),
    { action: 'studio.guide.open', body: { name: guide.name } });
  await page.evaluate(() => guidePanel.closed());
  assert.ok(await row.evaluate(button => button === document.activeElement));
});

test('a native close keeps the proposal, focuses the address and refreshes Home once', async t => {
  const page = await openStudio(t, {
    'studio.work': [{ result: null }, { result: { kind: 'site', site, address } }, { result: null }, { result: null }],
    'studio.explore': { result: { site, name: 'example-' } },
    'studio.draft.start': { result: homeWithDraft },
  });
  const field = page.getByRole('textbox', { name: 'HTTPS address' });
  await field.fill(address);
  await page.getByRole('button', { name: 'Explore' }).click();
  await page.getByRole('heading', { name: 'Start a guide' }).waitFor();
  const name = page.getByRole('textbox', { name: 'Guide name' });
  await name.fill(draft.name);
  await page.evaluate(() => window.guidePanel.closed());
  await page.evaluate(() => window.guidePanel.closed());
  assert.ok(await field.evaluate(el => el === document.activeElement));
  assert.equal(await field.inputValue(), address);
  assert.equal(await name.inputValue(), draft.name);
  assert.equal(await page.evaluate(() => studioActions.filter(r => r.action === 'studio.state').length), 2);
  await page.getByRole('button', { name: 'Start draft' }).click();
  await page.getByRole('button', { name: `Open ${draft.name}` }).waitFor();
});

test('re-exploring preserves the unfinished guide name only on the same canonical site', async t => {
  const opened = { result: { kind: 'site', site, address } };
  const next = { result: { ...opened.result, address: 'HTTPS://EXAMPLE.COM:443/other' } };
  const other = { result: { ...opened.result, site: 'example.com:8443', address: 'https://example.com:8443/other' } };
  const proposed = { result: { site, name: 'example-' } };
  const page = await openStudio(t, {
    'studio.work': [{ result: null }, opened, { result: null }, next, { result: null }, other],
    'studio.explore': [proposed, proposed, { result: { ...proposed.result, site: other.result.site } }],
  });
  await page.getByLabel('HTTPS address').fill(address);
  await page.getByRole('button', { name: 'Explore' }).click();
  await page.getByLabel('Guide name').fill('example-review');
  await page.evaluate(() => guidePanel.closed());
  await page.getByLabel('HTTPS address').fill(next.result.address);
  await page.getByRole('button', { name: 'Explore' }).click();
  await page.getByRole('heading', { name: 'Start a guide' }).waitFor();
  assert.equal(await page.getByLabel('Guide name').inputValue(), 'example-review');
  await page.evaluate(() => guidePanel.closed());
  await page.getByLabel('HTTPS address').fill(other.result.address);
  await page.getByRole('button', { name: 'Explore' }).click();
  await page.getByRole('heading', { name: 'Start a guide' }).waitFor();
  assert.equal(await page.getByLabel('Guide name').inputValue(), 'example-');
});

test('a failed catalog read after close shows the error on Home', async t => {
  const message = 'The studio could not read the checkout.';
  const page = await openStudio(t, {
    'studio.work': [{ result: guideWork }, { result: null }, { result: null }],
  });
  await page.getByRole('heading', { name: guide.title }).waitFor();
  await page.evaluate(() => new Promise(readingCatalog => {
    const broker = window.webkit.messageHandlers.broker;
    const post = broker.postMessage;
    broker.postMessage = request => {
      if (JSON.parse(request).action !== 'studio.state') return post(request);
      broker.postMessage = post;
      return new Promise(resolve => {
        window.refuseCatalog = error => resolve(JSON.stringify({ error }));
        readingCatalog();
      });
    };
    window.returnHome = guidePanel.closed();
  }));
  assert.equal(await page.locator('h1').textContent(), 'Guide studio');
  assert.equal(await page.getByRole('button', { name: /go back to Home/ }).count(), 0);
  assert.equal(await page.getByRole('region', { name: 'This page' }).count(), 0);
  await page.evaluate(async error => { refuseCatalog(error); await returnHome; }, message);
  assert.equal(await page.getByRole('alert').textContent(), message);
  await page.getByRole('button', { name: 'Retry' }).click();
  const row = page.getByRole('button', { name: `Open ${guide.title}` });
  await row.waitFor();
  assert.ok(await row.evaluate(button => button === document.activeElement));
  assert.equal(await page.getByRole('alert').count(), 0);
});

test('a close read overlapping Start draft returns to Home after the save', async t => {
  const page = await openStudio(t, {
    'studio.work': [{ result: null }, { result: { kind: 'site', site, address } }, { result: null }],
    'studio.explore': { result: { site, name: 'example-' } },
    'studio.draft.start': { result: homeWithDraft },
    'studio.state': [{ result: home }, { result: homeWithDraft }],
  });
  await page.getByLabel('HTTPS address').fill(address);
  await page.getByRole('button', { name: 'Explore' }).click();
  await page.getByLabel('Guide name').fill(draft.name);
  await page.evaluate(() => {
    const broker = window.webkit.messageHandlers.broker;
    const post = broker.postMessage;
    broker.postMessage = message => {
      broker.postMessage = post;
      return new Promise(resolve => { window.finishCloseRead = () => resolve('{"result":null}'); });
    };
    window.closeRead = guidePanel.closed();
  });
  await page.getByRole('button', { name: 'Start draft' }).click();
  await page.evaluate(async () => { finishCloseRead(); await closeRead; });
  await page.getByRole('button', { name: `Open ${draft.name}` }).waitFor();
  assert.ok(await page.getByLabel('HTTPS address').evaluate(el => el === document.activeElement));
});

test('a close before the first work render leaves the proposal on Home', async t => {
  const page = await openStudio(t, {
    'studio.work': { result: null },
    'studio.explore': { result: { site, name: 'example-' } },
  });
  await page.getByLabel('HTTPS address').fill(address);
  await page.evaluate(() => {
    const broker = window.webkit.messageHandlers.broker;
    const post = broker.postMessage;
    broker.postMessage = async message => {
      if (JSON.parse(message).action === 'studio.explore') await guidePanel.closed();
      return post(message);
    };
  });
  await page.getByRole('button', { name: 'Explore' }).click();
  assert.equal(await page.getByLabel('Guide name').inputValue(), 'example-');
  assert.ok(await page.getByLabel('HTTPS address').evaluate(el => el === document.activeElement));
});

test('a draft gets focus after close even when a written guide has its name', async t => {
  const page = await openStudio(t, {
    'studio.state': { result: { ...homeWithDraft, guides: [{ ...guide, name: draft.name }] } },
    'studio.draft.open': { result: null },
    'studio.work': [{ result: null }, { result: draftWork }, { result: null }],
  });
  const row = page.getByRole('button', { name: `Open ${draft.name}` });
  await row.click();
  await page.getByRole('button', { name: `Leave ${draft.name} and go back to Home` }).waitFor();
  await page.evaluate(() => guidePanel.closed());
  assert.ok(await row.evaluate(el => el === document.activeElement));
});

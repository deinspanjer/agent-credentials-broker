import assert from 'node:assert/strict';
import test from 'node:test';
import { webkit } from 'playwright-core';
import { studioOrigin, studioPage } from './studio-fixture.js';

const site = 'example.com';
const address = 'https://example.com/settings';
const draft = { kind: 'draft', name: 'example-draft', site, address, steps: [] };
const guide = {
  kind: 'guide', name: 'example-token', title: 'Example API token', service: 'example', site, address,
  version: 7, interruptions: ['Sign in'], steps: ['Choose a name', 'Set access', 'Copy the token'],
};

let browser;
test.before(async () => { browser = await webkit.launch(); });
test.after(() => browser.close());

function openPanel(t, replies, requests) {
  return studioPage(t, browser, { width: 400, height: 600 }, 'panel.html', { 'studio.work': replies }, requests);
}

test('the panel shows a read-only outline for each kind of work', async t => {
  for (const work of [draft, guide, { kind: 'site', site, address }]) {
    await t.test(work.kind, async t => {
      const page = await openPanel(t, { result: work });
      await page.getByRole('heading', { name: work.title || work.name || site, exact: true }).waitFor();
      assert.equal(await page.getByText(`${work.kind === 'site' ? 'exploring' : work.kind} · ${site}`, { exact: true }).count(), 1);
      const thisPage = page.getByRole('region', { name: 'This page' });
      assert.equal(await thisPage.getByText(address, { exact: true }).count(), 1);
      const outline = page.getByRole('region', { name: 'Outline' });
      if (work.kind === 'guide') {
        assert.match(await outline.innerText(), /example · Version 7/);
        assert.deepEqual(await outline.locator('ul li').allTextContents(), guide.interruptions);
        assert.deepEqual(await outline.locator('ol li').allTextContents(), guide.steps);
      } else {
        assert.equal(await outline.getByText(work.kind === 'draft' ? 'No steps yet.' : 'No guide yet.', { exact: true }).count(), 1);
      }
      assert.equal(await page.locator('button, input, select, textarea, [contenteditable], a[href]').count(), 0);
    });
  }
});

test('a page change refreshes the address from studio.work', async t => {
  const page = await openPanel(t, [{ result: { ...draft, address: '' } }, { result: draft }]);
  await page.getByRole('heading', { name: draft.name }).waitFor();
  const thisPage = page.getByRole('region', { name: 'This page' });
  assert.equal(await thisPage.getByText('Loading', { exact: true }).count(), 1);
  await page.evaluate(() => window.guidePanel.navigated());
  assert.equal(await thisPage.getByText(address, { exact: true }).count(), 1);
  assert.deepEqual(await page.evaluate(() => window.studioActions), [{ action: 'studio.work' }, { action: 'studio.work' }]);
});

test('a late reply from an earlier page cannot restore an old address', async t => {
  const page = await openPanel(t, { result: draft });
  await page.getByRole('heading', { name: draft.name }).waitFor();
  const latest = 'https://example.com/latest';
  await page.evaluate(async ({ draft, latest }) => {
    let answerFirst;
    const first = new Promise(resolve => { answerFirst = resolve; });
    let calls = 0;
    window.webkit.messageHandlers.broker.postMessage = async () => JSON.stringify({
      result: { ...draft, address: calls++ === 0 ? await first : latest },
    });
    const earlier = window.guidePanel.navigated();
    await window.guidePanel.navigated();
    answerFirst('https://example.com/earlier');
    await earlier;
  }, { draft, latest });
  assert.equal(await page.getByRole('region', { name: 'This page' }).getByText(latest, { exact: true }).count(), 1);
});

test('a refusal is visible above a long outline without losing the scroll position', async t => {
  const steps = Array.from({ length: 40 }, (_, index) => `Step ${index + 1}`);
  const error = 'No work window is open.';
  const page = await openPanel(t, [{ result: { ...guide, steps } }, { error }]);
  const last = page.getByText('Step 40', { exact: true });
  await last.scrollIntoViewIfNeeded();
  const before = await page.evaluate(() => window.scrollY);
  const heading = await page.getByRole('heading', { name: guide.title }).boundingBox();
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
  const page = await openPanel(t, { result: draft }, requests);
  await page.getByRole('heading', { name: draft.name }).waitFor();
  assert.deepEqual([...new Set(requests)], [studioOrigin]);
});

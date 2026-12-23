import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { extname, join } from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { webkit } from 'playwright-core';

// The guide window's strip (app/webkit/strip) in Playwright's WebKit. A stub
// stands in for the window's "guide" message handler and records what the
// strip sends.
const strip = fileURLToPath(new URL('../app/webkit/strip/', import.meta.url));
const origin = 'http://guide-strip.test';
const types = { '.html': 'text/html', '.css': 'text/css', '.js': 'text/javascript' };

async function openStrip(t) {
  const browser = await webkit.launch();
  t.after(() => browser.close());
  const page = await browser.newPage({ viewport: { width: 900, height: 150 } });
  await page.route('**/*', async route => {
    const url = new URL(route.request().url());
    if (url.origin !== origin) return route.abort();
    try {
      const name = url.pathname.slice(1);
      await route.fulfill({ body: await readFile(join(strip, name)), contentType: types[extname(name)] });
    } catch {
      await route.fulfill({ status: 404 });
    }
  });
  await page.addInitScript(() => {
    window.sent = [];
    window.webkit = { messageHandlers: { guide: { postMessage: message => window.sent.push(message) } } };
  });
  await page.goto(`${origin}/index.html`);
  return page;
}

const show = (page, state) => page.evaluate(state => window.guideStrip.show(state), state);

test('the strip shows the step, its status, and one button in a fixed place', async t => {
  const page = await openStrip(t);
  assert.deepEqual(await page.evaluate(() => window.sent), ['{"command":"ready"}']);

  await show(page, { number: 3, title: 'Permissions', status: '1 of 3 set', button: 'Fill this step',
    items: [{ label: 'Contents', value: 'Read and write', same: true }, { label: 'Issues', value: 'Read and write', same: false }] });
  assert.equal(await page.textContent('h1'), '3. Permissions');
  assert.equal(await page.textContent('#status'), '1 of 3 set');
  assert.deepEqual(await page.$$eval('#items li', items => items.map(item => [item.className, item.textContent])),
    [['same', 'Contents · Read and write'], ['differs', 'Issues · Read and write']]);
  const place = await page.locator('#button').boundingBox();

  for (const button of ['Stop', 'Retry', 'Generate token', 'Use this token']) {
    await show(page, { number: 4, title: 'Generate token', status: 'Check the values before you press the button.', button });
    assert.equal(await page.textContent('#button'), button);
    assert.deepEqual(await page.locator('#button').boundingBox(), place, `${button} moved the button`);
  }

  await page.click('#button');
  assert.deepEqual(await page.evaluate(() => window.sent.slice(1)), ['{"command":"press"}']);
});

test('the strip offers I copied it myself and shows only that a token is held', async t => {
  const page = await openStrip(t);
  await show(page, { number: 5, title: 'Use the token', status: '', button: 'Use this token', copied: true });
  await page.click('#copied');
  assert.deepEqual(await page.evaluate(() => window.sent.slice(1)), ['{"command":"copied"}']);

  await show(page, { number: 0, title: 'Token held', status: 'The app holds the token. Close the window to save it.', button: 'Close window', held: true });
  assert.equal(await page.isHidden('#copied'), true);
  assert.equal(await page.textContent('#status'), '✓ The app holds the token. Close the window to save it.');
});

test('a failed next action keeps its by-hand sentence; the studio can quiet Retry for a fill', async t => {
  const page = await openStrip(t);
  await show(page, { number: 4, title: 'Generate token', status: "The guide couldn't press Generate token.",
    byHand: 'Press Generate token on the page.', button: 'Retry' });
  assert.equal(await page.textContent('#by-hand'), 'Press Generate token on the page.');
  assert.equal(await page.textContent('#button'), 'Retry');
  const buttonBackground = () => page.$eval('#button', button => getComputedStyle(button).backgroundColor);
  const primary = await buttonBackground();

  await show(page, { number: 3, title: 'Permissions', status: "The guide couldn't find Issues. Repair it in the panel.",
    button: 'Retry', quiet: true });
  assert.equal(await page.isHidden('#by-hand'), true);
  assert.equal(await buttonBackground(), 'rgba(0, 0, 0, 0)');

  await show(page, { number: 3, title: 'Permissions', status: '0 of 3 set', button: 'Fill this step' });
  assert.equal(await buttonBackground(), primary);

  await show(page, { number: 0, title: 'Sign in', status: 'Sign in on the page.' });
  assert.equal(await page.isHidden('#button'), true);
  assert.equal(await page.isHidden('#by-hand'), true);
});

test('what the page adds by itself is listed as added, not as a difference', async t => {
  const page = await openStrip(t);
  await show(page, { number: 4, title: 'Generate token', status: 'Check the values before you press the button.', button: 'Generate token',
    items: [{ label: 'Issues', value: 'Read and write', same: true }, { label: 'Metadata: Read-only, added by GitHub', same: true, added: true }] });
  assert.deepEqual(await page.$$eval('#items li', items => items.map(item => [item.className, item.textContent])),
    [['same', 'Issues · Read and write'], ['same added', 'Metadata: Read-only, added by GitHub']]);
});

import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { extname, join } from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { webkit } from 'playwright-core';

// Interface tests load the embedded interface (app/ui) in Playwright's WebKit,
// the engine behind the app's WKWebView.
const ui = fileURLToPath(new URL('../app/ui/', import.meta.url));
const origin = 'http://config-app.test';
const types = { '.html': 'text/html', '.css': 'text/css', '.js': 'text/javascript', '.svg': 'image/svg+xml' };

async function openInterface(t) {
  const browser = await webkit.launch();
  t.after(() => browser.close());
  const page = await browser.newPage();
  await page.route(`${origin}/**`, async route => {
    const name = new URL(route.request().url()).pathname.slice(1);
    try {
      await route.fulfill({ body: await readFile(join(ui, name)), contentType: types[extname(name)] });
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
// repeats. It records each action.
async function stubRouter(page, replies) {
  await page.addInitScript(replies => {
    window.calls = [];
    window.webkit = { messageHandlers: { broker: { postMessage: async message => {
      const { action } = JSON.parse(message);
      window.calls.push(action);
      const queue = replies[action];
      return JSON.stringify(queue.length > 1 ? queue.shift() : queue[0]);
    } } } };
  }, replies);
}

const show = (page, screen) => page.evaluate(([url, screen]) => import(url).then(m => m.show(screen)), [`${origin}/app.js`, screen]);
const notice = page => page.getByRole('status');
const lines = async page => (await notice(page).innerText()).split(/\n+/);
const startButton = page => page.getByRole('button', { name: 'Start' });

for (const screen of ['unlock', 'home']) {
  test(`with a harness starter and no daemon, the ${screen} screen says the harness starts it and offers no Start`, async t => {
    const page = await openInterface(t);
    await stubRouter(page, { 'daemon.state': [{ result: { running: false, starter: 'harness' } }] });
    await page.goto(`${origin}/index.html`);
    await show(page, screen);
    assert.equal(await notice(page).innerText(),
      'The broker is not running. Open the harness that you installed it in, such as OpenChamber, to start it.');
    assert.equal(await startButton(page).count(), 0);
    assert.deepEqual(await page.evaluate(() => window.calls), ['daemon.state']);
  });

  test(`with a launch-agent starter and no daemon, Start on the ${screen} screen starts it`, async t => {
    const page = await openInterface(t);
    await stubRouter(page, {
      'daemon.state': [{ result: { running: false, starter: 'launch-agent' } }],
      'daemon.start': [{ result: { running: true, starter: 'launch-agent' } }],
    });
    await page.goto(`${origin}/index.html`);
    await show(page, screen);
    assert.deepEqual(await lines(page), ['The broker is not running.', 'Start', 'Start runs the broker now and at each login.']);
    await startButton(page).click();
    await notice(page).waitFor({ state: 'hidden' });
    assert.deepEqual(await page.evaluate(() => window.calls), ['daemon.state', 'daemon.start']);
  });
}

test('a failed Start shows the fixed text and offers Start again', async t => {
  const page = await openInterface(t);
  await stubRouter(page, {
    'daemon.state': [{ result: { running: false, starter: 'launch-agent' } }],
    'daemon.start': [{ error: 'The broker did not start.' }],
  });
  await page.goto(`${origin}/index.html`);
  await show(page, 'unlock');
  await startButton(page).click();
  await page.getByText('The broker did not start.').waitFor();
  assert.equal(await startButton(page).isEnabled(), true);
});

test('a running daemon needs no line, and an install without a starter says to reinstall', async t => {
  const page = await openInterface(t);
  await stubRouter(page, { 'daemon.state': [{ result: { running: true, starter: 'harness' } }, { result: { running: false, starter: '' } }] });
  await page.goto(`${origin}/index.html`);
  await show(page, 'unlock');
  assert.equal(await notice(page).isVisible(), false);
  await show(page, 'home');
  assert.equal(await notice(page).innerText(), 'The broker is not running. Install the broker again to record how it starts.');
  assert.equal(await startButton(page).count(), 0);
});

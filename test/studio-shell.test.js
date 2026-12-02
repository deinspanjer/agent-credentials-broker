import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { extname } from 'node:path';
import test from 'node:test';
import { webkit } from 'playwright-core';

const ui = new URL('../cmd/guide-studio/ui/', import.meta.url);
const origin = 'http://guide-studio.test';
const types = { '.html': 'text/html', '.css': 'text/css', '.js': 'text/javascript' };
const clone = '/fixture/clone & <worktree>';

let browser;
test.before(async () => { browser = await webkit.launch(); });
test.after(() => browser.close());

async function openStudio(t, reply, requests = []) {
  const page = await browser.newPage();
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
  await page.addInitScript(reply => {
    window.webkit = { messageHandlers: { broker: { postMessage: async message => {
      const { action } = JSON.parse(message);
      assertStudioState(action);
      return JSON.stringify(reply);
    } } } };
    function assertStudioState(action) {
      if (action !== 'studio.state') throw Error(`Unexpected action: ${action}`);
    }
  }, reply);
  await page.goto(`${origin}/index.html`);
  return page;
}

test('the home screen names the clone from the state action', async t => {
  const page = await openStudio(t, { result: { clone } });
  await page.getByRole('heading', { name: 'Guide studio' }).waitFor();
  const path = page.getByText(clone, { exact: true });
  await path.waitFor();
  assert.equal(await path.textContent(), clone);
});

test('a refusal from the state action appears on the home screen', async t => {
  const error = 'The studio could not read the clone.';
  const page = await openStudio(t, { error });
  const alert = page.getByRole('alert');
  await alert.waitFor();
  assert.equal(await alert.textContent(), error);
});

test('the home screen loads no resources from another origin', async t => {
  const requests = [];
  const page = await openStudio(t, { result: { clone } }, requests);
  await page.getByText(clone, { exact: true }).waitFor();
  assert.deepEqual([...new Set(requests)], [origin]);
});

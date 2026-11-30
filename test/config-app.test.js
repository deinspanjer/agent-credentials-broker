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

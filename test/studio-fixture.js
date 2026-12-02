import { readFile } from 'node:fs/promises';
import { extname } from 'node:path';

const ui = new URL('../cmd/guide-studio/ui/', import.meta.url);
export const studioOrigin = 'http://guide-studio.test';
const types = { '.html': 'text/html', '.css': 'text/css', '.js': 'text/javascript' };

export async function studioPage(t, browser, viewport, entry, replies, requests = []) {
  const page = await browser.newPage({ viewport });
  t.after(() => page.close());
  page.on('request', request => requests.push(new URL(request.url()).origin));
  await page.route('**/*', async route => {
    const url = new URL(route.request().url());
    if (url.origin !== studioOrigin) return route.abort();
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
  }, replies);
  await page.goto(`${studioOrigin}/${entry}`);
  return page;
}

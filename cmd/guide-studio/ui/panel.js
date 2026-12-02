import { call } from './bridge.js';
import { showError } from './elements.js';
import { showOutline } from './screens/outline.js';

const message = document.querySelector('#work-message');
let request = 0;
let hasOutline = false;

async function navigated() {
  const current = ++request;
  try {
    const work = await call('studio.work');
    if (current !== request) return;

    message.replaceChildren();
    document.querySelector('#page-address').textContent = work.address || 'Loading';
    if (!hasOutline) {
      document.querySelector('#work-title').textContent = work.title || work.name || work.site;
      const kind = work.kind === 'site' ? 'exploring' : work.kind;
      document.querySelector('#work-site').textContent = `${kind} · ${work.site}`;
      showOutline(document.querySelector('#work-outline'), work);
      hasOutline = true;
    }
  } catch (error) {
    if (current === request) showError(message, error.message);
  }
}

window.guidePanel = { navigated };
navigated();

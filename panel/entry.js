import { connectHost } from '@openchamber/sdk';
import { applyHostReady } from '@openchamber/sdk/ui';
import { mountConfig } from './form.jsx';

const host = connectHost();
let directory = null, update;

async function request(path, method = 'GET', body) {
  const response = await host.serviceRequest({ path, method, ...(body !== undefined ? { body } : {}) });
  if (!response.body || typeof response.body !== 'object') return { outcome: 'unavailable' };
  return response.body;
}

const adapter = {
  async load() {
    const result = await request('/config');
    // First-run discovery uses only offline config commands and scan.
    if (result.outcome === 'loaded') void request('/state').then(lease => {
      if (lease.state) update({ lease });
    }).catch(() => {});
    return result;
  },
  check: draft => request('/config/check', 'POST', { draft }),
  save: (draft, digest) => request('/config/save', 'POST', { draft, digest }),
  scan: ({ tools }) => request('/config/scan', 'POST', { directory, tools: tools ?? {} }),
};

host.onDirectory(path => {
  directory = path;
  update?.({ directory });
});
host.onReady(ready => {
  applyHostReady(ready, document.documentElement);
  if (!update) update = mountConfig(document.querySelector('#config'), adapter, {
    directory, copy: json => host.writeClipboard(json),
  });
});

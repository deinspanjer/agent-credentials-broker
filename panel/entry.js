import { connectHost, GUEST_REQUEST_BODY_MAX } from '@openchamber/sdk';
import { applyHostReady } from '@openchamber/sdk/ui';
import { mountConfig } from './form.jsx';
import { configurationJSON, writeConfigurationJSON } from './json.js';

const host = connectHost();
let directory = null, update;

async function request(path, method = 'GET', body) {
  const encoded = body === undefined ? undefined : JSON.stringify(body);
  if (encoded && new TextEncoder().encode(encoded).byteLength > GUEST_REQUEST_BODY_MAX)
    return { outcome: 'too-large' };
  const response = await host.serviceRequest({ path, method, ...(encoded !== undefined ? { body: encoded } : {}) });
  return JSON.parse(response.body);
}

const adapter = {
  async load() {
    const result = await request('/config');
    // First-run discovery uses only offline config commands and scan.
    if (result.outcome === 'loaded') void request('/state').then(lease => {
      if (lease.state) update({ lease });
    }).catch(() => {});
    if (result.outcome !== 'loaded') return result;
    const { json, ...rest } = result;
    return { ...rest, config: configurationJSON(json) };
  },
  check: draft => request('/config/check', 'POST', { draft: writeConfigurationJSON(draft, 2) + '\n' }),
  save: (draft, digest) => request('/config/save', 'POST', { draft: writeConfigurationJSON(draft, 2) + '\n', digest }),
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

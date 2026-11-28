import { mountConfig } from '../panel/form.jsx';

const { initial, scans, saveOutcome, lease } = window.testFixture;
const calls = window.configCalls = [];
const adapter = {
  async load() {
    calls.push(['load']);
    return structuredClone(window.reloaded ?? initial);
  },
  async check(draft) {
    calls.push(['check', structuredClone(draft)]);
    return { outcome: 'valid' };
  },
  async save(draft, digest) {
    calls.push(['save', structuredClone(draft), digest]);
    return saveOutcome ?? { outcome: 'saved', digest: 'second-revision' };
  },
  async scan(query) {
    calls.push(['scan', structuredClone(query)]);
    return scans;
  },
};
mountConfig(document.querySelector('#config'), adapter, {
  lease, directory: scans?.remotes?.length ? '/tmp/fixture-project' : null,
  copy: data => { window.copiedDraft = JSON.parse(data); },
});

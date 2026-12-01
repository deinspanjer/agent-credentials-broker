import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { registerHooks } from 'node:module';
import { setImmediate } from 'node:timers/promises';

// Replace just the iframe bridge and SDK widgets. Drive the real panel entry
// point through a form submit and return the body it sends over the bridge.
const { state, stateError, publicKey, input, expectError, expectView } = JSON.parse(readFileSync(0, 'utf8'));
const { promise: submitted, resolve } = Promise.withResolvers();
let keyRequests = 0;
let requests = 0;
const paths = [];
const response = body => ({ status: 200, body: JSON.stringify(body) });
globalThis.fixtureHost = {
  onReady: callback => callback({}),
  async serviceRequest({ path, body }) {
    requests++;
    paths.push(path);
    if (path === '/open-configuration') return response({ ok: true });
    if (path === '/state') return stateError ? { ...response({ error: stateError }), status: 503 } : response(state);
    if (path === '/input-key') { keyRequests++; return response({ publicKey }); }
    assert.equal(path, '/unlock');
    resolve(body);
    return response({});
  },
};
registerHooks({
  resolve(name, context, next) {
    const stub = {
      '@openchamber/sdk': 'export const connectHost = () => globalThis.fixtureHost;',
      '@openchamber/sdk/ui': `export function applyHostReady() {}
        export function mountButton(el, options) {
          Object.assign(el, options);
          return { update: update => Object.assign(el, update) };
        }`,
    }[name];
    return stub ? { url: `data:text/javascript,${encodeURIComponent(stub)}`, shortCircuit: true } : next(name, context);
  },
});

const elements = new Map();
const element = () => ({
  value: '',
  classList: { toggle() {} },
  toggleAttribute() {}, setAttribute() {}, focus() {}, replaceChildren() {},
  addEventListener(name, callback) { this[`on${name}`] = callback; },
});
globalThis.document = {
  getElementById(id) {
    if (!elements.has(id)) elements.set(id, element());
    return elements.get(id);
  },
  createElement: element,
  querySelector: element,
  addEventListener() {},
};
globalThis.window = { addEventListener() {} };
globalThis.ResizeObserver = class { observe() {} };
const schedule = globalThis.setTimeout;
globalThis.setTimeout = (...args) => schedule(...args).unref(); // Panel refresh must not keep the fixture alive.

await import('../status/ui.js');
await setImmediate(); // Wait for the ready handler to load the stub status.
if (expectView) {
  // Report what Work Status shows, then press Open configuration.
  elements.get('open-config').onClick();
  await setImmediate();
  process.stdout.write(JSON.stringify({
    detail: elements.get('detail').textContent,
    failures: elements.get('failures').hidden ? null : elements.get('failures').textContent,
    message: elements.get('message').textContent,
    combo: !elements.get('combo').hidden,
    openConfig: elements.get('open-config').label,
    paths,
  }));
} else if (stateError) {
  assert.equal(elements.get('message').textContent, expectError);
  assert.equal(elements.get('combo').hidden, true, 'broker actions stayed available');
  assert.equal(requests, 1);
  process.stdout.write('null');
} else {
  elements.get('primary').onClick();
  const field = elements.get('private-input');
  field.value = input;
  field.oninput();
  const disabled = elements.get('submit').disabled;
  const beforeSubmit = requests;
  elements.get('unlock-form').onsubmit({ preventDefault() {} });
  if (expectError) {
    await setImmediate();
    assert.equal(elements.get('message').textContent, expectError);
    assert.equal(field.value, '', 'submitted input stayed in the form');
    assert.equal(requests, beforeSubmit, 'oversized input sent a request');
    process.stdout.write('null');
  } else if (input === '') {
    await setImmediate();
    assert.equal(disabled, true, 'empty input enabled Submit');
    assert.equal(keyRequests, 0, 'empty input started an unlock');
    process.stdout.write('null');
  } else {
    assert.equal(disabled, false, 'non-empty input disabled Submit');
    const body = await submitted;
    assert.equal(field.value, '', 'submitted input stayed in the form');
    process.stdout.write(body);
  }
}

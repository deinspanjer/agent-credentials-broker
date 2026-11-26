import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import test from 'node:test';
import { unlockInOrder, workStatus } from '../status/isles.js';

const work = { isle: 'keeper/work', id: 'commander', label: 'Keeper', input: false };
const share = { isle: work.isle, id: 'share', label: 'one-time-share', input: true };
const personal = { ...work, isle: 'keeper/personal' };
const desktop = { isle: 'onepassword/personal', id: 'desktop', label: '1Password', input: false };
const token = { isle: desktop.isle, id: 'token', label: 'service account token', input: true };
const now = Date.parse('2030-01-01T08:00:00Z');
const expires = '2030-01-01T17:00:00Z';
const render = state => workStatus(state, now, iso => iso.slice(11, 16));

test('an oversized UTF-8 input is cleared and reported without a bridge request', () => {
  const output = execFileSync(process.execPath, ['testdata/submit-work-status.mjs'], {
    input: JSON.stringify({
      state: { state: 'locked', methods: [{ ...share, prompt: 'Fixture input' }] },
      input: 'é'.repeat(2048) + 'x',
      expectError: 'This input is too long.',
    }),
    encoding: 'utf8',
  });
  assert.equal(output, 'null');
});

test('an invalid configuration shows its rule instead of reporting no stores', () => {
  const configError = 'leaseHours must be a whole number from 1 to 2562047';
  assert.equal(execFileSync(process.execPath, ['testdata/submit-work-status.mjs'], {
    input: JSON.stringify({ state: { state: 'locked', methods: [], configError }, input: '', expectError: configError }),
    encoding: 'utf8',
  }), 'null');
});

test('Work Status shows the socket directory refusal', () => {
  const error = 'The broker socket directory must be owned by this user with mode 0700 and must not be a symbolic link.';
  assert.equal(execFileSync(process.execPath, ['testdata/submit-work-status.mjs'], {
    input: JSON.stringify({ stateError: error, input: '', expectError: error }),
    encoding: 'utf8',
  }), 'null');
});

test('a single locked isle shows the Keeper split button', () => {
  const view = render({ state: 'locked', methods: [work, share] });
  assert.equal(view.detail, 'Locked');
  assert.equal(view.primary.label, 'Unlock w/ Keeper');
  assert.deepEqual(view.menu.map(option => option.label), ['Unlock w/ one-time-share']);
  assert.equal(render({ state: 'locked', methods: [share] }).primary.label, 'Unlock w/ one-time-share');
});

test('a 1Password isle offers its desktop and token actions and shows its own deadline', () => {
  const locked = render({ state: 'locked', methods: [desktop, token] });
  assert.equal(locked.primary.label, 'Unlock w/ 1Password');
  assert.deepEqual(locked.menu.map(option => option.label), ['Unlock w/ service account token']);
  assert.equal(render({ state: 'locked', methods: [token] }).primary.label, 'Unlock w/ service account token');
  const unlocked = render({ state: 'unlocked', expires, isles: [{ isle: desktop.isle, expires }], methods: [desktop, token] });
  assert.equal(unlocked.detail, 'Unlocked until 17:00');
  assert.equal(unlocked.primary.label, 'Lock now');
  assert.equal(render({ state: 'unlocked', expires, methods: [desktop, token] }).detail, 'Locked');
});

test('partly unlocked Work Status reports the count and uses only the locked isles for the main action', () => {
  const view = render({ state: 'unlocked', expires, isles: [{ isle: work.isle, expires }], methods: [work, share, personal] });
  assert.equal(view.detail, '1 of 2 isles unlocked · 17:00');
  assert.equal(view.primary.label, 'Unlock all on this Mac');
  assert.deepEqual(view.primary.methods, [personal]);
  assert.deepEqual(view.menu.map(option => [option.label, option.isle]), [
    ['work: Renew w/ Keeper', undefined], ['work: Renew w/ one-time-share', undefined],
    ['work: Lock', work.isle], ['personal: Unlock w/ Keeper', undefined],
  ]);
});

test('a locked input-only isle puts the method choices on the main button', () => {
  const view = render({ state: 'locked', methods: [personal, share] });
  assert.deepEqual(view.primary, { label: 'Unlock…', action: 'menu' });
});

test('a stale status snapshot still shows the next live isle deadline', () => {
  const view = render({
    state: 'unlocked', expires: '2030-01-01T07:59:59Z',
    isles: [{ isle: work.isle, expires: '2030-01-01T07:59:59Z' }, { isle: personal.isle, expires }],
    methods: [work, personal],
  });
  assert.equal(view.detail, '1 of 2 isles unlocked · 17:00');
});

test('Unlock all waits for Keeper before trying 1Password, even after a failed isle', async () => {
  const view = render({ state: 'locked', methods: [work, share, desktop, token] });
  assert.deepEqual(view.primary.methods, [work, desktop]);
  const calls = [];
  const { promise, resolve } = Promise.withResolvers();
  const result = unlockInOrder(view.primary.methods, async method => {
    calls.push(method.isle);
    return method === work ? await promise : '';
  });
  assert.deepEqual(calls, [work.isle]);
  resolve('Fixture: record unavailable.');
  assert.deepEqual(await result, ['work: Fixture: record unavailable.']);
  assert.deepEqual(calls, [work.isle, desktop.isle]);
});

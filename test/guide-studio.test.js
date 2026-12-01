import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { extname, join } from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { webkit } from 'playwright-core';

// Interface tests of the guide studio (cmd/guide-studio/ui) in Playwright's
// WebKit. A stub router stands in for the studio's Go side: it answers
// studio.state with window.state, records every action and body, answers
// each other action from its replies, and may set the next state. The Go
// side's checks have their own tests in internal/guidestudio.
const ui = fileURLToPath(new URL('../cmd/guide-studio/ui/', import.meta.url));
const origin = 'http://guide-studio.test';
const types = { '.html': 'text/html', '.css': 'text/css', '.js': 'text/javascript' };

let browser;
test.before(async () => { browser = await webkit.launch(); });
test.after(() => browser.close());

async function openStudio(t, state, replies = {}) {
  const page = await browser.newPage();
  t.after(() => page.close());
  await page.route('**/*', async route => {
    const url = new URL(route.request().url());
    if (url.origin !== origin) return route.abort();
    try {
      await route.fulfill({ body: await readFile(join(ui, url.pathname.slice(1))), contentType: types[extname(url.pathname)] });
    } catch {
      await route.fulfill({ status: 404 });
    }
  });
  await page.addInitScript(([state, replies]) => {
    window.state = state;
    window.bodies = [];
    window.webkit = { messageHandlers: { broker: { postMessage: async message => {
      const { action, body } = JSON.parse(message);
      if (action === 'studio.state') return JSON.stringify({ result: window.state });
      window.bodies.push([action, body]);
      const queue = replies[action] ?? [{ result: null }];
      const reply = queue.length > 1 ? queue.shift() : queue[0];
      if (reply.state) window.state = reply.state;
      return JSON.stringify(reply.error ? { error: reply.error } : { result: reply.result ?? null });
    } } } };
  }, [state, replies]);
  await page.goto(`${origin}/index.html`);
  return page;
}

const bodies = (page, action) => page.evaluate(action => window.bodies.filter(([a]) => a === action).map(([, b]) => b), action);
const actions = page => page.evaluate(() => window.bodies.map(([a]) => a));

const home = (recipes = []) => ({
  open: false, recipes, personal: [], notice: '',
  values: { tokenName: 'agent-credentials-broker 2026-12-01', expiryDays: 90, contents: 'write', issues: 'write', pullRequests: 'write', allRepositories: true, repositories: [] },
});

const appValues = [
  { name: 'expiryDays', kind: 'number' }, { name: 'tokenName', kind: 'text' },
  { name: 'contentsAccess', kind: 'choice', choices: ['none', 'read', 'write'] }, { name: 'repositories', kind: 'list' },
];

const step = (id, extra = {}) => ({ id, label: `Step ${id}`, recognize: { role: 'heading', text: id }, read: {}, done: [], byHand: `Do ${id}.`, ...extra });

const opened = (overrides = {}) => ({
  open: true, name: 'example-token', new: false, window: true, address: 'https://example.com/settings/tokens/new',
  recipe: {
    name: 'example-token', title: 'Example', version: 3, service: 'example', credential: 'token', origin: 'https://example.com',
    routes: ['/settings/tokens/new'], languages: ['en'], open: 'https://example.com/settings/tokens/new?name={tokenName}', steps: [step('one'), step('two')],
  },
  counts: {}, next: -1, failures: null, leaks: null, picking: false, picked: null, pending: null, appValues, exact: [true, true], stateExact: [],
  ...overrides,
});

// ---- 1.3: home ----

test('the home screen lists each recipe with its service, version, steps, and oldest capture date', async t => {
  const page = await openStudio(t, home([
    { name: 'github-new-token', service: 'github', version: 4, steps: 5, captured: '2026-11-20' },
    { name: 'github-review-token', service: 'github', version: 2, steps: 4 },
  ]));
  const rows = await page.locator('tr.recipe').evaluateAll(rows => rows.map(row => [...row.cells].slice(0, 5).map(cell => cell.textContent)));
  assert.deepEqual(rows, [['github-new-token', 'github', '4', '5', '2026-11-20'], ['github-review-token', 'github', '2', '4', '']]);
});

for (const [name, address, error] of [
  ['github-new-token', 'https://github.com/settings/personal-access-tokens/new', 'That name is in use.'],
  ['example-token', 'http://example.com/tokens', 'The address must be HTTPS.'],
]) {
  test(`New recipe shows the studio's refusal and opens nothing: ${error}`, async t => {
    const page = await openStudio(t, home([{ name: 'github-new-token', service: 'github', version: 1, steps: 5 }]), { 'studio.new': [{ error }] });
    await page.fill('#new-name', name);
    await page.fill('#new-address', address);
    await page.getByRole('button', { name: 'New recipe' }).click();
    await page.locator('#new-error', { hasText: error }).waitFor();
    assert.deepEqual(await bodies(page, 'studio.new'), [{ name, address }]);
    assert.deepEqual(await actions(page), ['studio.new']);
    assert.equal(await page.locator('h1').textContent(), 'Guide studio');
  });
}

test('a new recipe shows its first step as recognized before it is written', async t => {
  const page = await openStudio(t, home(), {
    'studio.new': [{ state: opened({ new: true, recipe: { ...opened().recipe, version: 1, steps: [step('one')] }, counts: { 'steps.0.recognize': { count: 1, one: true } } }) }],
  });
  await page.fill('#new-name', 'example-token');
  await page.fill('#new-address', 'https://example.com/settings/tokens/new');
  await page.getByRole('button', { name: 'New recipe' }).click();
  await page.getByText('New, not yet written').waitFor();
  await page.locator('[data-step="0"] .recognized', { hasText: 'Recognized on this page' }).waitFor();
});

// ---- 2.2: editing steps ----

test('moving, adding, and removing steps send their edits', async t => {
  const page = await openStudio(t, opened());
  const second = page.locator('[data-step="1"][data-state="false"]');
  await second.getByRole('button', { name: 'Up' }).click();
  await second.getByRole('button', { name: 'Add a step after' }).click();
  await second.getByRole('button', { name: 'Remove the step' }).click();
  assert.deepEqual(await bodies(page, 'studio.edit'), [
    { op: 'moveStep', step: 1, by: -1 }, { op: 'addStep', step: 1 }, { op: 'removeStep', step: 1, state: false },
  ]);
  assert.equal(await page.locator('[data-step="0"]').getByRole('button', { name: 'Up' }).isDisabled(), true);
});

test('a matcher that finds nothing on the page shows a count of zero', async t => {
  const page = await openStudio(t, opened({
    recipe: { ...opened().recipe, steps: [step('one', { fill: [{ field: 'name', label: 'Name', control: { label: 'Token name' }, set: 'text', app: 'tokenName', reading: 'name' }] }), step('two')] },
    counts: { 'steps.0.recognize': { count: 1, one: true }, 'steps.0.fill.0.control': { count: 0, one: false } },
    exact: [false, true],
  }));
  const badge = page.locator('[data-count="steps.0.fill.0.control"]');
  await page.waitForFunction(() => document.querySelector('[data-count="steps.0.fill.0.control"]').textContent === '0');
  assert.equal(await badge.getAttribute('class'), 'count off');
  assert.equal(await page.locator('[data-step="0"] .save-step').isDisabled(), true);
});

// ---- 3.2: what a picked element is ----

const picked = { tag: 'input', role: 'textbox', options: [], proposals: [
  { matcher: { label: 'Token name' }, count: 2, one: false },
  { matcher: { named: 'token_name' }, count: 1, one: true },
] };

async function answer(t, choose, fill, target = 0) {
  const page = await openStudio(t, opened({ picked }));
  await page.locator(`[data-step="${target}"][data-state="false"]`).getByRole('button', { name: 'Pick', exact: true }).click();
  await page.evaluate(picked => { window.state = { ...window.state, picking: false, picked }; }, picked);
  await page.locator('#pick h3').waitFor();
  await page.getByRole('radio', { name: choose }).check();
  await fill(page.locator('#pick'));
  await page.locator('#pick').getByRole('button', { name: 'Apply' }).click();
  const edits = await bodies(page, 'studio.edit');
  return { page, edit: edits[edits.length - 1] };
}

test('the proposals show their counts, and the first that finds one element is chosen', async t => {
  const page = await openStudio(t, opened({ picked }));
  const items = await page.locator('#proposals li').evaluateAll(items => items.map(item => item.textContent));
  assert.deepEqual(items, ['Use {"label":"Token name"} 2', 'Use {"named":"token_name"} 1']);
  assert.equal(await page.inputValue('#picked-matcher'), '{"named":"token_name"}');
  assert.deepEqual((await bodies(page, 'studio.count'))[0], { matcher: { named: 'token_name' } });
});

test('a Recognize marker answer', async t => {
  const { edit } = await answer(t, "The step's Recognize marker", async () => {});
  assert.deepEqual(edit, { op: 'answer', step: 0, state: false, matcher: { named: 'token_name' }, answer: { as: 'recognize' } });
});

test('a field to fill answer takes its value only from the app values', async t => {
  let offered;
  const { edit } = await answer(t, 'A field to fill', async pick => {
    await pick.getByLabel('Field', { exact: true }).fill('name');
    await pick.getByLabel('Label', { exact: true }).fill('Name');
    offered = await pick.getByLabel('App value').locator('option').evaluateAll(options => options.map(option => option.value));
    await pick.getByLabel('App value').selectOption('tokenName');
  });
  assert.deepEqual(offered, appValues.map(value => value.name));
  assert.deepEqual(edit.answer, { as: 'fill', field: 'name', label: 'Name', set: 'text', app: 'tokenName' });
});

test('a fill with a fixed option label', async t => {
  const { edit } = await answer(t, 'A field to fill', async page => {
    await page.getByLabel('Field', { exact: true }).fill('access');
    await page.getByLabel('Set by').selectOption('option');
    await page.getByLabel('Value', { exact: true }).selectOption('fixed');
    await page.getByLabel('Option label').fill('All repositories');
  });
  assert.deepEqual(edit.answer, { as: 'fill', field: 'access', label: '', set: 'option', option: 'All repositories' });
});

test('a state to read answer with its kind and options', async t => {
  const { edit } = await answer(t, 'A state to read', async page => {
    await page.getByLabel('Name', { exact: true }).fill('contents');
    await page.getByLabel('Kind').selectOption('selection');
    await page.getByLabel('Options').fill('none = No access\nwrite = Read and write');
  });
  assert.deepEqual(edit.answer, { as: 'read', name: 'contents', kind: 'selection', options: { none: 'No access', write: 'Read and write' } });
});

test('a next action answer with its label and whether it submits', async t => {
  const { edit } = await answer(t, "The step's next action", async page => {
    await page.getByLabel('Label as the strip shows it').fill('Generate token');
    await page.getByLabel('Submits').check();
  });
  assert.deepEqual(edit.answer, { as: 'next', label: 'Generate token', submits: true });
});

test('the token field is offered only on the last step', async t => {
  const first = await openStudio(t, opened({ picked }));
  assert.equal(await first.getByRole('radio', { name: 'The token field' }).count(), 0);
  const { edit } = await answer(t, 'The token field', async () => {}, 1);
  assert.deepEqual(edit, { op: 'answer', step: 1, state: false, matcher: { named: 'token_name' }, answer: { as: 'token' } });
});

test('a page state offers only its Recognize marker', async t => {
  const page = await openStudio(t, opened({ recipe: { ...opened().recipe, states: [{ id: 'sign-in', label: 'Sign in', byHand: 'Sign in.' }] }, stateExact: [false] }));
  await page.locator('[data-state="true"]').getByRole('button', { name: 'Pick', exact: true }).click();
  await page.evaluate(picked => { window.state = { ...window.state, picked }; }, picked);
  await page.locator('#pick h3', { hasText: 'page state 1' }).waitFor();
  assert.deepEqual(await page.locator('#pick input[type=radio]').evaluateAll(radios => radios.map(radio => radio.value)), ['recognize']);
  assert.deepEqual((await bodies(page, 'studio.pick'))[0], { step: 0, state: true, container: false, scope: null });
});

test('the By hand sentence, a preset field, and a Done condition send their edits', async t => {
  const page = await openStudio(t, opened({
    recipe: { ...opened().recipe, steps: [step('one', {
      read: { name: { kind: 'match', control: { label: 'Token name' }, app: 'tokenName' } },
      fill: [{ field: 'name', label: 'Name', control: { label: 'Token name' }, set: 'text', app: 'tokenName', reading: 'name' }],
    }), step('two')] },
  }));
  const card = page.locator('[data-step="0"][data-state="false"]');
  await card.getByLabel('By hand').fill('Type the token name.');
  await card.getByLabel('By hand').blur();
  await card.locator('summary', { hasText: 'presets' }).click();
  await card.getByLabel('Parameter of name').fill('name');
  await card.getByLabel('Parameter of name').blur();
  await card.getByRole('button', { name: 'Add a condition' }).click();
  await card.getByLabel('Operator').selectOption('equals');
  await card.getByRole('button', { name: 'Apply Done' }).click();
  assert.deepEqual(await bodies(page, 'studio.edit'), [
    { op: 'setStep', step: 0, state: false, id: 'one', label: 'Step one', byHand: 'Type the token name.' },
    { op: 'setPreset', step: 0, fill: 'name', parameter: 'name' },
    { op: 'setDone', step: 0, done: [{ reading: 'name', op: 'equals' }] },
  ]);
});

// ---- 3.3: saving a step ----

test('Save step is unavailable while a matcher of the step finds two elements', async t => {
  const page = await openStudio(t, opened({ counts: { 'steps.0.recognize': { count: 2, one: false } }, exact: [false, true] }));
  await page.waitForFunction(() => document.querySelector('[data-count="steps.0.recognize"]').textContent === '2');
  assert.equal(await page.locator('[data-step="0"] .save-step').isDisabled(), true);
  assert.equal(await page.locator('[data-step="1"] .save-step').isDisabled(), false);
});

for (const failure of [
  { path: 'steps.0.byHand', text: 'a required value is missing' },
  { path: 'steps.0.preset.0.parameter', text: "the opening address lacks the preset's parameter" },
]) {
  test(`a save that fails the check shows the failure at its path: ${failure.path}`, async t => {
    const page = await openStudio(t, opened(), { 'studio.save': [{ result: { failures: [failure] }, state: opened({ failures: [failure] }) }] });
    await page.locator('[data-step="0"] .save-step').click();
    await page.locator('#failures', { hasText: `${failure.path}: ${failure.text}` }).waitFor();
    assert.equal(await page.locator('#failures h3').textContent(), 'Nothing was written');
    assert.deepEqual(await bodies(page, 'studio.save'), [{ fixture: true, step: 0, state: false, as: '' }]);
    assert.equal(await page.locator('#pending').count(), 0);
  });
}

test('a page that no route covers asks for the proposed route before it saves', async t => {
  const page = await openStudio(t, opened(), { 'studio.save': [{ result: { needRoute: '/wizard/*' } }, { result: {} }] });
  await page.locator('[data-step="1"] .save-step').click();
  assert.equal(await page.locator('#route').inputValue(), '/wizard/*');
  await page.getByRole('button', { name: 'Add the route and save' }).click();
  await page.waitForFunction(() => window.bodies.filter(([a]) => a === 'studio.save').length === 2);
  assert.deepEqual((await bodies(page, 'studio.save'))[1], { fixture: true, step: 1, state: false, as: '', route: '/wizard/*' });
});

// ---- 4: what was replaced, before writing ----

test('the studio shows each kind of value replaced and how often before Write', async t => {
  const pending = { file: 'one.html', size: 2048, report: [
    { kind: 'session', placeholder: 'SCRUBBED', count: 1 },
    { kind: 'login', value: 'example-user', placeholder: 'login-placeholder', count: 2 },
  ] };
  const page = await openStudio(t, opened(), { 'studio.save': [{ result: { pending }, state: opened({ pending }) }], 'studio.write': [{ state: opened() }] });
  await page.locator('[data-step="0"] .save-step').click();
  await page.locator('#report li').first().waitFor();
  assert.deepEqual(await page.locator('#report li').allTextContents(),
    ['session value → SCRUBBED × 1', 'login “example-user” → login-placeholder × 2']);
  assert.equal(await page.locator('#pending h3').textContent(), 'Fixture one.html, 2 KB');
  assert.deepEqual(await actions(page), ['studio.save']);
  await page.getByRole('button', { name: 'Write' }).click();
  await page.waitForFunction(() => window.bodies.some(([a]) => a === 'studio.write'));
});

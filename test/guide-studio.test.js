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

test('a page state offers only its Recognize marker, a personal value, and a scrub rule', async t => {
  const page = await openStudio(t, opened({ recipe: { ...opened().recipe, states: [{ id: 'sign-in', label: 'Sign in', byHand: 'Sign in.' }] }, stateExact: [false] }));
  await page.locator('[data-state="true"]').getByRole('button', { name: 'Pick', exact: true }).click();
  await page.evaluate(picked => { window.state = { ...window.state, picked }; }, picked);
  await page.locator('#pick h3', { hasText: 'page state 1' }).waitFor();
  assert.deepEqual(await page.locator('#pick input[type=radio]').evaluateAll(radios => radios.map(radio => radio.value)), ['recognize', 'personal', 'collect']);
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
  assert.equal(await card.getByLabel('Value of name').inputValue(), 'tokenName');
  await card.getByRole('button', { name: 'Mark as preset' }).click();
  await card.getByRole('button', { name: 'Add a condition' }).click();
  await card.getByLabel('Operator').selectOption('equals');
  await card.getByRole('button', { name: 'Apply Done' }).click();
  assert.deepEqual(await bodies(page, 'studio.edit'), [
    { op: 'setStep', step: 0, state: false, id: 'one', label: 'Step one', byHand: 'Type the token name.' },
    { op: 'setPreset', step: 0, fill: 'name', parameter: 'name', app: 'tokenName' },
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

// ---- Usability: personal values, the opening address, names, fields ----

test('a picked element answered as a personal value joins the personal values with its kind', async t => {
  const { page } = await answer(t, 'A personal value of yours', async pick => {
    await pick.getByLabel('Kind').selectOption('tokenname');
  });
  await page.waitForFunction(() => window.bodies.some(([a]) => a === 'studio.markPersonal'));
  assert.deepEqual(await bodies(page, 'studio.markPersonal'), [{ kind: 'tokenname', matcher: { named: 'token_name' } }]);
  assert.deepEqual(await bodies(page, 'studio.edit'), []);
});

test('collected personal values show as collected and are not sent back as typed', async t => {
  const page = await openStudio(t, opened({ personal: [
    { kind: 'name', value: 'Ada Lovelace' }, { kind: 'login', value: 'example-user', collected: true },
  ] }));
  assert.deepEqual(await page.locator('#collected li').allTextContents(), ['login “example-user” collected by the recipe\'s scrub rule']);
  assert.deepEqual(await page.locator('#personal .personal .value').evaluateAll(inputs => inputs.map(input => input.value)), ['Ada Lovelace']);
  await page.locator('#personal').getByRole('button', { name: 'Use these values' }).click();
  assert.deepEqual(await bodies(page, 'studio.personal'), [{ values: [{ kind: 'name', value: 'Ada Lovelace' }] }]);
});

test('the opening address shows with the app values, and Open with presets loads it', async t => {
  const address = 'https://example.com/settings/tokens/new?name=agent-credentials-broker%202026-12-01';
  const page = await openStudio(t, opened({ openAddress: address }));
  assert.equal(await page.locator('#open-address').textContent(), address);
  await page.getByRole('button', { name: 'Open with presets' }).click();
  await page.waitForFunction(() => window.bodies.some(([a]) => a === 'studio.openPresets'));
  const closed = await openStudio(t, opened({ openAddress: address, window: false }));
  assert.equal(await closed.getByRole('button', { name: 'Open with presets' }).isDisabled(), true);
});

test('a preset with fixed text sends the text', async t => {
  const page = await openStudio(t, opened({
    recipe: { ...opened().recipe, steps: [step('one', {
      read: { contents: { kind: 'selection', control: { label: 'Contents' }, options: { write: 'Read and write' } } },
      fill: [{ field: 'contents', label: 'Contents', control: { label: 'Contents' }, set: 'option', app: 'contentsAccess', options: { write: 'Read and write' }, reading: 'contents' }],
    }), step('two')] },
  }));
  const card = page.locator('[data-step="0"][data-state="false"]');
  await card.locator('summary', { hasText: 'presets' }).click();
  await card.getByLabel('Parameter of contents').fill('contents');
  await card.getByLabel('Value of contents').selectOption('');
  await card.getByLabel('Fixed text of contents').fill('write');
  await card.getByRole('button', { name: 'Mark as preset' }).click();
  assert.deepEqual(await bodies(page, 'studio.edit'), [{ op: 'setPreset', step: 0, fill: 'contents', parameter: 'contents', value: 'write' }]);
});

test('a preset shows what its parameter carries and can be removed', async t => {
  const page = await openStudio(t, opened({
    recipe: { ...opened().recipe, open: 'https://example.com/settings/tokens/new?contents=write', steps: [step('one', {
      fill: [{ field: 'contents', label: 'Contents', control: { label: 'Contents' }, set: 'option', app: 'contentsAccess', options: { write: 'Read and write' }, reading: 'contents' }],
      preset: [{ fill: 'contents', parameter: 'contents' }],
    }), step('two')] },
  }));
  const card = page.locator('[data-step="0"][data-state="false"]');
  await card.locator('summary', { hasText: 'presets (1)' }).click();
  assert.equal(await card.getByLabel('Value of contents').inputValue(), '');
  assert.equal(await card.getByLabel('Fixed text of contents').inputValue(), 'write');
  await card.getByRole('button', { name: 'Not preset' }).click();
  assert.deepEqual(await bodies(page, 'studio.edit'), [{ op: 'setPreset', step: 0, fill: 'contents', parameter: '' }]);
});

test('New recipe prefills the name from the site of the starting address and says what the name is for', async t => {
  const page = await openStudio(t, home());
  assert.match(await page.locator('#name-help').textContent(), /guides\/NAME\.json.*configuration app/);
  for (const [address, name] of [
    ['https://github.com/settings/tokens', 'github-'], ['https://api.bitbucket.org/', 'bitbucket-'],
    ['https://www.example.co.uk/x', 'example-'], ['https://192.0.2.1/', 'recipe-'],
  ]) {
    await page.fill('#new-address', address);
    assert.equal(await page.inputValue('#new-name'), name, address);
  }
  // Tab moves on to the name with the caret after the suggestion.
  await page.fill('#new-address', 'https://github.com/settings/tokens');
  await page.press('#new-address', 'Tab');
  await page.keyboard.type('new-token');
  assert.equal(await page.inputValue('#new-name'), 'github-new-token');
  // A name that the developer changed stays.
  await page.fill('#new-address', 'https://bitbucket.org/');
  assert.equal(await page.inputValue('#new-name'), 'github-new-token');
  await page.getByRole('button', { name: 'New recipe' }).click();
  assert.deepEqual(await bodies(page, 'studio.new'), [{ name: 'github-new-token', address: 'https://bitbucket.org/' }]);
});

test('the values the app fills in say what they are for', async t => {
  const page = await openStudio(t, home());
  assert.equal(await page.locator('#values h2').textContent(), 'Values the app fills in');
  assert.match(await page.locator('#values p.mu').textContent(), /configuration app types into the form when the guide fills a step.*opening address/);
});

test('no text field of the studio capitalizes, corrects, or checks spelling', async t => {
  const plain = page => page.locator('input, textarea').evaluateAll(fields => fields
    .filter(field => field.getAttribute('autocapitalize') !== 'off' || field.getAttribute('autocorrect') !== 'off' || field.getAttribute('spellcheck') !== 'false')
    .map(field => field.outerHTML));
  const homePage = await openStudio(t, home([{ name: 'github-new-token', service: 'github', version: 1, steps: 5 }]));
  await homePage.getByRole('button', { name: 'Add value' }).click();
  assert.ok(await homePage.locator('input, textarea').count() > 5);
  assert.deepEqual(await plain(homePage), []);
  const recipePage = await openStudio(t, opened({
    picked, personal: [{ kind: 'login', value: 'example-user' }],
    recipe: { ...opened().recipe, states: [{ id: 'sign-in', label: 'Sign in', byHand: 'Sign in.' }], steps: [step('one', {
      read: { name: { kind: 'match', control: { label: 'Token name' }, app: 'tokenName' } },
      fill: [{ field: 'name', label: 'Name', control: { label: 'Token name' }, set: 'text', app: 'tokenName', reading: 'name' }],
    }), step('two')] },
  }));
  for (const choice of ['A field to fill', 'A state to read', "The step's next action", 'A personal value of yours']) {
    await recipePage.getByRole('radio', { name: choice }).check();
    if (choice === 'A field to fill') await recipePage.getByLabel('Set by').selectOption('option');
    assert.deepEqual(await plain(recipePage), [], choice);
  }
  await recipePage.locator('[data-step="0"]').getByRole('button', { name: 'Add a condition' }).click();
  assert.ok(await recipePage.locator('textarea').count() >= 3);
  assert.deepEqual(await plain(recipePage), []);
});

// ---- Drafts survive redraws ----

test('New recipe refused for its name keeps the starting address and the name as typed', async t => {
  const error = 'A name has lowercase letters, digits, and hyphens.';
  const page = await openStudio(t, home(), { 'studio.new': [{ error }] });
  await page.fill('#new-address', 'https://example.test/settings/tokens');
  assert.equal(await page.inputValue('#new-name'), 'example-');
  await page.getByRole('button', { name: 'New recipe' }).click();
  await page.locator('#new-error', { hasText: error }).waitFor();
  assert.equal(await page.inputValue('#new-address'), 'https://example.test/settings/tokens');
  assert.equal(await page.inputValue('#new-name'), 'example-');
  // The name still follows the address, and finishing it sends both.
  await page.fill('#new-address', 'https://github.com/settings/tokens');
  assert.equal(await page.inputValue('#new-name'), 'github-');
});

test('Use these values keeps the unsaved edits of the other sections', async t => {
  const page = await openStudio(t, home(), { 'studio.personal': [{ state: { ...home(), personal: [{ kind: 'login', value: 'synthetic-login' }] } }] });
  await page.fill('#new-address', 'https://example.test/settings/tokens');
  await page.locator('#personal').getByRole('button', { name: 'Add value' }).click();
  await page.locator('#personal .value').fill('synthetic-login');
  await page.getByLabel('Token name').fill('synthetic token');
  await page.locator('#values').getByRole('button', { name: 'Use these values' }).click();
  await page.waitForFunction(() => window.bodies.some(([a]) => a === 'studio.values'));
  await page.locator('#personal .value').waitFor();
  assert.equal(await page.inputValue('#new-address'), 'https://example.test/settings/tokens');
  assert.deepEqual(await page.locator('#personal .value').evaluateAll(inputs => inputs.map(input => input.value)), ['synthetic-login']);
  // The values that were sent show as the studio has them; the other drafts stay.
  await page.getByLabel('Token name').fill('second draft');
  await page.locator('#personal').getByRole('button', { name: 'Use these values' }).click();
  await page.waitForFunction(() => window.bodies.some(([a]) => a === 'studio.personal'));
  assert.deepEqual(await bodies(page, 'studio.personal'), [{ values: [{ kind: 'login', value: 'synthetic-login' }] }]);
  assert.equal(await page.inputValue('#new-address'), 'https://example.test/settings/tokens');
  assert.equal(await page.getByLabel('Token name').inputValue(), 'second draft');
  // Drafts live in the page's memory only.
  assert.deepEqual(await page.evaluate(() => [localStorage.length, sessionStorage.length, document.cookie]), [0, 0, '']);
});

test('a value marked on the page joins the personal values beside an unsaved draft', async t => {
  const page = await openStudio(t, opened({ personal: [] }));
  await page.locator('#personal').getByRole('button', { name: 'Add value' }).click();
  await page.locator('#personal .value').fill('Ada Lovelace');
  await page.locator('#personal .kind').selectOption('name');
  await page.locator('#personal .value').blur();
  await page.evaluate(() => { window.state = { ...window.state, personal: [{ kind: 'login', value: 'synthetic-login' }] }; });
  await page.locator('#personal .value >> nth=1').waitFor();
  assert.deepEqual(await page.locator('#personal .value').evaluateAll(inputs => inputs.map(input => input.value)), ['Ada Lovelace', 'synthetic-login']);
});

test('a refused edit and a redraw of the recipe keep what the developer typed', async t => {
  const page = await openStudio(t, opened({
    recipe: { ...opened().recipe, steps: [step('one', {
      read: { name: { kind: 'match', control: { label: 'Token name' }, app: 'tokenName' } },
      fill: [{ field: 'name', label: 'Name', control: { label: 'Token name' }, set: 'text', app: 'tokenName', reading: 'name' }],
    }), step('two')] },
  }), { 'studio.edit': [{ error: 'The studio does not have this change.' }] });
  const card = page.locator('[data-step="0"][data-state="false"]');
  await card.getByLabel('By hand').fill('Type the token name.');
  await card.getByLabel('By hand').blur();
  await page.locator('#error', { hasText: 'does not have' }).waitFor();
  assert.equal(await card.getByLabel('By hand').inputValue(), 'Type the token name.');
  await card.locator('summary', { hasText: 'presets' }).click();
  await card.getByLabel('Parameter of name').fill('name');
  await card.getByRole('button', { name: 'Add a condition' }).click();
  await card.getByLabel('Operator').selectOption('equals');
  await card.getByLabel('Fixture state').fill('unprefilled');
  await card.getByLabel('Fixture state').blur();
  // The studio's state changes, and the poll redraws the screen.
  await page.evaluate(() => { window.state = { ...window.state, notice: 'The recipe file changed on disk.' }; });
  await page.locator('#notice').waitFor();
  assert.equal(await card.getByLabel('By hand').inputValue(), 'Type the token name.');
  assert.equal(await card.getByLabel('Parameter of name').inputValue(), 'name');
  assert.equal(await card.getByLabel('Parameter of name').isVisible(), true);
  assert.deepEqual(await card.getByLabel('Operator').evaluateAll(selects => selects.map(select => select.value)), ['equals']);
  assert.equal(await card.getByLabel('Fixture state').inputValue(), 'unprefilled');
});

test('a recipe without steps says where to start', async t => {
  const page = await openStudio(t, opened({ new: true, recipe: { ...opened().recipe, steps: [] }, exact: [] }));
  assert.match(await page.locator('#start-here').textContent(), /press Add the first step\. On the step, press Pick/);
  await page.getByRole('button', { name: 'Add the first step' }).click();
  assert.deepEqual(await bodies(page, 'studio.edit'), [{ op: 'addStep', step: -1 }]);
});

test('a recipe\'s drafts stay with it: another recipe and a removed step start clean', async t => {
  const page = await openStudio(t, opened(), { 'studio.edit': [{ state: opened({ recipe: { ...opened().recipe, steps: [step('one'), step('two')] } }) }] });
  await page.locator('summary', { hasText: 'The recipe:' }).click();
  await page.getByLabel('Title').fill('draft title');
  await page.getByLabel('Title').blur();
  const first = page.locator('[data-step="0"][data-state="false"]');
  await first.getByLabel('Fixture state').fill('unprefilled');
  await first.getByLabel('Fixture state').blur();
  // Removing the step forgets its drafts, though a new step takes its id.
  await first.getByRole('button', { name: 'Remove the step' }).click();
  await page.waitForFunction(() => window.bodies.some(([a, b]) => a === 'studio.edit' && b.op === 'removeStep'));
  assert.equal(await page.locator('[data-step="0"][data-state="false"]').getByLabel('Fixture state').inputValue(), '');
  // Another recipe does not show this one's drafts.
  await page.evaluate(() => { window.state = { ...window.state, name: 'other-token', recipe: { ...window.state.recipe, name: 'other-token', title: 'Other' } }; });
  await page.locator('h1', { hasText: 'other-token' }).waitFor();
  assert.equal(await page.getByLabel('Title').inputValue(), 'Other');
});

test('a marked value that the developer removes from the draft stays removed', async t => {
  const page = await openStudio(t, opened({ personal: [] }));
  await page.locator('#personal').getByRole('button', { name: 'Add value' }).click();
  await page.locator('#personal .value').fill('Ada Lovelace');
  await page.locator('#personal .value').blur();
  await page.evaluate(() => { window.state = { ...window.state, personal: [{ kind: 'login', value: 'synthetic-login' }] }; });
  await page.locator('#personal .value >> nth=1').waitFor();
  await page.locator('#personal .personal').nth(1).getByRole('button', { name: 'Remove' }).click();
  await page.evaluate(() => { window.state = { ...window.state, notice: 'Redrawn.' }; });
  await page.locator('#notice').waitFor();
  assert.deepEqual(await page.locator('#personal .value').evaluateAll(inputs => inputs.map(input => input.value)), ['Ada Lovelace']);
  await page.locator('#personal').getByRole('button', { name: 'Use these values' }).click();
  assert.deepEqual(await bodies(page, 'studio.personal'), [{ values: [{ kind: 'login', value: 'Ada Lovelace' }] }]);
});

test('a proposal chosen with Use stays chosen after a redraw', async t => {
  const page = await openStudio(t, opened({ picked }));
  await page.fill('#picked-matcher', '{"css":"#typed"}');
  await page.locator('#proposals li').first().getByRole('button', { name: 'Use' }).click();
  await page.evaluate(() => { window.state = { ...window.state, notice: 'Redrawn.' }; });
  await page.locator('#notice').waitFor();
  assert.equal(await page.inputValue('#picked-matcher'), '{"label":"Token name"}');
});

// ---- 8: before the GitHub recipes ----

test('Snapshot this page sends its name, shows what was replaced, and writes or discards', async t => {
  const snapshot = { file: '.studio-snapshots/example-token/sign-in.html', size: 3000, address: 'https://example.com/login', report: [
    { kind: 'token', placeholder: 'TOKEN_PLACEHOLDER', count: 1 }, { kind: 'login', value: 'example-user', placeholder: 'login-placeholder', count: 2 },
  ] };
  const page = await openStudio(t, opened({ new: true, recipe: { ...opened().recipe, steps: [] }, exact: [] }), {
    'studio.snapshot': [{ result: { snapshot }, state: opened({ snapshot }) }],
  });
  await page.fill('#snapshot-name', 'sign-in');
  await page.getByRole('button', { name: 'Snapshot this page' }).click();
  await page.locator('#snapshot-pending').waitFor();
  assert.deepEqual(await bodies(page, 'studio.snapshot'), [{ name: 'sign-in' }]);
  assert.equal(await page.locator('#snapshot-pending h3').textContent(), 'Snapshot .studio-snapshots/example-token/sign-in.html, 3 KB');
  assert.deepEqual(await page.locator('#snapshot-report li').allTextContents(),
    ['token → TOKEN_PLACEHOLDER × 1', 'login “example-user” → login-placeholder × 2']);
  assert.match(await page.locator('#snapshot-pending').textContent(), /Git ignores it/);
  await page.getByRole('button', { name: 'Write the snapshot' }).click();
  await page.getByRole('button', { name: 'Discard the snapshot' }).click();
  await page.waitForFunction(() => window.bodies.some(([a]) => a === 'studio.discardSnapshot'));
  assert.deepEqual((await actions(page)).filter(a => a.includes('napshot')), ['studio.snapshot', 'studio.writeSnapshot', 'studio.discardSnapshot']);
  const closed = await openStudio(t, opened({ window: false }));
  assert.equal(await closed.getByRole('button', { name: 'Snapshot this page' }).isDisabled(), true);
});

test('a page state saved before the first step says that it is held, and the first step writes it', async t => {
  const blank = { ...opened().recipe, steps: [], states: [{ id: 'sign-in', label: 'Sign in', recognize: { role: 'heading', text: 'Sign in' }, byHand: 'Sign in.' }] };
  const hold = { file: 'sign-in.html', size: 1024, report: [], hold: true };
  const page = await openStudio(t, opened({ new: true, recipe: blank, exact: [], stateExact: [true] }), {
    'studio.save': [{ result: { pending: hold }, state: opened({ new: true, recipe: blank, exact: [], stateExact: [true], pending: hold }) }],
    'studio.write': [{ result: { held: true }, state: opened({ new: true, recipe: blank, exact: [], stateExact: [true], held: [{ id: 'sign-in', file: 'sign-in.html' }] }) }],
  });
  assert.match(await page.locator('#start-here').textContent(), /sign-in, two-factor, or confirm-access page first, press Add a page state/);
  await page.locator('[data-state="true"] .save-step').click();
  await page.locator('#pending', { hasText: 'holds this page state' }).waitFor();
  assert.deepEqual(await bodies(page, 'studio.save'), [{ fixture: true, step: 0, state: true, as: '' }]);
  await page.getByRole('button', { name: 'Write' }).click();
  await page.locator('[data-state="true"] .held').waitFor();
  assert.equal(await page.locator('[data-state="true"] .held').textContent(), 'Held in memory: sign-in.html. The first saved step writes it.');
  const first = await openStudio(t, opened({ new: true, pending: { file: 'access.html', size: 1024, report: [], held: ['sign-in.html'] } }));
  assert.equal(await first.locator('#held-with').textContent(), 'Write also writes the held page states: sign-in.html.');
});

test('a hand edit during unsaved work asks to reload from disk or keep the working copy', async t => {
  const page = await openStudio(t, opened({ disk: true }), { 'studio.keepMine': [{ state: opened() }] });
  assert.match(await page.locator('#disk').textContent(), /The recipe file changed on disk.*Saving waits for your choice/);
  await page.getByRole('button', { name: 'Reload from disk' }).click();
  await page.getByRole('button', { name: 'Keep mine' }).click();
  await page.locator('#disk').waitFor({ state: 'detached' });
  assert.deepEqual(await actions(page), ['studio.reloadDisk', 'studio.keepMine']);
  const calm = await openStudio(t, opened());
  assert.equal(await calm.locator('#disk').count(), 0);
  // A file that fails the check can only be kept over.
  const broken = await openStudio(t, opened({ disk: true, diskFails: true }));
  assert.match(await broken.locator('#disk').textContent(), /fails the check/);
  assert.equal(await broken.getByRole('button', { name: 'Reload from disk' }).count(), 0);
  assert.equal(await broken.getByRole('button', { name: 'Keep mine' }).count(), 1);
});

test('the scrub rules editor adds, edits, and removes rules', async t => {
  const page = await openStudio(t, opened({ recipe: { ...opened().recipe, scrub: { collect: [
    { kind: 'login', control: { css: 'meta[name=user-login]' }, attribute: 'content' }, { kind: 'name', control: { css: '.vcard-fullname' } },
  ] } } }));
  const rules = page.locator('#scrub-rules');
  await rules.locator('summary').click();
  assert.equal(await rules.locator('summary').textContent(), 'Scrub rules (2)');
  await rules.locator('.collect').nth(1).getByRole('button', { name: 'Remove' }).click();
  await rules.getByRole('button', { name: 'Add a rule' }).click();
  await rules.locator('.collect').nth(1).getByLabel('Kind').fill('org');
  await rules.locator('.collect').nth(1).getByLabel('Matcher').fill('{"css":"a.org"}');
  await rules.getByRole('button', { name: 'Apply the rules' }).click();
  assert.deepEqual(await bodies(page, 'studio.edit'), [{ op: 'setCollect', collect: [
    { kind: 'login', control: { css: 'meta[name=user-login]' }, attribute: 'content' }, { kind: 'org', control: { css: 'a.org' } },
  ] }]);
});

test('a scrub rule answer takes its kind and attribute', async t => {
  const { edit } = await answer(t, 'A scrub rule', async pick => {
    await pick.getByLabel('Kind').selectOption('name');
    await pick.getByLabel('Attribute', { exact: true }).fill('alt');
  });
  assert.deepEqual(edit, { op: 'answer', step: 0, state: false, matcher: { named: 'token_name' }, answer: { as: 'collect', kind: 'name', attribute: 'alt' } });
});

test('a next action has its When editor, and a step without one has none', async t => {
  const next = { label: 'Regenerate', control: { role: 'button', text: 'Regenerate' } };
  const page = await openStudio(t, opened({ recipe: { ...opened().recipe, steps: [
    step('one', { read: { expires: { kind: 'date', control: { css: '#expires' } } }, next }), step('two'),
  ] } }));
  assert.equal(await page.locator('[data-step="1"] details.when').count(), 0);
  const card = page.locator('[data-step="0"][data-state="false"]');
  await card.locator('summary', { hasText: 'Next action offered when (0)' }).click();
  await card.locator('details.when').getByRole('button', { name: 'Add a condition' }).click();
  await card.locator('details.when').getByLabel('Operator').selectOption('before');
  await card.locator('details.when').getByLabel('Days').fill('7');
  await card.getByRole('button', { name: 'Apply When' }).click();
  assert.deepEqual(await bodies(page, 'studio.edit'), [{ op: 'setWhen', step: 0, when: [{ reading: 'expires', op: 'before', days: 7 }] }]);
});

test('the repositories that the app fills in are sent as a list, from the recipe screen too', async t => {
  const page = await openStudio(t, opened({ values: { ...home().values, allRepositories: false, repositories: ['octo/one'] } }));
  const values = page.locator('#values');
  assert.equal(await values.getByLabel('Repositories', { exact: true }).inputValue(), 'octo/one');
  await values.getByLabel('Repositories', { exact: true }).fill('octo/one\nocto/two, octo/three');
  await values.getByRole('button', { name: 'Use these values' }).click();
  assert.deepEqual((await bodies(page, 'studio.values'))[0].repositories, ['octo/one', 'octo/two', 'octo/three']);
  assert.match(await values.locator('p.mu').textContent(), /Done conditions on the open page, at once/);
});

test('a preset whose value none of its field\'s options has is named', async t => {
  const page = await openStudio(t, opened({
    recipe: { ...opened().recipe, steps: [step('one', {
      fill: [{ field: 'expiry', label: 'Expiry', control: { label: 'Expiration' }, set: 'option', app: 'expiryDays', options: { 7: '7 days', 30: '30 days' }, reading: 'expiry' }],
      preset: [{ fill: 'expiry', parameter: 'expires_in' }],
    }), step('two')] },
    presetNotes: [{ step: 0, fill: 'expiry', parameter: 'expires_in', value: '1', options: ['7', '30'] }],
  }));
  const text = 'expires_in=1 is none of the options of expiry (7, 30): the page shows a value that Fill this step cannot choose and Done cannot confirm. Choose one of the options in Values the app fills in, or add an option for it.';
  assert.equal(await page.locator('#preset-notes li').textContent(), text);
  assert.equal(await page.locator('[data-step="0"] .preset-note').textContent(), text);
  assert.equal(await page.locator('[data-step="0"] details.preset').getAttribute('open'), '');
});

// ---- Round 2: GitHub's pages ----

test('Pick on the page needs no step and offers only a personal value and a scrub rule with a pattern', async t => {
  const page = await openStudio(t, opened({ new: true, recipe: { ...opened().recipe, steps: [] }, exact: [] }));
  await page.locator('#personal').getByRole('button', { name: 'Pick on the page' }).click();
  await page.evaluate(picked => { window.state = { ...window.state, picked }; }, picked);
  await page.locator('#pick h3', { hasText: 'for the recipe' }).waitFor();
  assert.deepEqual(await page.locator('#pick input[type=radio]').evaluateAll(radios => radios.map(radio => radio.value)), ['personal', 'collect']);
  assert.deepEqual((await bodies(page, 'studio.pick'))[0], { step: -1, state: false, container: false, scope: null });
  await page.getByRole('radio', { name: 'A scrub rule' }).check();
  await page.locator('#pick').getByLabel('Kind').selectOption('other');
  await page.locator('#pick').getByLabel('Attribute', { exact: true }).fill('href');
  await page.locator('#pick').getByLabel('Pattern', { exact: true }).fill('/tokens/(\\d+)$');
  await page.locator('#pick').getByRole('button', { name: 'Apply' }).click();
  const edits = await bodies(page, 'studio.edit');
  assert.deepEqual(edits[edits.length - 1], { op: 'answer', step: -1, state: false, matcher: { named: 'token_name' },
    answer: { as: 'collect', kind: 'other', attribute: 'href', pattern: '/tokens/(\\d+)$' } });
  // The scrub rules card picks too.
  const rules = page.locator('#scrub-rules');
  await rules.locator('summary').click();
  assert.equal(await rules.getByRole('button', { name: 'Pick on the page' }).count(), 1);
});

test('the scrub rules editor sends a pattern, and the studio\'s own rules for the site are offered', async t => {
  const page = await openStudio(t, opened({ siteRules: 13, recipe: { ...opened().recipe, scrub: { collect: [
    { kind: 'other', control: { css: 'a.token' }, attribute: 'href', pattern: '/tokens/(\\d+)' },
  ] } } }));
  const rules = page.locator('#scrub-rules');
  await rules.locator('summary').click();
  assert.equal(await rules.locator('.collect .pattern').inputValue(), '/tokens/(\\d+)');
  await rules.getByRole('button', { name: 'Apply the rules' }).click();
  assert.match(await page.locator('#site-rules').textContent(), /13 scrub rules of its own for this site/);
  await page.getByRole('button', { name: 'Add the studio\'s rules' }).click();
  assert.deepEqual(await bodies(page, 'studio.edit'), [
    { op: 'setCollect', collect: [{ kind: 'other', control: { css: 'a.token' }, attribute: 'href', pattern: '/tokens/(\\d+)' }] },
    { op: 'addSiteRules' },
  ]);
  const none = await openStudio(t, opened({ siteRules: 0 }));
  assert.equal(await none.locator('#site-rules').count(), 0);
});

test('each answer for a provider\'s own controls sends what the developer chose', async t => {
  const dates = [...appValues, { name: 'expiryDate', kind: 'date' }];
  const withReading = opened({ appValues: dates, picked, recipe: { ...opened().recipe, steps: [step('one', { read: { issues: { kind: 'selection', control: { label: 'Issues' }, options: { write: 'Read and write' } } } }), step('two')] } });
  const run = async (choose, fill) => {
    const page = await openStudio(t, withReading);
    await page.locator('[data-step="0"][data-state="false"]').getByRole('button', { name: 'Pick', exact: true }).click();
    await page.evaluate(picked => { window.state = { ...window.state, picking: false, picked }; }, picked);
    await page.locator('#pick h3').waitFor();
    await page.getByRole('radio', { name: choose }).check();
    await fill(page.locator('#pick'));
    await page.locator('#pick').getByRole('button', { name: 'Apply' }).click();
    const edits = await bodies(page, 'studio.edit');
    return edits[edits.length - 1].answer;
  };
  assert.deepEqual(await run('A field to fill', async pick => {
    await pick.getByLabel('Field', { exact: true }).fill('expiry');
    await pick.getByLabel('Set by').selectOption('date');
    assert.deepEqual(await pick.getByLabel('App value').locator('option').evaluateAll(o => o.map(x => x.value)), ['expiryDate']);
    await pick.getByLabel('Option that shows the date field').fill('Custom');
  }), { as: 'fill', field: 'expiry', label: '', set: 'date', app: 'expiryDate', option: 'Custom' });
  assert.deepEqual(await run('A field to fill', async pick => {
    await pick.getByLabel('Field', { exact: true }).fill('add-issues');
    await pick.getByLabel('Set by').selectOption('option');
    await pick.getByLabel('Value', { exact: true }).selectOption('fixed');
    await pick.getByLabel('Option label').fill('Issues');
    await pick.getByLabel('Needed while').selectOption('issues');
  }), { as: 'fill', field: 'add-issues', label: '', set: 'option', option: 'Issues', reading: 'issues' });
  assert.deepEqual(await run('Something the page adds by itself', async pick => {
    await pick.getByLabel('Name', { exact: true }).fill('metadata');
    await pick.getByLabel('Line in the strip').fill('Metadata: Read-only, added by GitHub');
  }), { as: 'added', name: 'metadata', label: 'Metadata: Read-only, added by GitHub' });
  assert.deepEqual(await run("The step's next action", async pick => {
    await pick.getByLabel('Label as the strip shows it').fill('Update');
    await pick.getByLabel('Submits').check();
    await pick.getByLabel('After a fill').check();
  }), { as: 'next', label: 'Update', submits: true, afterFill: true });
});

test('Write names each file that it replaces or removes and says so on its button', async t => {
  const pending = { file: 'permissions.html', size: 2048, report: [], replaces: ['permissions.html'], removes: ['old-step.html'] };
  const page = await openStudio(t, opened({ pending }));
  assert.equal(await page.locator('#replaces').textContent(), 'Write replaces permissions.html.');
  assert.equal(await page.locator('#removes').textContent(), 'Write removes old-step.html, whose step the recipe no longer has.');
  assert.equal(await page.getByRole('button', { name: 'Write', exact: true }).count(), 0);
  await page.getByRole('button', { name: 'Write and replace' }).click();
  await page.waitForFunction(() => window.bodies.some(([a]) => a === 'studio.write'));
  assert.deepEqual(await bodies(page, 'studio.write'), [{ replace: true }]);
  // A save of the recipe alone that removes fixtures shows the same panel.
  const recipeOnly = await openStudio(t, opened({ pending: { size: 0, report: [], removes: ['old-step.html'] } }));
  assert.equal(await recipeOnly.locator('#pending h3').textContent(), 'The recipe');
  // A plain write says Write and sends nothing more.
  const plain = await openStudio(t, opened({ pending: { file: 'one.html', size: 1024, report: [] } }));
  await plain.getByRole('button', { name: 'Write', exact: true }).click();
  await plain.waitForFunction(() => window.bodies.some(([a]) => a === 'studio.write'));
  assert.deepEqual(await bodies(plain, 'studio.write'), [null]);
});

test('a snapshot whose name is in use says so and is written only with Replace the snapshot', async t => {
  const snapshot = { file: '.studio-snapshots/example-token/form.html', size: 1024, address: 'https://example.com/form', report: [], replaces: true };
  const page = await openStudio(t, opened({ snapshot }));
  assert.match(await page.locator('#snapshot-replaces').textContent(), /A snapshot of this name exists/);
  assert.equal(await page.getByRole('button', { name: 'Write the snapshot' }).count(), 0);
  await page.getByRole('button', { name: 'Replace the snapshot' }).click();
  await page.waitForFunction(() => window.bodies.some(([a]) => a === 'studio.writeSnapshot'));
  assert.deepEqual(await bodies(page, 'studio.writeSnapshot'), [{ replace: true }]);
});

test('a personal value takes the part of the element\'s text or attribute that the developer clicks', async t => {
  const values = [{ from: 'text', value: 'Signed in as example-user · example-user/dotfiles' }, { from: 'alt', value: '@example-user' }];
  const page = await openStudio(t, opened({ picked }), { 'studio.pickValues': [{ result: { values } }] });
  await page.locator('[data-step="0"][data-state="false"]').getByRole('button', { name: 'Pick', exact: true }).click();
  await page.evaluate(p => { window.state = { ...window.state, picking: false, picked: p }; }, picked);
  await page.locator('#pick h3').waitFor();
  await page.getByRole('radio', { name: 'A personal value of yours' }).check();
  const pick = page.locator('#pick');
  await pick.getByLabel('Value', { exact: true }).waitFor();
  assert.deepEqual(await bodies(page, 'studio.pickValues'), [{ matcher: { named: 'token_name' } }]);
  assert.equal(await pick.getByLabel('Value', { exact: true }).inputValue(), 'Signed in as example-user · example-user/dotfiles');
  assert.deepEqual(await pick.locator('#value-parts .part').allTextContents(), ['Signed', 'in', 'as', 'example-user', 'dotfiles']);
  await pick.locator('#value-parts .part', { hasText: 'example-user' }).click();
  await pick.getByLabel('From').selectOption('alt');
  assert.equal(await pick.getByLabel('Value', { exact: true }).inputValue(), '@example-user');
  await pick.locator('#value-parts .part', { hasText: 'example-user' }).click();
  await pick.getByRole('button', { name: 'Apply' }).click();
  await page.waitForFunction(() => window.bodies.some(([a]) => a === 'studio.markPersonal'));
  assert.deepEqual(await bodies(page, 'studio.markPersonal'), [{ kind: 'login', matcher: { named: 'token_name' }, value: 'example-user' }]);
});

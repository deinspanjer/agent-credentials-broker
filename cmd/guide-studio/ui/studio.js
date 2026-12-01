// The guide studio's interface. It asks the studio's Go side for its state
// and sends each action through the router (app/router.go); the studio's
// Go side does every check and every write.

export async function call(action, body) {
  const reply = JSON.parse(await globalThis.webkit.messageHandlers.broker.postMessage(JSON.stringify({ action, body })));
  if ('error' in reply) throw new Error(reply.error);
  return reply.result;
}

// What the developer types into the studio is code, matchers, labels, and
// names: no field capitalizes, corrects, or checks its spelling.
const plainText = { autocapitalize: 'off', autocorrect: 'off', spellcheck: 'false' };

// drafts holds what the developer typed into a field and has not yet
// applied, by the field's key, so that a redraw of the screen, after any
// action or a refusal, shows it again. It lives in this page's memory only:
// nothing stores it, and the studio's Go side sees none of it until an
// action sends it.
const drafts = new Map();

const fieldValue = el => (el.type === 'checkbox' ? el.checked : el.value);

// keep gives a field its draft under key, if any, and records each change.
function keep(el, key) {
  el.dataset.keep = key;
  if (drafts.has(key)) {
    if (el.type === 'checkbox') el.checked = drafts.get(key);
    else el.value = drafts.get(key);
  }
  const record = () => drafts.set(key, fieldValue(el));
  el.addEventListener('input', record);
  el.addEventListener('change', record);
}

// settle forgets the drafts under each key or key prefix, once the action
// that applies them has succeeded.
function settle(...prefixes) {
  for (const prefix of prefixes.flat()) {
    for (const key of [...drafts.keys()]) if (key === prefix || key.startsWith(`${prefix}:`)) drafts.delete(key);
  }
}

// h builds an element: attributes, event handlers (on*), and children. A
// field with keep takes and records its draft under that key.
function h(tag, attributes = {}, ...children) {
  const el = document.createElement(tag);
  if (tag === 'input' || tag === 'textarea') {
    for (const [key, value] of Object.entries(plainText)) el.setAttribute(key, value);
  }
  for (const [key, value] of Object.entries(attributes)) {
    if (value === undefined || value === null || value === false || key === 'keep') continue;
    if (key.startsWith('on')) el.addEventListener(key.slice(2), value);
    else if (key === 'value') el.value = value;
    else if (key === 'checked') el.checked = true;
    else el.setAttribute(key, value === true ? '' : value);
  }
  el.append(...children.flat().filter(child => child !== null && child !== undefined && child !== false));
  if (attributes.keep) keep(el, attributes.keep);
  return el;
}

const screen = () => document.getElementById('screen');
let view = null;
let shown = '';
let timer = null;
// The step or page state that picks and fixtures are for.
let target = { step: 0, state: false };
// What the developer is entering after a pick.
let draft = null;
let scope = null;
let routeAsked = '';

// act runs an action, shows its error, and refreshes the screen. On
// success it settles the drafts under done; a refusal keeps every draft.
async function act(action, body, where, done = []) {
  try {
    const result = await call(action, body);
    settle(done);
    await refresh(true);
    return result;
  } catch (error) {
    await refresh(true);
    showError(where, error.message);
    return undefined;
  }
}

function showError(where, text) {
  const el = document.getElementById(where ?? 'error');
  if (el) el.textContent = text;
}

// The drafts that belong to the open recipe, and the recipe they belong to.
const recipeDrafts = ['recipe', 'step', 'state', 'route', 'picked'];
let draftsOf = null;

export async function refresh(force = false) {
  view = await call('studio.state');
  // Another recipe, or none, starts without the last recipe's drafts.
  const open = view.open ? view.recipe.name : null;
  if (open !== draftsOf) {
    settle(recipeDrafts);
    draftsOf = open;
  }
  const key = JSON.stringify({ ...view, counts: null, address: null, next: null, exact: null, stateExact: null });
  const editing = document.activeElement && ['INPUT', 'TEXTAREA', 'SELECT'].includes(document.activeElement.tagName);
  if (force || (key !== shown && !editing)) {
    shown = key;
    screen().replaceChildren(view.open ? recipeScreen() : homeScreen());
  }
  if (view.open) live();
}

export function start() {
  refresh(true);
  clearInterval(timer);
  timer = setInterval(() => { if (view?.open) refresh(); }, 700);
}

// ---- Home ----

function homeScreen() {
  const recipes = view.recipes ?? [];
  return h('div', {},
    h('h1', {}, 'Guide studio'),
    view.notice ? h('p', { role: 'status' }, view.notice) : null,
    h('section', { id: 'recipes' },
      h('h2', {}, 'Recipes'),
      recipes.length === 0 ? h('p', { class: 'mu' }, 'No recipe in guides/ yet.') :
        h('table', {},
          h('tr', {}, ...['Name', 'Service', 'Version', 'Steps', 'Captured', ''].map(t => h('th', {}, t))),
          ...recipes.map(r => h('tr', { class: 'recipe' },
            h('td', {}, r.name, r.failures ? h('ul', { class: 'alert' }, ...r.failures.map(f => h('li', {}, `${f.path}: ${f.text}`))) : null),
            h('td', {}, r.service ?? ''), h('td', {}, r.version ? String(r.version) : ''), h('td', {}, String(r.steps)),
            h('td', {}, r.captured ?? ''),
            h('td', {}, h('button', { onclick: () => act('studio.open', { name: r.name }, 'error'), disabled: !!r.failures }, 'Open'))))),
      h('p', { id: 'error', class: 'error', role: 'alert' })),
    newRecipe(),
    personalValues(),
    appValues());
}

// secondLevels are the labels that, under a two-letter country domain,
// stand for a kind of registrant, as co in example.co.uk.
const secondLevels = ['ac', 'co', 'com', 'edu', 'gov', 'net', 'org'];

// siteLabel is the label of a host that names the site: github for
// github.com, bitbucket for api.bitbucket.org; '' for an IP address or a
// single label. The studio's Go side names a new recipe's service the same way.
export function siteLabel(host) {
  const labels = host.toLowerCase().replace(/^\.+|\.+$/g, '').split('.');
  if (labels.length < 2 || /^\d+$/.test(labels[labels.length - 1])) return '';
  let i = labels.length - 2;
  if (i > 0 && labels[i + 1].length === 2 && secondLevels.includes(labels[i])) i--;
  return labels[i].replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '');
}

// suggestName is the start of a recipe name for a starting address: the
// site's label and a hyphen, for the developer to finish.
function suggestName(address) {
  let host;
  try {
    host = new URL(address.trim()).hostname;
  } catch {
    return '';
  }
  return host ? `${siteLabel(host) || 'recipe'}-` : '';
}

function newRecipe() {
  const address = h('input', { id: 'new-address', 'aria-label': 'Starting address', placeholder: 'https://github.com/settings/tokens', size: 50, keep: 'new:address' });
  const name = h('input', { id: 'new-name', 'aria-label': 'Name', placeholder: 'github-new-token', size: 24, keep: 'new:name' });
  // The name follows the address until the developer changes it.
  address.addEventListener('input', () => {
    const next = suggestName(address.value);
    if (name.value === (drafts.get('new:suggested') ?? '')) {
      name.value = next;
      drafts.set('new:name', next);
    }
    drafts.set('new:suggested', next);
  });
  // Focus leaves the caret after the suggestion, so typing finishes it.
  name.addEventListener('focus', () => setTimeout(() => name.setSelectionRange(name.value.length, name.value.length)));
  return h('section', { id: 'new' },
    h('h2', {}, 'New recipe'),
    h('div', { class: 'row' }, h('label', {}, 'Starting address', address)),
    h('p', { class: 'mu' }, 'Any page of the provider\'s site to start on, such as its settings page; its origin becomes the recipe\'s. The studio builds the opening address later, from the fields you mark as preset.'),
    h('div', { class: 'row' }, h('label', {}, 'Name', name),
      h('button', { class: 'primary', onclick: () => act('studio.new', { name: name.value.trim(), address: address.value.trim() }, 'new-error', 'new') }, 'New recipe')),
    h('p', { class: 'mu', id: 'name-help' }, 'The name is the recipe\'s file, guides/NAME.json, and the name by which the configuration app finds the guide, such as github-new-token.'),
    h('p', { class: 'mu' }, 'The provider\'s page opens in a window of its own. Sign in there; you author the recipe in this window.'),
    h('p', { id: 'new-error', class: 'error', role: 'alert' }));
}

// The kinds of personal value that the studio offers; a recipe's scrub
// rule may collect others.
const personalKinds = [['login', 'login'], ['name', 'name'], ['org', 'org'], ['tokenname', 'token name'], ['other', 'other']];

function kindSelect(kind, attributes = {}) {
  const kinds = personalKinds.some(([value]) => value === kind) ? personalKinds : [...personalKinds, [kind, kind]];
  return h('select', { 'aria-label': 'Kind', ...attributes }, ...kinds.map(([value, text]) => h('option', { value, selected: value === kind }, text)));
}

// listDraft returns the rows of a list that the developer edits as a
// whole: the draft's rows when there is one, followed by each row that the
// studio added since the draft began; otherwise the studio's rows.
function listDraft(key, current, same) {
  const d = drafts.get(key);
  if (!d) return current;
  const rows = [...d.rows, ...current.filter(c => !d.base.some(b => same(b, c)) && !d.rows.some(r => same(r, c)))];
  // The rows shown now are the draft, and what the studio has now its
  // base, so that a row the developer removes stays removed.
  drafts.set(key, { base: current, rows });
  return rows;
}

// recordList records a list's rows as its draft, with the studio's rows
// that the draft began from.
function recordList(key, base, rows) {
  drafts.set(key, { base: drafts.get(key)?.base ?? base, rows });
}

function personalValues() {
  const all = view.personal ?? [];
  const typed = all.filter(p => !p.collected).map(p => ({ kind: p.kind, value: p.value }));
  const same = (a, b) => a.value.trim().toLowerCase() === b.value.trim().toLowerCase();
  const rows = h('div', {});
  const read = () => [...rows.querySelectorAll('.personal')].map(row => ({ kind: row.querySelector('.kind').value, value: row.querySelector('.value').value }));
  const record = () => recordList('personal', typed, read());
  rows.addEventListener('input', record);
  rows.addEventListener('change', record);
  const addRow = (kind = 'login', value = '') => rows.append(h('div', { class: 'row personal' },
    kindSelect(kind, { class: 'kind' }),
    h('input', { class: 'value', 'aria-label': 'Value', value, size: 30 }),
    h('button', { onclick: event => { event.target.parentElement.remove(); record(); } }, 'Remove')));
  listDraft('personal', typed, same).forEach(p => addRow(p.kind, p.value));
  const collected = all.filter(p => p.collected);
  const save = () => act('studio.personal', { values: read().filter(p => p.value.trim() !== '') }, 'personal-error', 'personal');
  return h('section', { id: 'personal' },
    h('h2', {}, 'Your personal values'),
    h('p', { class: 'mu' }, 'Your login, name, and other values that identify you on the provider: type them here, or pick one on the page and answer that it is a personal value. Fixtures show a placeholder in their place, and the studio refuses to write a fixture or recipe that still holds one. They stay in memory until the studio quits and are never written.'),
    rows,
    collected.length ? h('ul', { id: 'collected' }, ...collected.map(p => h('li', { class: 'collected' },
      `${p.kind} “${p.value}”`, ' ', h('span', { class: 'mu' }, 'collected by the recipe\'s scrub rule')))) : null,
    h('div', { class: 'row' }, h('button', { onclick: () => { addRow(); record(); } }, 'Add value'), h('button', { class: 'primary', onclick: save }, 'Use these values')),
    h('p', { id: 'personal-error', class: 'error', role: 'alert' }));
}

function appValues() {
  const v = view.values;
  const name = h('input', { 'aria-label': 'Token name', value: v.tokenName, size: 40, keep: 'values:tokenName' });
  const expiry = h('input', { 'aria-label': 'Expiry in days', type: 'number', value: String(v.expiryDays), min: 1, max: 366, keep: 'values:expiryDays' });
  const level = (label, value, key) => h('select', { 'aria-label': label, keep: `values:${key}` },
    ...['none', 'read', 'write'].map(l => h('option', { value: l, selected: l === value }, l)));
  const contents = level('Contents', v.contents, 'contents');
  const issues = level('Issues', v.issues, 'issues');
  const pulls = level('Pull requests', v.pullRequests, 'pullRequests');
  const all = h('input', { type: 'checkbox', 'aria-label': 'All repositories', checked: v.allRepositories, keep: 'values:allRepositories' });
  return h('section', { id: 'values' },
    h('h2', {}, 'Values the app fills in'),
    h('p', { class: 'mu' }, 'These are the values that the configuration app types into the form when the guide fills a step. The studio uses them to test Fill this step, from the next page you open, and to build the opening address.'),
    h('div', { class: 'row' }, name, expiry, contents, issues, pulls, h('label', {}, all, 'All repositories'),
      h('button', {
        onclick: () => act('studio.values', {
          tokenName: name.value, expiryDays: Number(expiry.value), contents: contents.value, issues: issues.value,
          pullRequests: pulls.value, allRepositories: all.checked, repositories: v.repositories ?? [],
        }, 'values-error', 'values'),
      }, 'Use these values')),
    h('p', { id: 'values-error', class: 'error', role: 'alert' }));
}

// ---- A recipe ----

const edit = (body, where = 'error', done = []) => act('studio.edit', body, where, done);
const json = value => JSON.stringify(value);

function countBadge(key) {
  return h('span', { class: 'count', 'data-count': key, title: 'Elements that the matcher finds on the page' }, '–');
}

// live updates what the page shows without redrawing the screen.
function live() {
  for (const badge of document.querySelectorAll('[data-count]')) {
    const c = view.counts?.[badge.dataset.count];
    badge.textContent = c ? String(c.count) : '–';
    badge.className = 'count ' + (c ? (c.one ? 'one' : 'off') : '');
  }
  const address = document.getElementById('address');
  if (address) address.textContent = view.window ? view.address : 'The page is closed.';
  document.querySelectorAll('[data-step]').forEach(card => {
    const i = Number(card.dataset.step);
    const state = card.dataset.state === 'true';
    const recognized = view.counts?.[`${state ? 'states' : 'steps'}.${i}.recognize`]?.one;
    card.querySelector('.recognized').textContent = recognized ? 'Recognized on this page' : '';
    const next = card.querySelector('.next-outlined');
    if (next) next.textContent = !state && view.next === i ? 'The guide would relay this next action now: its button is outlined on the page. Press it there yourself.' : '';
    const save = card.querySelector('.save-step');
    if (save) save.disabled = !(state ? view.stateExact?.[i] : view.exact?.[i]);
  });
}

function recipeScreen() {
  const r = view.recipe;
  return h('div', {},
    h('div', { class: 'row' },
      h('h1', {}, r.name),
      h('span', { class: 'mu' }, view.new ? 'New, not yet written' : `Version ${r.version}`),
      view.window ? null : h('button', { onclick: () => act('studio.reopen') }, 'Open the page'),
      h('button', { onclick: () => act('studio.save', { fixture: false }, 'error'), title: 'Saves the order of the steps, removed steps, and the recipe\'s own fields. A new or changed step is saved with its own Save step, on its page.' }, 'Save recipe'),
      h('button', { onclick: () => act('studio.close') }, 'Close')),
    h('p', { id: 'address', class: 'mu' }),
    h('div', { class: 'row', id: 'opening' },
      h('span', { class: 'mu' }, 'Opening address'), h('code', { id: 'open-address' }, view.openAddress ?? ''),
      h('button', { onclick: () => act('studio.openPresets', null, 'error'), disabled: !view.window }, 'Open with presets')),
    h('p', { class: 'mu' }, 'The studio builds it from the fields marked as preset and the values the app fills in.'),
    view.notice ? h('p', { role: 'status', id: 'notice' }, view.notice) : null,
    h('p', { id: 'error', class: 'error', role: 'alert' }),
    failures(),
    pendingPanel(),
    routePanel(),
    pickPanel(),
    personalValues(),
    recipeFields(r),
    h('h2', {}, 'Steps'),
    r.steps.length === 0 ? h('section', { id: 'start-here', role: 'status' },
      h('h3', {}, 'Start here'),
      h('p', {}, 'The recipe has no step yet. Sign in in the provider\'s window, then press Add the first step. On the step, press Pick, click the page\'s heading in the provider\'s window, answer The step\'s Recognize marker, and press Apply.')) : null,
    h('button', { class: r.steps.length === 0 ? 'primary' : undefined, onclick: () => edit({ op: 'addStep', step: -1 }) },
      r.steps.length === 0 ? 'Add the first step' : 'Add a step at the start'),
    ...r.steps.map((step, i) => stepCard(r, step, i, false)),
    h('h2', {}, 'Page states'),
    ...(r.states ?? []).map((state, i) => stepCard(r, state, i, true)),
    h('button', { onclick: () => edit({ op: 'addState' }) }, 'Add a page state'));
}

function failures() {
  const list = [...(view.failures ?? []).map(f => `${f.path}: ${f.text}`),
    ...(view.leaks ?? []).map(l => `${l.where}, line ${l.line}: ${l.kind}`)];
  if (list.length === 0) return null;
  return h('section', { id: 'failures', class: 'alert', role: 'alert' },
    h('h3', {}, 'Nothing was written'),
    h('ul', {}, ...list.map(text => h('li', {}, text))));
}

function pendingPanel() {
  const p = view.pending;
  if (!p) return null;
  const rows = (p.report ?? []).map(item => h('li', {},
    item.value ? `${item.kind} “${item.value}” → ${item.placeholder}` : `${item.kind === 'session' ? 'session value' : item.kind} → ${item.placeholder}`,
    ` × ${item.count}`));
  return h('section', { id: 'pending' },
    h('h3', {}, `Fixture ${p.file}, ${Math.ceil(p.size / 1024)} KB`),
    h('p', {}, rows.length ? 'The scrub replaced:' : 'The scrub replaced nothing.'),
    h('ul', { id: 'report' }, ...rows),
    h('div', { class: 'row' },
      h('button', { class: 'primary', onclick: () => act('studio.write', null, 'error') }, 'Write'),
      h('button', { onclick: () => act('studio.discard') }, 'Discard')));
}

function routePanel() {
  if (!routeAsked) return null;
  const route = h('input', { id: 'route', 'aria-label': 'Route', value: routeAsked, size: 40, keep: 'route' });
  return h('section', { id: 'route-panel' },
    h('p', {}, 'No route of the recipe covers this page. Add this route, with * for one segment:'),
    h('div', { class: 'row' }, route,
      h('button', { class: 'primary', onclick: () => saveStep({ route: route.value.trim() }) }, 'Add the route and save'),
      h('button', { onclick: () => { routeAsked = ''; refresh(true); } }, 'Cancel')));
}

async function saveStep(extra = {}) {
  const field = document.getElementById(`as-${target.state ? 's' : ''}${target.step}`);
  const as = field?.value.trim() ?? '';
  try {
    const result = await call('studio.save', { fixture: true, step: target.step, state: target.state, as, ...extra });
    if (!result?.needRoute) settle('route');
    if (result?.pending) settle(field?.dataset.keep ?? []);
    routeAsked = result?.needRoute ?? '';
    await refresh(true);
  } catch (error) {
    routeAsked = '';
    await refresh(true);
    showError('error', error.message);
  }
}

function recipeFields(r) {
  const field = (label, value, key, size = 30) => h('input', { 'aria-label': label, value: value ?? '', size, keep: `recipe:${key}` });
  const title = field('Title', r.title, 'title');
  const service = field('Service', r.service, 'service', 14);
  const credential = field('Credential', r.credential, 'credential', 14);
  const tokenForm = field('Token form', r.tokenForm, 'tokenForm', 14);
  const open = field('Opening address', r.open, 'open', 70);
  const routes = field('Routes', (r.routes ?? []).join(' '), 'routes', 70);
  const languages = field('Languages', (r.languages ?? []).join(' '), 'languages', 10);
  const apply = () => edit({ op: 'setRecipe', recipe: {
    title: title.value, service: service.value, credential: credential.value, tokenForm: tokenForm.value, open: open.value,
    routes: routes.value.split(/\s+/).filter(Boolean), languages: languages.value.split(/\s+/).filter(Boolean),
  } }, 'error', 'recipe');
  return h('details', { class: 'card' },
    h('summary', {}, 'The recipe: title, service, address, routes'),
    h('div', { class: 'row' }, 'Title', title, 'Service', service, 'Credential', credential, 'Token form', tokenForm),
    h('div', { class: 'row' }, 'Opening address', open),
    h('p', { class: 'mu' }, 'Marking a field as preset sets its query parameter here. {tokenName}, {expiryDays}, and the other app values stand for the values the app fills in.'),
    h('div', { class: 'row' }, 'Routes', routes, 'Languages', languages),
    h('button', { onclick: apply }, 'Apply'));
}

// The controls of a step, each with its path for counts and edits.
function controlsOf(step, i) {
  const out = [];
  const at = rest => `steps.${i}.${rest}`;
  if (step.recognize) out.push({ name: 'Recognize', path: 'recognize', key: at('recognize'), matcher: step.recognize });
  for (const [name, reading] of Object.entries(step.read ?? {})) {
    out.push({ name: `Read ${name} (${reading.kind}${reading.app ? ` of ${reading.app}` : ''})`, path: `read.${name}`, key: at(`read.${name}.control`), matcher: reading.control });
  }
  (step.fill ?? []).forEach((fill, j) => out.push({
    name: `Fill ${fill.field}: ${fill.set}${fill.app ? ` from ${fill.app}` : ''}${fill.option ? ` “${fill.option}”` : ''}`,
    path: `fill.${fill.field}`, key: at(`fill.${j}.control`), matcher: fill.control,
  }));
  if (step.next) out.push({ name: `Next action “${step.next.label}”${step.next.submits ? ', submits' : ''}`, path: 'next', key: at('next.control'), matcher: step.next.control });
  if (step.token) out.push({ name: 'Token field', path: 'token', key: at('token'), matcher: step.token });
  return out;
}

function stepCard(r, step, i, state) {
  const where = state ? `states.${i}` : `steps.${i}`;
  // Drafts follow the step by its id, which a reorder keeps.
  const sk = `${state ? 'state' : 'step'}:${step.id}`;
  const id = h('input', { 'aria-label': 'Id', value: step.id, size: 16, keep: `${sk}:id` });
  const label = h('input', { 'aria-label': 'Label', value: step.label, size: 24, keep: `${sk}:label` });
  const byHand = h('textarea', { 'aria-label': 'By hand', rows: 2, keep: `${sk}:byHand` }, step.byHand ?? '');
  const setStep = () => edit({ op: 'setStep', step: i, state, id: id.value.trim(), label: label.value, byHand: byHand.value }, 'error',
    [`${sk}:id`, `${sk}:label`, `${sk}:byHand`]);
  for (const input of [id, label, byHand]) input.addEventListener('change', setStep);
  const controls = state ? (step.recognize ? [{ name: 'Recognize', path: 'recognize', key: `${where}.recognize`, matcher: step.recognize }] : []) : controlsOf(step, i);
  const selected = target.step === i && target.state === state;
  return h('div', { class: 'card' + (selected ? ' selected' : ''), 'data-step': String(i), 'data-state': String(state) },
    h('div', { class: 'row' }, h('h3', {}, `${state ? 'State' : `${i + 1}.`} ${step.label}`), h('span', { class: 'recognized mu' })),
    h('p', { class: 'next-outlined' }),
    h('div', { class: 'row' }, 'Id', id, 'Label', label),
    h('div', { class: 'row' }, 'By hand'), byHand,
    h('table', {}, ...controls.map(c => h('tr', {},
      h('td', {}, c.name), h('td', {}, countBadge(c.key)),
      h('td', {}, matcherInput(c.matcher, `${sk}:matcher:${c.path}`, (value, key) => edit({ op: 'setMatcher', step: i, state, path: c.path, matcher: value }, 'error', key))),
      h('td', {}, h('button', { onclick: () => edit({ op: 'removeControl', step: i, state, path: c.path }) }, 'Remove'))))),
    state ? null : doneEditor(step, i, sk),
    state ? null : presetEditor(step, i, sk),
    h('div', { class: 'row' },
      h('button', { onclick: () => { target = { step: i, state }; pick(false); } }, 'Pick'),
      state ? null : h('button', { onclick: () => { target = { step: i, state }; pick(true); } }, 'Pick a container'),
      state ? null : h('button', { onclick: () => edit({ op: 'moveStep', step: i, by: -1 }), disabled: i === 0 }, 'Up'),
      state ? null : h('button', { onclick: () => edit({ op: 'moveStep', step: i, by: 1 }), disabled: i === r.steps.length - 1 }, 'Down'),
      state ? null : h('button', { onclick: () => edit({ op: 'addStep', step: i }) }, 'Add a step after'),
      h('button', { onclick: () => edit({ op: 'removeStep', step: i, state }, 'error', sk) }, state ? 'Remove the state' : 'Remove the step')),
    h('div', { class: 'row' },
      h('input', { id: `as-${state ? 's' : ''}${i}`, 'aria-label': 'Fixture state', placeholder: 'state, such as unprefilled', size: 22, keep: `${sk}:as` }),
      h('button', { class: 'primary save-step', disabled: true, onclick: () => { target = { step: i, state }; saveStep(); } }, state ? 'Save the state' : 'Save step')),
    !state && step.token ? h('p', { class: 'mu' }, 'This step shows a new token. The studio reads none; delete the token at the provider when the recipe is saved.') : null);
}

// matcherInput edits a matcher as JSON; change applies it.
function matcherInput(matcher, key, apply) {
  const input = h('input', { class: 'matcher', value: json(matcher), 'aria-label': 'Matcher', keep: key });
  input.addEventListener('change', () => {
    try {
      apply(JSON.parse(input.value), key);
    } catch {
      showError('error', 'A matcher is JSON, such as {"label": "Token name"}.');
    }
  });
  return input;
}

const ops = ['set', 'equals', 'includesAll', 'atLeast', 'before'];

// conditionOf reads one row of the Done editor.
function conditionOf(row) {
  const c = { reading: row.querySelector('.reading').value, op: row.querySelector('.op').value };
  const app = row.querySelector('.app').value;
  const value = row.querySelector('.value').value.trim();
  const days = row.querySelector('.days').value.trim();
  if (app) c.app = app;
  if (value) c.value = /^\d+$/.test(value) ? Number(value) : value;
  if (days) c.days = Number(days);
  if (row.querySelector('.not').checked) c.not = true;
  return c;
}

function doneEditor(step, i, sk) {
  const rows = h('div', {});
  const key = `${sk}:done`;
  const record = () => recordList(key, step.done ?? [], [...rows.querySelectorAll('.condition')].map(conditionOf));
  rows.addEventListener('input', record);
  rows.addEventListener('change', record);
  const readings = Object.keys(step.read ?? {});
  const addRow = (c = { reading: readings[0] ?? '', op: 'set' }) => {
    const reading = h('select', { class: 'reading', 'aria-label': 'Reading' }, ...readings.map(name => h('option', { value: name, selected: name === c.reading }, name)));
    const op = h('select', { class: 'op', 'aria-label': 'Operator' }, ...ops.map(o => h('option', { value: o, selected: o === c.op }, o)));
    const app = h('select', { class: 'app', 'aria-label': 'App value' }, h('option', { value: '' }, 'no app value'),
      ...view.appValues.map(v => h('option', { value: v.name, selected: v.name === c.app }, v.name)));
    const value = h('input', { class: 'value', 'aria-label': 'Value', value: c.value === undefined ? '' : String(c.value), size: 10 });
    const days = h('input', { class: 'days', 'aria-label': 'Days', type: 'number', value: c.days === undefined ? '' : String(c.days), size: 4 });
    const not = h('input', { class: 'not', type: 'checkbox', 'aria-label': 'Not', checked: c.not });
    rows.append(h('div', { class: 'row condition' }, reading, op, app, value, days, h('label', {}, not, 'not'),
      h('button', { onclick: event => { event.target.parentElement.remove(); record(); } }, 'Remove')));
  };
  // A draft keeps its own rows; Done has no stable row identity to merge.
  (drafts.get(key)?.rows ?? step.done ?? []).forEach(c => addRow(c));
  const apply = () => edit({ op: 'setDone', step: i, done: [...rows.querySelectorAll('.condition')].map(conditionOf) }, 'error', key);
  return h('details', { class: 'done', open: drafts.has(key) || ((step.done ?? []).length === 0 && readings.length > 0) },
    h('summary', {}, `Done when (${(step.done ?? []).length})`),
    rows,
    h('div', { class: 'row' }, h('button', { onclick: () => { addRow(); record(); }, disabled: readings.length === 0 }, 'Add a condition'),
      h('button', { onclick: apply }, 'Apply Done')));
}

// openValue returns what a query parameter of the opening address carries:
// { app } for an app value written {NAME}, or { fixed } text.
function openValue(open, parameter) {
  const query = (open ?? '').split('?')[1] ?? '';
  for (const part of query.split('&')) {
    const [key, value = ''] = part.split('=');
    if (key !== parameter) continue;
    const app = /^\{(\w+)\}$/.exec(value);
    if (app) return { app: app[1] };
    try {
      return { fixed: decodeURIComponent(value) };
    } catch {
      return { fixed: value };
    }
  }
  return null;
}

function presetEditor(step, i, sk) {
  if (!(step.fill ?? []).length) return null;
  const apps = view.appValues.filter(v => v.kind !== 'list');
  const editing = [...drafts.keys()].some(key => key.startsWith(`${sk}:preset:`));
  return h('details', { class: 'preset', open: editing },
    h('summary', {}, `Fields that the opening address presets (${(step.preset ?? []).length})`),
    h('p', { class: 'mu' }, 'Mark a field as preset on the page that shows it: name the query parameter that sets it and the value it carries. The studio adds the parameter to the opening address, on this page.'),
    ...step.fill.map(fill => {
      const current = (step.preset ?? []).find(p => p.fill === fill.field)?.parameter ?? '';
      const carries = (current && openValue(view.recipe.open, current)) || (fill.app ? { app: fill.app } : { fixed: '' });
      const pk = `${sk}:preset:${fill.field}`;
      const parameter = h('input', { 'aria-label': `Parameter of ${fill.field}`, value: current, size: 16, placeholder: 'query parameter', keep: `${pk}:parameter` });
      const source = h('select', { 'aria-label': `Value of ${fill.field}`, keep: `${pk}:source` },
        ...apps.map(v => h('option', { value: v.name, selected: carries.app === v.name }, `app value ${v.name}`)),
        h('option', { value: '', selected: carries.app === undefined }, 'fixed text'));
      const fixed = h('input', { 'aria-label': `Fixed text of ${fill.field}`, value: carries.fixed ?? '', size: 12, placeholder: 'such as write', keep: `${pk}:fixed` });
      const set = () => {
        const body = { op: 'setPreset', step: i, fill: fill.field, parameter: parameter.value.trim() };
        if (body.parameter) {
          if (source.value) body.app = source.value;
          else body.value = fixed.value.trim();
        }
        edit(body, 'error', pk);
      };
      return h('div', { class: 'row' }, fill.field, parameter, source, fixed,
        h('button', { onclick: set }, current ? 'Change the preset' : 'Mark as preset'),
        current ? h('button', { onclick: () => edit({ op: 'setPreset', step: i, fill: fill.field, parameter: '' }, 'error', pk) }, 'Not preset') : null);
    }));
}

// ---- Pick mode ----

async function pick(container) {
  draft = null;
  settle('picked');
  // A scope serves the next pick only.
  const within = scope;
  scope = null;
  try {
    await call('studio.pick', { step: target.step, state: target.state, container, scope: within });
  } catch (error) {
    showError('error', error.message);
  }
  await refresh(true);
}

function pickPanel() {
  if (view.picking) {
    return h('section', { id: 'pick' },
      h('p', {}, 'Click an element on the page. The click does not reach the page. Esc cancels.'),
      h('button', { onclick: () => act('studio.cancelPick') }, 'Cancel pick'));
  }
  const picked = view.picked;
  if (!picked) return null;
  const proposals = picked.proposals ?? [];
  const best = proposals.find(p => p.one) ?? proposals[0];
  const matcher = h('input', { class: 'matcher', id: 'picked-matcher', 'aria-label': 'Matcher', value: best ? json(best.matcher) : '', keep: 'picked:matcher' });
  const sendCount = () => {
    try {
      call('studio.count', { matcher: JSON.parse(matcher.value) });
    } catch {
      // The count waits for valid JSON.
    }
  };
  matcher.addEventListener('input', sendCount);
  sendCount();
  const last = !target.state && target.step === view.recipe.steps.length - 1;
  const personal = ['personal', 'A personal value of yours, such as your login'];
  const kinds = target.state ? [['recognize', 'The Recognize marker'], personal] : [
    ['recognize', 'The step\'s Recognize marker'], ['fill', 'A field to fill'], ['read', 'A state to read'],
    ['next', 'The step\'s next action'], ...(last ? [['token', 'The token field']] : []), personal];
  draft ??= { as: kinds[0][0] };
  const details = h('div', { id: 'answer-details' });
  const showDetails = () => details.replaceChildren(...answerFields(draft, picked));
  showDetails();
  return h('section', { id: 'pick' },
    h('h3', {}, `Picked ${picked.tag}${picked.role ? ` (${picked.role})` : ''} for ${target.state ? 'page state' : 'step'} ${target.step + 1}`),
    h('ul', { id: 'proposals' }, ...proposals.map(p => h('li', {},
      // The input event records the draft and sends the count.
      h('button', { onclick: () => { matcher.value = json(p.matcher); matcher.dispatchEvent(new Event('input')); } }, 'Use'), ' ',
      h('code', {}, json(p.matcher)), ' ', h('span', { class: 'count ' + (p.one ? 'one' : 'off') }, String(p.count))))),
    h('div', { class: 'row' }, matcher, countBadge('extra')),
    h('fieldset', {}, h('legend', {}, 'What is it?'),
      ...kinds.map(([value, text]) => h('label', {},
        h('input', { type: 'radio', name: 'as', value, checked: draft.as === value, onchange: () => { draft = { as: value }; showDetails(); } }), text))),
    details,
    h('div', { class: 'row' },
      h('button', { class: 'primary', onclick: () => applyAnswer(matcher) }, 'Apply'),
      h('button', { onclick: () => { scope = JSON.parse(matcher.value); act('studio.count', { matcher: null }); } }, 'Use as the scope of the next pick'),
      h('button', { onclick: () => { draft = null; act('studio.cancelPick'); } }, 'Done')),
    h('p', { id: 'answer-error', class: 'error', role: 'alert' }));
}

// optionLines reads "key = label" lines.
const optionLines = text => Object.fromEntries(text.split('\n').map(line => line.split('=').map(part => part.trim()))
  .filter(([key, label]) => key && label));

function answerFields(d, picked) {
  const input = (key, label, size = 20) => {
    const el = h('input', { 'aria-label': label, value: d[key] ?? '', size });
    el.addEventListener('input', () => { d[key] = el.value; });
    return h('label', {}, label, el);
  };
  const select = (key, label, options, onchange) => {
    const el = h('select', { 'aria-label': label }, ...options.map(([value, text]) => h('option', { value, selected: d[key] === value }, text)));
    d[key] ??= options[0]?.[0] ?? '';
    el.addEventListener('change', () => { d[key] = el.value; onchange?.(); });
    return h('label', {}, label, el);
  };
  const options = (label) => {
    const el = h('textarea', { 'aria-label': label, rows: 3, placeholder: 'value = label on the page, one per line' },
      d.optionsText ?? (picked.options ?? []).map(o => ` = ${o}`).join('\n'));
    d.optionsText = el.value;
    el.addEventListener('input', () => { d.optionsText = el.value; });
    return h('label', {}, label, el);
  };
  const apps = view.appValues.map(v => [v.name, `${v.name} (${v.kind})`]);
  const redraw = () => document.getElementById('answer-details')?.replaceChildren(...answerFields(d, picked));
  switch (d.as) {
    case 'fill': {
      const out = [input('field', 'Field'), input('label', 'Label'),
        select('set', 'Set by', [['text', 'typing text'], ['option', 'choosing an option'], ['check', 'checking a box']], redraw)];
      if (d.set === 'text') out.push(select('app', 'App value', apps));
      if (d.set === 'option') {
        out.push(select('source', 'Value', [['app', 'an app value'], ['fixed', 'a fixed option label']], redraw));
        if (d.source === 'fixed') out.push(input('option', 'Option label', 30));
        else out.push(select('app', 'App value', apps), options('Options'));
      }
      return out;
    }
    case 'read': {
      const out = [input('name', 'Name'), select('kind', 'Kind', ['set', 'count', 'date', 'selection', 'match'].map(k => [k, k]), redraw)];
      if (d.kind === 'selection') out.push(options('Options'));
      if (d.kind === 'match') out.push(select('app', 'App value', apps));
      return out;
    }
    case 'next':
      return [input('label', 'Label as the strip shows it', 24), h('label', {},
        h('input', { type: 'checkbox', 'aria-label': 'Submits', checked: d.submits, onchange: event => { d.submits = event.target.checked; } }), 'It submits the form')];
    case 'personal': {
      d.kind ??= 'login';
      const kind = kindSelect(d.kind);
      kind.addEventListener('change', () => { d.kind = kind.value; });
      return [h('label', {}, 'Kind', kind),
        h('p', { class: 'mu' }, 'The element\'s text joins your personal values for this session, as if you typed it. It is never written.')];
    }
    default:
      return [];
  }
}

function applyAnswer(matcherInputEl) {
  let matcher;
  try {
    matcher = JSON.parse(matcherInputEl.value);
  } catch {
    showError('answer-error', 'A matcher is JSON, such as {"label": "Token name"}.');
    return;
  }
  const d = draft;
  if (d.as === 'personal') {
    markPersonal(d.kind ?? 'login', matcher);
    return;
  }
  const answer = { as: d.as };
  if (d.as === 'fill') {
    Object.assign(answer, { field: d.field ?? '', label: d.label ?? '', set: d.set });
    if (d.set === 'text') answer.app = d.app;
    if (d.set === 'option' && d.source === 'fixed') answer.option = d.option ?? '';
    if (d.set === 'option' && d.source !== 'fixed') Object.assign(answer, { app: d.app, options: optionLines(d.optionsText ?? '') });
  } else if (d.as === 'read') {
    Object.assign(answer, { name: d.name ?? '', kind: d.kind });
    if (d.kind === 'selection') answer.options = optionLines(d.optionsText ?? '');
    if (d.kind === 'match') answer.app = d.app;
  } else if (d.as === 'next') {
    Object.assign(answer, { label: d.label ?? '', submits: !!d.submits });
  }
  draft = null;
  edit({ op: 'answer', step: target.step, state: target.state, matcher, answer }, 'answer-error');
}

async function markPersonal(kind, matcher) {
  try {
    await call('studio.markPersonal', { kind, matcher });
    draft = null;
    await refresh(true);
  } catch (error) {
    await refresh(true);
    showError('answer-error', error.message);
  }
}

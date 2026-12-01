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
// The step or page state that picks and fixtures are for; a pick for the
// recipe itself, a personal value or a scrub rule, has page set.
let target = { step: 0, state: false };
const pickForRecipe = () => { target = { step: -1, state: false, page: true }; pick(false); };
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
const recipeDrafts = ['recipe', 'step', 'state', 'route', 'picked', 'snapshot'];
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
    h('div', { class: 'row' }, h('button', { onclick: () => { addRow(); record(); } }, 'Add value'), h('button', { class: 'primary', onclick: save }, 'Use these values'),
      view.open ? h('button', { onclick: pickForRecipe, disabled: !view.window, title: 'Pick a value on the page; it needs no step.' }, 'Pick on the page') : null),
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
  const repositories = h('textarea', { 'aria-label': 'Repositories', rows: 2, placeholder: 'OWNER/REPO, one per line, such as octo/example', keep: 'values:repositories' },
    (v.repositories ?? []).join('\n'));
  return h('section', { id: 'values' },
    h('h2', {}, 'Values the app fills in'),
    h('p', { class: 'mu' }, 'These are the values that the configuration app types into the form when the guide fills a step. The studio uses them to test Fill this step and the Done conditions on the open page, at once, and to build the opening address.'),
    h('div', { class: 'row' }, name, expiry, contents, issues, pulls, h('label', {}, all, 'All repositories')),
    h('label', { class: 'mu' }, 'Repositories, as the route grants them, for a Done condition on repositories'), repositories,
    h('div', { class: 'row' },
      h('button', {
        onclick: () => act('studio.values', {
          tokenName: name.value, expiryDays: Number(expiry.value), contents: contents.value, issues: issues.value,
          pullRequests: pulls.value, allRepositories: all.checked, repositories: repositories.value.split(/[\s,]+/).filter(Boolean),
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
    presetNotes(),
    h('div', { class: 'row', id: 'snapshot' },
      h('input', { id: 'snapshot-name', 'aria-label': 'Snapshot name', placeholder: 'name, or empty for the page\'s path', size: 28, keep: 'snapshot:name' }),
      h('button', { onclick: () => act('studio.snapshot', { name: document.getElementById('snapshot-name').value.trim() }, 'error', 'snapshot'), disabled: !view.window,
        title: 'Saves the page as it shows now, scrubbed as a fixture is, to .studio-snapshots/, which Git ignores. It needs no step and works on any page of the recipe\'s origin.' }, 'Snapshot this page')),
    view.notice ? h('p', { role: 'status', id: 'notice' }, view.notice) : null,
    h('p', { id: 'error', class: 'error', role: 'alert' }),
    diskPanel(),
    failures(),
    pendingPanel(),
    snapshotPanel(),
    routePanel(),
    pickPanel(),
    personalValues(),
    view.values ? appValues() : null,
    recipeFields(r),
    scrubRules(r),
    h('h2', {}, 'Steps'),
    r.steps.length === 0 ? h('section', { id: 'start-here', role: 'status' },
      h('h3', {}, 'Start here'),
      h('p', {}, 'The recipe has no step yet. Sign in in the provider\'s window, then press Add the first step. On the step, press Pick, click the page\'s heading in the provider\'s window, answer The step\'s Recognize marker, and press Apply.'),
      h('p', {}, 'If the provider shows a sign-in, two-factor, or confirm-access page first, press Add a page state and save it there with Save the state: the studio holds it in memory and writes it with the first step.')) : null,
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

// reportList shows what the scrub replaced.
function reportList(report, id) {
  const rows = (report ?? []).map(item => h('li', {},
    item.value ? `${item.kind} “${item.value}” → ${item.placeholder}` : `${item.kind === 'session' ? 'session value' : item.kind} → ${item.placeholder}`,
    ` × ${item.count}`));
  return [h('p', {}, rows.length ? 'The scrub replaced:' : 'The scrub replaced nothing.'), h('ul', { id }, ...rows)];
}

function pendingPanel() {
  const p = view.pending;
  if (!p) return null;
  // A write that replaces or removes a file says so, and its button says so.
  const replacing = (p.replaces?.length ?? 0) + (p.removes?.length ?? 0) > 0;
  return h('section', { id: 'pending' },
    h('h3', {}, p.file ? `Fixture ${p.file}, ${Math.ceil(p.size / 1024)} KB` : 'The recipe'),
    ...(p.file ? reportList(p.report, 'report') : []),
    p.hold ? h('p', { class: 'mu' }, 'The recipe has no written step yet, so Write holds this page state in the studio\'s memory and writes it with the first step. Closing the recipe drops it.') : null,
    p.held?.length ? h('p', { class: 'mu', id: 'held-with' }, `Write also writes the held page states: ${p.held.join(', ')}.`) : null,
    p.replaces?.length ? h('p', { class: 'alert', id: 'replaces' }, `Write replaces ${p.replaces.join(', ')}.`) : null,
    p.removes?.length ? h('p', { class: 'alert', id: 'removes' }, `Write removes ${p.removes.join(', ')}, whose step the recipe no longer has.`) : null,
    h('div', { class: 'row' },
      replacing
        ? h('button', { class: 'primary', onclick: () => act('studio.write', { replace: true }, 'error') }, 'Write and replace')
        : h('button', { class: 'primary', onclick: () => act('studio.write', null, 'error') }, 'Write'),
      h('button', { onclick: () => act('studio.discard') }, 'Discard')));
}

function snapshotPanel() {
  const p = view.snapshot;
  if (!p) return null;
  return h('section', { id: 'snapshot-pending' },
    h('h3', {}, `Snapshot ${p.file}, ${Math.ceil(p.size / 1024)} KB`),
    h('p', { class: 'mu' }, `Of ${p.address}. A snapshot is for designing a recipe against the provider's page; Git ignores it, and no test reads it.`),
    p.replaces ? h('p', { class: 'alert', id: 'snapshot-replaces' }, 'A snapshot of this name exists. Replace the snapshot writes over it; to keep both, discard this one and snapshot the page again with another name.') : null,
    ...reportList(p.report, 'snapshot-report'),
    h('div', { class: 'row' },
      p.replaces
        ? h('button', { class: 'primary', onclick: () => act('studio.writeSnapshot', { replace: true }, 'error') }, 'Replace the snapshot')
        : h('button', { class: 'primary', onclick: () => act('studio.writeSnapshot', null, 'error') }, 'Write the snapshot'),
      h('button', { onclick: () => act('studio.discardSnapshot') }, 'Discard the snapshot')));
}

// diskPanel asks what to do when the recipe file changed on disk while the
// studio holds unsaved work.
function diskPanel() {
  if (!view.disk) return null;
  return h('section', { id: 'disk', class: 'alert', role: 'alert' },
    h('h3', {}, 'The recipe file changed on disk'),
    view.diskFails
      ? h('p', {}, 'The file fails the check, so the studio keeps running its working copy. Fix the file, or keep the working copy and write over the file\'s edit. Saving waits until then.')
      : h('p', {}, 'The studio keeps running your working copy, which has changes that the file does not: an unsaved step or page state, a fixture that waits for Write, or a held page state. Saving waits for your choice.'),
    h('div', { class: 'row' },
      view.diskFails ? null : h('button', { onclick: () => act('studio.reloadDisk', null, 'error') }, 'Reload from disk'),
      view.diskFails ? null : h('span', { class: 'mu' }, 'runs the file\'s version and drops your unsaved changes'),
      h('button', { onclick: () => act('studio.keepMine', null, 'error') }, 'Keep mine'),
      h('span', { class: 'mu' }, 'keeps your changes; your next save writes over the file\'s changes')));
}

// presetNotes names each preset whose value none of its field's options
// has, such as an expiry of 1 day on a menu of 7, 30, 60, and 90.
function presetNotes() {
  const notes = view.presetNotes ?? [];
  if (notes.length === 0) return null;
  return h('ul', { id: 'preset-notes', class: 'alert' }, ...notes.map(n => h('li', {}, presetNote(n))));
}

const presetNote = n => `${n.parameter}=${n.value} is none of the options of ${n.fill} (${n.options.join(', ')}): the page shows a value that Fill this step cannot choose and Done cannot confirm. Choose one of the options in Values the app fills in, or add an option for it.`;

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

// scrubRules edits the recipe's scrub.collect rules: each names elements,
// by a matcher, whose text, or one attribute, is personal on every page.
function scrubRules(r) {
  const key = 'recipe:collect';
  const current = r.scrub?.collect ?? [];
  const rows = h('div', {});
  const read = () => [...rows.querySelectorAll('.collect')].map(row => ({
    kind: row.querySelector('.kind').value.trim(), matcher: row.querySelector('.matcher').value, attribute: row.querySelector('.attribute').value.trim(),
    pattern: row.querySelector('.pattern').value.trim(),
  }));
  const record = () => drafts.set(key, { rows: read() });
  rows.addEventListener('input', record);
  rows.addEventListener('change', record);
  const addRow = (rule = { kind: 'login', matcher: '', attribute: '', pattern: '' }) => rows.append(h('div', { class: 'row collect' },
    h('input', { class: 'kind', 'aria-label': 'Kind', value: rule.kind, size: 10 }),
    h('input', { class: 'matcher', 'aria-label': 'Matcher', value: rule.matcher, placeholder: '{"css": "meta[name=user-login]"}' }),
    h('input', { class: 'attribute', 'aria-label': 'Attribute', value: rule.attribute, size: 12, placeholder: 'attribute, or text' }),
    h('input', { class: 'pattern', 'aria-label': 'Pattern', value: rule.pattern ?? '', size: 24, placeholder: 'part, such as /u/(\\d+)' }),
    h('button', { onclick: event => { event.target.parentElement.remove(); record(); } }, 'Remove')));
  (drafts.get(key)?.rows ?? current.map(c => ({ kind: c.kind, matcher: json(c.control), attribute: c.attribute ?? '', pattern: c.pattern ?? '' }))).forEach(addRow);
  const apply = () => {
    let collect;
    try {
      collect = read().map(rule => ({ kind: rule.kind, control: JSON.parse(rule.matcher), ...(rule.attribute ? { attribute: rule.attribute } : {}),
        ...(rule.pattern ? { pattern: rule.pattern } : {}) }));
    } catch {
      showError('error', 'A matcher is JSON, such as {"css": "meta[name=user-login]"}.');
      return;
    }
    edit({ op: 'setCollect', collect }, 'error', key);
  };
  // The studio's own rules for the site show outside the card, which is
  // often closed.
  const site = view.siteRules > 0 ? h('p', { id: 'site-rules', role: 'status' },
    `The studio has ${view.siteRules} scrub rules of its own for this site that the recipe lacks: the signed-in login, user ID, and token IDs and names.`,
    ' ', h('button', { onclick: () => edit({ op: 'addSiteRules' }, 'error', key) }, 'Add the studio\'s rules')) : null;
  return h('div', {}, site, h('details', { class: 'card', id: 'scrub-rules', open: drafts.has(key) },
    h('summary', {}, `Scrub rules (${current.length})`),
    h('p', { class: 'mu' }, 'Each rule names elements whose text, or one attribute, is a personal value on every page of the service, such as the signed-in login in a meta tag or the names of other tokens in a list. A pattern takes the value out of part of it: its one group in brackets, such as the token ID in /settings/personal-access-tokens/(\\d+). The studio collects what they find on each page and scrubs it from every fixture and snapshot. A CSS matcher also finds elements that are not shown. Pick on the page and answer A scrub rule to add one from the page.'),
    rows,
    h('div', { class: 'row' }, h('button', { onclick: () => { addRow(); record(); } }, 'Add a rule'), h('button', { onclick: apply }, 'Apply the rules'),
      h('button', { onclick: pickForRecipe, disabled: !view.window }, 'Pick on the page'))));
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
  if (step.next) {
    out.push({ name: `Next action “${step.next.label}”${step.next.submits ? ', submits' : ''}${step.next.afterFill ? ', after a fill' : ''}`, path: 'next', key: at('next.control'), matcher: step.next.control });
  }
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
    state ? null : conditionEditor(step, i, sk, 'done'),
    state || !step.next ? null : conditionEditor(step, i, sk, 'when'),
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
    !state && step.token ? h('p', { class: 'mu' }, 'This step shows a new token. The studio reads none; delete the token at the provider when the recipe is saved.') : null,
    state ? heldNote(step) : null);
}

// heldNote says which fixtures of a page state wait in memory for the
// recipe's first step.
function heldNote(state) {
  const files = (view.held ?? []).filter(held => held.id === state.id).map(held => held.file);
  if (files.length === 0) return null;
  return h('p', { class: 'mu held' }, `Held in memory: ${files.join(', ')}. The first saved step writes it.`);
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

// conditionEditor edits the step's Done condition (which 'done'), or when
// its next action is offered (which 'when').
function conditionEditor(step, i, sk, which) {
  const list = which === 'done' ? step.done ?? [] : step.next?.when ?? [];
  const rows = h('div', {});
  const key = `${sk}:${which}`;
  const record = () => recordList(key, list, [...rows.querySelectorAll('.condition')].map(conditionOf));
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
  // A draft keeps its own rows; a condition has no stable row identity to merge.
  (drafts.get(key)?.rows ?? list).forEach(c => addRow(c));
  const conditions = () => [...rows.querySelectorAll('.condition')].map(conditionOf);
  const apply = () => edit(which === 'done' ? { op: 'setDone', step: i, done: conditions() } : { op: 'setWhen', step: i, when: conditions() }, 'error', key);
  return h('details', { class: which, open: drafts.has(key) || (which === 'done' && list.length === 0 && readings.length > 0) },
    h('summary', {}, which === 'done' ? `Done when (${list.length})` : `Next action offered when (${list.length})`),
    which === 'when' ? h('p', { class: 'mu' }, 'With no condition, the guide offers the next action whenever the step shows and its Done condition fails. With conditions, only while each holds.') : null,
    rows,
    h('div', { class: 'row' }, h('button', { onclick: () => { addRow(); record(); }, disabled: readings.length === 0 }, 'Add a condition'),
      h('button', { onclick: apply }, which === 'done' ? 'Apply Done' : 'Apply When')));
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
  const notes = (view.presetNotes ?? []).filter(n => n.step === i);
  return h('details', { class: 'preset', open: editing || notes.length > 0 },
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
      const note = notes.find(n => n.fill === fill.field);
      return h('div', {}, h('div', { class: 'row' }, fill.field, parameter, source, fixed,
        h('button', { onclick: set }, current ? 'Change the preset' : 'Mark as preset'),
        current ? h('button', { onclick: () => edit({ op: 'setPreset', step: i, fill: fill.field, parameter: '' }, 'error', pk) }, 'Not preset') : null),
        note ? h('p', { class: 'alert preset-note' }, presetNote(note)) : null);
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
  const collect = ['collect', 'A scrub rule: its text, an attribute, or part of one is personal on every page'];
  const kinds = target.page ? [personal, collect] : target.state ? [['recognize', 'The Recognize marker'], personal, collect] : [
    ['recognize', 'The step\'s Recognize marker'], ['fill', 'A field to fill'], ['read', 'A state to read'],
    ['next', 'The step\'s next action'], ...(last ? [['token', 'The token field']] : []),
    ['added', 'Something the page adds by itself, such as GitHub\'s Metadata'], personal, collect];
  draft ??= { as: kinds[0][0] };
  const details = h('div', { id: 'answer-details' });
  const showDetails = () => details.replaceChildren(...answerFields(draft, picked));
  showDetails();
  return h('section', { id: 'pick' },
    h('h3', {}, `Picked ${picked.tag}${picked.role ? ` (${picked.role})` : ''} for ${target.page ? 'the recipe' : `${target.state ? 'page state' : 'step'} ${target.step + 1}`}`),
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
    // A value that these options lack, kept from another kind of answer,
    // gives way to the first option.
    if (!options.some(([value]) => value === d[key])) d[key] = options[0]?.[0] ?? '';
    const el = h('select', { 'aria-label': label }, ...options.map(([value, text]) => h('option', { value, selected: d[key] === value }, text)));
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
      const readings = Object.keys(view.recipe.steps[target.step]?.read ?? {});
      const out = [input('field', 'Field'), input('label', 'Label'),
        select('set', 'Set by', [['text', 'typing text'], ['option', 'choosing an option'], ['check', 'checking a box'], ['date', 'typing a date']], redraw)];
      if (d.set === 'text') out.push(select('app', 'App value', apps));
      if (d.set === 'date') {
        out.push(select('app', 'App value', view.appValues.filter(v => v.kind === 'date').map(v => [v.name, `${v.name} (${v.kind})`])),
          input('option', 'Option that shows the date field', 20),
          h('p', { class: 'mu' }, 'Pick the element around the menu and the date field, such as GitHub\'s expiry. When it shows no date field, the fill first chooses this option, such as Custom. Leave it empty for a date field alone.'));
      }
      if (d.set === 'option') {
        out.push(select('source', 'Value', [['app', 'an app value'], ['fixed', 'a fixed option label']], redraw));
        if (d.source === 'fixed') out.push(input('option', 'Option label', 30));
        else out.push(select('app', 'App value', apps), options('Options'));
      }
      if (readings.length) {
        out.push(select('reading', 'Needed while', [['', 'its own reading is not as the app wants'], ...readings.map(name => [name, `the reading ${name} is not as the app wants`])]),
          h('p', { class: 'mu' }, 'Choose an existing reading for a fill that prepares another, such as choosing Issues under Add permissions before Issues\' level is set: the guide runs it while that reading\'s Done condition fails, before the fills listed after it.'));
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
        h('input', { type: 'checkbox', 'aria-label': 'Submits', checked: d.submits, onchange: event => { d.submits = event.target.checked; } }), 'It submits the form'),
      h('label', {},
        h('input', { type: 'checkbox', 'aria-label': 'After a fill', checked: d.afterFill, onchange: event => { d.afterFill = event.target.checked; } }),
        'Offer it only after a fill on the page, such as Update on a page that edits in place')];
    case 'added':
      return [input('name', 'Name'), input('label', 'Line in the strip', 36),
        h('p', { class: 'mu' }, 'The step counts the element, and while the page shows it, the strip lists this line as added by the page, never as a difference, such as Metadata: Read-only, added by GitHub.')];
    case 'personal': {
      d.kind ??= 'login';
      const kind = kindSelect(d.kind);
      kind.addEventListener('change', () => { d.kind = kind.value; });
      // The element's values are read only for this answer, from the page,
      // scrubbed of what the session already knows.
      const matcherText = document.getElementById('picked-matcher')?.value ?? '';
      if (d.sourcesFor !== matcherText) {
        d.sourcesFor = matcherText;
        d.sources = null;
        d.value = undefined;
        let matcher;
        try { matcher = JSON.parse(matcherText); } catch { matcher = null; }
        call('studio.pickValues', { matcher })
          .then(result => { d.sources = result?.values ?? []; })
          .catch(() => { d.sources = []; })
          .then(redraw);
      }
      if (d.sources === null) return [h('label', {}, 'Kind', kind), h('p', { class: 'mu' }, 'Reading the element…')];
      const sources = d.sources;
      if (sources.length === 0) {
        return [h('label', {}, 'Kind', kind), h('p', { class: 'mu' }, 'The element shows no text or attribute to take a value from: pick another.')];
      }
      if (!sources.some(source => source.from === d.from)) d.from = sources[0].from;
      const source = sources.find(s => s.from === d.from);
      d.value ??= source.value;
      const from = select('from', 'From', sources.map(s => [s.from, s.from === 'text' ? 'its text' : `its ${s.from} attribute`]), () => {
        d.value = sources.find(s => s.from === d.from).value;
        redraw();
      });
      // The parts of the source, so that the developer takes the personal
      // part of a sentence or a path, such as LOGIN in "Signed in as LOGIN"
      // or in "LOGIN/repo-name", by a click.
      const parts = [...new Set(source.value.split(/[\s/@:,;()|·#?=&]+/).filter(part => part.length >= 2))];
      return [h('label', {}, 'Kind', kind), from,
        h('div', { class: 'row', id: 'value-parts' }, h('span', { class: 'mu' }, 'Take'),
          h('button', { onclick: () => { d.value = source.value; redraw(); } }, 'all of it'),
          ...parts.filter(part => part !== source.value).map(part => h('button', { class: 'part', onclick: () => { d.value = part; redraw(); } }, part))),
        input('value', 'Value', 40),
        h('p', { class: 'mu' }, 'Take only the personal part, such as the login in "Signed in as LOGIN", so that every other place that shows it is scrubbed too. The studio checks that the element holds it. It joins your personal values for this session and is never written.')];
    }
    case 'collect': {
      d.kind ??= 'login';
      const kind = kindSelect(d.kind);
      kind.addEventListener('change', () => { d.kind = kind.value; });
      return [h('label', {}, 'Kind', kind), input('attribute', 'Attribute', 14), input('pattern', 'Pattern', 24),
        h('p', { class: 'mu' }, 'The recipe gains a rule: on every page, what the matcher finds, its text or the attribute you name, is scrubbed as a personal value of this kind. A pattern takes part of it, its one group in brackets, such as /u/(\\d+) for the user ID in an avatar\'s address. Edit the matcher to name more elements, such as each token in a list.')];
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
    markPersonal(d.kind ?? 'login', matcher, (d.value ?? '').trim());
    return;
  }
  const answer = { as: d.as };
  if (d.as === 'fill') {
    Object.assign(answer, { field: d.field ?? '', label: d.label ?? '', set: d.set });
    if (d.set === 'text') answer.app = d.app;
    if (d.set === 'option' && d.source === 'fixed') answer.option = d.option ?? '';
    if (d.set === 'option' && d.source !== 'fixed') Object.assign(answer, { app: d.app, options: optionLines(d.optionsText ?? '') });
    if (d.set === 'date') Object.assign(answer, { app: d.app, ...(d.option?.trim() ? { option: d.option.trim() } : {}) });
    if (d.reading) answer.reading = d.reading;
  } else if (d.as === 'read') {
    Object.assign(answer, { name: d.name ?? '', kind: d.kind });
    if (d.kind === 'selection') answer.options = optionLines(d.optionsText ?? '');
    if (d.kind === 'match') answer.app = d.app;
  } else if (d.as === 'next') {
    Object.assign(answer, { label: d.label ?? '', submits: !!d.submits, ...(d.afterFill ? { afterFill: true } : {}) });
  } else if (d.as === 'added') {
    Object.assign(answer, { name: d.name ?? '', label: d.label ?? '' });
  } else if (d.as === 'collect') {
    Object.assign(answer, { kind: d.kind ?? 'login', attribute: (d.attribute ?? '').trim(), ...((d.pattern ?? '').trim() ? { pattern: d.pattern.trim() } : {}) });
  }
  draft = null;
  edit({ op: 'answer', step: target.step, state: target.state, matcher, answer }, 'answer-error');
}

async function markPersonal(kind, matcher, value) {
  try {
    await call('studio.markPersonal', { kind, matcher, ...(value ? { value } : {}) });
    draft = null;
    await refresh(true);
  } catch (error) {
    await refresh(true);
    showError('answer-error', error.message);
  }
}

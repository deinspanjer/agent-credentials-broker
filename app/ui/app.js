import { call } from './bridge.js';
import { inline, render } from './markdown.js';

// The interface text follows one rule: a line appears only if it tells the
// user something to do or something that changes their choice.

// What a screen that needs the daemon says while none runs, by the
// installation's starter (app/starter.go).
export const daemonText = {
  harness: 'The broker is not running. Open the harness that you installed it in, such as OpenChamber, to start it.',
  'launch-agent': 'The broker is not running.',
  '': 'The broker is not running. Install the broker again to record how it starts.',
  start: 'Start runs the broker now and at each login.',
};

const storeNames = { keeper: 'Keeper', onepassword: '1Password', keychain: 'macOS Keychain' };
const readFrom = { keeper: 'Keeper', onepassword: '1Password', keychain: 'the Keychain' };

// Store rows (design.md, "The Store step lists every store").
const storeRows = report => [
  report.keeper
    ? { store: 'keeper', state: 'One step on this Mac', ok: true }
    : { store: 'keeper', state: 'Link each time', line: 'Unlocks with a One-Time Share link each time. Keeper Commander makes it one step.', setUp: true },
  report.onePassword
    ? { store: 'onepassword', state: 'One step through the app', ok: true, account: true }
    : { store: 'onepassword', state: 'Token each time', line: 'Unlocks with a service account token each time.' },
  report.keychain.usable
    ? { store: 'keychain', state: 'Built in', ok: true }
    : { store: 'keychain', state: 'Unavailable', line: sentence(report.keychain.reason), unavailable: true },
];

// The primary Use: the one store with its one-step program, otherwise the one
// store that is ready without an each-time input, otherwise none.
export function primaryStore(report) {
  const oneStep = [report.keeper && 'keeper', report.onePassword && 'onepassword'].filter(Boolean);
  if (oneStep.length === 1) return oneStep[0];
  const ready = [...oneStep, report.keychain.usable && 'keychain'].filter(Boolean);
  return ready.length === 1 ? ready[0] : '';
}

const eachTimeOffer = {
  keeper: 'Continue with a One-Time Share link each time',
  onepassword: 'Continue with a service account token each time',
};

// The unlock methods of the first run, by the daemon's method IDs.
const methodText = {
  touchid: { button: 'Unlock with Touch ID' },
  password: { button: 'Unlock with isle password', prompt: 'Isle password' },
  commander: { button: 'Unlock with Keeper' },
  desktop: { button: 'Unlock with 1Password', hint: '1Password asks you to approve.' },
  share: { button: 'Unlock', prompt: 'Keeper One-Time Share link' },
  token: { button: 'Unlock', prompt: '1Password service account token' },
};

// The done screen's additions. Their flows are not part of this version.
const additions = login => [
  ['Limit credentials to specific projects', `${login ? `This token now serves every ${login} repository` : 'Each token now serves every repository of its account'} that it can reach. Assign an isle or a credential to chosen projects instead.`, 'Choose projects'],
  ['Sign agent commits', 'Commits show as Verified, signed with an SSH key that only agents use. The key needs a passphrase.', 'Set up signing'],
  ['Add another isle', 'A separate set of credentials that unlocks and locks on its own.', 'Add an isle'],
  ['Issues and pull requests in other owners’ repositories', 'A second, narrow token for public repositories you do not own. Each write asks you first.', 'Add the token'],
  ['Bitbucket Cloud', 'Git and the Bitbucket CLI with an Atlassian API token.', 'Add Bitbucket'],
  ['Work as a GitHub App bot', 'Agents act as a bot account. GitHub revokes its tokens when the isle locks.', 'Add an App'],
  ['Unlock when away from this Mac', 'Approve an unlock from a phone or another device when agents need it and you are not at the desk.', 'Set up remote unlock'],
  ['Change the lock deadline', 'Each isle can have its own lock deadline.', 'Change'],
];

export const tokenPage = 'https://github.com/settings/personal-access-tokens/new';

function sentence(text) {
  return text ? text[0].toUpperCase() + text.slice(1).replace(/\.?$/, '.') : '';
}

const el = (tag, className, text) => {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
};

const button = (label, className, onClick) => {
  const node = el('button', className, label);
  node.type = 'button';
  if (onClick) node.addEventListener('click', onClick);
  return node;
};

// A labelled control. The hint describes the control and is not its name.
let fields = 0;
const field = (label, input, hint) => {
  const node = el('div', 'fld');
  input.id = `field-${++fields}`;
  const name = el('label', '', label);
  name.htmlFor = input.id;
  node.append(name, input);
  if (hint) {
    const note = el('span', 'mu sm', hint);
    note.id = `${input.id}-hint`;
    input.setAttribute('aria-describedby', note.id);
    node.append(note);
  }
  return node;
};

const secretInput = placeholder => {
  const input = el('input', 'inp');
  input.type = 'password';
  input.autocomplete = 'off';
  input.spellcheck = false;
  if (placeholder) input.placeholder = placeholder;
  return input;
};

const failure = () => {
  const node = el('p', 'warn');
  node.setAttribute('role', 'alert');
  node.hidden = true;
  return node;
};

const fail = (node, error) => {
  node.textContent = error ? error.message ?? error : '';
  node.hidden = !node.textContent;
};

const clock = new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit' });
const day = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeZone: 'UTC' });
const time = iso => clock.format(new Date(iso));

// Shows how this installation starts the daemon while none runs, with Start
// only for the launch agent. Draws nothing once the daemon runs. started
// runs after Start succeeds.
async function daemonNotice(box, started) {
  box.replaceChildren();
  let state;
  try {
    state = await call('daemon.state');
  } catch (error) {
    box.append(el('p', 'warn', error.message));
    box.hidden = false;
    return false;
  }
  box.hidden = state.running;
  if (state.running) return true;
  box.append(el('p', '', daemonText[state.starter] ?? daemonText['']));
  if (state.starter !== 'launch-agent') return false;
  const start = el('button', 'btn pri', 'Start');
  const failure = el('p', 'warn');
  failure.hidden = true;
  start.addEventListener('click', async () => {
    start.disabled = true;
    start.textContent = 'Starting…';
    failure.hidden = true;
    try {
      const result = await call('daemon.start');
      if (result.running) {
        box.replaceChildren();
        box.hidden = true;
        started?.();
        return;
      }
    } catch (error) {
      failure.textContent = error.message;
      failure.hidden = false;
    }
    start.disabled = false;
    start.textContent = 'Start';
  });
  box.append(start, el('p', 'mu sm', daemonText.start), failure);
  return false;
}

// The first run's state in the interface. Secrets stay in input fields
// until Continue or Unlock sends them, and the fields are cleared then.
const run = { report: null, store: '', oneStep: false, records: [], vaults: [], login: '', checked: null };

const screens = {
  store: { step: 1, title: 'Set up agent credentials', draw: drawStore },
  token: { step: 2, title: 'Git token for agents', draw: drawToken },
  unlock: { step: 3, title: 'Unlock and check', daemon: true, draw: drawUnlock },
  done: { step: 4, title: '', draw: drawDone },
  home: { title: 'Isles', daemon: true, draw: drawHome },
};

// Draws a screen: a first-run step with the step list, or the home screen.
export async function show(name) {
  const screen = screens[name];
  const rail = document.querySelector('.rail');
  rail.hidden = !screen.step;
  for (const [i, step] of [...rail.querySelectorAll('.stp')].entries()) {
    step.classList.toggle('cur', i + 1 === screen.step);
    step.classList.toggle('done', i + 1 < screen.step);
  }
  // A new element per screen, so no listener of an earlier screen remains.
  const main = el('div', 'step');
  document.querySelector('.step').replaceWith(main);
  main.dataset.screen = name;
  main.append(el('h1', '', screen.title));
  let running = true;
  if (screen.daemon) {
    const box = el('div', 'note');
    box.setAttribute('role', 'status');
    box.hidden = true;
    main.append(box);
    running = await daemonNotice(box, () => show(name));
  }
  await screen.draw(main, running);
}

// Starts the first run: detection, then the Store step.
export async function startSetup() {
  Object.assign(run, { report: null, store: '', oneStep: false, records: [], vaults: [], login: '', checked: null });
  run.report = await call('setup.begin');
  await show('store');
}

// Opens on the first step without a configuration, and on the home screen
// with one.
export async function start() {
  try {
    const state = await call('config.state');
    if (state.exists) await show('home');
    else await startSetup();
  } catch (error) {
    const main = document.querySelector('.step');
    main.replaceChildren(el('h1', '', 'Set up agent credentials'), el('p', 'warn', error.message));
  }
}

// ---- Store step ----

function drawStore(main) {
  const report = run.report;
  main.append(el('p', '', 'The broker hands agents credentials you made for them, and only until a deadline.'));
  if (report.configExists) main.append(el('p', 'warn', 'Finishing setup replaces the current config.json.'));
  main.append(el('h2', '', 'Credential store'));
  const list = el('div', 'list');
  const primary = primaryStore(report);
  for (const row of storeRows(report)) list.append(storeRow(row, row.store === primary));
  main.append(list, checkedDisclosure(report));
}

function storeRow(row, primary) {
  const card = el('div', 'card row');
  card.dataset.store = row.store;
  const head = el('div', 'head');
  const name = el('div', 'grow');
  const title = el('div', 'title');
  title.append(el('span', 'name', storeNames[row.store]), el('span', `chip${row.ok ? ' ok' : row.unavailable ? '' : ' warn'}`, row.state));
  name.append(title);
  if (row.line) name.append(el('div', 'sm mu', row.line));
  head.append(name);
  const actions = el('div', 'acts');
  const panel = el('div', 'panel');
  panel.hidden = true;
  const problem = failure();
  if (!row.unavailable) {
    const use = button('Use', primary ? 'btn pri' : 'btn', () => useStore(row, use, panel, problem));
    actions.append(use);
  }
  if (row.setUp) {
    const setUp = button('Set up', 'btn', async () => {
      const open = panel.hidden;
      panel.replaceChildren();
      if (open) panel.append(await setupSteps(row.store, true));
      panel.hidden = !open;
      setUp.textContent = open ? 'Close' : 'Set up';
      setUp.setAttribute('aria-expanded', String(open));
    });
    setUp.setAttribute('aria-expanded', 'false');
    actions.append(setUp);
  }
  head.append(actions);
  card.append(head, problem, panel);
  return card;
}

// A store's setup steps, rendered from app/setup/STORE.md. With recheck,
// they end with Check again, which runs detection and redraws the step.
async function setupSteps(store, recheck) {
  const box = el('div', 'md');
  try {
    const response = await fetch(`setup/${store}.md`);
    box.append(render(await response.text()));
  } catch {
    box.append(el('p', 'warn', 'The setup steps could not be shown.'));
  }
  if (recheck) {
    const again = button('Check again', 'btn pri', async () => {
      again.disabled = true;
      try {
        run.report = await call('setup.recheck');
        await show('store');
      } catch (error) {
        again.disabled = false;
        box.append(el('p', 'warn', error.message));
      }
    });
    box.append(again);
  }
  return box;
}

async function useStore(row, use, panel, problem) {
  fail(problem);
  if (row.account && !panel.querySelector('[data-account]')) {
    // The 1Password app connects to one account, named as its sidebar shows it.
    const account = el('input', 'inp');
    account.dataset.account = '';
    account.autocomplete = 'off';
    account.spellcheck = false;
    const connect = button('Connect', 'btn pri', () => choose({ store: row.store, account: account.value.trim() }, connect, panel, problem, row));
    panel.replaceChildren(field('1Password account', account, 'The account name at the top of the 1Password sidebar.'), connect);
    panel.hidden = false;
    account.focus();
    return;
  }
  await choose({ store: row.store }, use, panel, problem, row);
}

async function choose(choice, control, panel, problem, row) {
  const label = control.textContent;
  control.disabled = true;
  control.textContent = 'Checking…';
  try {
    const ready = await call('setup.store', choice);
    Object.assign(run, { store: ready.store, oneStep: ready.oneStep, records: ready.records ?? [], vaults: ready.vaults ?? [] });
    await show('token');
    return;
  } catch (error) {
    fail(problem, error);
    if (row.store !== 'keychain' && row.ok) {
      // A failed ready check opens the store's steps and offers the
      // each-time method. It tries no other method by itself.
      panel.replaceChildren(await setupSteps(row.store, false),
        button(eachTimeOffer[row.store], 'btn', () => choose({ store: row.store, eachTime: true }, control, panel, problem, row)));
      panel.hidden = false;
    }
  }
  control.disabled = false;
  control.textContent = label;
}

function checkedDisclosure(report) {
  const details = el('details');
  details.append(el('summary', 'sm', 'What was checked on this Mac'));
  const grid = el('div', 'card sm checked');
  const rows = [
    ['Git', report.git.path ? `${report.git.version}, ${report.git.path}` : 'Not found. Install Git 2.46 or later.'],
    ['GitHub CLI', report.gh || 'Not found. Only gh commands need it.'],
    ['Bitbucket CLI', report.bkt || 'Not found. Only Bitbucket needs it.'],
  ];
  for (const [name, value] of rows) grid.append(el('span', '', name), el('span', 'mu', value));
  details.append(grid);
  return details;
}

// ---- Token step ----

function drawToken(main) {
  const store = run.store;
  main.append(el('p', '', 'A GitHub fine-grained personal access token for agents, for every repository of your account.'));
  const login = el('input', 'inp');
  login.autocomplete = 'off';
  login.spellcheck = false;
  login.autocapitalize = 'none';
  login.value = run.login;
  const loginProblem = failure();
  const loginField = field('GitHub username', login, 'The account that the token is for.');
  loginField.append(loginProblem);
  main.append(loginField);
  // add-token-guide draws its guide here.
  const guide = el('div', 'guide');
  guide.dataset.slot = 'guide';
  main.append(guide, byHand(store, run.oneStep));

  const form = { login, valid: () => false, body: () => ({}) };
  if (store === 'keychain') keychainFields(main, form);
  else if (store === 'keeper' && !run.oneStep) keeperLabel(main, form);
  else picker(main, form);

  const problem = failure();
  const next = button('Continue', 'btn pri');
  const update = () => { next.disabled = !login.value.trim() || !form.valid(); };
  form.update = update;
  main.addEventListener('input', update);
  update();
  login.addEventListener('change', async () => {
    try {
      await call('setup.username', { login: login.value.trim() });
      fail(loginProblem);
    } catch (error) { fail(loginProblem, error); }
  });
  next.addEventListener('click', async () => {
    next.disabled = true;
    next.textContent = 'Saving…';
    fail(problem);
    const body = { login: login.value.trim(), ...form.body() };
    // The secrets stay in the fields only until the save ends.
    form.clear?.();
    try {
      await call('setup.save', body);
      run.login = body.login;
      await show('unlock');
      return;
    } catch (error) {
      fail(problem, error);
    } finally {
      body.token = body.password = body.repeat = '';
    }
    next.textContent = 'Continue';
    update();
  });
  main.append(problem, nav(() => backToStore(), next));
}

async function backToStore() {
  try { run.report = await call('setup.recheck'); } catch { /* keep the last report */ }
  await show('store');
}

function nav(back, next) {
  const row = el('div', 'nav');
  row.append(button('Back', 'lnk', back), next);
  return row;
}

function byHand(store, oneStep) {
  const details = el('details');
  details.append(el('summary', 'sm', 'Create it by hand'));
  const steps = el('ol', 'card sm');
  const link = el('a', '', 'Open the GitHub token page');
  link.href = tokenPage;
  const open = el('li');
  open.append(link);
  const access = el('li');
  access.append(...inline('Repository access: **All repositories**. Narrow it on that page if you want.'));
  const permissions = el('li');
  permissions.append(...inline('Permissions: **Contents**, **Issues**, and **Pull requests**, each read and write.'));
  const last = store === 'keychain' ? 'Generate the token and paste it below.'
    : store === 'keeper' && !oneStep ? 'Generate the token, save it in a Keeper record, and type its field below.'
    : `Generate the token, then paste it below to save it in ${storeNames[store]}, or pick the field that holds it.`;
  steps.append(open, access, permissions, el('li', '', last));
  details.append(steps);
  return details;
}

function keychainFields(main, form) {
  const token = secretInput('github_pat_…');
  const password = secretInput('New password');
  const repeat = secretInput('Repeat the password');
  const touch = button('', 'opt on');
  touch.setAttribute('aria-pressed', 'true');
  touch.append(el('span', 'box'), el('span', '', 'Unlock with Touch ID on this Mac'));
  touch.addEventListener('click', () => {
    const on = touch.getAttribute('aria-pressed') !== 'true';
    touch.setAttribute('aria-pressed', String(on));
    touch.classList.toggle('on', on);
  });
  main.append(field('Token', token),
    field('Isle password', password, 'An isle is a set of credentials that unlock and lock together.'),
    field('Repeat the isle password', repeat), touch);
  if (!run.report.touchID) {
    main.append(el('p', 'mu sm', 'Touch ID is not available now. Until it is, macOS asks for the Mac login password or Apple Watch.'));
  }
  form.valid = () => !!token.value && !!password.value && !!repeat.value;
  form.body = () => ({ token: token.value, password: password.value, repeat: repeat.value, touchID: touch.getAttribute('aria-pressed') === 'true' });
  form.clear = () => { token.value = password.value = repeat.value = ''; };
}

const shareNote = 'A share link for this record exposes every field in it. Keep the record for agents only.';

function keeperLabel(main, form) {
  const kind = el('select', 'inp');
  for (const [value, label] of [['custom', 'Custom field label'], ['standard', 'Standard field type']]) {
    const option = el('option', '', label);
    option.value = value;
    kind.append(option);
  }
  const label = el('input', 'inp');
  label.autocomplete = 'off';
  label.spellcheck = false;
  main.append(field('Field kind', kind), field('Field', label, 'Exactly as Keeper shows it, such as the label of a custom field or password.'),
    el('p', 'mu sm', shareNote));
  form.valid = () => !!label.value;
  form.body = () => ({ field: { [kind.value]: label.value } });
}

// Lists a password manager's levels: record and field for Keeper; vault,
// item, and field for 1Password. A held token can be saved as a new entry
// or into a picked field.
function picker(main, form) {
  const keeper = run.store === 'keeper';
  const token = secretInput('github_pat_…');
  const tokenField = field('Token to save', token, `Leave it empty to pick a field that already holds the token.`);
  const box = el('div', 'levels');
  const reference = el('div', 'saved');
  reference.hidden = true;
  const problem = failure();
  const pick = { vault: '', item: '', record: null, field: null, newEntry: false };
  form.valid = () => pick.newEntry ? !!token.value : !!pick.field;
  form.body = () => keeper
    ? pick.newEntry ? { token: token.value, newRecord: true } : { token: token.value, record: pick.record.uid, field: pick.field.mapping }
    : pick.newEntry ? { token: token.value, vault: pick.vault, newItem: true } : { token: token.value, onePassword: pick.field.ref };
  form.clear = () => { token.value = ''; };

  // The new-entry option shows while a token is held, under the name that
  // the first run gives it.
  const refreshNew = (root = box) => {
    for (const option of root.querySelectorAll('[data-new]')) {
      option.hidden = !token.value;
      option.firstChild.textContent = `New ${keeper ? 'record' : 'item'} github-${form.login.value.trim()}`;
    }
  };
  token.addEventListener('input', () => refreshNew());
  form.login.addEventListener('input', () => refreshNew());
  const level = (label, entries, choose, { search, newEntry } = {}) => {
    const group = el('div', 'level');
    group.dataset.level = label;
    group.append(el('h2', '', label));
    const options = el('div', 'options');
    let query;
    if (search) {
      query = el('input', 'inp');
      query.type = 'search';
      query.placeholder = search;
      query.setAttribute('aria-label', search);
      group.append(query);
    }
    const draw = () => {
      const filter = query?.value.toLowerCase() ?? '';
      const shown = entries.filter(e => e.name.toLowerCase().includes(filter));
      const buttons = shown.map(entry => {
        const option = button('', 'opt', () => {
          for (const b of options.children) b.setAttribute('aria-pressed', String(b === option));
          choose(entry);
        });
        option.setAttribute('aria-pressed', 'false');
        option.append(el('span', 'grow', entry.name), el('span', 'mu sm', entry.meta ?? ''));
        return option;
      });
      if (newEntry) {
        const option = button('', 'opt', () => {
          for (const b of options.children) b.setAttribute('aria-pressed', String(b === option));
          newEntry();
        });
        option.setAttribute('aria-pressed', 'false');
        option.dataset.new = '';
        option.append(el('span', 'grow'), el('span', 'mu sm', 'saves the token'));
        buttons.unshift(option);
      }
      options.replaceChildren(...buttons);
      refreshNew(options);
    };
    query?.addEventListener('input', draw);
    draw();
    group.append(options);
    if (!entries.length && !newEntry) group.append(el('p', 'warn sm', keeper
      ? 'This record has no field that holds a secret. Add one in Keeper, or pick another record.'
      : 'Nothing here holds a secret. Pick another one.'));
    return group;
  };

  const clearBelow = depth => {
    while (box.children.length > depth) box.lastChild.remove();
    pick.field = null;
    pick.newEntry = false;
    reference.hidden = true;
    form.update?.();
  };
  const listing = async (depth, action, body, then) => {
    clearBelow(depth);
    fail(problem);
    try {
      then(await call(action, body));
    } catch (error) { fail(problem, error); }
  };
  const picked = text => {
    reference.replaceChildren(el('h2', '', 'Saved reference'), el('div', 'code', text));
    if (keeper) reference.append(el('p', 'mu sm', shareNote));
    reference.hidden = false;
    form.update?.();
  };

  const keeperFields = record => listing(1, 'setup.keeperFields', { record: record.uid }, fields => {
    pick.record = record;
    box.append(level('Field', fields.map(f => ({ name: f.label || f.type, meta: f.kind === 'custom' ? 'custom field' : f.type,
      mapping: f.kind === 'standard' ? { standard: f.type } : { custom: f.label } })), f => {
      pick.field = f;
      pick.newEntry = false;
      picked(`${record.name} › ${f.name}`);
    }));
  });
  const newRecord = () => {
    clearBelow(1);
    pick.newEntry = true;
    picked(`github-${form.login.value.trim()} › Password`);
  };
  const opItems = vault => listing(1, 'setup.onePasswordItems', { vault: vault.id }, list => {
    pick.vault = vault.id;
    box.append(level('Item', list.map(i => ({ id: i.ID, name: i.Title, meta: i.Category })), item => opFields(vault, item),
      { search: 'Search items', newEntry: () => { clearBelow(2); pick.newEntry = true; picked(`${vault.name} › github-${form.login.value.trim()} › credential`); } }));
  });
  const opFields = (vault, item) => listing(2, 'setup.onePasswordFields', { vault: vault.id, item: item.id }, fields => {
    box.append(level('Field', fields.map(f => ({ name: f.Title, meta: f.Concealed ? 'concealed' : '', ref: f })), f => {
      pick.field = f;
      pick.newEntry = false;
      picked(`${vault.name} › ${item.name} › ${f.name}`);
    }));
  });
  const vaults = list => box.append(level('Vault', list.map(v => ({ id: v.ID, name: v.Title })), opItems));

  main.append(tokenField);
  if (keeper) {
    box.append(level('Record', run.records.map(r => ({ uid: r.uid, name: r.title, meta: r.type })), keeperFields,
      { search: 'Search records', newEntry: newRecord }));
  } else if (run.oneStep) {
    vaults(run.vaults);
  } else {
    // Without the app, a service account token lists the vaults that 1Password grants to it.
    const account = secretInput('ops_…');
    const list = button('List vaults', 'btn', async () => {
      list.disabled = true;
      const value = account.value;
      account.value = '';
      await listing(0, 'setup.serviceAccount', { token: value }, vaults);
      list.disabled = false;
    });
    const sa = field('1Password service account token', account, 'The app keeps it until the first unlock, which uses it.');
    sa.append(list);
    main.append(sa);
  }
  main.append(box, problem, reference);
}

// ---- Unlock step ----

async function drawUnlock(main) {
  let methods;
  try {
    methods = await call('setup.methods');
  } catch (error) {
    main.append(el('p', 'warn', error.message));
    return;
  }
  const controls = el('div', 'unlock');
  const result = el('div', 'card checks');
  result.setAttribute('role', 'status');
  result.hidden = true;
  const problem = failure();
  const finish = button('Finish', 'btn pri', async () => {
    await call('setup.leave');
    await show('done');
  });
  finish.disabled = true;

  const unlock = async (method, input, control) => {
    const label = control.textContent;
    control.disabled = true;
    control.textContent = 'Unlocking…';
    fail(problem);
    const body = { method };
    if (input) {
      body.input = input.value;
      input.value = '';
    }
    try {
      run.checked = await call('setup.unlock', body);
      body.input = '';
      controls.replaceChildren();
      result.replaceChildren(...checks(run.checked));
      result.hidden = false;
      finish.disabled = false;
      return;
    } catch (error) {
      body.input = '';
      fail(problem, error);
    }
    control.disabled = false;
    control.textContent = label;
    // A held token serves one unlock; a retry asks for it.
    if (methods.held && method === 'token') {
      methods = await call('setup.methods');
      drawMethods();
    }
  };
  const drawMethods = () => {
    controls.replaceChildren();
    for (const method of methods.methods) {
      const text = methodText[method];
      if (text.hint) controls.append(el('p', '', text.hint));
      if (method === 'token' && methods.held) {
        const go = button('Unlock with the service account token', 'btn pri', () => unlock(method, null, go));
        controls.append(go);
      } else if (text.prompt) {
        const input = secretInput();
        const form = el('form', 'inline');
        const go = el('button', 'btn pri', text.button);
        go.type = 'submit';
        form.append(field(text.prompt, input), go);
        form.addEventListener('submit', event => {
          event.preventDefault();
          if (input.value) unlock(method, input, go);
        });
        controls.append(form);
      } else {
        const go = button(text.button, 'btn pri', () => unlock(method, null, go));
        controls.append(go);
      }
    }
  };
  drawMethods();
  main.append(controls, result, problem, nav(() => show('token'), finish));
}

function checks(checked) {
  const line = (text, sub) => {
    const row = el('div', 'check');
    row.append(el('div', '', text));
    if (sub) row.append(el('div', 'mu sm', sub));
    return row;
  };
  return [
    line(`Token read from ${readFrom[checked.store]}`),
    line(`GitHub account: ${checked.login}`),
    line(checked.tokenExpires ? `Token expires ${day.format(new Date(checked.tokenExpires))}` : 'GitHub reported no expiry for this token.'),
    line(`Locks at ${time(checked.expires)}`),
  ];
}

// ---- Done screen ----

function drawDone(main) {
  const { login, expires } = run.checked;
  main.querySelector('h1').textContent = `Agents can use every ${login} repository`;
  main.append(el('p', '', `As ${login}, until ${time(expires)}. New agent shells pick it up.`));
  const check = el('div', 'card');
  check.append(el('div', '', `To check, run this in a new agent shell in a checkout of a ${login} repository:`), el('div', 'code', 'git fetch'));
  main.append(check, addWhenNeeded(login));
  const links = el('div', 'links');
  links.append(button('Go to the home screen', 'lnk', () => show('home')), button('Run setup again', 'lnk', () => startSetup()));
  main.append(links);
}

// The optional additions, each closed until opened, one open at a time.
function addWhenNeeded(login) {
  const box = el('div', 'additions');
  box.append(el('h2', '', 'Add when needed'));
  const rows = additions(login).map(([title, why, action]) => {
    const card = el('div', 'card addition');
    const toggle = button('', 'opt bare');
    toggle.append(el('span', 'grow', title), el('span', 'chev mu', '›'));
    toggle.setAttribute('aria-expanded', 'false');
    const body = el('div', 'body');
    const act = button(action, 'btn');
    act.disabled = true;
    act.title = 'Not in this version.';
    body.append(el('p', 'mu sm', why), act);
    body.hidden = true;
    toggle.addEventListener('click', () => {
      const open = body.hidden;
      for (const other of rows) {
        other.querySelector('.body').hidden = true;
        other.querySelector('[aria-expanded]').setAttribute('aria-expanded', 'false');
      }
      body.hidden = !open;
      toggle.setAttribute('aria-expanded', String(open));
    });
    card.append(toggle, body);
    return card;
  });
  box.append(...rows);
  return box;
}

// ---- Home screen ----

async function drawHome(main, running) {
  let state;
  try {
    state = await call('config.state');
  } catch (error) {
    main.append(el('p', 'warn', error.message));
    return;
  }
  if (state.failures?.length) {
    const list = el('ul', 'failures');
    list.setAttribute('aria-label', 'Configuration failures');
    for (const f of state.failures) {
      const item = el('li');
      if (f.path) item.append(el('code', '', f.path), ' ');
      item.append(f.text);
      list.append(item);
    }
    main.append(el('p', 'warn', 'config.json fails the check. Fix each setting, then reopen this screen.'), list);
  } else if (state.exists) {
    let status = null;
    const problem = failure();
    if (running) {
      try { status = await call('daemon.status'); } catch (error) { fail(problem, error); }
    }
    const list = el('div', 'list');
    for (const isle of state.isles ?? []) list.append(isleCard(isle, status, problem));
    main.append(list, problem);
  }
  if (state.exists && !state.failures?.length) main.append(addWhenNeeded(state.logins?.length === 1 ? state.logins[0] : ''));
  main.append(button('Run setup again', 'lnk', () => startSetup()));
}

function isleCard(isle, status, problem) {
  const card = el('div', 'card isle');
  card.dataset.isle = isle;
  const [store, name] = [isle.slice(0, isle.indexOf('/')), isle.slice(isle.indexOf('/') + 1)];
  const lease = status?.isles?.find(i => i.isle === isle && Date.parse(i.expires) > Date.now());
  const head = el('div', 'head');
  const title = el('div', 'grow');
  const line = el('div', 'title');
  line.append(el('span', 'name', name), el('span', `chip${lease ? ' ok' : ''}`, status ? lease ? `Unlocked until ${time(lease.expires)}` : 'Locked' : storeNames[store] ?? store));
  title.append(line);
  if (status) title.append(el('div', 'sm mu', storeNames[store] ?? store));
  head.append(title);
  card.append(head);
  if (!status) return card;
  const actions = el('div', 'acts');
  const after = async promise => {
    fail(problem);
    try {
      await promise;
      await show('home');
    } catch (error) { fail(problem, error); }
  };
  for (const method of status.methods.filter(m => m.isle === isle)) {
    const verb = lease ? 'Renew' : 'Unlock';
    if (method.input) {
      const input = secretInput();
      const form = el('form', 'inline');
      const go = el('button', 'btn', `${verb} with ${method.label}`);
      go.type = 'submit';
      form.append(field(method.prompt, input), go);
      form.addEventListener('submit', event => {
        event.preventDefault();
        if (!input.value) return;
        const body = { isle, method: method.id, input: input.value };
        input.value = '';
        go.disabled = true;
        after(call('daemon.unlock', body)).finally(() => { body.input = ''; go.disabled = false; });
      });
      card.append(form);
    } else {
      const go = button(`${verb} with ${method.label}`, 'btn', () => {
        go.disabled = true;
        after(call('daemon.unlock', { isle, method: method.id })).finally(() => { go.disabled = false; });
      });
      actions.append(go);
    }
  }
  if (lease) actions.append(button('Lock', 'btn', () => after(call('daemon.lock', { isle }))));
  head.append(actions);
  return card;
}

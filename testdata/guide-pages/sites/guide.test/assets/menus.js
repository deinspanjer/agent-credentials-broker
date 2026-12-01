// Behavior of the hand-made pages with custom controls, built like
// GitHub's token pages as its snapshots show them: an expiry menu whose
// Custom choice shows a date field, a permission row per permission whose
// level is a menu that the page draws only when its button is pressed,
// Metadata that the page adds by itself, an Add permissions button whose
// panel chooses several permissions and stays open, a Generate token button that
// opens a modal dialog repeating Generate token, and a page that edits in
// place with two Update buttons. window.clicks records every button or link
// click; window.submits counts what would reach the provider.
window.clicks = [];
window.submits = [];
document.addEventListener('click', event => {
  const target = event.target.closest('button, a, [role=menuitemradio], [role=option]');
  if (target) window.clicks.push(target.textContent.replace(/\s+/g, ' ').trim());
}, true);

// A form that would submit counts, whether or not the page lets it.
document.addEventListener('submit', () => window.submits.push('form'), true);

const DAY = 24 * 60 * 60 * 1000;
const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const iso = date => date.toISOString().slice(0, 10);
const human = date => `${months[date.getUTCMonth()]} ${String(date.getUTCDate()).padStart(2, '0')}, ${date.getUTCFullYear()}`;
const today = () => {
  const now = new Date();
  return new Date(Date.UTC(now.getFullYear(), now.getMonth(), now.getDate()));
};
const after = days => new Date(today().getTime() + days * DAY);

// The expiry menu: a button that controls a list it shows and hides, as
// GitHub's action menu does with its popover.
function expiryMenu() {
  const button = document.getElementById('expiry-button');
  const list = document.getElementById('expiry-list');
  if (!button) return;
  const custom = document.getElementById('custom-date');
  for (const item of list.querySelectorAll('[role=menuitemradio]')) {
    const days = item.dataset.value;
    if (/^\d+$/.test(days)) item.querySelector('.label').textContent = `${days} days (${human(after(Number(days)))})`;
    item.addEventListener('click', () => choose(days));
  }
  button.addEventListener('click', () => {
    const open = list.hidden;
    list.hidden = !open;
    button.setAttribute('aria-expanded', String(open));
  });
  function choose(days) {
    for (const item of list.querySelectorAll('[role=menuitemradio]')) item.setAttribute('aria-checked', String(item.dataset.value === days));
    const chosen = list.querySelector(`[data-value="${days}"] .label`).textContent;
    button.querySelector('.label').textContent = chosen;
    document.getElementById('custom-wrapper').hidden = days !== 'custom';
    if (days === 'custom' && !custom.value) custom.value = iso(after(1));
    list.hidden = true;
    button.setAttribute('aria-expanded', 'false');
  }
  const params = new URLSearchParams(location.search);
  const days = params.get('expires_in') ?? '30';
  if (['7', '30', '60', '90'].includes(days)) choose(days);
  else {
    choose('custom');
    if (/^\d+$/.test(days)) custom.value = iso(after(Number(days)));
  }
  custom.min = iso(after(1));
  custom.max = iso(after(366));
}

const levels = { read: 'Read-only', write: 'Read and write' };
const descriptions = { 'Read-only': 'Read access.', 'Read and write': 'Read and write access.' };

// A permission row: its level button draws a menu, labelled by the
// button, at the end of the page, as GitHub's permission selector does.
function row(name, level, removable = true) {
  const li = document.createElement('li');
  li.setAttribute('aria-label', `${name}. More information available below.`);
  li.dataset.permission = name;
  const heading = document.createElement('h3');
  heading.textContent = name;
  li.append(heading);
  const button = document.createElement('button');
  button.type = 'button';
  button.id = `level-${name.toLowerCase().replace(/\s+/g, '-')}`;
  if (removable) {
    button.setAttribute('aria-haspopup', 'true');
    button.setAttribute('aria-expanded', 'false');
  }
  button.innerHTML = '<span class="muted">Access:</span><span class="level"></span>';
  button.querySelector('.level').textContent = level;
  if (removable) button.addEventListener('click', () => levelMenu(button));
  li.append(button);
  if (removable) {
    const remove = document.createElement('button');
    remove.type = 'button';
    remove.setAttribute('aria-label', `Remove ${name}`);
    remove.textContent = '×';
    li.append(remove);
  }
  return li;
}

function levelMenu(button) {
  document.getElementById('level-menu')?.remove();
  if (button.getAttribute('aria-expanded') === 'true') {
    button.setAttribute('aria-expanded', 'false');
    return;
  }
  // The menu appears after the page's next frame, as a framework draws it.
  setTimeout(() => {
    const menu = document.createElement('ul');
    menu.id = 'level-menu';
    menu.setAttribute('role', 'menu');
    menu.setAttribute('aria-labelledby', button.id);
    for (const level of ['Read-only', 'Read and write']) {
      const item = document.createElement('li');
      item.setAttribute('role', 'menuitemradio');
      item.setAttribute('aria-checked', String(button.querySelector('.level').textContent === level));
      item.innerHTML = '<span class="name"></span> <span class="description"></span>';
      item.querySelector('.name').textContent = level;
      item.querySelector('.description').textContent = descriptions[level];
      item.addEventListener('click', () => {
        button.querySelector('.level').textContent = level;
        button.setAttribute('aria-expanded', 'false');
        menu.remove();
        addMetadata();
      });
      menu.append(item);
    }
    document.body.append(menu);
    button.setAttribute('aria-expanded', 'true');
  }, 30);
}

// GitHub adds Metadata, read-only, once any repository permission is set.
function addMetadata() {
  const list = document.getElementById('permission-list');
  if (!list || list.querySelector('[data-permission=Metadata]') || !list.querySelector('[data-permission]')) return;
  list.append(row('Metadata', 'Read-only', false));
}

function permissions() {
  const list = document.getElementById('permission-list');
  if (!list) return;
  const params = new URLSearchParams(location.search);
  for (const [name, key] of [['Contents', 'contents'], ['Issues', 'issues'], ['Pull requests', 'pull_requests']]) {
    const level = levels[params.get(key) ?? list.dataset[key] ?? ''];
    if (level) list.append(row(name, level));
  }
  addMetadata();
}

// Add permissions opens a panel that lists every permission; choosing one
// adds its row at Read-only, and choosing it again removes it. The panel
// stays open until its button is pressed again, as GitHub's does.
function addPermissions() {
  const button = document.getElementById('add-permissions');
  const panel = document.getElementById('permission-panel');
  if (!button || !panel) return;
  const list = document.getElementById('permission-list');
  const listed = name => list.querySelector(`[data-permission="${name}"]`);
  const sync = () => {
    for (const option of panel.querySelectorAll('[role=option]')) option.setAttribute('aria-selected', String(!!listed(option.textContent.trim())));
  };
  button.addEventListener('click', () => {
    const open = panel.hidden;
    sync();
    panel.hidden = !open;
    button.setAttribute('aria-expanded', String(open));
  });
  for (const option of panel.querySelectorAll('[role=option]')) {
    option.addEventListener('click', () => {
      const name = option.textContent.trim();
      if (listed(name)) listed(name).remove();
      else list.append(row(name, 'Read-only'));
      addMetadata();
      sync();
    });
  }
}

function generate() {
  const button = document.getElementById('generate');
  const dialog = document.getElementById('confirm');
  if (!button || !dialog) return;
  button.addEventListener('click', () => dialog.showModal());
  dialog.querySelector('[type=submit]').addEventListener('click', event => {
    event.preventDefault();
    window.submits.push('generate');
    location.assign('/tokens/created');
  });
  dialog.querySelector('.cancel').addEventListener('click', () => dialog.close());
}

function update() {
  for (const button of document.querySelectorAll('.update')) {
    button.addEventListener('click', event => {
      event.preventDefault();
      window.submits.push('update');
      // The page loads again as saved, with the levels that its rows show.
      const saved = new URLSearchParams({ updated: '1' });
      const keys = { Contents: 'contents', Issues: 'issues', 'Pull requests': 'pull_requests' };
      for (const li of document.querySelectorAll('#permission-list [data-permission]')) {
        const level = li.querySelector('.level').textContent;
        const key = keys[li.dataset.permission];
        if (key) saved.set(key, level === 'Read and write' ? 'write' : 'read');
      }
      location.assign(`${location.pathname}?${saved}`);
    });
  }
}

document.addEventListener('DOMContentLoaded', () => {
  expiryMenu();
  permissions();
  addPermissions();
  generate();
  update();
});

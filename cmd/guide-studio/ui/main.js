import { call } from './bridge.js';
import { element, showError } from './elements.js';
import { forgetValues, readState } from './state.js';
import { showHome } from './screens/home.js';
import { showWork } from './screens/work.js';

const screen = document.querySelector('#screen');
const heading = document.querySelector('h1');
let work;
let proposal;
let openedFrom;
let revision = 0;
let reading = false;
let acting = false;
let notified = false;

function drawHome(state) {
  const previous = openedFrom || work;
  openedFrom = undefined;
  work = null;
  screen.replaceChildren();
  const path = showHome(screen, state, proposal, actions);
  if (previous) {
    const row = Array.from(screen.querySelectorAll('button[data-name]'))
      .find(({ dataset }) => dataset.kind === previous.kind && dataset.name === previous.name &&
        (previous.kind !== 'draft' || dataset.site === previous.site));
    (row || screen.querySelector('#address')).focus();
  }
  return path;
}

async function loadHome(request) {
  // The site is already closed. The catalog can be slow or unavailable.
  openedFrom ??= work;
  work = undefined;
  heading.textContent = 'Guide studio';
  heading.parentElement.replaceChildren(heading);
  screen.parentElement.classList.remove('work-panel');
  screen.replaceChildren();
  let state;
  try {
    state = await readState();
  } catch (error) {
    if (request !== revision) return;
    showError(screen, error.message);
    const retry = element('button', 'Retry');
    retry.addEventListener('click', refresh);
    screen.append(retry);
    return;
  }
  if (request !== revision) return;
  const path = drawHome(state);
  if (state.selfCheck) await call('studio.shown', path.textContent);
}

async function refresh() {
  const request = ++revision;
  reading = true;
  try {
    const next = await call('studio.work');
    if (request !== revision) return;
    if (!next) {
      // undefined on launch, null once Home has been drawn.
      if (work === null && !openedFrom) return;
      await loadHome(request);
      return;
    }
    if (!work || next.kind !== work.kind || next.name !== work.name || next.site !== work.site) {
      screen.parentElement.classList.add('work-panel');
      showWork(screen, next, proposal, actions);
    }
    work = next;
    document.querySelector('#page-address').textContent = work.address || 'Loading';
  } catch (error) {
    if (request === revision) showError(document.querySelector('#work-message') || screen, error.message);
  } finally {
    if (request === revision) reading = false;
  }
}

// Native notifications can precede an open's reply (and its proposal), or
// follow a close. Read the authoritative work once the action has settled.
function nativeChange() {
  if (!acting) return refresh();
  notified = true;
}

async function run(target, action, body, apply) {
  if (acting) return;
  acting = true;
  // A read already in flight may be our only notification of a native
  // close. Replace the invalidated read even if this action is refused.
  notified = reading;
  reading = false;
  ++revision;
  const controls = screen.parentElement.querySelectorAll('button:enabled, input:enabled');
  const focused = document.activeElement;
  // Focus the persistent heading *before* AppKit gives the new page the
  // first responder. A later DOM focus() would take keyboard input back.
  if (action === 'studio.explore' || action.endsWith('.open')) heading.focus();
  for (const control of controls) control.disabled = true;
  let changed = false;
  try {
    const result = await call(action, body);
    target.querySelector('[role="alert"]')?.remove();
    changed = apply ? apply(result) : true;
  } catch (error) {
    showError(target, error.message);
  } finally {
    acting = false;
    const update = changed || notified;
    notified = false;
    if (update) await refresh();
    for (const control of controls) control.disabled = false;
    if (focused.isConnected && screen.contains(focused) && !changed) focused.focus();
  }
}

function openRow(row, kind, body) {
  return run(row, `studio.${kind}.open`, body, () => {
    openedFrom = { kind, ...body };
    return true;
  });
}

const actions = {
  explore: (form, address) => run(form, 'studio.explore', { address }, result => {
    if (proposal?.site !== result.site) forgetValues('name');
    proposal = { ...result, address };
    openedFrom = { kind: 'site' };
    return true;
  }),
  openGuide: (row, { name }) => openRow(row, 'guide', { name }),
  openDraft: (row, { site, name }) => openRow(row, 'draft', { site, name }),
  back: () => run(document.querySelector('#work-message'), 'studio.work.close'),
  startDraft: (form, address, name) => {
    const message = document.querySelector('#work-message');
    return run(message || form, 'studio.draft.start', { address, name }, state => {
      proposal = undefined;
      forgetValues('address', 'name');
      if (message) {
        message.replaceChildren(element('p', `Draft ${name} saved. Go back to Home to open it.`));
        form.closest('section').remove();
      } else {
        drawHome(state);
      }
    });
  },
};

window.guidePanel = { navigated: nativeChange, closed: nativeChange };
await refresh();

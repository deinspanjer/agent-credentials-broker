import { call } from './bridge.js';
import { element, showError } from './elements.js';
import { forgetValues, readState } from './state.js';
import { showHome } from './screens/home.js';
import { drawPicker, showResult, showWork } from './screens/work.js';

const screen = document.querySelector('#screen');
const heading = document.querySelector('h1');
let work;
let proposal;
let workUI;
let pick;
let repairFocus;
const pointFeedback = new Map();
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
  const path = showHome(screen, state, actions);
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
  pick = proposal = workUI = undefined;
  repairFocus = undefined;
  pointFeedback.clear();
  heading.textContent = 'Guide studio';
  heading.parentElement.replaceChildren(heading);
  document.querySelector('.work-toolbar')?.remove();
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

async function refresh(collect = false) {
  const request = ++revision;
  reading = true;
  try {
    if (collect === true) await call('studio.page.collect');
    if (request !== revision) return;
    const next = await call('studio.work');
    if (request !== revision) return;
    if (!next) {
      // undefined on launch, null once Home has been drawn.
      if (work === null && !openedFrom) return;
      await loadHome(request);
      return;
    }
    if (!work || next.name !== work.name || next.site !== work.site || (next.kind === 'site') !== (work.kind === 'site')) {
      screen.parentElement.classList.add('work-panel');
      pick = undefined;
      repairFocus = undefined;
      pointFeedback.clear();
      workUI = showWork(screen, next, proposal?.name || '', actions);
    }
    work = next;
    const focused = document.activeElement;
    workUI.update(next);
    if (repairFocus) {
      if (focused !== repairFocus.from && focused !== document.body) {
        repairFocus = undefined;
      } else {
        const control = [...screen.querySelectorAll('button[data-point]')]
          .find(button => button.dataset.point === repairFocus.point);
        const fold = control?.closest('details');
        if (fold?.getClientRects().length) fold.open = true;
        if (control?.getClientRects().length) {
          control.focus({ preventScroll: true });
          control.scrollIntoView({ block: 'nearest' });
          repairFocus = undefined;
        } else if (!['loading', 'page'].includes(next.page?.state)) {
          // A repair can pass the step immediately, so there is no row to focus.
          repairFocus = undefined;
        }
      }
    }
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

async function run(target, action, body, apply, reject) {
  if (acting) return;
  acting = true;
  // A read already in flight may be our only notification of a native
  // close. Replace the invalidated read even if this action is refused.
  notified = reading;
  reading = false;
  ++revision;
  const buttons = action.endsWith('.cancel') ? 'button:enabled:not([role=tab])' : 'button:enabled';
  const controls = screen.parentElement.querySelectorAll(`${buttons}, input:enabled, select:enabled`);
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
    if (reject) reject(error.message);
    else showError(target, error.message);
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
  explore: (form, address, rowSite) => run(form, 'studio.explore', { address }, result => {
    proposal = result;
    openedFrom = { kind: 'site', name: rowSite };
    return true;
  }),
  openGuide: (row, { name }) => openRow(row, 'guide', { name }),
  openDraft: (row, { site, name }) => openRow(row, 'draft', { site, name }),
  back: () => run(document.querySelector('#work-message'), 'studio.work.close'),
  startDraft: (site, name) => workAction('start', 'studio.draft.start', { name }, result => {
    if (result?.findings) return;
    forgetValues(`name:${site}`);
    if (!openedFrom?.name) forgetValues('address');
    proposal = undefined;
  }),
  capture: () => workAction('capture', 'studio.page.capture'),
  startPlay: () => workAction('play', 'studio.play.start', undefined, clearPoint),
  endPlay: () => workAction('play', 'studio.play.end', undefined, clearPoint),
  writeRecipe: (replace, apply) => workAction('recipe', 'studio.handoff.write', replace ? { replace: true } : undefined, apply),
  takeRecipe: apply => workAction('recipe', 'studio.handoff.take', undefined, apply),
  writeCaptures: () => workAction('captures', 'studio.captures.write'),
  forget: placeholder => workAction('mark', 'studio.values.forget', { placeholder }),
  cancel: () => workAction('mark', 'studio.mark.cancel', undefined, () => setPick(null)),
  take: body => workAction('mark', 'studio.mark.take', body, () => setPick(null)),
  mark: () => workAction('mark', 'studio.mark.start', undefined, () => {
    const waiting = {};
    setPick(waiting);
    // Do not await the click inside run(): the author can capture, cancel,
    // or leave the site while the page owns the pick.
    call('studio.mark.result').then(result => {
      if (pick === waiting) setPick(result.cancelled ? null : result);
    }).catch(error => {
      if (pick !== waiting) return;
      setPick(null);
      showError(workUI.messages.mark, error.message);
    });
  }),
  point: handle => run(workUI.messages.work, 'studio.point.start', { point: handle }, started => {
    pointFeedback.delete(handle);
    if (started.unusable) {
      pointFeedback.set(handle, started);
      setPick(null);
      return;
    }
    const waiting = { point: handle, prompt: started.prompt };
    setPick(waiting);
    void selectionResult(waiting);
  }, unusable => {
    pointFeedback.set(handle, { unusable });
    setPick(null);
  }),
  cancelPoint: () => workAction('work', 'studio.point.cancel', undefined, () => setPick(null)),
  changeTab: () => {
    repairFocus = undefined;
    if (!pick) return;
    const cancel = pick.point ? actions.cancelPoint : actions.cancel;
    setPick(null);
    void cancel();
  },
};

async function selectionResult(waiting) {
  try {
    while (pick === waiting) {
      const result = await call('studio.point.result');
      if (pick !== waiting) return;
      if (result.pending) {
        waiting.unusable = result.unusable;
        waiting.prompt = result.prompt;
        waiting.skipped = result.skipped;
        setPick(waiting);
        continue;
      }
      if (result.unusable || result.findings) pointFeedback.set(waiting.point, result);
      const focused = document.activeElement;
      const restoreFocus = result.repair?.point && (focused.dataset.point === waiting.point || focused === document.body);
      setPick(null);
      if (restoreFocus) repairFocus = { from: document.activeElement, point: result.repair.point };
      if (result.cancelled) return;
      if (acting) notified = true;
      else await refresh();
    }
  } catch (error) {
    if (pick !== waiting) return;
    pointFeedback.set(waiting.point, { unusable: error.message });
    setPick(null);
  }
}

function setPick(next) {
  pick = next;
  const root = document.querySelector('#picker');
  if (root) drawPicker(root, next?.point ? null : next, actions);
  workUI?.showPoint(next?.point ? next : null, pointFeedback);
}

function clearPoint() {
  if (pick?.point) setPick(null);
}

document.addEventListener('keydown', event => {
  if (event.key !== 'Escape' || !pick) return;
  event.preventDefault();
  if (pick.point) actions.cancelPoint();
  else actions.cancel();
});

function workAction(area, action, body, apply) {
  const message = workUI.messages[area];
  return run(message, action, body, result => {
    showResult(message, result, action, work);
    apply?.(result);
    return true;
  }).then(() => {
    if (!message.childElementCount || !message.getClientRects().length) return;
    message.scrollIntoView({ block: message.offsetHeight > screen.clientHeight ? 'start' : 'nearest' });
    if (area === 'recipe') {
      message.tabIndex = -1;
      message.focus({ preventScroll: true });
    }
  });
}

window.guidePanel = {
  async navigated() {
    repairFocus = undefined;
    pointFeedback.clear();
    if (workUI) setPick(null);
    if (!acting) return refresh(true);
    notified = true;
    await call('studio.page.collect');
    return nativeChange();
  },
  closed: nativeChange,
  changed: nativeChange,
};
await refresh();

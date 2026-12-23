import { call } from './bridge.js';
import { element, showError } from './elements.js';
import { forgetValues, readState } from './state.js';
import { showHome } from './screens/home.js';
import { drawPicker, drawPointPicker, showResult, showWork } from './screens/work.js';

const screen = document.querySelector('#screen');
const heading = document.querySelector('h1');
let work;
let proposal;
let updateWork;
let pick;
let pendingTakeIn;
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
  pick = proposal = updateWork = pendingTakeIn = undefined;
  heading.textContent = 'Guide studio';
  heading.parentElement.replaceChildren(heading);
  document.querySelector('#work-message')?.remove();
  document.querySelector('#point-picker')?.remove();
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
    if (!work || next.kind !== work.kind || next.name !== work.name || next.site !== work.site) {
      screen.parentElement.classList.add('work-panel');
      pick = undefined;
      updateWork = showWork(screen, next, proposal?.name || '', actions);
    }
    work = next;
    updateWork(next);
    showActivePoint();
    if (pendingTakeIn && next.kind === 'draft' && next.name === pendingTakeIn.name && next.site === pendingTakeIn.site) {
      pendingTakeIn = undefined;
      revealTakeIn(next);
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

async function run(target, action, body, apply) {
  if (acting) return;
  acting = true;
  // A read already in flight may be our only notification of a native
  // close. Replace the invalidated read even if this action is refused.
  notified = reading;
  reading = false;
  ++revision;
  const controls = screen.parentElement.querySelectorAll('button:enabled, input:enabled, select:enabled');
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
  explore: (form, address, rowSite) => run(form, 'studio.explore', { address }, result => {
    proposal = result;
    openedFrom = { kind: 'site', name: rowSite };
    return true;
  }),
  openGuide: (row, { name }) => openRow(row, 'guide', { name }),
  openDraft: (row, { site, name }) => openRow(row, 'draft', { site, name }),
  back: () => run(document.querySelector('#work-message'), 'studio.work.close'),
  startDraft: (site, name) => workAction('studio.draft.start', { name }, result => {
    if (result?.findings) return;
    forgetValues(`name:${site}`);
    if (!openedFrom?.name) forgetValues('address');
    proposal = undefined;
  }),
  capture: () => workAction('studio.page.capture'),
  startPlay: () => workAction('studio.play.start'),
  endPlay: () => workAction('studio.play.end'),
  writeRecipe: (replace, apply) => workAction('studio.handoff.write', replace ? { replace: true } : undefined, apply),
  takeRecipe: apply => workAction('studio.handoff.take', undefined, apply),
  writeCaptures: () => workAction('studio.captures.write'),
  forget: placeholder => workAction('studio.values.forget', { placeholder }),
  cancel: () => workAction('studio.mark.cancel', undefined, () => setPick(null)),
  take: body => workAction('studio.mark.take', body, () => setPick(null)),
  mark: () => workAction('studio.mark.start', undefined, () => {
    const waiting = {};
    setPick(waiting);
    // Do not await the click inside run(): the author can capture, cancel,
    // or leave the site while the page owns the pick.
    call('studio.mark.result').then(result => {
      if (pick === waiting) setPick(result.cancelled ? null : result);
    }).catch(error => {
      if (pick !== waiting) return;
      setPick(null);
      showError(document.querySelector('#work-message'), error.message);
    });
  }),
  point: handle => workAction('studio.point.start', { point: handle }, started => {
    const message = document.querySelector('#work-message');
    message.replaceChildren();
    if (started.unusable) {
      setPick(null);
      showResult(message, started, 'studio.point.result', work);
      return;
    }
    const waiting = { point: handle, prompt: started.prompt };
    setPick(waiting);
    void selectionResult(waiting);
  }),
  cancelPoint: () => workAction('studio.point.cancel', undefined, () => setPick(null)),
};

async function selectionResult(waiting) {
  try {
    while (pick === waiting) {
      const result = await call('studio.point.result');
      if (pick !== waiting) return;
      if (result.pending) {
        waiting.reason = result.unusable;
        waiting.prompt = result.prompt;
        waiting.skipped = result.skipped;
        setPick(waiting);
        continue;
      }
      setPick(null);
      if (result.cancelled) return;
      showResult(document.querySelector('#work-message'), result, 'studio.point.result', work);
      if (result.repair) screen.scrollTop = 0;
      if (acting) notified = true;
      else await refresh();
    }
  } catch (error) {
    if (pick !== waiting) return;
    setPick(null);
    const message = document.querySelector('#work-message');
    message.replaceChildren();
    showError(message, error.message);
  }
}

function setPick(next) {
  pick = next;
  const root = document.querySelector('#picker');
  if (root) drawPicker(root, next?.point ? null : next, actions);
  const pointRoot = document.querySelector('#point-picker');
  if (pointRoot) drawPointPicker(pointRoot, next?.point ? next : null, actions.cancelPoint);
  showActivePoint();
}

function showActivePoint() {
  for (const control of screen.querySelectorAll('.point-controls, .marker-walk-advice')) {
    control.hidden = control.dataset.point === pick?.point;
  }
}

document.addEventListener('keydown', event => {
  if (event.key !== 'Escape' || !pick) return;
  event.preventDefault();
  if (pick.point) actions.cancelPoint();
  else actions.cancel();
});

function workAction(action, body, apply) {
  const message = document.querySelector('#work-message');
  return run(message, action, body, result => {
    showResult(message, result, action, work);
    apply?.(result);
    // A native change can supersede this action's first read of studio.work.
    if (action === 'studio.handoff.take') {
      const revealed = result?.kind === 'draft' ? result : result?.unchanged && work?.play ? work : null;
      if (revealed) pendingTakeIn = { name: revealed.name, site: revealed.site };
    }
    return true;
  });
}

function revealTakeIn(next) {
  screen.querySelector('#recipe-problems').open = false;
  screen.scrollTop = 0;
  const report = screen.querySelector('#what-the-guide-sees-on-this-page');
  if (next.play && next.page && next.runs) {
    report.tabIndex = -1;
    report.focus({ preventScroll: true });
    return;
  }
  const title = screen.querySelector('#outline');
  const outline = title.closest('section');
  const firstStep = outline.querySelector('ol > li');
  const bottom = screen.getBoundingClientRect().bottom;
  let focus = title;
  if ((firstStep ?? title).getBoundingClientRect().bottom > bottom) {
    outline.scrollIntoView({ block: 'start' });
    if (firstStep && firstStep.getBoundingClientRect().top >= bottom) {
      focus = firstStep;
      focus.scrollIntoView({ block: 'start' });
    }
  }
  focus.tabIndex = -1;
  focus.focus({ preventScroll: true });
}

window.guidePanel = {
  async navigated() {
    if (pick) setPick(null);
    if (!acting) return refresh(true);
    notified = true;
    await call('studio.page.collect');
    return nativeChange();
  },
  closed: nativeChange,
  changed: nativeChange,
};
await refresh();

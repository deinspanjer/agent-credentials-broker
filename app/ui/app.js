import { call } from './bridge.js';

// What a screen that needs the daemon says while none runs, by the
// installation's starter (app/starter.go).
export const daemonText = {
  harness: 'The broker is not running. Open the harness that you installed it in, such as OpenChamber, to start it.',
  'launch-agent': 'The broker is not running.',
  '': 'The broker is not running. Install the broker again to record how it starts.',
  start: 'Start runs the broker now and at each login.',
};

const el = (tag, className, text) => {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
};

// Shows how this installation starts the daemon while none runs, with Start
// only for the launch agent. Draws nothing once the daemon runs.
async function daemonNotice(box) {
  box.replaceChildren();
  let state;
  try {
    state = await call('daemon.state');
  } catch (error) {
    box.append(el('p', 'warn', error.message));
    box.hidden = false;
    return;
  }
  box.hidden = state.running;
  if (state.running) return;
  box.append(el('p', '', daemonText[state.starter] ?? daemonText['']));
  if (state.starter !== 'launch-agent') return;
  const start = el('button', 'btn pri', 'Start');
  const failure = el('p', 'warn');
  failure.hidden = true;
  start.addEventListener('click', async () => {
    start.disabled = true;
    start.textContent = 'Starting…';
    failure.hidden = true;
    try {
      const started = await call('daemon.start');
      if (started.running) {
        box.replaceChildren();
        box.hidden = true;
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
}

const screens = {
  store: { step: 1, title: 'Set up agent credentials' },
  unlock: { step: 3, title: 'Unlock and check', daemon: true },
  home: { title: 'Isles', daemon: true },
};

// Draws a screen: a first-run step with the step list, or the home screen.
export async function show(name) {
  const screen = screens[name];
  const rail = document.querySelector('.rail');
  rail.hidden = !screen.step;
  for (const [i, step] of [...rail.querySelectorAll('.stp')].entries()) {
    step.classList.toggle('cur', i + 1 === screen.step);
  }
  const main = document.querySelector('.step');
  main.dataset.screen = name;
  main.replaceChildren(el('h1', '', screen.title));
  if (screen.daemon) {
    const box = el('div', 'note');
    box.setAttribute('role', 'status');
    box.hidden = true;
    main.append(box);
    await daemonNotice(box);
  }
}

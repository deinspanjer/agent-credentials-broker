import { forgetValues, readState } from './state.js';
import { call } from './bridge.js';
import { showError } from './elements.js';
import { showHome } from './screens/home.js';
import { showOutline } from './screens/outline.js';

const screen = document.querySelector('#screen');
let state;
let proposal;

function drawHome() {
  screen.replaceChildren();
  return showHome(screen, state, proposal, {
    explore: (form, address) => run(form, 'studio.explore', { address }, result => {
      proposal = { ...result, address };
      forgetValues('address');
      drawHome();
      document.querySelector('#name').focus();
    }),
    startDraft: (form, address, name) => run(form, 'studio.draft.start', { address, name }, result => {
      state = result;
      proposal = undefined;
      forgetValues('address', 'name');
      drawHome();
    }),
    openGuide: (row, { name }) => open(row, 'studio.guide.open', { name }),
    openDraft: (row, { site, name }) => open(row, 'studio.draft.open', { site, name }),
  });
}

function open(row, action, body) {
  return run(row, action, body, outline => {
    const button = row.querySelector('button');
    showOutline(screen, outline, () => {
      drawHome();
      [...screen.querySelectorAll('button')].find(item => item.ariaLabel === button.ariaLabel)?.focus();
    });
  });
}

async function run(target, action, body, apply) {
  const controls = screen.querySelectorAll('button:enabled, input:enabled');
  const focused = document.activeElement;
  for (const control of controls) control.disabled = true;
  try {
    apply(await call(action, body));
  } catch (error) {
    showError(target, error.message);
  } finally {
    for (const control of controls) control.disabled = false;
    if (focused.isConnected && screen.contains(focused)) focused.focus();
  }
}

try {
  state = await readState();
  const clone = drawHome();
  if (state.selfCheck) await call('studio.shown', clone.textContent);
} catch (error) {
  showError(screen, error.message);
}

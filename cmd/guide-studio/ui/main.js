import { readState } from './state.js';
import { call } from './bridge.js';
import { showError, showHome } from './screens/home.js';

const screen = document.querySelector('main');

try {
  const state = await readState();
  const clone = showHome(screen, state);
  if (state.selfCheck) await call('studio.shown', clone.textContent);
} catch (error) {
  showError(screen, error.message);
}

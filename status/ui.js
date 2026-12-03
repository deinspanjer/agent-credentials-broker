import { connectHost } from '@openchamber/sdk';
import { applyHostReady, mountButton } from '@openchamber/sdk/ui';
import { inputTooLong, sealInput } from './seal.js';
import { configView, isleName, unlockInOrder, workStatus } from './isles.js';
import { brokerVersionMismatch, noConfigurationApp, unsafeSocketDirectory } from '../service/diagnostics.js';

const host = connectHost();
const el = id => document.getElementById(id);
const clock = new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit', timeZoneName: 'short' });
const secure = () => !!globalThis.crypto?.subtle;
let state, busy, timer, revision = 0, started = false, menuKey, form;
const uncertain = 'The action could not be confirmed. Check the current broker state.';
class StatusFailure extends Error {}
const primary = mountButton(el('primary'), { size: 'sm', label: '', onClick: () => {} });
const submit = mountButton(el('submit'), { size: 'sm', label: 'Submit', onClick: submitForm });
const openConfig = mountButton(el('open-config'), { size: 'sm', variant: 'outline', label: 'Open configuration', onClick: openConfiguration });

function render(error = '') {
  const waiting = !!busy || !!state?.pending;
  const view = workStatus(state, Date.now(), expires => clock.format(new Date(expires)));
  const config = configView(state);
  const methods = state?.methods ?? [];
  const options = view.menu;
  const hasChoices = options.length > 0;
  const ready = state && Array.isArray(state.methods);
  el('detail').textContent = config.notSetUp ? config.notSetUp : view.detail;
  el('failures').textContent = config.lines.join('\n');
  el('failures').hidden = !config.lines.length;
  openConfig.update({ variant: config.notSetUp ? 'default' : 'outline' });
  const failures = (state?.unlocks ?? []).filter(u => u.error && methods.some(m => m.isle === u.isle));
  const renewing = busy === 'renew' || state?.unlocks?.some(u => u.pending && state.isles?.some(i =>
    i.isle === u.isle && Date.parse(i.expires) > Date.now()));
  const unlockError = failures.some(u => u.error === brokerVersionMismatch) ? brokerVersionMismatch
    : failures.map(u => view.multiple ? `${isleName(u.isle)}: ${u.error}` : u.error).join(' ');
  const message = error || !waiting && unlockError;
  el('message').toggleAttribute('data-error', !!message);
  el('message').textContent = message || (busy === 'lock' ? 'Locking…' : waiting ? renewing ? 'Renewing…' : 'Unlocking…'
    : state && !ready ? brokerVersionMismatch
    : config.notSetUp || config.lines.length ? ''
    : ready && !methods.length ? 'No store in config.json.'
    : state?.methods?.some(m => m.input) && !secure() ? 'Private input needs a secure OpenChamber connection.' : '');
  if (form && form.signature !== JSON.stringify(state?.methods)) closeForm();
  el('unlock-form').hidden = !form;
  el('private-input').disabled = waiting;
  submit.update({ label: waiting ? 'Submitting…' : 'Submit', disabled: waiting || !el('private-input').value, loading: !!form && waiting });
  el('combo').hidden = !!config.notSetUp || !view.primary && !hasChoices;
  el('combo').classList.toggle('has-choices', hasChoices);
  el('choices').hidden = !hasChoices;
  el('choices').disabled = waiting || options.every(blocked);
  el('choices').setAttribute('aria-label', view.multiple ? 'Isle actions' : view.hasLease ? 'Renewal methods' : 'Other unlock methods');
  if (!hasChoices || el('choices').disabled) menu(false);
  const key = JSON.stringify([options, secure()]);
  if (key !== menuKey) {
    menuKey = key;
    el('options').replaceChildren(...options.map(item => option(item.label, blocked(item), () => activate(item))));
  }
  el('primary').hidden = !view.primary;
  primary.update({
    label: busy === 'lock' ? 'Locking…' : view.primary?.label ?? '',
    disabled: waiting || blocked(view.primary), loading: waiting && !form,
    onClick: () => activate(view.primary),
  });
}

async function openConfiguration() {
  openConfig.update({ disabled: true });
  try {
    const { status, body } = await host.serviceRequest({ method: 'POST', path: '/open-configuration' });
    if (status >= 300) render(JSON.parse(body).error === noConfigurationApp ? noConfigurationApp : 'The configuration app did not open.');
  } catch { render('The configuration app did not open.'); }
  openConfig.update({ disabled: false });
}

function blocked(item) { return !!item?.method?.input && !secure(); }

function activate(item) {
  if (!item || busy || state?.pending) return;
  if (item.action === 'menu') menu(el('options').hidden);
  else if (item.action === 'unlock') selectMethod(item.method);
  else void change(item);
}

function option(label, disabled, onClick) {
  const button = document.createElement('button');
  button.type = 'button';
  button.textContent = label;
  button.disabled = disabled;
  button.onclick = () => { menu(false); onClick(); };
  return button;
}

function closeForm() {
  form = undefined;
  el('private-input').value = '';
}

function selectMethod(method) {
  closeForm();
  if (!method.input) { void change({ action: 'unlock', method }); return; }
  form = { method, signature: JSON.stringify(state.methods) };
  el('input-prompt').textContent = method.prompt;
  render();
  el('private-input').focus();
}

function submitForm() {
  if (!form || busy || state?.pending) return;
  const input = el('private-input').value;
  if (input) void change({ action: 'unlock', method: form.method }, input);
}

async function call(method, path, payload) {
  const { status, body } = await host.serviceRequest({ method, path, ...(payload ? { body: payload } : {}) });
  if (status === 409 && path === '/unlock') {
    const { configError } = JSON.parse(body);
    if (typeof configError === 'string' && configError) throw new StatusFailure(configError);
  }
  if (status === 503) {
    const { error } = JSON.parse(body);
    if (error === unsafeSocketDirectory || error === brokerVersionMismatch) throw new StatusFailure(error);
  }
  if (status >= 300) throw Error('Request failed.');
  return JSON.parse(body);
}

async function refresh(version = revision, notice = '') {
  try {
    const next = await call('GET', '/state');
    if (version !== revision) return;
    if (state?.pending && !next.pending &&
        !next.unlocks?.some(u => u.isle === form?.method.isle && u.error)) closeForm();
    state = next;
    render(notice);
  } catch (err) {
    if (version !== revision) return;
    state = null;
    render(err instanceof StatusFailure ? err.message
      : notice || 'Check the extension’s service permission and that the broker is running on the Mac.');
  }
  clearTimeout(timer);
  const until = state?.expires ? Date.parse(state.expires) - Date.now() : 15000;
  timer = setTimeout(() => refresh(), state?.pending ? 750 : Math.max(500, Math.min(15000, until)));
}

async function change({ action, method, isle, methods }, input = '') {
  if (busy || state?.pending) return;
  clearTimeout(timer);
  const version = ++revision;
  busy = action === 'lock' ? 'lock' : state.isles?.some(i => i.isle === method?.isle && Date.parse(i.expires) > Date.now()) ? 'renew' : 'unlock';
  menu(false);
  el('private-input').value = '';
  if (!method?.input) closeForm();
  render();
  let notice = '';
  try {
    if (action === 'all') {
      const failures = await unlockInOrder(methods, async m => {
        try {
          await call('POST', '/unlock', JSON.stringify({ isle: m.isle, method: m.id }));
          while (true) {
            state = await call('GET', '/state');
            render();
            const progress = state.unlocks?.find(u => u.isle === m.isle);
            if (progress?.error === brokerVersionMismatch) throw new StatusFailure(brokerVersionMismatch);
            if (!progress?.pending) return progress?.error || '';
            await new Promise(resolve => setTimeout(resolve, 750));
          }
        } catch (err) {
          if (err instanceof StatusFailure && err.message === brokerVersionMismatch) throw err;
          return err instanceof StatusFailure ? err.message : uncertain;
        }
      });
      notice = failures.join(' ');
    } else if (method) {
      const choice = { isle: method.isle, method: method.id };
      if (method.input) {
        choice.sealed = await sealInput(async () => (await call('GET', '/input-key')).publicKey, input);
        input = '';
      }
      await call('POST', '/unlock', JSON.stringify(choice));
      state = { ...state, pending: true };
    } else await call('POST', '/lock', isle ? JSON.stringify({ isle }) : undefined);
  } catch (err) { notice = err instanceof StatusFailure || err.message === inputTooLong ? err.message : uncertain; }
  finally { input = ''; }
  busy = null;
  if (notice === inputTooLong) {
    render(notice);
    timer = setTimeout(() => refresh(), 15000);
    return;
  }
  await refresh(version, notice);
}

function menu(open) {
  el('options').hidden = !open;
  el('choices').setAttribute('aria-expanded', String(open));
  if (open) el('options').querySelector('button:not(:disabled)')?.focus();
}
el('choices').onclick = () => menu(el('options').hidden);
el('unlock-form').onsubmit = event => { event.preventDefault(); submitForm(); };
el('private-input').addEventListener('input', () => render());
document.addEventListener('pointerdown', event => {
  if (!event.target.closest('#combo, #options')) menu(false);
});
document.addEventListener('keydown', event => {
  if (event.key === 'Escape' && (!el('options').hidden || form)) {
    menu(false); closeForm(); render(); el('choices').focus();
  }
});
window.addEventListener('pagehide', closeForm);
new ResizeObserver(() => {
  void host.setHeight(Math.ceil(document.querySelector('main').getBoundingClientRect().height)).catch(() => {});
}).observe(document.querySelector('main'));
host.onReady(ready => {
  applyHostReady(ready, document.documentElement);
  if (!started) { started = true; void refresh(); } else render();
});

import { rememberValue, typedValue } from './state.js';

export function element(tag, text) {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  return node;
}

export function textField(key, label, fallback = '') {
  const field = element('input');
  field.type = 'text';
  field.id = key;
  field.setAttribute('autocapitalize', 'off');
  field.setAttribute('autocorrect', 'off');
  field.setAttribute('spellcheck', 'false');
  field.value = typedValue(key, fallback);
  field.addEventListener('input', () => rememberValue(key, field.value));

  const caption = element('label', label);
  caption.htmlFor = field.id;
  return { caption, field };
}

export function showError(container, message) {
  container.querySelector('[role="alert"]')?.remove();
  const notice = element('p', message);
  notice.setAttribute('role', 'alert');
  container.append(notice);
}

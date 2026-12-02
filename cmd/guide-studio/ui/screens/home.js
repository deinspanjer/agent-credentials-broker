import { element } from '../elements.js';

export function showHome(screen, { clone }) {
  const path = element('code', clone);
  const card = element('section');
  card.append(element('h2', 'Clone'), path);
  screen.append(card);
  return path;
}

export function showError(screen, message) {
  const notice = element('p', message);
  notice.setAttribute('role', 'alert');
  screen.append(notice);
}

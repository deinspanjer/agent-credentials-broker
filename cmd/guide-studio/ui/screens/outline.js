import { element } from '../elements.js';

export function showOutline(screen, outline, home) {
  const back = element('button', 'Home');
  back.type = 'button';
  back.addEventListener('click', home);

  const card = element('section');
  const title = element('h2', outline.title || outline.name);
  title.className = 'outline-title';
  card.append(title);
  if (outline.service) {
    card.append(element('p', `${outline.service} · Version ${outline.version}`));
  }
  card.append(element('p', `Site: ${outline.site}`));
  if (outline.interruptions?.length) {
    card.append(element('h3', 'Interruptions'), labels('ul', outline.interruptions));
  }
  card.append(element('h3', 'Steps'));
  card.append(outline.steps.length ? labels('ol', outline.steps) : element('p', 'No steps yet.'));
  screen.replaceChildren(back, card);
  back.focus();
}

function labels(tag, items) {
  const list = element(tag);
  for (const item of items) list.append(element('li', item));
  return list;
}

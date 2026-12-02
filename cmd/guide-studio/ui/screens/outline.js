import { element } from '../elements.js';

export function showOutline(card, outline) {
  if (outline.kind === 'site') {
    card.append(element('p', 'No guide yet.'));
    return;
  }
  if (outline.service) {
    card.append(element('p', `${outline.service} · Version ${outline.version}`));
  }
  if (outline.interruptions?.length) {
    card.append(element('h3', 'Interruptions'), labels('ul', outline.interruptions));
  }
  card.append(element('h3', 'Steps'));
  card.append(outline.steps.length ? labels('ol', outline.steps) : element('p', 'No steps yet.'));
}

function labels(tag, items) {
  const list = element(tag);
  for (const item of items) list.append(element('li', item));
  return list;
}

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
  if (!outline.steps.length) {
    card.append(element('p', 'No steps yet.'));
    return;
  }
  const steps = labels('ol', outline.steps);
  for (const { step, place, text } of outline.failures ?? []) {
    if (!step) continue;
    const description = place === 'by-hand sentence' && text === 'a required value is missing'
      ? 'Add instructions for doing this step by hand.'
      : `${place ? `${place}: ` : ''}${text}${text.endsWith('.') ? '' : '.'}`;
    const note = element('p', description);
    note.className = 'outline-failure';
    steps.children[step - 1].append(note);
  }
  card.append(steps);
}

function labels(tag, items) {
  const list = element(tag);
  for (const item of items) list.append(element('li', item));
  return list;
}

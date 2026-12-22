import { element } from '../elements.js';

export function showOutline(card, outline) {
  if (outline.kind === 'site') {
    card.append(element('p', 'No guide yet.'));
    return;
  }
  if (outline.service) {
    card.append(element('p', `${outline.service} · Version ${outline.version}`));
  }
  if (outline.play) card.append(element('p', 'Marks show what the play has seen so far.'));
  if (outline.interruptions?.length) {
    card.append(element('h3', 'Interruptions'), labels('ul', outline.interruptions));
  }
  card.append(element('h3', 'Steps'));
  if (!outline.steps.length) {
    card.append(element('p', 'No steps yet.'));
    return;
  }
  const steps = labels('ol', outline.steps);
  const marks = { passed: 'passed earlier', passedOver: 'passed over', expected: 'expected' };
  for (const [i, mark] of (outline.play?.steps ?? []).entries()) {
    if (!marks[mark]) continue;
    const text = element('span', marks[mark]);
    text.className = 'play-mark';
    steps.children[i].append(' ', text);
  }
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

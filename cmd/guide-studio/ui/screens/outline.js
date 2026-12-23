import { element } from '../elements.js';

export function showOutline(card, outline) {
  if (outline.interruptions?.length) {
    card.append(element('p', `May appear on the way: ${outline.interruptions.join(', ')}.`));
  }
  if (!outline.steps?.length) {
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
    const required = text === 'a required value is missing';
    const subject = place === 'marker' ? 'how to recognize this step' : place;
    const description = required && place === 'by-hand sentence' ? 'Add instructions for doing this step by hand.'
      : required && place === 'marker' ? 'Choose an element the guide can use to recognize this step.'
      : `${subject ? `${subject}: ` : ''}${text}${text.endsWith('.') ? '' : '.'}`;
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

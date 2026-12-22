import { element } from '../elements.js';

export function showOutline(card, outline) {
  if (outline.kind === 'site') {
    card.append(element('p', 'Start a guide to see its recipe here.'));
    return;
  }
  const provider = { github: 'GitHub', bitbucket: 'Bitbucket', atlassian: 'Atlassian' };
  const name = Object.hasOwn(provider, outline.service) ? provider[outline.service] : outline.service;
  const metadata = [name && `Provider: ${name}`, outline.version && `Version ${outline.version}`].filter(Boolean);
  if (metadata.length) card.append(element('p', metadata.join(' · ')));
  if (outline.interruptions?.length) {
    card.append(element('h3', 'Interruptions'), labels('ul', outline.interruptions));
  }
  card.append(element('h3', 'Steps'));
  if (!outline.steps.length) {
    card.append(element('p', 'No steps yet.'));
    return;
  }
  card.append(element('p', outline.play ? 'The recipe’s steps, in order. Marks show what happened in this play.' : 'The recipe’s steps, in order.'));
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

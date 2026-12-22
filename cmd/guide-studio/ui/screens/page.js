import { element } from '../elements.js';

function showPart(part) {
  const row = element('li');
  const title = element('div');
  title.className = 'page-part-title';
  title.append(element('strong', part.name));
  if (!part.name.toLowerCase().endsWith(` ${part.kind}`) && part.name.toLowerCase() !== part.kind) {
    title.append(element('span', part.kind));
  }
  row.append(title);
  if (part.hidden) {
    const hidden = element('p', `Page name ${part.hidden}`);
    hidden.className = 'page-part-note';
    row.append(hidden);
  }
  if (part.names?.length) row.append(element('p', `Also: ${part.names.join(', ')}`));

  const counts = [];
  if (part.found != null) {
    counts.push(part.found === 0 ? 'not found' : part.found === 1 ? 'found once' : `found ${part.found}`);
  }
  if (part.scope != null) {
    counts.push(part.scope === 0 ? 'container not found' : `${part.scope} matching containers`);
  }
  if (counts.length) {
    const found = element('p', counts.join(' · '));
    if (part.verdict === 'none' || part.verdict === 'many') found.className = 'page-part-differs';
    row.append(found);
  }
  if (part.verdict === 'differs') {
    const read = part.read?.startsWith('not read:') ? part.read : `shows ${part.read}`;
    const differs = element('p', `differs: ${read}, wants ${part.wants}`);
    differs.className = 'page-part-differs';
    row.append(differs);
  } else if (part.read) {
    let read = part.read;
    if (part.verdict === 'ok' && part.wants) {
      read = part.read === 'the value that the guide wants' ? 'as wanted' : `as wanted · ${part.read}`;
    }
    row.append(element('p', read));
  }
  if (part.lookedFor) row.append(element('p', part.lookedFor));
  if (part.action) row.append(element('p', part.action));
  for (const text of part.notes ?? []) {
    const note = element('p', text);
    note.className = 'page-part-note';
    row.append(note);
  }
  return row;
}

export function pageReport(section, content) {
  let last, expanded = false;
  return page => {
    section.hidden = !page;
    const current = JSON.stringify(page);
    if (current === last) return;
    last = current;
    expanded = content.querySelector('details')?.open ?? expanded;
    content.replaceChildren();
    if (!page) return;
    content.append(element('p', page.line));
    if (page.notice) content.append(element('p', page.notice));
    if (!page.parts?.length) return;
    const list = element('ul');
    list.className = 'page-parts';
    list.append(...page.parts.slice(0, 8).map(showPart));
    content.append(list);

    const rest = page.parts.slice(8);
    if (!rest.length) return;
    const fold = element('details');
    fold.open = expanded;
    const remaining = element('ul');
    remaining.className = 'page-parts';
    remaining.append(...rest.map(showPart));
    fold.append(element('summary', `${rest.length} more ${rest.length === 1 ? 'part' : 'parts'}`), remaining);
    content.append(fold);
  };
}

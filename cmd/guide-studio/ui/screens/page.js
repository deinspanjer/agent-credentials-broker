import { element } from '../elements.js';

function showPart(part, point) {
  const row = element('li');
  const title = element('p');
  title.className = 'page-part-title';
  const roles = part.roles?.join(', ');
  const hasKind = !part.kind || part.name.toLowerCase().endsWith(` ${part.kind}`) || part.name.toLowerCase() === part.kind;
  title.append(element('strong', `${roles ? `${roles}: ` : ''}${part.name}${hasKind ? '' : ` ${part.kind}`}`));

  const facts = [];
  if (part.found != null && !(part.verdict === 'none' && part.lookedFor)) {
    const validEmptyReading = part.found === 0 && part.read && part.verdict !== 'none' && part.verdict !== 'many';
    const count = validEmptyReading ? 'found 0' : markerCount(part.found);
    facts.push(part.verdict === 'many' && part.found >= 2 && part.roles?.includes('Reads')
      ? `Can’t read it: ${count}`
      : count);
  }
  if (part.scope != null) {
    facts.push(part.scope === 0 ? 'container not found' : `${part.scope} matching containers`);
  }
  if (part.verdict !== 'none' && part.verdict !== 'many') {
    const repeatsCount = part.found === 0 && part.read === 'none' ||
      part.found >= 2 && part.read === String(part.found);
    if (part.verdict === 'differs' && part.wants) {
      facts.push(part.read && !repeatsCount ? `differs: shows ${part.read}, expected ${part.wants}` : `differs: expected ${part.wants}`);
    } else if (part.read) {
      if (part.verdict === 'ok' && part.wants) {
        facts.push('as wanted');
        if (!repeatsCount && part.read !== 'the value that the guide wants') facts.push(part.read);
      } else if (!repeatsCount) {
        facts.push(part.read);
      }
    }
  } else if (part.wants) {
    facts.push(`expected ${part.wants}`);
  }
  if (facts.length) {
    const state = element('span', ` · ${facts.join(' · ')}`);
    if (['none', 'many', 'differs'].includes(part.verdict)) state.className = 'page-part-differs';
    title.append(state);
  }
  row.append(title);
  if (part.hidden) {
    const hidden = element('p', `Page name ${part.hidden}`);
    hidden.className = 'page-part-note';
    row.append(hidden);
  }
  if (part.names?.length) row.append(element('p', `Also in the recipe: ${part.names.join(', ')}`));

  if (part.lookedFor) row.append(element('p', part.lookedFor));
  if (part.action) row.append(element('p', part.action));
  for (const text of part.notes ?? []) {
    const note = element('p', text);
    note.className = 'page-part-note';
    row.append(note);
  }
  if (part.point) {
    const controls = element('div');
    controls.className = 'point-controls';
    controls.dataset.point = part.point;
    if (part.pointAdvice) controls.append(element('p', part.pointAdvice));
    const pick = element('button', 'Point at it');
    pick.className = 'point-at-part';
    pick.onclick = () => point(part.point);
    controls.append(pick);
    row.append(controls);
  } else if (part.pointAdvice) row.append(element('p', part.pointAdvice));
  return row;
}

function markerCount(found) {
  if (found == null) return 'count unavailable';
  return found === 0 ? 'not found' : found === 1 ? 'found once' : `found ${found}`;
}

function showPlayDetails(content, play, markerOpen) {
  if (play.earlier) content.append(element('p', play.earlier));
  if (play.marker) {
    const { lookedFor, found, scope, offRoute, ambiguous, advice } = play.marker;
    const fold = element('details');
    fold.className = 'play-marker';
    if (offRoute || found >= 2 || ambiguous) fold.dataset.openForDiagnosis = '';
    fold.open = Object.hasOwn(fold.dataset, 'openForDiagnosis') || markerOpen;
    fold.append(element('summary', 'If this page should show it'));
    if (offRoute) fold.append(element('p', "This page is not on the guide's routes."));
    if (found !== 0 || offRoute || ambiguous || !advice) {
      const facts = [markerCount(found)];
      if (ambiguous) facts.push(scope >= 2 ? `${scope} matching containers` : 'the container is ambiguous');
      fold.append(element('p', `Marker: ${lookedFor} · ${facts.join(' · ')}.`));
    }
    if (advice) fold.append(element('p', advice));
    content.append(fold);
  }
  for (const { step, label, lookedFor, found } of play.passedOver ?? []) {
    const reason = found === 0 ? 'its marker was not found' : 'the guide never showed its marker';
    content.append(element('p', `Passed over step ${step} “${label}”: ${reason}.`));
    if (lookedFor) content.append(element('p', `Looked for ${lookedFor}${found === 0 ? '' : `: ${markerCount(found)}`}.`));
  }
}

export function pageReport(section, content, point) {
  let last, lastMarker, expanded = false;
  return (page, play, path, address) => {
    section.hidden = !page;
    const current = JSON.stringify([page, play, path, address]);
    if (current === last) return;
    last = current;
    expanded = content.querySelector('.page-more-parts')?.open ?? expanded;
    const marker = play?.marker && JSON.stringify([address, play.expects, play.marker.lookedFor]);
    const markerOpen = marker === lastMarker && content.querySelector('.play-marker:not([data-open-for-diagnosis])')?.open;
    lastMarker = marker;
    content.replaceChildren();
    if (!page) return;
    if (path) {
      const location = element('p', `Page: ${path}`);
      location.className = 'page-path';
      content.append(location);
    }
    const intro = element('p', 'See what matched and what the guide read.');
    intro.className = 'page-part-note';
    content.append(intro);
    if (play) {
      const line = element('p', play.line);
      line.className = 'play-line';
      content.append(line);
    }
    if (!play?.shown && !play?.between) {
      content.append(element('p', page.line));
    }
    if (play) showPlayDetails(content, play, markerOpen);
    if (page.notice) content.append(element('p', page.notice));
    if (!page.parts?.length) return;
    const list = element('ul');
    list.className = 'page-parts';
    list.append(...page.parts.slice(0, 8).map(part => showPart(part, point)));
    content.append(list);

    const rest = page.parts.slice(8);
    if (!rest.length) return;
    const fold = element('details');
    fold.className = 'page-more-parts';
    fold.open = expanded;
    const remaining = element('ul');
    remaining.className = 'page-parts';
    remaining.append(...rest.map(part => showPart(part, point)));
    fold.append(element('summary', `${rest.length} more ${rest.length === 1 ? 'part' : 'parts'}`), remaining);
    content.append(fold);
  };
}

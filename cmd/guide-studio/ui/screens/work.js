import { element } from '../elements.js';
import { draftForm, section } from './home.js';
import { showOutline } from './outline.js';
import { pageReport } from './page.js';

function button(label, click) {
  const node = element('button', label);
  node.onclick = click;
  return node;
}

const replacementLabels = new Map(Object.entries({
  login: 'logins', name: 'names', org: 'organizations', id: 'IDs',
  repository: 'repositories', tokenname: 'token names', tokendescription: 'token descriptions',
  session: 'session values', email: 'email addresses', token: 'tokens', other: 'other page values',
}));

function report(items) {
  const totals = new Map();
  for (const { kind, count } of items) totals.set(kind, (totals.get(kind) ?? 0) + count);
  return Array.from(totals, ([kind, count]) => `${replacementLabels.get(kind) ?? kind} ×${count}`).join(', ');
}

function findingList(findings) {
  const list = element('ul');
  for (const { where, line, kind } of findings) {
    list.append(element('li', `${where}, line ${line}: ${kind}.`));
  }
  return list;
}

export function showResult(message, result, action) {
  delete message.dataset.conflict;
  if (action === 'studio.captures.write' && result) {
    const { written, path, refused } = result;
    message.replaceChildren(element('p', `Wrote ${written} ${written === 1 ? 'capture' : 'captures'} to ${path}.`));
    if (refused.length) {
      const list = element('ul');
      for (const item of refused) {
        const row = element('li', item.unreadable ? `${item.file} could not be read.` : item.file);
        if (item.findings?.length) row.append(findingList(item.findings));
        list.append(row);
      }
      message.append(list);
    }
  } else if (action.startsWith('studio.handoff.') && result) {
    if (action === 'studio.handoff.take' && result.kind === 'draft') {
      const steps = result.steps.length;
      const left = result.failures?.length ?? 0;
      message.replaceChildren(element('p', `Took in recipe.json: ${steps} ${steps === 1 ? 'step' : 'steps'}, ${left} ${left === 1 ? 'thing' : 'things'} left.`));
    } else if (result.findings || result.failures) {
      const list = result.findings ? findingList(result.findings) : failureList(result.failures);
      list.setAttribute('role', 'alert');
      message.replaceChildren(list);
    } else if (result.differs) {
      message.dataset.conflict = 'true';
      message.replaceChildren(element('p', 'Choose what to do in Recipe file.'));
    } else if (result.path) {
      message.replaceChildren(element('p', `Wrote the recipe to ${result.path}.`));
    } else if (result.unchanged) {
      message.replaceChildren(element('p', 'The draft already holds this file.'));
    }
  } else if (result?.findings) {
    const list = element('ul');
    list.setAttribute('role', 'alert');
    for (const {where, line, kind} of result.findings) {
      let next = 'Report the page before capturing it again.';
      if (['github_pat_ value', 'ghp_ value', 'GitHub token value', 'Atlassian token value'].includes(kind)) {
        next = 'This page shows a token. Leave the page, or capture it once the token no longer shows.';
      } else if (kind === 'email address' || kind.startsWith('personal value')) {
        next = 'The scrub missed it. Mark it on the page if it is personal, or report the page.';
      } else if (kind.startsWith('credential') || kind === 'bearer credential') {
        next = 'Leave the page, or capture it once the credential no longer shows.';
      }
      list.append(element('li', `${where}, line ${line}: ${kind}. ${next}`));
    }
    message.replaceChildren(list);
  } else if (result?.capture) {
    const {file, report: items} = result.capture;
    message.replaceChildren(element('p', `Captured ${file}. ${items.length ? `Replaced ${report(items)}.` : 'No replacements.'}`));
  }
}

function choices(label, items, change) {
  const field = element('label');
  const caption = element('span', label);
  caption.id = `pick-${label.toLowerCase()}`;
  const select = element('select');
  select.setAttribute('aria-labelledby', caption.id);
  for (const text of items) select.append(element('option', text));
  select.onchange = () => change(select.selectedIndex);
  field.append(caption, select);
  return field;
}

// The picker owns its controls until the pick changes. Refreshing the flow
// or the values never replaces a source, part, or kind the author chose.
export function drawPicker(root, pick, actions) {
  root.replaceChildren();
  if (!pick) {
    root.append(button('Mark a personal value', actions.mark));
    return;
  }
  const cancel = button('Cancel', actions.cancel);
  if (!pick.sources) {
    root.append(element('p', 'Click the value on the page. Escape or Cancel stops.'), cancel);
    return;
  }
  if (!pick.sources.length) {
    root.append(element('p', 'This element has no value to take.'), cancel);
    return;
  }
  const kinds = ['login', 'name', 'org', 'id', 'other'];
  let source = 0, part, kind = kinds[0];
  const partField = element('div');
  function parts() {
    part = undefined;
    partField.replaceChildren(choices('Part', ['Whole source', ...pick.sources[source].parts], index => { part = index ? index - 1 : undefined; }));
  }
  parts();
  root.append(choices('Source', pick.sources.map(s => `${s.from}: ${s.value}`), index => { source = index; parts(); }), partField,
    choices('Kind', kinds, index => { kind = kinds[index]; }), button('Take value', () => actions.take({source, part, kind})), cancel);
}

function valueList(values, forget) {
  const list = element('ul');
  list.className = 'value-list';
  for (const v of values) {
    const row = element('li');
    row.append(element('span', `${v.kind}: ${v.value} → ${v.placeholder}${v.notUsed ? ' · not used on this site' : ''}`),
      button(v.collected ? 'Ignore' : 'Forget', () => forget(v.placeholder)));
    list.append(row);
  }
  return list;
}

function showValues(root, values, forget) {
  const open = root.querySelector('details')?.open || false;
  root.replaceChildren();
  if (!values.length) { root.append(element('p', 'No personal values yet.')); return; }
  const marks = values.filter(v => !v.collected);
  if (marks.length) root.append(valueList(marks, forget));
  const collected = values.filter(v => v.collected);
  if (!collected.length) return;
  const counts = new Map();
  for (const v of collected) counts.set(v.kind, (counts.get(v.kind) || 0) + 1);
  const details = element('details');
  details.open = open;
  details.append(element('summary', 'collected: ' + Array.from(counts, ([kind, count]) => `${kind} ${count}`).join(', ')), valueList(collected, forget));
  root.append(details);
}

function failureList(failures) {
  const list = element('ul');
  for (const { owner, place, text } of failures) {
    const subject = [owner, place].filter(Boolean).join(', ');
    list.append(element('li', `${subject}: ${text}${text.endsWith('.') ? '' : '.'}`));
  }
  return list;
}

const recipeTerms = new Map([
  ['service', 'provider name'], ['credential', 'credential type'],
  ['routes', 'page routes'], ['languages', 'page languages'],
]);

function recipeProblemList(failures) {
  const missing = failures.filter(({ owner, place, text }) =>
    owner === 'The recipe' && place && text === 'a required value is missing');
  if (missing.length < 2) return failureList(failures);
  const list = failureList(failures.filter(failure => !missing.includes(failure)));
  const places = missing.map(({ place }) => recipeTerms.get(place) ?? place);
  const names = new Intl.ListFormat('en').format(places);
  list.prepend(element('li', `Missing from the recipe: ${names}.`));
  return list;
}

function showFileChange(notice, { name, fileChange }) {
  if (!fileChange) return;
  const file = `guides/${name}.json`;
  const change = fileChange.applied ? 'changed and was applied.'
    : fileChange.gone ? 'is gone. The guide is still running as before.'
    : 'changed and was not applied.';
  notice.append(element('p', `${file} ${change}`));
  if (fileChange.failures?.length) notice.append(failureList(fileChange.failures));
}

function showNotices(notice, work) {
  notice.replaceChildren();
  if (work.openElsewhere) {
    const { checkout } = work.openElsewhere;
    notice.append(element('p', checkout
      ? `This site is open in another studio in ${checkout}. You cannot change this site here until it closes there.`
      : 'This site is open in another studio. You cannot change this site here until it closes there.'));
  }
  const base = work.base;
  if (base && !base.same) {
    const file = `guides/${work.name}.json`;
    const started = base.started === null ? `an unversioned copy of ${file}` : `version ${base.started} of ${file}`;
    const checkout = base.gone ? 'This checkout has no such file.'
      : base.checkout === null ? 'This checkout has another file.'
      : `This checkout has version ${base.checkout}.`;
    notice.append(element('p', `The draft started from ${started}. ${checkout}`));
  }
  showFileChange(notice, work);
}

function recipePanel(path, message, actions) {
  const controls = element('div');
  controls.className = 'recipe-actions';
  const panel = section('Recipe file', element('code', path));
  const conflict = element('p', 'The file in the work area differs from this recipe.');
  function showButtons(differs) {
    controls.replaceChildren();
    conflict.remove();
    const take = button('Take in', () => actions.takeRecipe(result => {
      if (result?.kind === 'draft' || result?.unchanged) showButtons(false);
    }));
    if (differs) {
      panel.insertBefore(conflict, controls);
      controls.append(take, button('Replace the file', () => write(true)), button('Cancel', () => {
        if (message.dataset.conflict) message.replaceChildren();
        showButtons(false);
      }));
    } else {
      controls.append(button('Write out', () => write(false)), take);
    }
  }
  function write(replace) {
    actions.writeRecipe(replace, result => showButtons(result?.differs === true));
  }
  panel.append(controls);
  showButtons(false);
  return panel;
}

export function showWork(screen, work, suggested, actions) {
  const heading = document.querySelector('h1');
  const back = button('Back to Home', actions.back);
  const context = element('p');
  while (heading.nextElementSibling) heading.nextElementSibling.remove();
  heading.parentElement.append(back, context);
  const message = document.querySelector('#work-message') || element('div');
  message.id = 'work-message';
  message.setAttribute('aria-live', 'polite');
  screen.before(message);
  const address = element('code');
  address.id = 'page-address';
  const capturePanel = section('Capture and mark', address);
  const picker = element('div');
  picker.id = 'picker';
  drawPicker(picker, null, actions);
  const capture = button('Capture this page', actions.capture);
  capture.className = 'primary';
  capturePanel.append(capture, picker);
  const notice = element('div');
  notice.id = 'guide-file-change';
  notice.setAttribute('aria-live', 'polite');
  const reportContent = element('div');
  const reportSection = section('What the guide sees on this page', reportContent);
  const playHeader = element('div');
  playHeader.className = 'play-header';
  const playButtons = element('div');
  const startPlay = button('Play', async () => {
    await actions.startPlay();
    startPlay.focus({ preventScroll: true });
  });
  const endPlay = button('End play', async () => {
    await actions.endPlay();
    (endPlay.hidden ? startPlay : endPlay).focus({ preventScroll: true });
  });
  playButtons.append(startPlay, endPlay);
  playHeader.append(reportSection.firstElementChild, playButtons);
  reportSection.prepend(playHeader);
  const showReport = pageReport(reportSection, reportContent);
  const failures = element('div');
  const whatIsLeft = section('What is left', failures);
  const details = element('details');
  details.id = 'recipe-problems';
  const detailSummary = element('summary');
  const detailList = element('div');
  details.append(detailSummary, detailList);
  whatIsLeft.append(details);
  const outline = element('div');
  const outlineSection = section('Outline', outline);
  screen.replaceChildren(element('p', "Going back to Home ends this page's session. Drafts are saved as you work."),
    notice, reportSection, whatIsLeft);
  if (work.kind !== 'site') screen.append(outlineSection);
  if (work.handoff) screen.append(recipePanel(work.handoff, message, actions));
  screen.append(capturePanel);
  if (work.kind === 'site') screen.append(section('Start a guide', draftForm(work.site, suggested, actions.startDraft)));
  const values = element('div'), flow = element('div');
  const flowSection = section('Flow', flow);
  if (work.site) flowSection.append(button('Write captures out', actions.writeCaptures));
  screen.append(section('Personal values', values), flowSection);
  if (work.kind === 'site') screen.append(outlineSection);
  return next => {
    const scroll = screen.scrollTop;
    const title = next.title || next.name || next.site;
    heading.textContent = title;
    back.setAttribute('aria-label', `Leave ${title} and go back to Home`);
    context.textContent = [next.kind === 'site' ? 'exploring' : next.kind, next.site === title ? '' : next.site].filter(Boolean).join(' · ');
    address.textContent = next.site ? (next.address || 'Loading') : 'This guide has no site to load.';
    capture.hidden = picker.hidden = !next.site;
    showNotices(notice, next);
    const playing = Boolean(next.play);
    startPlay.textContent = playing ? 'Play again' : 'Play';
    endPlay.hidden = !playing;
    showReport(next.runs ? next.page : undefined, next.play, next.pagePath, next.address);
    failures.replaceChildren();
    details.hidden = true;
    detailList.replaceChildren();
    whatIsLeft.hidden = !next.failures?.length;
    if (!whatIsLeft.hidden) {
      if (!next.runs && next.steps?.length) {
        const placement = next.failures.some(({ owner, place }) =>
          owner === 'The recipe' && /^(origin|routes|languages)( |$)/.test(place));
        failures.append(element('p', placement
          ? 'No step runs until the origin, routes, and languages pass the recipe check.'
          : 'No step runs until a step passes the recipe check.'));
      }
      const general = next.failures.filter(failure => !failure.step);
      const hasStepFailures = general.length < next.failures.length;
      if (!next.site && general[0]?.place === 'origin') failures.append(failureList(general.splice(0, 1)));
      if (general.length > 1) {
        detailSummary.textContent = `${general.length} ${hasStepFailures ? 'other ' : ''}recipe problems`;
        detailList.append(recipeProblemList(general));
        details.hidden = false;
      } else if (general.length === 1) {
        failures.append(failureList(general));
      }
      if (hasStepFailures) failures.append(element('p', 'See Outline for step details.'));
    }
    outline.replaceChildren();
    showOutline(outline, next);
    showValues(values, next.values || [], actions.forget);
    const list = element('ol');
    for (const item of next.captures || []) {
      const row = element('li');
      row.value = item.number;
      row.append(element('strong', item.title || item.file), element('p', item.captured), element('p', report(item.report) || 'No replacements.'));
      list.append(row);
    }
    flow.replaceChildren(list.childElementCount ? list : element('p', 'No captures yet.'));
    screen.scrollTop = scroll;
  };
}

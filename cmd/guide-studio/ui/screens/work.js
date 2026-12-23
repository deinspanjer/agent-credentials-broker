import { element } from '../elements.js';
import { draftForm, section } from './home.js';
import { showOutline } from './outline.js';
import { pageReport } from './page.js';

function button(label, click) {
  const node = element('button', label);
  node.onclick = click;
  return node;
}

const valueLabels = new Map(Object.entries({
  login: ['Login', 'logins'], name: ['Name', 'names'], org: ['Organization', 'organizations'], id: ['ID', 'IDs'],
  repository: ['Repository', 'repositories'], tokenname: ['Token name', 'token names'], tokendescription: ['Token description', 'token descriptions'],
  session: ['Session value', 'session values'], email: ['Email address', 'email addresses'], token: ['Token', 'tokens'],
  ip: ['IP address', 'IP addresses'], other: ['Other page value', 'other page values'],
}));

const sourceLabels = {
  text: 'Page text', alt: 'Image description', title: 'Tooltip', 'aria-label': 'Accessibility label',
  href: 'Link address', src: 'Resource address', value: 'Field value', content: 'Metadata', datetime: 'Date or time',
};

function report(items) {
  const totals = new Map();
  for (const { kind, count } of items) {
    totals.set(kind, (totals.get(kind) ?? 0) + count);
  }
  return Array.from(totals, ([kind, count]) => `${valueLabels.get(kind)?.[1] ?? `custom kind “${kind}”`} ×${count}`).join(', ');
}

function findingList(findings, label = kind => kind) {
  const list = element('ul');
  for (const { where, line, kind } of findings) {
    list.append(element('li', `${where}, line ${line}: ${label(kind)}.`));
  }
  return list;
}

const tokenFindings = new Set(['github_pat_ value', 'ghp_ value', 'GitHub token value', 'Atlassian token value']);

function captureRefusal(findings) {
  const warning = element('div');
  warning.setAttribute('role', 'alert');
  const count = findings.length;
  warning.append(element('p', `Page not captured. ${count} ${count === 1 ? 'finding' : 'findings'} below.`));
  const groups = new Map();
  for (const finding of findings) {
    const { kind } = finding;
    let next = 'Report the page before trying again.';
    if (tokenFindings.has(kind)) {
      next = 'Try again once the page no longer contains the token.';
    } else if (kind === 'email address' || kind.startsWith('personal value')) {
      next = 'Mark the value on the page if it is yours, then try again. Otherwise, report the page.';
    } else if (kind.startsWith('credential') || kind === 'bearer credential') {
      next = 'Try again once the page no longer contains the credential.';
    }
    if (!groups.has(next)) groups.set(next, []);
    groups.get(next).push(finding);
  }
  for (const [next, items] of groups) {
    warning.append(element('p', next), findingList(items, kind => {
      if (kind === 'github_pat_ value') return 'GitHub fine-grained personal access token';
      if (kind === 'ghp_ value') return 'GitHub classic personal access token';
      return kind;
    }));
  }
  return warning;
}

export function showResult(message, result, action, work) {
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
      const issues = left ? `, ${left} ${left === 1 ? 'problem' : 'problems'}` : '';
      message.replaceChildren(element('p', `Draft updated from recipe.json. ${steps} ${steps === 1 ? 'step' : 'steps'}${issues}.`));
    } else if (result.findings) {
      const warning = element('div');
      warning.setAttribute('role', 'alert');
      const took = action === 'studio.handoff.take';
      const next = took
        ? 'Draft not updated. Remove the values below from recipe.json, then press Take in.'
        : work?.kind === 'guide'
          ? 'Recipe not written. Remove the values below from the open guide’s file under guides/, then press Write out.'
          : 'Recipe not written. Remove the values below in an edited copy at the path under Recipe file, then press Take in.';
      warning.append(element('p', next));
      warning.append(findingList(result.findings));
      message.replaceChildren(warning);
    } else if (result.failures) {
      const list = failureList(result.failures);
      list.setAttribute('role', 'alert');
      message.replaceChildren(list);
    } else if (result.differs) {
      message.dataset.conflict = 'true';
      message.replaceChildren();
    } else if (result.path) {
      message.replaceChildren(element('p', `Wrote the recipe to ${result.path}.`));
    } else if (result.unchanged) {
      message.replaceChildren(element('p', 'Nothing new in recipe.json: it matches the saved draft.'));
    }
  } else if (result?.findings) {
    if (action === 'studio.page.capture') {
      message.replaceChildren(captureRefusal(result.findings));
    } else {
      const warning = element('div');
      warning.setAttribute('role', 'alert');
      warning.append(element('p', 'Draft not started. Choose a guide name without any of the values described below.'), findingList(result.findings));
      message.replaceChildren(warning);
    }
  } else if (result?.capture) {
    const {file, report: items} = result.capture;
    const saved = element('p', `Captured ${file}. ${items.length ? `Replaced ${report(items)}.` : 'No replacements.'}`);
    saved.className = 'capture-saved';
    message.replaceChildren(saved);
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
    root.append(element('p', 'Click the value on the page.'), cancel);
    return;
  }
  if (!pick.sources.length) {
    root.append(element('p', 'Nothing to mark here.'), cancel);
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
  root.append(choices('Source', pick.sources.map(s => `${Object.hasOwn(sourceLabels, s.from) ? sourceLabels[s.from] : s.from}: ${s.value}`), index => { source = index; parts(); }), partField,
    choices('Kind', kinds.map(key => valueLabels.get(key)[0]), index => { kind = kinds[index]; }), button('Take value', () => actions.take({source, part, kind})), cancel);
}

function valueList(values, forget) {
  const list = element('ul');
  list.className = 'value-list';
  for (const v of values) {
    const row = element('li');
    const kind = valueLabels.get(v.kind)?.[0] ?? 'Personal value';
    const replacement = v.notUsed ? 'not replaced on this site' : `replaced with ${v.placeholder}`;
    row.append(element('span', `${kind}: ${v.value} · ${replacement}`),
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
  const details = element('details');
  details.open = open;
  details.append(element('summary', `Found automatically: ${report(collected.map(({ kind }) => ({ kind, count: 1 })))}`), valueList(collected, forget));
  root.append(details);
}

function failureList(failures) {
  const list = element('ul');
  for (const { owner, place, text } of failures) {
    const name = recipeTerms.get(place) ?? place;
    if (owner === 'The recipe' && name && text === 'a required value is missing') {
      list.append(element('li', `Missing from the recipe: ${name}.`));
    } else {
      const subject = [owner, name].filter(Boolean).join(', ');
      list.append(element('li', `${subject}: ${text}${text.endsWith('.') ? '' : '.'}`));
    }
  }
  return list;
}

const recipeTerms = new Map([
  ['service', 'provider name'], ['credential', 'credential type'],
  ['origin', 'site address'], ['routes', 'page routes'], ['languages', 'supported languages'],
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
  if (work.handoffDiffers) {
    notice.append(element('p', 'recipe.json in the work area differs from the repaired draft. On the Recipe tab, press Write out, then Replace the file, to keep this repair. Or press Take in to use the work area’s copy instead.'));
  }
}

function recipePanel(path, message, actions) {
  const controls = element('div');
  controls.className = 'recipe-actions';
  const panel = section('Recipe file', element('code', path));
  const intro = element('p', 'Write out a copy to edit. Take in brings your edits back.');
  const conflict = element('p', 'recipe.json already has different contents. Take it in to use that copy, or replace it with the recipe open here.');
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
    actions.writeRecipe(replace, result => {
      showButtons(result?.differs === true);
      if (result?.differs) {
        controls.scrollIntoView({ block: 'nearest' });
        controls.firstElementChild.focus({ preventScroll: true });
      }
    });
  }
  panel.append(intro, controls, message);
  showButtons(false);
  return { panel, intro };
}

function workTabs(screen, panels, initial, cancelPick) {
  const tabs = element('div');
  tabs.className = 'work-tabs';
  tabs.setAttribute('role', 'tablist');
  tabs.setAttribute('aria-label', 'Guide work');
  const names = ['This page', 'Recipe', 'Captures'];
  let current;
  const buttons = panels.map((panel, index) => {
    const tab = button(names[index], () => select(index));
    tab.id = `work-tab-${index}`;
    panel.id = `work-view-${index}`;
    tab.setAttribute('role', 'tab');
    tab.setAttribute('aria-controls', panel.id);
    panel.setAttribute('role', 'tabpanel');
    panel.setAttribute('aria-labelledby', tab.id);
    panel.tabIndex = 0;
    tabs.append(tab);
    return tab;
  });
  function select(index) {
    if (index === current || buttons[index].disabled) return;
    if (current !== undefined) {
      cancelPick();
      screen.scrollTop = 0;
    }
    current = index;
    buttons.forEach((tab, i) => {
      tab.tabIndex = i === index ? 0 : -1;
      tab.setAttribute('aria-selected', String(i === index));
      panels[i].hidden = i !== index;
    });
  }
  tabs.onkeydown = event => {
    const index = { ArrowLeft: (current + 2) % 3, ArrowRight: (current + 1) % 3, Home: 0, End: 2 }[event.key];
    if (index === undefined || buttons[index].disabled) return;
    event.preventDefault();
    select(index);
    buttons[index].focus();
  };
  select(initial);
  return { tabs, recipe: buttons[1] };
}

export function showWork(screen, work, suggested, actions) {
  const heading = document.querySelector('h1');
  const back = button('Back to Home', actions.back);
  const context = element('p');
  while (heading.nextElementSibling) heading.nextElementSibling.remove();
  heading.parentElement.append(back, context);
  document.querySelector('.work-toolbar')?.remove();
  const toolbar = element('div');
  toolbar.className = 'work-toolbar';
  screen.before(toolbar);
  const live = () => {
    const region = element('div');
    region.setAttribute('aria-live', 'polite');
    region.className = 'action-result';
    return region;
  };
  const messages = Object.fromEntries(
    ['work', 'play', 'recipe', 'capture', 'captures', 'mark', 'start'].map(name => [name, live()]),
  );
  messages.work.id = 'work-message';
  const address = element('p');
  address.id = 'page-address';
  const capturePanel = element('section');
  capturePanel.setAttribute('aria-label', 'Capture this page');
  const captureIntro = element('p', 'Save a scrubbed copy of this page for an agent to study.');
  const picker = element('div');
  picker.id = 'picker';
  drawPicker(picker, null, actions);
  const capture = button('Capture this page', actions.capture);
  capture.className = 'primary';
  capturePanel.append(captureIntro, address, capture, messages.capture);
  const notice = element('div');
  notice.id = 'guide-file-change';
  notice.setAttribute('aria-live', 'polite');
  const reportContent = element('div');
  const reportSection = element('section');
  reportSection.className = 'work-step';
  reportSection.setAttribute('aria-label', 'Current step');
  const noStep = section('This page', element('p', 'This guide can’t run yet. The Recipe tab lists what is missing.'));
  const playHeader = element('div');
  playHeader.className = 'play-header';
  const playButtons = element('div');
  const startPlay = button('Play', async () => {
    await actions.startPlay();
    startPlay.focus({ preventScroll: true });
  });
  startPlay.title = 'Loads the page where the guide starts.';
  const endPlay = button('End play', async () => {
    await actions.endPlay();
    (endPlay.hidden ? startPlay : endPlay).focus({ preventScroll: true });
  });
  playButtons.append(startPlay, endPlay);
  const playPosition = element('p');
  playPosition.className = 'play-position';
  playHeader.append(playPosition, playButtons);
  reportSection.append(playHeader, messages.play, reportContent);
  const showReport = pageReport(reportContent, actions);
  const failures = element('div');
  const whatIsLeft = section('What is left', failures);
  const details = element('details');
  details.id = 'recipe-problems';
  const detailSummary = element('summary');
  const detailList = element('div');
  details.append(detailSummary, detailList);
  whatIsLeft.append(details);
  const outline = element('div');
  const outlineSection = section('Steps', outline);
  const recipeFile = work.handoff && recipePanel(work.handoff, messages.recipe, actions);
  const values = element('div'), flow = element('div');
  const personal = section('Personal values', element('p', 'The studio replaces these values in new page captures, except where noted.'));
  personal.append(values, picker, messages.mark);
  const flowSection = section('Captured pages', flow);
  if (work.site) flowSection.append(button('Write captures out', actions.writeCaptures), messages.captures);
  const capturesView = element('div');
  capturesView.className = 'capture-view';
  capturesView.append(capturePanel, personal, flowSection);
  toolbar.append(messages.work, notice);
  screen.replaceChildren();
  let recipeTab;
  if (work.kind === 'site') {
    const form = draftForm(work.site, suggested, actions.startDraft);
    const start = section('Start a guide', form);
    start.append(messages.start);
    screen.append(start, capturesView);
  } else {
    const thisPage = element('div');
    thisPage.append(reportSection, noStep);
    const recipeView = element('div');
    recipeView.append(whatIsLeft, outlineSection);
    if (recipeFile) recipeView.append(recipeFile.panel);
    const panels = [thisPage, recipeView, capturesView];
    const { tabs, recipe } = workTabs(screen, panels, work.runs ? 0 : 1, actions.changeTab);
    recipeTab = recipe;
    toolbar.append(tabs);
    screen.append(...panels);
  }
  let latest, selection, feedback = new Map();
  function update(next) {
    latest = next;
    const scroll = screen.scrollTop;
    const title = next.title || next.name || next.site;
    heading.textContent = title;
    back.title = next.site ? `Closes ${next.site} and ends its sign-in session in the studio.` : 'Closes this recipe and returns to Home.';
    context.textContent = next.kind === 'site' ? 'Exploring this site' : [next.kind === 'draft' && 'Draft recipe', next.site || 'No site is open.'].filter(Boolean).join(' · ');
    address.textContent = next.site ? (next.address || 'Loading the page…') : 'No page to capture.';
    captureIntro.hidden = !next.site;
    capture.hidden = picker.hidden = !next.site;
    showNotices(notice, next);
    const playing = Boolean(next.play);
    startPlay.textContent = playing ? 'Play again' : 'Play';
    startPlay.classList.toggle('primary', !playing);
    endPlay.hidden = !playing;
    const step = next.page?.state === 'step' && !next.page.done ? next.page.step : next.play?.expects;
    const introduction = !playing && ['between', 'elsewhere', 'interruption'].includes(next.page?.state);
    playHeader.classList.toggle('play-introduction', introduction);
    playPosition.textContent = introduction ? 'Press Play to load the page where the guide starts and test the steps.'
      : !playing ? '' : step ? `Playing · step ${step} of ${next.steps.length}`
      : next.play.end === 'complete' ? 'Play complete' : next.play.end ? 'At the end of the guide' : 'Playing';
    reportSection.hidden = !next.runs;
    if (next.runs) showReport(next, selection, feedback);
    noStep.hidden = next.runs;
    failures.replaceChildren();
    details.hidden = true;
    detailList.replaceChildren();
    whatIsLeft.hidden = !next.failures?.length;
    if (recipeTab) recipeTab.textContent = whatIsLeft.hidden ? 'Recipe' : `Recipe · ${next.failures.length} left`;
    if (recipeFile) recipeFile.intro.hidden = !whatIsLeft.hidden;
    if (!whatIsLeft.hidden) {
      const repair = next.handoff ? 'If you need a copy, press Write out. Fix recipe.json, then press Take in.' : '';
      if (!next.runs && next.steps?.length) {
        const placement = next.failures.some(({ owner, place }) =>
          owner === 'The recipe' && /^(origin|routes|languages)( |$)/.test(place));
        const blocked = placement
          ? 'No steps run until the site address, page routes, and supported languages pass the recipe check.'
          : 'At least one step must pass the recipe check before the guide can run.';
        failures.append(element('p', repair ? `${blocked} ${repair}` : blocked));
      } else if (repair) {
        failures.append(element('p', repair));
      }
      const general = next.failures.filter(failure => !failure.step);
      const hasStepFailures = general.length < next.failures.length;
      if (!next.site && general[0]?.place === 'origin') failures.append(failureList(general.splice(0, 1)));
      if (general.length > 3) {
        detailSummary.textContent = `${general.length} ${hasStepFailures ? 'other ' : ''}recipe problems`;
        detailList.append(recipeProblemList(general));
        details.hidden = false;
      } else if (general.length) {
        failures.append(recipeProblemList(general));
      }
      if (hasStepFailures) failures.append(element('p', 'See the steps below.'));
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
    flow.replaceChildren(list.childElementCount ? list : element('p', next.site ? 'None yet.' : 'Open a site to see its captured pages.'));
    screen.scrollTop = scroll;
  }
  function showPoint(pick, answers) {
    const starting = pick?.point && pick.point !== selection?.point;
    selection = pick;
    feedback = answers;
    if (latest?.runs) {
      showReport(latest, selection, feedback);
      if (starting) {
        const cancel = Array.from(reportContent.querySelectorAll('button[data-point]')).find(node => node.dataset.point === pick.point);
        cancel?.scrollIntoView({ block: 'nearest' });
      }
    }
  }
  return { update, messages, showPoint };
}

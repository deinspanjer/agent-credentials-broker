import { element } from '../elements.js';

const uses = (part, role) => part.roles?.includes(role);
const justStep = part => uses(part, 'Marker') && part.roles.length === 1;
const justNextCount = part => part.nextCount && uses(part, 'Reads') && part.roles.length === 1;
const openDraft = 'This guide has a draft. Go back to Home and open the draft to repair it.';
const editFile = 'Edit the recipe file, then press Take in on the Recipe tab.';
const plural = (count, thing) => `${count} ${thing}${count === 1 ? '' : 's'}`;

function fieldProblem(part, selecting) {
  if (part.ambiguous) {
    return "The guide can't tell which part of the page to look in.";
  }
  if (part.verdict === 'many' || part.fillIssue?.reason === 'many') {
    return part.found >= 2
      ? `${part.found} matches. The guide can't tell which to use.${!selecting && part.outlined ? ' The page outlines them.' : ''}`
      : "More than one control matches. The guide can't tell which to use.";
  }
  if (part.verdict === 'none' || part.fillIssue?.reason === 'none') return "The guide can't find it on this page.";
  if (part.fillIssue?.reason === 'kind') return "The guide found it but couldn't set it. Select the control itself.";
  if (part.fillIssue?.reason === 'option') {
    const name = part.fillIssue.option === '(hidden)' || !part.fillIssue.option ? 'the required choice' : `“${part.fillIssue.option}”`;
    const kind = part.kind === 'menu' ? 'menu' : part.kind === 'group' ? 'group' : 'control';
    return `This ${kind} has no ${name}. If it is the wrong control, select the right one.`;
  }
  if (part.locatorIssue === 'account') {
    return 'This selector may work only for one account or token.';
  }
  if (part.locatorIssue === 'personal') {
    return 'This selector contains a personal value and may only work for you.';
  }
  return '';
}

function fieldState(part, done) {
  if (part.set) return 'set correctly';
  if (part.repaired) return 'repaired';
  if (uses(part, 'Reads') && !uses(part, 'Fills') && part.verdict === 'ok' && part.wants) return 'check passed';
  if (done && uses(part, 'Fills')) return '';
  if (part.found !== 1 || !uses(part, 'Fills') && !uses(part, 'Token')) return '';
  return 'ready';
}

function selectionControls(parent, target, context, again = false) {
  const handle = target.point;
  if (!handle) return;
  const active = context.selection?.point === handle;
  const feedback = active ? context.selection : context.feedback.get(handle);
  const controls = element('div');
  controls.className = 'point-controls';
  if (feedback) {
    const message = element('div');
    message.className = 'point-feedback';
    message.setAttribute('aria-live', 'polite');
    if (feedback.unusable || feedback.lead) message.append(element('p', feedback.unusable || feedback.lead));
    if (feedback.findings?.length) {
      const list = element('ul');
      for (const { where, line, kind } of feedback.findings) list.append(element('li', `${where}, line ${line}: ${kind}.`));
      message.append(list);
    }
    if (feedback.prompt) message.append(element('p', feedback.prompt));
    controls.append(message);
  }
  const button = element('button', active ? 'Cancel' : again ? 'Select again' : 'Select on page');
  button.dataset.point = handle;
  button.className = 'point-at-part';
  button.onclick = () => {
    button.focus({ preventScroll: true });
    if (active) context.actions.cancelPoint();
    else context.actions.point(handle);
  };
  controls.append(button);
  parent.append(controls);
}

function showPart(row, context, done) {
  const { part, problem, byHand } = row;
  const item = element('li');
  const label = element('p');
  label.className = 'page-part-title';
  label.append(element('strong', part.unnamed && part.name === part.selector ? 'A check of this step' : part.name));
  const state = problem ? part.repaired ? 'repaired' : '' : fieldState(part, done);
  if (state) label.append(element('span', ` · ${state}`));
  if (problem) item.classList.add('part-attention');
  if (state === 'set correctly') item.classList.add('part-set');
  item.append(label);
  if (problem && (!part.point || part.point !== context.selection?.point)) item.append(element('p', problem));
  if (byHand) item.append(element('p', 'Set this on the page yourself.'));
  if (!problem && part.pointAdvice && part.pointAdvice !== openDraft) item.append(element('p', part.pointAdvice));
  if (problem && !part.point && !part.pointAdvice) item.append(element('p', editFile));
  if (!problem && !byHand && part.choice && part.choice !== '(hidden)' && state !== 'set correctly') {
    item.append(element('p', `Shows “${part.choice}”.`));
  }
  if (!problem && uses(part, 'Next') && part.action) item.append(element('p', part.action));
  selectionControls(item, part, context, part.repaired);
  return item;
}

function technicalDetails(parent, entries, context, expanded) {
  if (!entries.length) return;
  const details = element('details');
  details.className = 'technical-details';
  details.open = expanded;
  details.append(element('summary', 'Technical details'));
  for (const { title, selector, part, evidence } of entries) {
    details.append(element('h3', title));
    if (selector) details.append(element('p', `Page element selector: ${selector}.`));
    if (evidence) details.append(element('p', evidence));
    if (part?.hidden) details.append(element('p', `Page name ${part.hidden}.`));
    if (part?.names?.length) details.append(element('p', `Also in the recipe: ${part.names.join(', ')}.`));
    if (uses(part ?? {}, 'Token')) details.append(element('p', 'The studio reads no token.'));
    if (uses(part ?? {}, 'Next') && part.found != null) {
      details.append(element('p', `${part.found} ${part.found === 1 ? 'match' : 'matches'} on the page.`));
    }
    if (part?.read && uses(part, 'Reads') && !uses(part, 'Fills') && !uses(part, 'Token') &&
        !['none', 'many'].includes(part.verdict)) details.append(element('p', `Reading: ${part.read}.`));
    for (const note of part?.notes ?? []) {
      if (!note.startsWith('Looks for ') && !note.startsWith('This locator names one account or token')) details.append(element('p', note));
    }
    if (part?.repair?.previous) details.append(element('p', `Before the repair: ${part.repair.previous}.`));
    if (part?.repair?.changed?.length > 1) {
      details.append(element('p', `Updated ${new Intl.ListFormat('en').format(part.repair.changed)}.`));
    }
    const handle = part?.point;
    const feedback = context.selection?.point === handle ? context.selection : context.feedback.get(handle);
    const skipped = [...(part?.repair?.skipped ?? []), ...(feedback?.skipped ?? [])];
    if (skipped.length) {
      const list = element('ul');
      for (const { shape, reason } of skipped) list.append(element('li', `Skipped ${shape}: ${reason}`));
      details.append(list);
    }
  }
  parent.append(details);
}

function stepOffer(parent, target, label, context, skipped = false) {
  const block = element('div');
  block.className = 'step-advice';
  let message;
  if (skipped) {
    message = `The guide skipped step ${target.step} “${label}”${target.found === 0 ? ": it doesn't recognize it on this page." : ' in this play.'}`;
  } else if (target.ambiguous) {
    message = "The guide can't tell which part of the page to look in.";
  } else if (target.found > 1) {
    message = `${target.found} places match this step. The guide can't tell which is right.`;
  } else {
    message = `The guide can't find "${label}" on this page.`;
  }
  block.append(element('p', message));
  if (target.advice && (!target.point || context.selection?.point !== target.point)) block.append(element('p', target.advice));
  selectionControls(block, target, context);
  parent.append(block);
}

function walkDetails(parent, path, target, expanded) {
  const details = element('details');
  details.className = 'walk-details';
  details.open = expanded;
  details.append(element('summary', 'Already on the step’s page?'));
  details.append(element('p', `${path && path !== '(hidden)' ? `This page (${path})` : 'This page'} is outside the guide’s routes. If the step belongs here, add this page to the routes in the recipe file, then press Take in on the Recipe tab.`));
  if (target?.found != null) {
    const evidence = target.ambiguous ? 'Several parts of the page match the selector’s container.'
      : `${target.found} ${target.found === 1 ? 'match' : 'matches'} for the step on this page.`;
    details.append(element('p', evidence));
  }
  parent.append(details);
}

function headline(parent, words, warning = false) {
  const text = element('p', words);
  text.className = warning ? 'step-advice step-warning' : 'step-advice';
  parent.append(text);
}

function shownStep(parent, page, play, context, expanded, otherRepair) {
  const rows = page.parts ?? [];
  const step = rows.find(justStep);
  const current = rows.filter(part => !justNextCount(part)).map(part => ({
    part,
    problem: fieldProblem(part, Boolean(context.selection)),
    byHand: uses(part, 'Reads') && !uses(part, 'Fills') && part.wants && ['pending', 'differs'].includes(part.verdict),
  })).filter(({ part, problem, byHand }) => justStep(part) ? Boolean(problem)
    : !part.unnamed || Boolean(problem || byHand || part.repaired));
  const display = current.map(({ part }) => part);
  const broken = current.filter(row => row.problem);
  const hands = current.filter(row => row.byHand && !row.problem);
  const fills = current.filter(row => uses(row.part, 'Fills'));
  if (play?.earlier) headline(parent, play.earlier);
  if (play?.earlierOpen) headline(parent, 'Finish this step first.');
  if (page.notice) headline(parent, page.notice);
  if (step?.repaired && !display.includes(step)) {
    const repaired = element('div');
    repaired.className = 'step-advice';
    repaired.append(element('p', `The guide now recognizes “${page.title}”.`));
    selectionControls(repaired, step, context, true);
    parent.append(repaired);
  }
  if (broken.length) {
    const noun = broken.every(row => uses(row.part, 'Fills')) ? 'field' : 'part';
    const action = !context.selection && broken.every(row => row.part.point)
      ? broken.length === 1 ? ' Select it on the page.' : ' Select each one on the page.'
      : '';
    const need = broken.length === 1 && justStep(broken[0].part)
      ? 'This step needs repair.' : `${plural(broken.length, noun)} ${broken.length === 1 ? 'needs' : 'need'} repair.`;
    headline(parent, need + action, true);
  } else if (page.done && fills.length && fills.every(row => row.part.set) && !hands.length && !otherRepair) {
    headline(parent, fills.length === 1 ? 'The field is set correctly.' : `All ${fills.length} fields are set correctly.`);
  } else if (!page.done && !page.stopped && !page.notice && !context.selection) {
    const ready = page.canFill && fills.length && fills.every(({ part }) =>
      (part.set || part.found === 1) && !context.feedback.has(part.point));
    if (!fills.length && page.byHand && !display.some(part => uses(part, 'Next') && part.action)) {
      headline(parent, page.byHand);
    } else if (ready || hands.length) {
      const fill = ready && !otherRepair && !hands.length && !play?.earlier
        ? 'Everything is ready. Press Fill this step, above the page, to try it.'
        : ready ? 'Press Fill this step above the page to set the guide’s fields.' : '';
      const hand = hands.length ? `Set ${plural(hands.length, 'part')} on the page yourself.` : '';
      headline(parent, [fill, hand].filter(Boolean).join(' '));
    }
  }
  if (display.some(part => part.pointAdvice === openDraft) || step?.pointAdvice === openDraft) headline(parent, openDraft);
  const working = current.filter(row =>
    !row.problem && !row.byHand && !row.part.pointAdvice && (!row.part.point || row.part.point !== context.selection?.point));
  const hidden = new Set(working.slice(8));
  const parts = element('ul');
  parts.className = 'page-parts';
  for (const row of current) if (!hidden.has(row)) parts.append(showPart(row, context, page.done));
  if (parts.childElementCount) parent.append(parts);
  if (hidden.size) {
    const fold = element('details');
    fold.className = 'page-more-parts';
    fold.open = expanded.more;
    const list = element('ul');
    list.className = 'page-parts';
    for (const row of hidden) list.append(showPart(row, context, page.done));
    fold.append(element('summary', `${hidden.size} more ${working.every(row => fieldState(row.part, page.done) === 'ready') ? 'are ready' : 'working parts'}`), list);
    parent.append(fold);
  }
  return rows.map(part => ({
    title: justStep(part) ? `Step “${page.title}”` : justNextCount(part) ? 'Completion check for the next action' : part.name,
    selector: justNextCount(part) ? '' : part.selector, part,
  }));
}

export function pageReport(content, actions) {
  let last, identity;
  return (work, selection, feedback) => {
    const { page, play, pagePath, address } = work;
    const expected = play?.expects;
    const target = play?.marker;
    const passedOver = play?.passedOver ?? [];
    const label = target?.label || work.steps?.[expected - 1];
    const shown = page?.state === 'step' && (!page.done || !expected);
    const current = JSON.stringify([page, play, work.steps, pagePath, address, selection, [...feedback]]);
    if (current === last) return;
    last = current;
    const key = JSON.stringify([address, shown ? page.step : expected]);
    const expanded = key === identity ? {
      technical: content.querySelector('.technical-details')?.open,
      walk: content.querySelector('.walk-details')?.open,
      more: content.querySelector('.page-more-parts')?.open,
    } : {};
    identity = key;
    const active = document.activeElement;
    const focusPoint = content.contains(active) ? active.dataset.point : undefined;
    const context = { selection, feedback, actions };
    content.replaceChildren();
    const title = shown ? page.title : label;
    if (title) {
      const heading = element('h2', title);
      heading.className = 'step-title';
      content.append(heading);
    }
    let details = [];
    if (!page || ['outside', 'unavailable', 'loading', 'page'].includes(page.state)) {
      headline(content, page?.line || 'Reading the page…');
    } else if (page.state === 'interruption') {
      headline(content, `The guide sees “${page.title}” here. Do that on the page${play ? '; the play goes on afterwards' : ''}.`);
    } else if (shown) {
      if (target && !target.offRoute) {
        stepOffer(content, target, label, context);
        details.push({ title: `Step “${label}”`, selector: target.lookedFor, part: target });
      }
    } else if (target && !target.offRoute) {
      if (page.done) headline(content, `Step ${page.step} is done. Continue on the page until this step appears.`);
      stepOffer(content, target, label, context);
      details.push({ title: `Step “${label}”`, selector: target.lookedFor, part: target });
    } else if (expected) {
      headline(content, page.done ? `Step ${page.step} is done. Continue on the page until this step appears.`
        : 'Go on to the page that shows this step.');
      if (target?.offRoute || page.state === 'elsewhere') walkDetails(content, pagePath, target, expanded.walk);
    }
    for (const passed of passedOver) {
      stepOffer(content, passed, passed.label, context, true);
      details.push({ title: `Step “${passed.label}”`, selector: passed.lookedFor, part: passed });
    }
    if (shown) details.push(...shownStep(content, page, play, context, expanded, Boolean(target) || passedOver.length > 0));
    if (play?.end && (!shown || page.done)) {
      const endings = {
        complete: 'Every step has passed in this play.',
        skipped: 'The play reached the guide’s last step.',
        incomplete: 'Every step that can run has passed. The Recipe tab lists what keeps the others from running.',
      };
      const passedHere = new Set(passedOver.map(({ step }) => step));
      const earlierSkips = (play.steps ?? []).flatMap((state, i) =>
        state === 'passedOver' && !passedHere.has(i + 1) ? [`Step ${i + 1} “${work.steps[i]}” was skipped.`] : []);
      headline(content, [endings[play.end], ...earlierSkips, 'To test from the start, press Play again.'].filter(Boolean).join(' '));
    }
    technicalDetails(content, details, context, expanded.technical);
    if (focusPoint) {
      const focus = Array.from(content.querySelectorAll('button[data-point]')).find(node => node.dataset.point === focusPoint);
      focus?.focus({ preventScroll: true });
      if (focus?.textContent === 'Cancel') focus.scrollIntoView({ block: 'nearest' });
    }
  };
}

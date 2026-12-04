import { element } from '../elements.js';
import { draftForm, section } from './home.js';
import { showOutline } from './outline.js';

function button(label, click) {
  const node = element('button', label);
  node.onclick = click;
  return node;
}

function report(items) {
  return items.map(({kind, count}) => `${kind === 'session' ? 'session values' : kind} ×${count}`).join(', ');
}

export function showResult(message, result) {
  if (result?.findings) {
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

export function showWork(screen, work, suggested, actions) {
  const title = work.title || work.name || work.site;
  const heading = document.querySelector('h1');
  heading.textContent = title;
  const back = button('Back to Home', actions.back);
  back.setAttribute('aria-label', `Leave ${title} and go back to Home`);
  while (heading.nextElementSibling) heading.nextElementSibling.remove();
  heading.parentElement.append(back, element('p', `${work.kind === 'site' ? 'exploring' : work.kind} · ${work.site}`));
  const message = element('div');
  message.id = 'work-message';
  message.setAttribute('aria-live', 'polite');
  const address = element('code');
  address.id = 'page-address';
  const page = section('This page', address);
  const picker = element('div');
  picker.id = 'picker';
  drawPicker(picker, null, actions);
  const capture = button('Capture this page', actions.capture);
  capture.className = 'primary';
  page.append(capture, picker);
  screen.replaceChildren(element('p', "Going back to Home ends this page's session. Drafts are saved as you work."), message, page);
  if (work.kind === 'site') screen.append(section('Start a guide', draftForm(work.site, suggested, actions.startDraft)));
  const values = element('div'), flow = element('div');
  const outline = section('Outline');
  showOutline(outline, work);
  screen.append(section('Personal values', values), section('Flow', flow), outline);
  return next => {
    address.textContent = next.address || 'Loading';
    showValues(values, next.values || [], actions.forget);
    const list = element('ol');
    for (const item of next.captures || []) {
      const row = element('li');
      row.value = item.number;
      row.append(element('strong', item.title || item.file), element('p', item.captured), element('p', report(item.report) || 'No replacements.'));
      list.append(row);
    }
    flow.replaceChildren(list.childElementCount ? list : element('p', 'No captures yet.'));
  };
}

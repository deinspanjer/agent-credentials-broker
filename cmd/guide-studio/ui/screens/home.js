import { element, showError, textField } from '../elements.js';

export function showHome(screen, { clone, guides, drafts, sites }, proposal, actions) {
  const path = element('code', clone);
  screen.append(section('Clone', path));

  const rows = element('ul');
  rows.className = 'guide-list';
  for (const guide of guides) {
    const details = `${guide.service} · Version ${guide.version} · ${stepCount(guide.stepCount)}`;
    rows.append(guideRow(guide, details, actions.openGuide));
  }
  for (const draft of drafts) {
    const details = `${draft.site} · new · ${draft.stepCount ? stepCount(draft.stepCount) : 'no steps yet'}`;
    rows.append(guideRow(draft, details, actions.openDraft));
  }
  screen.append(section('Guides', rows.childElementCount ? rows : element('p', 'No guides or drafts yet.')));

  const siteList = element('ul');
  siteList.className = 'site-list';
  for (const site of sites) siteList.append(element('li', site));
  screen.append(section('Sites', sites.length ? siteList : element('p', 'No sites yet.')));
  screen.append(exploreForm(proposal, actions));
  return path;
}

function section(title, content) {
  const card = element('section');
  const heading = element('h2', title);
  heading.id = title.toLowerCase().replaceAll(' ', '-');
  card.setAttribute('aria-labelledby', heading.id);
  card.append(heading, content);
  return card;
}

function stepCount(count) {
  return count === 1 ? '1 step' : `${count} steps`;
}

function guideRow(item, details, open) {
  const row = element('li');
  const title = item.title || item.name;
  row.append(element('strong', title));
  if (item.problem) {
    showError(row, item.problem);
    return row;
  }
  row.append(element('p', details));
  const button = element('button', 'Open');
  button.type = 'button';
  button.setAttribute('aria-label', `Open ${title}`);
  button.addEventListener('click', () => open(row, item));
  row.append(button);
  return row;
}

function exploreForm(proposal, { explore, startDraft }) {
  const address = textField('address', 'HTTPS address', proposal?.address);
  address.field.inputMode = 'url';
  address.field.placeholder = 'https://example.com/settings';
  const addressForm = element('form');
  addressForm.append(address.caption, address.field, submitButton('Start a guide'));
  addressForm.addEventListener('submit', event => {
    event.preventDefault();
    explore(addressForm, address.field.value);
  });
  const card = section('Explore a site', addressForm);
  if (!proposal) return card;

  const name = textField('name', 'Guide name', proposal.name);
  const nameForm = element('form');
  const start = submitButton('Start draft');
  const enableStart = () => { start.disabled = address.field.value !== proposal.address; };
  address.field.addEventListener('input', enableStart);
  enableStart();
  nameForm.append(element('p', `Site: ${proposal.site}`), name.caption, name.field, start);
  nameForm.addEventListener('submit', event => {
    event.preventDefault();
    if (!start.disabled) startDraft(nameForm, proposal.address, name.field.value);
  });
  card.append(nameForm);
  return card;
}

function submitButton(text) {
  const button = element('button', text);
  button.type = 'submit';
  button.className = 'primary';
  return button;
}

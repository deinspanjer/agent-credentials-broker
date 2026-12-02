import { element, showError, textField } from '../elements.js';

export function showHome(screen, { clone, guides, drafts, sites }, proposal, actions) {
  const path = element('code', clone);
  const checkout = section('Broker checkout', path);
  checkout.append(element('p', 'The agent-credentials-broker checkout that the studio runs in. Written guides come from its guides/ folder. The studio writes nothing here. Drafts stay in your studio store.'));
  screen.append(checkout);

  const rows = element('ul');
  rows.className = 'guide-list';
  for (const guide of guides) {
    const details = `${guide.service} · Version ${guide.version} · ${stepCount(guide.stepCount)}`;
    rows.append(guideRow('guide', guide, details, actions.openGuide));
  }
  for (const draft of drafts) {
    const details = `${draft.site} · new · ${draft.stepCount ? stepCount(draft.stepCount) : 'no steps yet'}`;
    rows.append(guideRow('draft', draft, details, actions.openDraft));
  }
  screen.append(section('Guides', rows.childElementCount ? rows : element('p', 'No guides or drafts yet.')));

  const siteList = element('ul');
  siteList.className = 'site-list';
  for (const site of sites) siteList.append(element('li', site));
  screen.append(section('Sites', sites.length ? siteList : element('p', 'No sites yet.')));
  screen.append(exploreForm(proposal, actions));
  return path;
}

export function section(title, content) {
  const card = element('section');
  const heading = element('h2', title);
  heading.id = title.toLowerCase().replaceAll(' ', '-');
  card.setAttribute('aria-labelledby', heading.id);
  card.append(heading);
  if (content) card.append(content);
  return card;
}

function stepCount(count) {
  return count === 1 ? '1 step' : `${count} steps`;
}

function guideRow(kind, item, details, open) {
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
  button.dataset.name = item.name;
  button.dataset.kind = kind;
  if (kind === 'draft') button.dataset.site = item.site;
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
  addressForm.append(address.caption, address.field, submitButton('Explore'));
  addressForm.addEventListener('submit', event => {
    event.preventDefault();
    explore(addressForm, address.field.value);
  });
  const card = section('Explore a site', addressForm);
  if (!proposal) return card;

  const nameForm = draftForm(proposal, startDraft);
  const start = nameForm.querySelector('button');
  const enableStart = () => { start.disabled = address.field.value !== proposal.address; };
  address.field.addEventListener('input', enableStart);
  enableStart();
  card.append(nameForm);
  return card;
}

export function draftForm(proposal, startDraft) {
  const name = textField('name', 'Guide name', proposal.name);
  const nameForm = element('form');
  const start = submitButton('Start draft');
  nameForm.append(element('p', `Site: ${proposal.site}`), name.caption, name.field, start);
  nameForm.addEventListener('submit', event => {
    event.preventDefault();
    if (!start.disabled) startDraft(nameForm, proposal.address, name.field.value);
  });
  return nameForm;
}

function submitButton(text) {
  const button = element('button', text);
  button.type = 'submit';
  button.className = 'primary';
  return button;
}

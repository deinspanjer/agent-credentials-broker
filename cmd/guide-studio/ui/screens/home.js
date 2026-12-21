import { element, showError, textField } from '../elements.js';

export function showHome(screen, { clone, guides, drafts, sites, captureCounts = {} }, actions) {
  const path = element('code', clone);
  const checkout = section('Broker checkout', path);
  checkout.append(element('p', 'The agent-credentials-broker checkout that the studio runs in. Written guides come from its guides/ folder. The studio writes only into the .studio/ work area, which Git ignores. Drafts stay in your studio store.'));
  screen.append(checkout);

  const rows = element('ul');
  rows.className = 'guide-list';
  for (const guide of guides) {
    const details = [guide.service, guide.version && `Version ${guide.version}`,
      stepCount(guide.stepCount), guide.site];
    rows.append(guideRow('guide', guide, details, actions.openGuide));
  }
  for (const draft of drafts) {
    const details = [draft.site, draft.version ? `Version ${draft.version}` : 'new',
      draft.stepCount ? stepCount(draft.stepCount) : 'no steps yet'];
    rows.append(guideRow('draft', draft, details, actions.openDraft));
  }
  screen.append(section('Guides', rows.childElementCount ? rows : element('p', 'No guides or drafts yet.')));

  const siteList = element('ul');
  siteList.className = 'site-list';
  for (const site of sites) {
    const row = element('li');
    const count = captureCounts[site] || 0;
    row.append(element('strong', site), element('p', `${count} ${count === 1 ? 'capture' : 'captures'}`));
    const explore = element('button', 'Explore');
    explore.dataset.kind = 'site';
    explore.dataset.name = site;
    explore.setAttribute('aria-label', `Explore ${site}`);
    explore.onclick = () => actions.explore(row, `https://${site}/`, site);
    row.append(explore);
    siteList.append(row);
  }
  screen.append(section('Sites', sites.length ? siteList : element('p', 'No sites yet.')));
  screen.append(exploreForm(actions));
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
    showError(row, item.problem === 'This file is not a recipe.' ? 'not a recipe' : item.problem);
    return row;
  }
  if (item.failureCount) {
    const count = item.failureCount;
    details.push(`fails the recipe check: ${count} ${count === 1 ? 'failure' : 'failures'}`);
  }
  row.append(element('p', details.filter(Boolean).join(' · ')));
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

function exploreForm({ explore }) {
  const address = textField('address', 'HTTPS address');
  address.field.inputMode = 'url';
  address.field.placeholder = 'https://example.com/settings';
  const addressForm = element('form');
  addressForm.append(address.caption, address.field, submitButton('Explore'));
  addressForm.addEventListener('submit', event => {
    event.preventDefault();
    explore(addressForm, address.field.value);
  });
  return section('Explore a site', addressForm);
}

export function draftForm(site, suggested, startDraft) {
  const name = textField(`name:${site}`, 'Guide name', suggested);
  const form = element('form');
  form.append(name.caption, name.field, submitButton('Start guide'));
  form.onsubmit = event => {
    event.preventDefault();
    startDraft(site, name.field.value);
  };
  return form;
}

function submitButton(text) {
  const button = element('button', text);
  button.type = 'submit';
  button.className = 'primary';
  return button;
}

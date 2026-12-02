import { element } from '../elements.js';
import { draftForm, section } from './home.js';
import { showOutline } from './outline.js';

export function showWork(screen, work, proposal, actions) {
  const title = work.title || work.name || work.site;
  const heading = document.querySelector('h1');
  heading.textContent = title;
  const back = element('button', 'Back to Home');
  back.setAttribute('aria-label', `Leave ${title} and go back to Home`);
  back.addEventListener('click', actions.back);
  heading.parentElement.append(back, element('p', `${work.kind === 'site' ? 'exploring' : work.kind} · ${work.site}`));
  const note = element('p', "Going back to Home ends this page's session. Drafts are saved as you work.");
  const message = element('div');
  message.id = 'work-message';
  message.setAttribute('aria-live', 'polite');
  const address = element('code');
  address.id = 'page-address';
  const outline = section('Outline');
  showOutline(outline, work);
  screen.replaceChildren(note, message, section('This page', address), outline);
  if (work.kind === 'site' && proposal) {
    screen.append(section('Start a guide', draftForm(proposal, actions.startDraft)));
  }
}

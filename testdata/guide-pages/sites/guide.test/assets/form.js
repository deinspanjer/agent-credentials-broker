// Behavior of the hand-made token form pages: GitHub-like prefill from the
// address, the expiry date, Metadata added by the page, and a record of
// every button or link click in window.clicks.
window.clicks = [];
document.addEventListener('click', event => {
  const target = event.target.closest('button, a, input[type=submit], input[type=button]');
  if (target) window.clicks.push((target.textContent || target.value).trim());
}, true);

const levels = { read: 'Read-only', write: 'Read and write' };
const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

function chooseOption(select, label) {
  for (const option of select.options) option.selected = option.textContent.trim() === label;
}

function showExpiry() {
  const select = document.querySelector('[name=expires_in]');
  const out = document.getElementById('expires-on');
  if (!select || !out) return;
  const date = new Date();
  date.setDate(date.getDate() + Number(select.value));
  out.textContent = `${months[date.getMonth()]} ${date.getDate()}, ${date.getFullYear()}`;
}

function addMetadata() {
  const metadata = document.querySelector('[name=metadata]');
  if (!metadata) return;
  const any = [...document.querySelectorAll('[data-permission]')].some(select => select.value !== 'none');
  if (any && metadata.value === 'none') chooseOption(metadata, 'Read-only');
}

document.addEventListener('DOMContentLoaded', () => {
  const params = new URLSearchParams(location.search);
  const name = document.querySelector('[name=token_name]');
  if (name && params.has('name')) name.value = params.get('name');
  const expiry = document.querySelector('[name=expires_in]');
  if (expiry && params.has('expires_in')) {
    for (const option of expiry.options) option.selected = option.value === params.get('expires_in');
  }
  for (const select of document.querySelectorAll('[data-permission]')) {
    const level = levels[params.get(select.name)];
    if (level) chooseOption(select, level);
    select.addEventListener('change', addMetadata);
  }
  addMetadata();
  if (expiry) expiry.addEventListener('change', showExpiry);
  showExpiry();
  const generate = document.getElementById('generate');
  if (generate) generate.addEventListener('click', () => location.assign('/tokens/created'));
});

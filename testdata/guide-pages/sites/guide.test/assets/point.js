document.querySelector('[data-testid="expiry"] button').id = `expiry-${Date.now()}`;
window.clicks = [];
window.submits = [];
addEventListener('click', event => {
  const control = event.target.closest('a, button');
  if (control) window.clicks.push(control.textContent);
});
addEventListener('submit', event => {
  event.preventDefault();
  window.submits.push(event.target.getAttribute('action'));
});

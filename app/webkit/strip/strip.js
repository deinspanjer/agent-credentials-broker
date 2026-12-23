// The guide's strip shows host state and sends only named commands.
const send = command => window.webkit?.messageHandlers?.guide?.postMessage(JSON.stringify({ command }));
const $ = id => document.getElementById(id);

window.guideStrip = {
  show(state) {
    $('number').textContent = state.number ? `${state.number}. ` : '';
    $('title').textContent = state.title ?? '';
    $('status').textContent = state.held ? `✓ ${state.status}` : state.status ?? '';
    $('by-hand').textContent = state.byHand ?? '';
    $('by-hand').hidden = !state.byHand;
    const items = $('items');
    items.replaceChildren(...(state.items ?? []).map(item => {
      const li = document.createElement('li');
      // What the page added by itself is no difference: it reads as added.
      li.className = item.added ? 'same added' : item.same ? 'same' : 'differs';
      li.textContent = item.value ? `${item.label} · ${item.value}` : item.label;
      return li;
    }));
    const button = $('button');
    button.textContent = state.button ?? '';
    button.hidden = !state.button;
    button.classList.toggle('quiet', state.quiet === true);
    $('open').hidden = !state.openLink;
    const progress = $('progress');
    progress.hidden = !state.busy;
    progress.max = state.total || 1;
    progress.value = state.done || 0;
    $('copied').hidden = !state.copied;
  },
};

$('button').addEventListener('click', () => send('press'));
$('open').addEventListener('click', event => {
  event.preventDefault();
  send('open');
});
$('copied').addEventListener('click', () => send('copied'));
send('ready');

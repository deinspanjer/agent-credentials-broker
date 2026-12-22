// The guide studio's event listeners for pick mode. The studio's window
// runs this file in the guide's content world when each document starts,
// before the page's own scripts, so that its capture listeners on the
// window see each event before any listener of the page. They do nothing
// until a pick sets state.pick.
const guideStudioTypes = [
  'pointerdown', 'pointerup', 'pointercancel', 'pointerout', 'pointerenter', 'pointerleave',
  'pointermove', 'pointerover', 'mousedown', 'mouseup', 'mouseout', 'mouseenter', 'mouseleave',
  'mousemove', 'mouseover', 'click', 'dblclick', 'auxclick', 'contextmenu',
  'touchstart', 'touchend', 'touchmove', 'keydown', 'keypress', 'keyup',
];

function guideStudioListen() {
  const state = (globalThis.guideStudioState ??= { pick: null });
  if (!state.listening) {
    state.listening = true;
    // A provider's Show password button changes type to text. Remember
    // password fields from document start, even before the first capture.
    const passwords = new WeakSet();
    function remember(changes) {
      for (const change of changes) {
        if (change.target instanceof HTMLInputElement && change.oldValue?.toLowerCase() === 'password') passwords.add(change.target);
      }
    }
    const types = new MutationObserver(remember);
    types.observe(document, { subtree: true, attributes: true, attributeFilter: ['type'], attributeOldValue: true });
    state.isPassword = el => {
      remember(types.takeRecords());
      return passwords.has(el) || el.type === 'password' || /password/i.test(el.autocomplete);
    };
    state.activated = revision => {
      if (state.pick && state.pick.revision !== revision) state.pick.finish(null);
      if (state.selection?.revision !== revision) state.selection = null;
      if (state.playOutline && state.playOutline.revision !== revision) state.playOutline.clear();
    };
    const forward = event => state.pick?.handle(event);
    for (const type of guideStudioTypes) addEventListener(type, forward, true);
  }
  return state;
}

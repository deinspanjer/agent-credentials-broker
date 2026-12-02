// The guide studio's event listeners for pick mode. The studio's window
// runs this file in the guide's content world when each document starts,
// before the page's own scripts, so that its capture listeners on the
// window see each event before any listener of the page. They do nothing
// until a pick sets state.pick.
const guideStudioTypes = [
  'pointerdown', 'pointerup', 'pointercancel', 'pointerout', 'pointerenter', 'pointerleave',
  'pointermove', 'pointerover', 'mousedown', 'mouseup', 'mouseout', 'mouseenter', 'mouseleave',
  'mousemove', 'mouseover', 'click', 'dblclick', 'auxclick', 'contextmenu',
  'touchstart', 'touchend', 'touchmove', 'keydown',
];

function guideStudioListen() {
  const state = (globalThis.guideStudioState ??= { pick: null });
  if (!state.listening) {
    state.listening = true;
    state.activated = revision => {
      if (state.pick && state.pick.revision !== revision) state.pick.finish(null);
      if (state.selection?.revision !== revision) state.selection = null;
    };
    const forward = event => state.pick?.handle(event);
    for (const type of guideStudioTypes) addEventListener(type, forward, true);
  }
  return state;
}

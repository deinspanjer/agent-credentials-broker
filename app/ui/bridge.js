// Sends one action to the app's Go router (app/router.go) through the web
// view's message handler and returns the handler's result. A failed action
// throws an Error whose message is the router's fixed text.
export async function call(action, body) {
  const reply = JSON.parse(await globalThis.webkit.messageHandlers.broker.postMessage(JSON.stringify({ action, body })));
  if ('error' in reply) throw new Error(reply.error);
  return reply.result;
}

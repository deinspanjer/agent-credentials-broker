export async function call(action, body) {
  const handler = window.webkit.messageHandlers.broker;
  const reply = JSON.parse(await handler.postMessage(JSON.stringify({ action, body })));
  if (reply.error) throw new Error(reply.error);
  return reply.result;
}

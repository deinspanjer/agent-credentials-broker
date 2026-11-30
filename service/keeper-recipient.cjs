const { getSecrets, initializeStorage, inMemoryStorage } = require('@keeper-security/secrets-manager-core');
const { isAbsolute } = require('node:path');
const shareHosts = ["keepersecurity.com", "keepersecurity.eu", "keepersecurity.com.au", "keepersecurity.ca", "keepersecurity.jp", "govcloud.keepersecurity.us"];

async function receive(link) {
  const match = /^https:\/\/([^/]+)\/vault\/share\/#([\w-]{43})$/.exec(link);
  if (!match || match[0] !== link || !shareHosts.includes(match[1])) throw Error();
  const storage = inMemoryStorage({});
  await initializeStorage(storage, match[2], match[1]);
  const { records } = await getSecrets({ storage, requestTimeoutMs: 15000 });
  if (records.length !== 1) throw Error();
  return records[0].data;
}

// A mapping is {custom: LABEL}, matched by exact label among the custom
// fields, or {standard: TYPE}, matched by type among the standard fields.
function matchingFields(record, field) {
  const keys = field !== null && typeof field === 'object' && !Array.isArray(field) ? Object.keys(field) : [];
  if (keys.length !== 1) throw Error();
  const [kind] = keys;
  const name = field[kind];
  if (typeof name !== 'string' || name === '') throw Error();
  if (kind === 'custom') return record.custom?.filter(f => f?.label === name);
  if (kind === 'standard') return record.fields?.filter(f => f?.type === name);
  throw Error();
}

function selectFields(record, mapping) {
  const entries = Object.entries(mapping);
  if (!entries.length) throw Error();
  const fields = entries.map(([name, field]) => {
    if (!name.trim()) throw Error();
    const matches = matchingFields(record, field);
    const values = matches?.[0]?.value;
    if (matches?.length !== 1 || !Array.isArray(values) || values.length !== 1 ||
        typeof values[0] !== 'string' || !values[0].trim()) throw Error();
    return [name, values[0]];
  });
  return Object.fromEntries(fields);
}

async function commander(uid, path) {
  if (!/^[\w-]{22}$/.test(uid)) throw Error();
  const { execFile } = require('node:child_process');
  const { promisify } = require('node:util');
  const read = promisify(execFile)(path, ['get', '--format=json', uid],
    { cwd: process.env.HOME, timeout: 90000, maxBuffer: 512 * 1024 });
  read.child.stdin.end();
  const { stdout } = await read;
  const record = JSON.parse(stdout);
  if (record.record_uid !== uid) throw Error();
  return record;
}

async function readFields({ fields, link, uid, commanderPath }, fromUid = commander, fromLink = receive) {
  if (link) return selectFields(await fromLink(link), fields);
  if (typeof commanderPath !== 'string' || !isAbsolute(commanderPath)) throw Error();
  return selectFields(await fromUid(uid, commanderPath), fields);
}

async function main() {
  if (process.stdin.isTTY || process.stdout.isTTY) throw Error();
  let input = '';
  for await (const chunk of process.stdin) {
    input += chunk;
    if (input.length > 32768) throw Error();
  }
  process.stdout.write(JSON.stringify(await readFields(JSON.parse(input))));
}

module.exports = { receive, selectFields, readFields };
if (require.main === module) {
  for (const key of ['log', 'warn', 'error', 'info', 'debug']) console[key] = () => {};
  main().catch(() => { process.exitCode = 1; });
}

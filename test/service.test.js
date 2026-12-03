import assert from 'node:assert/strict';
import { once } from 'node:events';
import http from 'node:http';
import { chmod, mkdir, mkdtemp, rm, symlink, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { brokerBundleID, brokerCommand, NoConfigurationApp, openConfiguration, openConfigurationCommand, service, withStartup } from '../service/main.js';
import { readFields, selectFields } from '../service/keeper-recipient.cjs';

test('a slow desktop isle prompt does not block status or start a duplicate', async t => {
  const { promise, resolve } = Promise.withResolvers();
  let prompts = 0, unlocked = false;
  const method = { isle: 'onepassword/personal', id: 'desktop', label: '1Password', input: false, prompt: '' };
  const expires = '2030-01-01T09:00:00Z';
  const isles = [{ isle: method.isle, expires }];
  const server = service('fixture', async action => {
    if (action === 'unlock') {
      prompts++;
      await promise;
      unlocked = true;
    }
    if (action === 'lock') unlocked = false;
    return unlocked ? { state: 'unlocked', expires, isles, methods: [method] } : { state: 'locked', methods: [method] };
  });
  server.listen(0, '127.0.0.1');
  await once(server, 'listening');
  t.after(() => { resolve(); server.closeAllConnections(); server.close(); });
  const base = `http://127.0.0.1:${server.address().port}`;
  const call = (path, method = 'GET', body) => fetch(base + path, { method, headers: { authorization: 'Bearer fixture' }, body });
  assert.equal((await fetch(base + '/unlock-mac', { method: 'POST' })).status, 401);
  assert.equal((await call('/unlock-mac', 'POST')).status, 404);
  const body = JSON.stringify({ isle: method.isle, method: method.id });
  assert.equal((await call('/unlock', 'POST', body)).status, 202);
  assert.equal((await call('/unlock', 'POST', body)).status, 409);
  assert.equal(prompts, 1);
  assert.equal((await (await call('/state')).json()).pending, true);
  resolve();
  assert.deepEqual(await (await call('/state')).json(), { state: 'unlocked', expires, isles, methods: [method], pending: false });
  assert.equal((await (await call('/lock', 'POST')).json()).state, 'locked');
});

test('Keeper input rejects plaintext; an accepted envelope never appears in responses', async t => {
  const envelope = Buffer.alloc(285, 1).toString('base64');
  const largest = Buffer.alloc(4380, 2).toString('base64');
  const calls = [];
  const method = { isle: 'keeper/default', id: 'share', label: 'one-time-share', input: true, prompt: 'Share link' };
  const server = service('fixture', async (action, args) => {
    if (action === 'unlock') {
      calls.push(args);
      throw Error(envelope);
    }
    return { state: 'locked', methods: [method] };
  }).listen(0, '127.0.0.1');
  await once(server, 'listening');
  t.after(() => { server.closeAllConnections(); server.close(); });
  const base = `http://127.0.0.1:${server.address().port}`;
  const choice = sealed => ({ isle: method.isle, method: method.id, sealed });
  const post = sealed => fetch(base + '/unlock', { method:'POST', headers:{authorization:'Bearer fixture'}, body: JSON.stringify(choice(sealed)) });
  for (const rejected of ['https://keepersecurity.com/vault/share/#fixture', envelope.slice(1), largest + 'A',
    'A'.repeat(376), 'A'.repeat(5844), 'A'.repeat(379) + '\n', Buffer.alloc(256).toString('base64')]) {
    assert.equal((await post(rejected)).status, 400);
  }
  const oversized = JSON.stringify(choice(largest)).padEnd(8193, ' ');
  assert.equal((await fetch(base + '/unlock', { method:'POST', headers:{authorization:'Bearer fixture'}, body: oversized })).status, 400);
  assert.deepEqual(calls, []);
  assert.equal((await post(envelope)).status, 202);
  assert.equal((await post(largest)).status, 202);
  assert.deepEqual(calls, [choice(envelope), choice(largest)]);
  const state=await (await fetch(base+'/state',{headers:{authorization:'Bearer fixture'}})).json();
  assert.equal(state.state,'locked');
  assert.deepEqual(state.unlocks, [{ isle: method.isle, pending: false,
    error: 'Could not unlock the isle. Check the configuration and try again.' }]);
  assert.ok(!JSON.stringify(state).includes(envelope));
});

test('concurrent status checks cold-start once; an ambiguous unlock is never replayed', async () => {
  let starts=0, running=false, attempts=0;
  const command=withStartup('fixture', async()=>{starts++;running=true},async(_,action)=>{
    if(action==='unlock') attempts++;
    if(!running || action==='unlock')throw Object.assign(Error(),{code:'ECONNREFUSED'});
    return {state:'locked'};
  });
  assert.deepEqual(await Promise.all([command('status'),command('status')]),[{state:'locked'},{state:'locked'}]);
  await assert.rejects(command('unlock', { isle: 'keeper/default', method: 'share', sealed: 'sealed' }));
  assert.equal(starts,1);assert.equal(attempts,1);
});

test('Work Status refuses an unsafe socket directory before dialing', async t => {
  const root = await mkdtemp(join(tmpdir(), 'acb-'));
  const dir = join(root, 'real'), link = join(root, 'link'), file = join(root, 'file');
  const uid = process.getuid();
  const calls = [];
  const method = { isle: 'keeper/default', id: 'share', label: 'Keeper', input: true, prompt: 'Share link' };
  const publicKey = 'A'.repeat(392);
  const socket = http.createServer(async (req, res) => {
    const parts = [];
    for await (const chunk of req) parts.push(chunk);
    const { action } = JSON.parse(Buffer.concat(parts));
    calls.push(action);
    res.end(JSON.stringify(action === 'input-key' ? { publicKey } : { state: 'locked', methods: [method] }));
  });
  let path, starts = 0;
  const server = service('fixture', (...args) => withStartup(path, async () => {
    starts++;
    await mkdir(dir, { mode: 0o700 });
    socket.listen(path);
    await once(socket, 'listening');
  })(...args)).listen(0, '127.0.0.1');
  t.after(async () => {
    server.close();
    if (socket.listening) await new Promise(r => socket.close(r));
    await rm(root, { recursive: true, force: true });
  });
  await once(server, 'listening');
  const call = (endpoint, args) => fetch(`http://127.0.0.1:${server.address().port}${endpoint}`, {
    method: args ? 'POST' : 'GET', headers: { authorization: 'Bearer fixture' }, body: args && JSON.stringify(args),
  });
  path = join(dir, 'b.sock');
  assert.equal((await call('/state')).status, 200, 'a missing state directory still allows a default cold start');
  assert.deepEqual(await (await call('/input-key')).json(), { publicKey });
  await symlink(dir, link, 'dir');
  await writeFile(file, '');
  const args = { isle: method.isle, method: method.id, sealed: 'A'.repeat(380) };
  const diagnostic = 'The broker socket directory must be owned by this user with mode 0700 and must not be a symbolic link.';
  calls.length = 0;
  for (const condition of ['mode', 'symbolic link', 'regular file', 'wrong owner']) {
    await t.test(condition, async t => {
      path = join(condition === 'symbolic link' ? link : condition === 'regular file' ? file : dir, 'b.sock');
      await chmod(dir, condition === 'mode' ? 0o755 : 0o700);
      if (condition === 'wrong owner') t.mock.method(process, 'getuid', () => uid + 1);
      for (const [endpoint, body] of [['/state'], ['/input-key'], ['/unlock', args]]) {
        const response = await call(endpoint, body);
        assert.equal(response.status, 503);
        assert.deepEqual(await response.json(), { error: diagnostic });
      }
      assert.deepEqual(calls.splice(0), []);
      assert.equal(starts, 1, 'an unsafe directory must not trigger startup');
    });
  }
});

test('a missing or ambiguous binding cannot substitute another credential', () => {
  const classic = {label:'Upstream',value:['fixture-classic']};
  const daily = {label:'Daily',value:['fixture-daily']};
  const mapping = {daily:{custom:'Daily'},upstream:{custom:'Upstream'}};
  assert.deepEqual(selectFields({custom:[classic,daily]},mapping), {daily:'fixture-daily',upstream:'fixture-classic'});
  for (const custom of [[classic], [classic,daily,daily], [classic,{...daily,label:'Daily '}], [classic,{...daily,value:[]}],
                        [classic,{...daily,value:['one','two']}]]) {
    assert.throws(() => selectFields({custom},mapping));
  }
});

// A login record as `keeper get --format=json` prints it and as a share's
// record data holds it: standard fields by type, custom fields by label.
const loginRecord = {
  title: 'EXAMPLE-RECORD', type: 'login',
  fields: [
    { type: 'login', value: ['fixture-user'] },
    { type: 'password', value: ['fixture-standard-password'] },
  ],
  custom: [
    { type: 'secret', label: 'Password', value: ['fixture-custom-password'] },
    { type: 'secret', label: 'EXAMPLE LABEL', value: ['fixture-custom'] },
  ],
};

test('a standard mapping selects by type and a custom mapping by exact label', async () => {
  assert.deepEqual(selectFields(loginRecord, { standard: { standard: 'password' }, custom: { custom: 'Password' } }),
    { standard: 'fixture-standard-password', custom: 'fixture-custom-password' });
  assert.deepEqual(selectFields(loginRecord, { daily: { custom: 'EXAMPLE LABEL' } }), { daily: 'fixture-custom' });
  const empty = { ...loginRecord, fields: [{ type: 'password', value: [] }] };
  const blank = { ...loginRecord, fields: [{ type: 'password', value: [' '] }] };
  const twice = { ...loginRecord, fields: [...loginRecord.fields, { type: 'password', value: ['fixture-other'] }] };
  for (const record of [empty, blank, twice]) {
    assert.throws(() => selectFields(record, { daily: { standard: 'password' } }));
  }
  for (const mapping of [{ standard: 'Password' }, { custom: 'password' }, { standard: 'password', custom: 'Password' },
                         { label: 'Password' }, {}, 'Password', ['password'], null, { custom: '' }]) {
    assert.throws(() => selectFields(loginRecord, { daily: mapping }));
  }
  // The Commander path and the share path select from the record alike.
  const fields = { standard: { standard: 'password' }, custom: { custom: 'Password' } };
  const want = { standard: 'fixture-standard-password', custom: 'fixture-custom-password' };
  const share = { link: 'https://keepersecurity.com/vault/share/#' + 'a'.repeat(43), fields };
  const deny = async () => { throw Error(); };
  assert.deepEqual(await readFields(share, deny, async () => loginRecord), want);
  const commander = { uid: 'B'.repeat(22), commanderPath: '/fixture/keeper', fields };
  assert.deepEqual(await readFields(commander, async () => loginRecord, deny), want);
});

test('Commander receives only an absolute configured executable', async () => {
  const input = { uid: 'B'.repeat(22), fields: { daily: { custom: 'Daily' } } };
  const paths = [];
  const read = async (_uid, path) => {
    paths.push(path);
    return { custom: [{ label: 'Daily', value: ['fixture-token'] }] };
  };
  await assert.rejects(readFields({ ...input, commanderPath: 'keeper' }, read));
  assert.deepEqual(paths, []);
  assert.deepEqual(await readFields({ ...input, commanderPath: '/fixture/keeper' }, read), { daily: 'fixture-token' });
  assert.deepEqual(paths, ['/fixture/keeper']);
});

test('panel replies expose only lease state even if the socket reply has extra fields', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'acb-'));
  const path = join(dir, 'b.sock');
  const method = { isle: 'keeper/default', id: 'share', label: 'one-time-share', input: true, prompt: 'Share link' };
  const isle = { isle: method.isle, expires: '2030-01-01T09:00:00Z' };
  const server = http.createServer((req, res) => {
    req.resume();
    res.end(JSON.stringify({ state: 'unlocked', expires: isle.expires, source: 'ignored', internal: 'fixture',
      stores: { keeper: { isles: { default: { fields: { daily: { custom: 'EXAMPLE LABEL' } } } } } },
      methods: [{ ...method, internal: 'fixture' }, { ...method, input: 'true' }],
      isles: [{ ...isle, internal: 'fixture' }, { ...isle, expires: 2030 }, { ...isle, isle: 'keeper' }] }));
  });
  server.listen(path);
  await once(server, 'listening');
  t.after(async () => { await new Promise(r => server.close(r)); await rm(dir, { recursive: true, force: true }); });
  assert.deepEqual(await brokerCommand(path, 'status'),
    { state: 'unlocked', expires: '2030-01-01T09:00:00.000Z',
      isles: [{ ...isle, expires: '2030-01-01T09:00:00.000Z' }], methods: [method] });
});

test('Work Status reports unsupported socket operations without restarting or replaying them', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'acb-'));
  const path = join(dir, 'b.sock');
  const method = { isle: 'keeper/default', id: 'commander', label: 'Keeper', input: false, prompt: '' };
  const restart = 'agent-credentials-broker: this command and the running broker are incompatible; restart the broker with the installed build.';
  const calls = [];
  let unsupported = 'status';
  const { promise: unlockAnswered, resolve: answerUnlock } = Promise.withResolvers();
  const socket = http.createServer(async (req, res) => {
    let body = '';
    for await (const chunk of req) body += chunk;
    const { action } = JSON.parse(body);
    calls.push(action);
    res.setHeader('content-type', 'application/json');
    if (action !== unsupported) return res.end(JSON.stringify({ state: 'locked', methods: [method] }));
    if (action === 'lock') {
      res.statusCode = 501;
      return res.end('untrusted fixture text');
    }
    res.end('{"error":"unknown broker command","code":64}\n');
  }).listen(path);
  const command = withStartup(path, () => assert.fail('a responding daemon triggered startup'), async (...args) => {
    try { return await brokerCommand(...args); }
    finally { if (args[1] === 'unlock') answerUnlock(); }
  });
  const panel = service('fixture', command).listen(0, '127.0.0.1');
  t.after(async () => {
    panel.closeAllConnections();
    panel.close();
    await new Promise(resolve => socket.close(resolve));
    await rm(dir, { recursive: true, force: true });
  });
  await Promise.all([once(socket, 'listening'), once(panel, 'listening')]);
  const send = (url, args) => fetch(`http://127.0.0.1:${panel.address().port}${url}`, {
    method: args ? 'POST' : 'GET', headers: { authorization: 'Bearer fixture' }, body: args && JSON.stringify(args),
  });
  const unlock = { isle: method.isle, method: method.id };
  for (const [action, url, args] of [
    ['status', '/state'], ['status', '/unlock', unlock], ['input-key', '/input-key'], ['lock', '/lock', {}],
  ]) {
    unsupported = action;
    const response = await send(url, args);
    assert.equal(response.status, 503);
    assert.deepEqual(await response.json(), { error: restart });
  }
  unsupported = 'unlock';
  assert.equal((await send('/unlock', unlock)).status, 202);
  await unlockAnswered;
  assert.deepEqual((await (await send('/state')).json()).unlocks, [{ isle: method.isle, pending: false, error: restart }]);
  assert.deepEqual(calls, ['status', 'status', 'input-key', 'lock', 'status', 'unlock', 'status']);
});

test('Work Status keeps the configuration refusal from a daemon that reports one error', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'acb-'));
  const path = join(dir, 'b.sock');
  const configError = 'invalid broker config.json';
  const actions = [];
  const socket = http.createServer(async (req, res) => {
    let body = '';
    for await (const chunk of req) body += chunk;
    actions.push(JSON.parse(body).action);
    res.setHeader('content-type', 'application/json');
    res.end(JSON.stringify({ state: 'locked', configError, methods: [] }));
  }).listen(path);
  const panel = service('fixture', (action, args) => brokerCommand(path, action, args)).listen(0, '127.0.0.1');
  t.after(async () => {
    panel.closeAllConnections();
    panel.close();
    await new Promise(resolve => socket.close(resolve));
    await rm(dir, { recursive: true, force: true });
  });
  await Promise.all([once(socket, 'listening'), once(panel, 'listening')]);
  const base = `http://127.0.0.1:${panel.address().port}`;
  const headers = { authorization: 'Bearer fixture' };
  assert.deepEqual(await (await fetch(base + '/state', { headers })).json(), {
    state: 'locked', methods: [], configErrors: [{ rule: 'invalid-config', path: '', text: configError }], pending: false,
  });
  const unlock = await fetch(base + '/unlock', {
    method: 'POST', headers, body: JSON.stringify({ isle: 'keeper/default', method: 'commander' }),
  });
  assert.equal(unlock.status, 409);
  assert.deepEqual(await unlock.json(), { configError });
  assert.deepEqual(actions, ['status', 'status']);
});

test('different isles unlock independently and only fixed daemon failures reach Work Status', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'acb-'));
  const path = join(dir, 'b.sock');
  const isles = ['keeper/work', 'keeper/personal'];
  const { promise, resolve } = Promise.withResolvers();
  const { promise: workStarted, resolve: startWork } = Promise.withResolvers();
  const { promise: personalFinished, resolve: finishPersonal } = Promise.withResolvers();
  const methods = isles.map(isle => ({ isle, id: 'commander', input: false, label: 'Keeper', prompt: '' }));
  const calls = [];
  const socket = http.createServer(async (req, res) => {
    let body = '';
    for await (const chunk of req) body += chunk;
    const args = JSON.parse(body);
    if (args.action === 'status') return res.end(JSON.stringify({ state: 'locked', methods }));
    calls.push(args);
    if (args.action === 'lock') return res.end(JSON.stringify({ state: 'locked' }));
    if (args.isle === isles[0]) {
      startWork();
      await promise;
      return res.end(JSON.stringify({ code: 69, error: 'unexpected daemon text' }));
    }
    res.end(JSON.stringify({ code: 69, unlockFailure: true, error: 'Fixture: record unavailable.' }));
  }).listen(path);
  const server = service('fixture', async (action, args) => {
    try { return await brokerCommand(path, action, args); }
    finally { if (action === 'unlock' && args.isle === isles[1]) finishPersonal(); }
  }).listen(0, '127.0.0.1');
  t.after(async () => {
    resolve();
    server.closeAllConnections();
    server.close();
    socket.closeAllConnections();
    await new Promise(r => socket.close(r));
    await rm(dir, { recursive: true, force: true });
  });
  await Promise.all([once(server, 'listening'), once(socket, 'listening')]);
  const base = `http://127.0.0.1:${server.address().port}`;
  const send = (url, args) => fetch(base + url, { method: args === undefined ? 'GET' : 'POST',
    headers: { authorization: 'Bearer fixture' }, body: args === undefined ? undefined : JSON.stringify(args) });
  const unlock = isle => send('/unlock', { isle, method: 'commander' });
  assert.equal((await unlock(isles[0])).status, 202);
  await workStarted;
  assert.equal((await unlock(isles[0])).status, 409);
  assert.equal((await unlock(isles[1])).status, 202);
  await personalFinished;
  const state = await (await send('/state')).json();
  assert.deepEqual(state.unlocks, [{ isle: isles[0], pending: true, error: '' },
    { isle: isles[1], pending: false, error: 'Fixture: record unavailable.' }]);
  assert.equal((await send('/lock', { isle: isles[1] })).status, 200);
  assert.equal((await send('/lock', {})).status, 200);
  assert.deepEqual(calls, [
    ...isles.map(isle => ({ action: 'unlock', isle, method: 'commander' })),
    { action: 'lock', isle: isles[1] }, { action: 'lock' },
  ]);
});

test('configuration diagnostics reach Work Status without losing a lease or starting a rejected unlock', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'acb-'));
  const path = join(dir, 'b.sock');
  const method = { isle: 'keeper/default', id: 'commander', input: false, label: 'Keeper', prompt: '' };
  const expires = '2030-01-01T09:00:00.000Z';
  const state = { state: 'unlocked', expires, isles: [{ isle: method.isle, expires }] };
  const configError = 'config.json has an unknown setting';
  const configErrors = [{ rule: 'unknown-setting', path: 'extra', text: configError },
    { rule: 'lease-hours', path: 'leaseHours', text: 'leaseHours must be a whole number from 1 to 2562047' }];
  const { promise: attempted, resolve: finishAttempt } = Promise.withResolvers();
  let valid = false, attempts = 0;
  const socket = http.createServer(async (req, res) => {
    let body = '';
    for await (const chunk of req) body += chunk;
    if (JSON.parse(body).action === 'unlock') {
      valid = false; // The owner edits between preflight and the daemon's unlock read.
      attempts++;
      return res.end(JSON.stringify({ code: 69, configError, error: 'unmarked private text' }));
    }
    return res.end(JSON.stringify({ ...state, methods: valid ? [method] : [],
      configErrors: valid ? [] : [...configErrors, { rule: 'Bad Rule', path: '', text: 'unmarked private text' }],
      configError: 'stale shape', error: 'unmarked private text' }));
  }).listen(path);
  const server = service('fixture', async (action, args) => {
    try { return await brokerCommand(path, action, args); }
    finally { if (action === 'unlock') finishAttempt(); }
  }).listen(0, '127.0.0.1');
  t.after(async () => {
    server.closeAllConnections();
    server.close();
    socket.closeAllConnections();
    await new Promise(r => socket.close(r));
    await rm(dir, { recursive: true, force: true });
  });
  await Promise.all([once(server, 'listening'), once(socket, 'listening')]);
  const send = (url, args) => fetch(`http://127.0.0.1:${server.address().port}${url}`, {
    method: args ? 'POST' : 'GET', headers: { authorization: 'Bearer fixture' }, body: args && JSON.stringify(args),
  });
  const unlock = () => send('/unlock', { isle: method.isle, method: method.id });
  assert.deepEqual(await (await send('/state')).json(), { ...state, methods: [], pending: false,
    configErrors: [...configErrors, { rule: 'invalid-config', path: '', text: 'invalid broker config.json' }] });
  const refused = await unlock();
  assert.equal(refused.status, 409);
  assert.deepEqual(await refused.json(), { configError });
  assert.equal(attempts, 0);
  valid = true;
  assert.deepEqual(await (await send('/state')).json(), { ...state, methods: [method], pending: false });
  assert.equal((await unlock()).status, 202);
  await attempted;
  const raced = await (await send('/state')).json();
  assert.deepEqual(raced, { ...state, methods: [], pending: false,
    configErrors: [...configErrors, { rule: 'invalid-config', path: '', text: 'invalid broker config.json' }],
    unlocks: [{ isle: method.isle, pending: false, error: configError }] });
  assert.equal(attempts, 1);
});

test('without config.json, status says so and an unlock is refused before it starts', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'acb-'));
  const path = join(dir, 'b.sock');
  let unlocks = 0;
  const socket = http.createServer(async (req, res) => {
    let body = '';
    for await (const chunk of req) body += chunk;
    if (JSON.parse(body).action === 'unlock') unlocks++;
    res.end(JSON.stringify({ state: 'locked', methods: [], configErrors: [], configMissing: true }));
  }).listen(path);
  const server = service('fixture', (action, args) => brokerCommand(path, action, args)).listen(0, '127.0.0.1');
  t.after(async () => {
    server.closeAllConnections();
    server.close();
    socket.closeAllConnections();
    await new Promise(r => socket.close(r));
    await rm(dir, { recursive: true, force: true });
  });
  await Promise.all([once(server, 'listening'), once(socket, 'listening')]);
  const send = (url, args) => fetch(`http://127.0.0.1:${server.address().port}${url}`, {
    method: args ? 'POST' : 'GET', headers: { authorization: 'Bearer fixture' }, body: args && JSON.stringify(args),
  });
  assert.deepEqual(await (await send('/state')).json(), { state: 'locked', methods: [], configMissing: true, pending: false });
  const refused = await send('/unlock', { isle: 'keeper/work', method: 'commander' });
  assert.equal(refused.status, 409);
  assert.deepEqual(await refused.json(), { configError: 'The broker is not set up.' });
  assert.equal(unlocks, 0);
});

test('Open configuration runs open -b with the broker bundle ID and takes no argument', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'acb-'));
  t.after(() => rm(dir, { recursive: true, force: true }));
  assert.equal(await brokerBundleID(dir), null);
  await assert.rejects(openConfiguration(dir, () => assert.fail('an unsigned build ran open')), NoConfigurationApp);
  await mkdir(join(dir, 'AgentCredentialsBroker.app/Contents'), { recursive: true });
  await writeFile(join(dir, 'AgentCredentialsBroker.app/Contents/Info.plist'), `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
	<key>CFBundleExecutable</key>
	<string>agent-credentials-broker</string>
	<key>CFBundleIdentifier</key>
	<string>com.example.broker</string>
</dict>
</plist>
`);
  const runs = [];
  await openConfiguration(dir, async (file, args) => { runs.push([file, ...args]); });
  assert.deepEqual(runs, [['/usr/bin/open', '-b', 'com.example.broker.config']]);
  assert.deepEqual(openConfigurationCommand('com.example.broker'), ['/usr/bin/open', ['-b', 'com.example.broker.config']]);

  let opened = 0;
  const server = service('fixture', async () => ({ state: 'locked', methods: [] }), async () => { opened++; })
    .listen(0, '127.0.0.1');
  t.after(() => { server.closeAllConnections(); server.close(); });
  await once(server, 'listening');
  const post = body => fetch(`http://127.0.0.1:${server.address().port}/open-configuration`, {
    method: 'POST', headers: { authorization: 'Bearer fixture' }, body });
  assert.equal((await post(JSON.stringify({ bundle: 'com.example.other' }))).status, 400);
  assert.equal(opened, 0);
  assert.equal((await post()).status, 200);
  assert.equal(opened, 1);
});

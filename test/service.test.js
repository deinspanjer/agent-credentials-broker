import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { once } from 'node:events';
import http from 'node:http';
import { chmod, mkdir, mkdtemp, readFile, readdir, rm, stat, symlink, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { brokerCommand, service, withStartup } from '../service/main.js';
import { configuration, standardToolDirs } from '../service/config.js';
import { readFields, selectFields } from '../service/keeper-recipient.cjs';

async function configFixture(t) {
  const root = await mkdtemp(join(tmpdir(), 'acb-config-'));
  const home = join(root, 'home');
  const directory = join(root, 'state');
  const path = join(directory, 'config.json');
  const broker = join(root, 'agent-credentials-broker');
  await mkdir(directory, { mode: 0o700 });
  await mkdir(home);
  await writeFile(broker, `#!${process.execPath}
const fs = require('node:fs');
const [cmd, path] = process.argv.slice(2);
if (process.env.HOME !== ${JSON.stringify(home)} && cmd !== 'normalize-shell-remotes' ||
    process.env.PATH !== '/usr/bin:/bin' || process.env.KEEPER_TOKEN) process.exit(88);
if (cmd === 'config-schema') {
  process.stdout.write('{"properties":{"stores":{"type":"object"}}}');
} else if (cmd === 'normalize-shell-remotes') {
  const targets = JSON.parse(fs.readFileSync(0)).map(url => {
    const match = /(?:\\/\\/|@)(github\\.com|bitbucket\\.org)[/:](.+)\\.git$/.exec(url);
    return match ? {host: match[1], repo: match[2]} : null;
  });
  process.stdout.write(JSON.stringify(targets));
} else if (cmd === 'config-check') {
  if (path !== '/dev/stdin' && (fs.statSync(path).mode & 0o777) !== 0o600) process.exit(81);
  const data = JSON.parse(fs.readFileSync(path === '/dev/stdin' ? 0 : path));
  if (data.badRule) {
    process.stderr.write('config.json has an unknown setting [fixture/@private]\\n');
    process.exit(69);
  }
  if (data.rawDiagnostic) {
    process.stderr.write('fixture-private-payload [unknown-setting]\\n');
    process.exit(69);
  }
  if (Object.keys(data).some(name => !['stores', 'leaseHours'].includes(name))) {
    process.stderr.write('config.json has an unknown setting [unknown-setting]\\n');
    process.exit(69);
  }
} else process.exit(64);`, { mode: 0o700 });
  const toolDirs = [join(root, 'standard-first'), join(root, 'standard-second')];
  const elsewhere = join(root, 'elsewhere');
  const systemApps = join(root, 'Applications');
  const systemGit = join(root, 'macOS/git');
  const config = configuration({ directory, broker, home, search: elsewhere, toolDirs, systemApps, systemGit });
  const server = service('fixture', () => assert.fail('config routes must not contact the daemon'), config);
  server.listen(0, '127.0.0.1');
  await once(server, 'listening');
  t.after(async () => {
    server.closeAllConnections();
    await new Promise(resolve => server.close(resolve));
    await rm(root, { recursive: true, force: true });
  });
  const url = `http://127.0.0.1:${server.address().port}/config`;
  const call = (route = '', data = {}, expected = 200, raw) => {
    if (Object.hasOwn(data, 'draft') && typeof data.draft !== 'string') data = { ...data, draft: JSON.stringify(data.draft) };
    return fetch(url + route, {
      method: route ? 'POST' : 'GET', headers: { authorization: 'Bearer fixture' },
      body: route ? raw ?? JSON.stringify(data) : undefined,
    }).then(async res => {
      assert.equal(res.status, expected);
      return res.json();
    });
  };
  return { root, home, directory, path, broker, toolDirs, elsewhere, systemApps, systemGit, call };
}

test('config load returns the digest of the checked bytes and withholds an invalid file', async t => {
  const { call, path } = await configFixture(t);
  const original = '{"stores":{}}\n';
  await writeFile(path, original);
  assert.deepEqual(await call(), {
    outcome: 'loaded', path, json: original, schema: { properties: { stores: { type: 'object' } } },
    digest: createHash('sha256').update(original).digest('hex'),
  });
  await writeFile(path, '{"stores":{},"fixture-private-key":"fixture-private-value"}');
  const rejected = await call();
  assert.equal(rejected.outcome, 'invalid');
  assert.equal(rejected.diagnostic, 'config.json has an unknown setting');
  assert.equal(rejected.rule, 'unknown-setting');
  assert.equal(rejected.path, path);
  assert.doesNotMatch(JSON.stringify(rejected), /fixture-private/);
  assert.equal((await call('/save', { draft: { stores: {}, leaseHours: 2 }, digest: rejected.digest })).outcome, 'saved');
  assert.deepEqual(JSON.parse(await readFile(path)), { stores: {}, leaseHours: 2 });
});

test('config save checks private temporary bytes, then replaces only the loaded revision', async t => {
  const { directory, path, call, broker } = await configFixture(t);
  const missing = await call();
  assert.equal(missing.outcome, 'missing');
  assert.equal(missing.digest, null);
  const draft = { stores: {} };
  await writeFile(join(directory, '.config-panel-draft-2147483647-00000000-0000-0000-0000-000000000000'),
    'fixture leftover', { mode: 0o644 });
  assert.equal((await call('/check', { draft })).outcome, 'valid');
  assert.deepEqual(await readdir(directory), []);
  const first = await call('/save', { draft, digest: missing.digest });
  assert.equal(first.outcome, 'saved');
  assert.equal((await stat(path)).mode & 0o777, 0o600);
  const original = await readFile(path, 'utf8');
  const rejected = await call('/save', { draft: { private: 'fixture-private' }, digest: first.digest });
  assert.deepEqual(rejected, { outcome: 'rejected', diagnostic: 'config.json has an unknown setting', rule: 'unknown-setting' });
  assert.deepEqual(await call('/save', { draft: { badRule: true }, digest: first.digest }),
    { outcome: 'rejected', diagnostic: 'config.json has an unknown setting' });
  assert.deepEqual(await call('/save', { draft: { rawDiagnostic: true }, digest: first.digest }),
    { outcome: 'rejected', diagnostic: 'invalid broker config.json' });
  assert.equal(await readFile(path, 'utf8'), original);
  await writeFile(path, '{"stores":{},"leaseHours":3}');
  assert.equal((await call('/save', { draft, digest: first.digest })).outcome, 'changed');
  assert.equal(await readFile(path, 'utf8'), '{"stores":{},"leaseHours":3}');
  const loaded = await call();
  const accepted = await call('/save', { draft: { stores: {}, leaseHours: 4 }, digest: loaded.digest });
  assert.equal(accepted.outcome, 'saved');
  assert.deepEqual(JSON.parse(await readFile(path)), { stores: {}, leaseHours: 4 });
  const results = await Promise.all([5, 6].map(leaseHours =>
    call('/save', { draft: { stores: {}, leaseHours }, digest: accepted.digest })));
  assert.deepEqual(results.map(result => result.outcome).sort(), ['changed', 'saved']);
  await rm(broker);
  assert.deepEqual(await call(), { outcome: 'unavailable' });
  assert.deepEqual(await call('/check', { draft }), { outcome: 'unavailable' });
  assert.deepEqual(await readdir(directory), ['config.json']);
});

test('configuration routes withhold secret-shaped values even when the broker accepts the shape', async t => {
  const { call, path, directory } = await configFixture(t);
  for (const value of ['ghp_placeholder-value', 'ATATT3xFfSyntheticFixtureOnly', Buffer.from('reader@example.test:fixture-only').toString('base64')]) {
    const draft = { stores: { keeper: { isles: { fixture: { fields: { one: value } } } } } };
    await writeFile(path, JSON.stringify(draft));
    const loaded = await call();
    assert.equal(loaded.outcome, 'unsafe');
    assert.equal(JSON.stringify(loaded).includes(value), false);
    const rejected = await call('/save', { draft, digest: loaded.digest });
    assert.equal(rejected.rule, 'secret-shaped-locator');
    assert.equal(JSON.stringify(rejected).includes(value), false);

    // A duplicate later in the draft must not hide a secret from the
    // readiness check, since the intermediate file would still contain it.
    const shadowed = JSON.stringify(draft).replace(JSON.stringify(value), `"${value}","one":"Fixture label"`);
    assert.equal((await call('/check', { draft: shadowed })).rule, 'secret-shaped-locator');
  }
  assert.deepEqual(await readdir(directory), ['config.json']);
});

test('configuration routes count UTF-8 bytes against the 64,000 byte limit', async t => {
  const { call } = await configFixture(t);
  const exact = JSON.stringify({ draft: '{"stores":{}}' }).padEnd(64_000, ' ');
  assert.equal((await call('/check', undefined, 200, exact)).outcome, 'valid');
  const wide = JSON.stringify({ draft: `{"stores":{},"extra":"${'é'.repeat(32_000)}"}` });
  assert.equal((await call('/check', undefined, 413, wide)).outcome, 'too-large');
});

test('config scan finds files without running tools and returns only normalized checkout targets', async t => {
  const { root, home, call, broker, toolDirs, elsewhere, systemApps, systemGit } = await configFixture(t);
  const dirsGo = await readFile(new URL('../tools.go', import.meta.url), 'utf8');
  assert.deepEqual(JSON.parse(`[${/var standardToolDirs = \[\]string\{(.*?)\}/.exec(dirsGo)[1]}]`), standardToolDirs);
  for (const dir of [...toolDirs, elsewhere, systemApps, join(root, 'macOS')]) await mkdir(dir);
  const ran = join(root, 'tool-ran');
  const executable = '#!/bin/sh\n: > ' + JSON.stringify(ran) + '\n';
  await writeFile(join(toolDirs[0], 'keeper'), executable, { mode: 0o700 });
  await writeFile(join(toolDirs[1], 'gh'), executable, { mode: 0o700 });
  await writeFile(join(elsewhere, 'bkt'), executable, { mode: 0o700 });
  await writeFile(systemGit, executable, { mode: 0o700 });
  const blank = await call('/scan', { directory: root });
  assert.equal(blank.keychain, false);
  assert.equal(blank.onepassword, null);
  assert.deepEqual(blank.remotes, []);
  assert.deepEqual(blank.tools.gh, { path: join(toolDirs[1], 'gh'), location: 'standard' });
  assert.deepEqual(blank.tools.bkt, { path: join(elsewhere, 'bkt'), location: 'path' });
  assert.equal(blank.tools.git.path, systemGit);
  const app = join(home, 'Applications/1Password.app');
  await mkdir(app, { recursive: true });
  const checkout = join(root, 'project');
  await mkdir(checkout);
  const git = (...args) => execFileSync('/usr/bin/git', args, { cwd: checkout,
    env: { HOME: home, PATH: '/usr/bin:/bin', GIT_CONFIG_NOSYSTEM: '1' } });
  git('init', '-q');
  git('remote', 'add', 'origin', 'git@github.com:placeholder-user/project.git');
  git('remote', 'add', 'work', 'https://bitbucket.org/team/project.git');
  git('remote', 'add', 'ignored', 'https://fixture-private@example.test/my/project.git');
  const scanned = await call('/scan', { directory: checkout, tools: { bkt: join(elsewhere, 'bkt') } });
  assert.equal(scanned.onepassword, app);
  assert.deepEqual(scanned.tools.bkt, { path: join(elsewhere, 'bkt'), location: 'configured' });
  assert.deepEqual(scanned.remotes, [
    { host: 'github.com', repo: 'placeholder-user/project' }, { host: 'bitbucket.org', repo: 'team/project' },
  ]);
  await mkdir(join(systemApps, '1Password.app'));
  assert.equal((await call('/scan')).onepassword, join(systemApps, '1Password.app'));
  await rm(broker);
  const bundle = 'AgentCredentialsBroker.app/Contents';
  await mkdir(join(root, bundle, 'MacOS'), { recursive: true });
  await writeFile(join(root, bundle, 'MacOS/agent-credentials-broker'), executable);
  await writeFile(join(root, bundle, 'embedded.provisionprofile'), 'fixture profile');
  await symlink(`${bundle}/MacOS/agent-credentials-broker`, broker);
  assert.equal((await call('/scan')).keychain, true);
  await assert.rejects(stat(ran), { code: 'ENOENT' });
});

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
  const mapping = {daily:'Daily',upstream:'Upstream'};
  for (const custom of [[classic], [classic,daily,daily], [classic,{...daily,label:'Daily '}], [classic,{...daily,value:[]}],
                        [classic,{...daily,value:['one','two']}]]) {
    assert.throws(() => selectFields({custom},mapping));
  }
});

test('Commander receives only an absolute configured executable', async () => {
  const input = { uid: 'B'.repeat(22), fields: { daily: 'Daily' } };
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
      ...(valid ? {} : { configError }), error: 'unmarked private text' }));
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
  assert.deepEqual(await (await send('/state')).json(), { ...state, methods: [], configError, pending: false });
  const refused = await unlock();
  assert.equal(refused.status, 409);
  assert.deepEqual(await refused.json(), { configError });
  assert.equal(attempts, 0);
  valid = true;
  assert.deepEqual(await (await send('/state')).json(), { ...state, methods: [method], pending: false });
  assert.equal((await unlock()).status, 202);
  await attempted;
  const raced = await (await send('/state')).json();
  assert.deepEqual(raced, { ...state, methods: [], pending: false, configError,
    unlocks: [{ isle: method.isle, pending: false, error: configError }] });
  assert.equal(attempts, 1);
});

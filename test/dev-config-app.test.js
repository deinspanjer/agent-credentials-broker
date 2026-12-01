import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { mkdtempSync, readdirSync, realpathSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, before, test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { answers, build, daemonName, stateEnv } from '../tools/dev-config-app.mjs';

const root = fileURLToPath(new URL('..', import.meta.url));
let temp, bin;

// Short paths: the daemon's socket must fit the socket path limit.
const scratch = prefix => realpathSync(mkdtempSync(join(temp, prefix)));

before(() => {
  temp = realpathSync(mkdtempSync(join(tmpdir(), 'acb-t-')));
  bin = join(temp, 'bin');
  build(root, bin, { full: false });
});
after(() => rmSync(temp, { recursive: true, force: true }));

const sleep = ms => new Promise(resolve => setTimeout(resolve, ms));
const alive = pid => { try { process.kill(pid, 0); return true; } catch { return false; } };

async function until(check, what) {
  for (let i = 0; i < 200; i++) {
    if (await check()) return;
    await sleep(100);
  }
  assert.fail(`timed out waiting for ${what}`);
}

test('the tagged Go tests pass in a development build', () => {
  const result = spawnSync('go', ['test', '-count=1', '-tags', 'brokerdev', './internal/daemon'],
    { cwd: root, env: { ...process.env, [stateEnv]: scratch('g-') }, encoding: 'utf8' });
  assert.equal(result.status, 0, result.stdout + result.stderr);
});

test('a development daemon without the isolated state directory exits 78 and writes nothing', () => {
  const cwd = scratch('c-');
  const env = { ...process.env };
  delete env[stateEnv];
  for (const value of [undefined, 'relative/state']) {
    if (value !== undefined) env[stateEnv] = value;
    const result = spawnSync(join(bin, daemonName), ['serve'], { cwd, env, input: '', encoding: 'utf8' });
    assert.equal(result.status, 78, result.stderr);
    assert.deepEqual(readdirSync(cwd), []);
  }
});

// The daemon starts itself as the 1Password token worker, and as the signing
// prompt, with an environment of PATH alone. Those runs read no state, so they
// must not need the isolated directory. Empty input reaches no store.
test('a development build runs its own helper without the isolated state directory', () => {
  const result = spawnSync(join(bin, daemonName), ['--internal-onepassword-token-read'],
    { cwd: scratch('w-'), env: { PATH: '/usr/bin:/bin' }, input: '', encoding: 'utf8' });
  assert.notEqual(result.status, 78);
  assert.doesNotMatch(result.stderr, new RegExp(stateEnv));
});

// Starts the runner with a stand-in app that, like a development build,
// exits when its standard input closes.
async function runner(t) {
  const state = join(scratch('r-'), 's');
  const script = `import(${JSON.stringify(join(root, 'tools/dev-config-app.mjs'))}).then(m => m.run({ state: ${JSON.stringify(state)}, bin: ${JSON.stringify(bin)}, build: false, app: ['/bin/cat'] })).then(code => process.exit(code))`;
  const child = spawn(process.execPath, ['--input-type=module', '-e', script], { stdio: ['ignore', 'ignore', 'pipe'] });
  const exited = new Promise(resolve => child.on('exit', (code, signal) => resolve({ code, signal })));
  let log = '';
  child.stderr.setEncoding('utf8');
  child.stderr.on('data', chunk => { log += chunk; });
  t.after(() => { if (child.exitCode === null && child.signalCode === null) child.kill('SIGKILL'); });
  await until(() => /Isolated app \d+ started/.test(log), 'the runner to start the app');
  const pid = Number(log.match(/Isolated daemon (\d+) answers on (.*)\n/)[1]);
  // A daemon that outlives a failed test would hold the runner's stderr open.
  t.after(() => { if (alive(pid)) process.kill(pid, 'SIGKILL'); });
  assert.equal(log.match(/answers on (.*)\n/)[1], join(state, 'broker.sock'));
  assert.equal(await answers(state), true);
  return { child, exited, state, pid };
}

test('stopping the runner stops the isolated daemon', async t => {
  const r = await runner(t);
  r.child.kill('SIGTERM');
  assert.deepEqual(await r.exited, { code: 0, signal: null });
  assert.equal(alive(r.pid), false);
  assert.equal(await answers(r.state), false);
});

test('killing the runner stops the isolated daemon', async t => {
  const r = await runner(t);
  r.child.kill('SIGKILL');
  await r.exited;
  await until(() => !alive(r.pid), 'the daemon to stop');
  assert.equal(await answers(r.state), false);
});

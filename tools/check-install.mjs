// Check a scratch installation without opening the owner's state or a provider.
import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { once } from 'node:events';
import { copyFileSync, existsSync, lstatSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, readlinkSync, realpathSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:net';
import { homedir } from 'node:os';
import { join, resolve } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { pathToFileURL } from 'node:url';
import { checkProviderGit } from './check-provider-git.mjs';

assert.equal(process.argv.length, 3, 'Expected the scratch install prefix');
const prefix = realpathSync(resolve(process.argv[2]));
const current = join(prefix, 'current');
const release = realpathSync(current);
const bin = join(current, 'bin');
const daemon = join(bin, 'agent-credentials-broker');
assert.match(readlinkSync(current), /^versions\/\d+\.\d+\.\d+.*-[a-f0-9]{12}$/);
console.log(`current -> ${readlinkSync(current)}`);

// The install records the daemon starter beside current, and puts a signed
// build's configuration app in the installing account's ~/Applications.
const starter = readFileSync(join(prefix, 'starter'), 'utf8');
assert.match(starter, /^(harness|launch-agent)\n$/);
console.log(`starter: ${starter.trim()}`);
assert.ok(!readdirSync(bin).includes('Agent Credentials Broker.app'), 'The package holds no configuration app');
const installedApp = join(homedir(), 'Applications/Agent Credentials Broker.app');
const appInfo = key => spawnSync('/usr/bin/plutil', ['-extract', key, 'raw', '-o', '-', join(installedApp, 'Contents/Info.plist')],
  { encoding: 'utf8' }).stdout.trim();
if (existsSync(join(bin, 'AgentCredentialsBroker.app'))) {
  const broker = spawnSync('/usr/bin/plutil', ['-extract', 'CFBundleIdentifier', 'raw', '-o', '-',
    join(bin, 'AgentCredentialsBroker.app/Contents/Info.plist')], { encoding: 'utf8' }).stdout.trim();
  assert.equal(appInfo('CFBundleIdentifier'), `${broker}.config`);
  assert.equal(appInfo('BrokerPrefix'), prefix);
  console.log(`configuration app: ${installedApp}`);
} else {
  assert.ok(!existsSync(installedApp) || appInfo('BrokerPrefix') !== prefix, 'An unsigned build installed an app');
  console.log('configuration app: none (unsigned build)');
}

function tree(dir, prefix = '') {
  for (const entry of readdirSync(dir, { withFileTypes: true }).sort((a, b) => a.name.localeCompare(b.name))) {
    assert.ok(!entry.name.startsWith('.'), `Unexpected temporary file: ${entry.name}`);
    const path = join(dir, entry.name);
    console.log(prefix + entry.name + (entry.isDirectory() ? '/' : entry.isSymbolicLink() ? ` -> ${readlinkSync(path)}` : ''));
    if (entry.isDirectory()) tree(path, prefix + '  ');
    if (entry.isSymbolicLink()) assert.ok(realpathSync(path).startsWith(release + '/'));
  }
}

assert.deepEqual(readdirSync(current).sort(), ['bin', 'package.json', 'plugin', 'service', 'status']);
assert.ok(!existsSync(join(bin, 'checkout-route.mjs')));
tree(current);
const manifest = JSON.parse(readFileSync(join(current, 'package.json'), 'utf8'));
assert.equal(manifest.name, 'agent-credentials-broker');
assert.equal(manifest.openchamber.id, manifest.name);
assert.equal(manifest.openchamber.name, 'Agent Credentials Broker');
assert.deepEqual(manifest.openchamber.contributes.service.permissions.sockets[0].candidates.darwin,
  ['~/.local/state/agent-credentials-broker/broker.sock']);
assert.deepEqual(readdirSync(join(current, 'plugin')).sort(), ['index.js', 'paths.js']);
assert.deepEqual(readdirSync(join(current, 'service')).sort(), ['diagnostics.js', 'main.js']);
assert.match(readdirSync(join(current, 'status')).sort().join(' '), /^controls-[a-f0-9]{16}\.js index\.html$/);
for (const command of ['gh', 'bkt', 'gh-agent', 'broker-ssh-keygen', 'git-remote-agent-credentials-broker-refused']) {
  assert.equal(readlinkSync(join(bin, command)), 'agent-credentials-broker');
}

// macOS caps Unix socket paths at 103 bytes. Use a short fixture HOME.
const scratch = mkdtempSync('/tmp/acbp-');
const home = join(scratch, 'h');
const state = join(home, '.local/state/agent-credentials-broker');
const checkout = join(scratch, 'project');
const env = { HOME: home, PATH: '/usr/bin:/bin', GIT_CONFIG_NOSYSTEM: '1', GIT_TERMINAL_PROMPT: '0' };
const run = (file, args, environment = env, code = 0) => {
  const result = spawnSync(file, args, { cwd: checkout, env: environment, encoding: 'utf8', timeout: 5000 });
  assert.equal(result.status, code, `${file}: ${result.stderr || result.error}`);
  return (code === 0 ? result.stdout : result.stderr).trimEnd();
};
const git = (environment, ...args) => run('/usr/bin/git', args, environment);

async function checkLauncher() {
  const preload = join(scratch, 'launcher-fixture.mjs');
  writeFileSync(preload, `
    import assert from 'node:assert/strict';
    import subprocess from 'node:child_process';
    import { EventEmitter } from 'node:events';
    import { realpathSync } from 'node:fs';
    import http from 'node:http';
    import { syncBuiltinESMExports } from 'node:module';
    // Assert the service's real spawn request, then replace the daemon with a
    // local fixture. The real daemon resolves the account HOME via macOS.
    subprocess.spawn = (command, args) => {
      assert.equal(realpathSync(command), ${JSON.stringify(realpathSync(daemon))});
      assert.deepEqual(args, ['serve']);
      const child = new EventEmitter();
      child.unref = () => {};
      http.createServer((req, res) => {
        req.resume();
        res.end('{"state":"locked","methods":[]}');
      }).listen(${JSON.stringify(join(state, 'broker.sock'))}, () => child.emit('spawn'));
      return child;
    };
    syncBuiltinESMExports();
  `);
  const at = createServer().listen(0, '127.0.0.1');
  await once(at, 'listening');
  const { port } = at.address();
  await new Promise(done => at.close(done));
  const child = spawn(process.execPath, ['--import', preload, join(current, 'service/main.js')], {
    cwd: scratch, env: { ...env, OPENCHAMBER_SERVICE_TOKEN: 'fixture', OPENCHAMBER_SERVICE_PORT: String(port) },
    stdio: ['ignore', 'inherit', 'inherit'],
  });
  const done = once(child, 'exit');
  try {
    const headers = { authorization: 'Bearer fixture' };
    const url = `http://127.0.0.1:${port}`;
    const until = Date.now() + 4000;
    for (;;) {
      const health = await fetch(`${url}/health`, { headers, signal: AbortSignal.timeout(500) }).catch(() => null);
      if (health?.ok) break;
      assert.ok(child.exitCode === null && Date.now() < until, 'Installed service did not start');
      await delay(25);
    }
    const response = await fetch(`${url}/state`, { headers, signal: AbortSignal.timeout(5000) });
    assert.equal(response.status, 200);
    assert.deepEqual(await response.json(), { state: 'locked', methods: [], pending: false });
    console.log('PASS installed service through current: daemon launch resolved inside release (socket stub)');
  } finally {
    if (child.exitCode === null) child.kill();
    await done;
  }
}

try {
  mkdirSync(state, { recursive: true, mode: 0o700 });
  mkdirSync(checkout);
  const config = join(state, 'config.json');
  copyFileSync(new URL('../testdata/work/config.json', import.meta.url), config);
  assert.equal(run(daemon, ['config-check', config]), 'config.json is valid');
  const invalid = join(scratch, 'bad.json');
  writeFileSync(invalid, '{"private-fixture-key":"private-fixture-value","stores":{}}');
  assert.equal(run(daemon, ['config-check', invalid], env, 69), 'unknown-setting private-fixture-key config.json has an unknown setting');
  writeFileSync(invalid, JSON.stringify({ stores: {}, githubIdentity: { credential: 'github.daily', login: 'owner' } }));
  assert.equal(run(daemon, ['config-check', invalid], env, 69), 'unknown-setting githubIdentity config.json has an unknown setting');
  console.log('PASS installed config-check: valid fixture, removed route shape, and a diagnostic without the value, with no daemon');

  git(env, 'init', '-q');
  git(env, 'remote', 'add', 'origin', 'git@github.com:owner/repo.git');
  const originalHome = process.env.HOME;
  let installedPlugin;
  try {
    process.env.HOME = home;
    installedPlugin = await import(pathToFileURL(join(current, 'plugin/index.js')).href);
  } finally {
    if (originalHome === undefined) delete process.env.HOME;
    else process.env.HOME = originalHome;
  }
  const { default: plugin, routeShell } = installedPlugin;
  let hook;
  await plugin.setup({ shell: { hook(name, handler) { assert.equal(name, 'create.before'); hook = handler; } } });
  const route = async command => {
    const e = { cwd: checkout, env: { ...env }, shell: '/bin/sh', command };
    await hook(e);
    return e;
  };
  const routed = await route('true');
  assert.equal(routed.env.PATH.split(':')[0], bin);
  const { result } = installedPlugin.routePaths(state, realpathSync(join(checkout, '.git')));
  const original = lstatSync(result).ino;
  const gitQuery = await route('exec git remote get-url --push origin');
  assert.equal(lstatSync(result).ino, original, 'a cache hit must reuse the saved result');
  assert.equal(run(gitQuery.shell, ['-c', gitQuery.command], gitQuery.env), 'https://github.com/owner/repo.git');
  assert.ok(!readdirSync(bin).some(name => name === 'git' || name === 'git-lfs'));
  assert.match(git(routed.env, 'config', '--get', 'url.https://github.com/owner/repo.git.insteadOf'), /^agent-credentials-broker-route:/);
  assert.ok(git(routed.env, 'config', '--get', 'credential.https://github.com/owner/repo.git.helper').includes(daemon));
  for (const tool of ['gh', 'bkt']) {
    const shell = await route(`exec ${tool} auth login`);
    assert.match(run(shell.shell, ['-c', shell.command], shell.env, 64), /this auth command is not available through the broker/);
  }
  const inspect = mode => run(daemon, ['checkout-route', mode, checkout]);
  assert.match(inspect('show'), /^routed\n"origin": https:\/\/github\.com\/owner\/repo\.git/);
  inspect('exclude');
  assert.equal(inspect('show'), 'excluded');
  assert.deepEqual((await route('true')).env, env);
  inspect('include');
  assert.match(inspect('show'), /^routed/);
  git(env, 'remote', 'set-url', 'origin', 'git@github.com:other/repo.git');
  assert.deepEqual((await route('pwd')).env, env);
  assert.equal(JSON.parse(readFileSync(result)).kind, 'none');
  console.log('PASS installed plugin, Git helper path, Git and provider wrappers, and checkout commands through current');
  await checkProviderGit(bin, routeShell, { installed: true, bundle: lstatSync(daemon).isSymbolicLink() });
  console.log('PASS installed gh and bkt command names: Git fetched with the fixture broker credential');
  await checkLauncher();
} finally {
  rmSync(scratch, { recursive: true, force: true });
}

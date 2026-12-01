#!/usr/bin/env node
// Runs the configuration app and a daemon, development builds of this clone,
// against an isolated state directory, and stops them together.
// docs/reference.md, "tools/dev-config-app.mjs", describes it.
import { spawn, spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { chmodSync, copyFileSync, lstatSync, mkdirSync, mkdtempSync, realpathSync, rmSync } from 'node:fs';
import { request } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

export const stateEnv = 'AGENT_CREDENTIALS_BROKER_DEV_STATE';
export const daemonName = 'agent-credentials-broker';
export const appName = 'agent-credentials-broker-config-dev';
// sockaddr_un.sun_path on macOS holds 104 bytes with the terminating NUL.
const socketLimit = 103;
const root = fileURLToPath(new URL('..', import.meta.url));

// The clone's builds stay in the clone. Its state directory lives under the
// temporary directory, named for the clone's real path, because a socket in
// a deep worktree would pass the socket path limit.
export function layout(clone = root) {
  const real = realpathSync(clone);
  const id = createHash('sha256').update(real).digest('hex').slice(0, 12);
  return { clone: real, bin: join(real, '.dev-config-app', 'bin'), state: join(tmpdir(), `acb-dev-${id}`) };
}

// Builds the development daemon and, with full, what the app's run needs
// beside it: the development app and the Keeper recipient that the daemon
// starts from its own directory for a Keeper unlock.
export function build(clone, bin, { full = true } = {}) {
  const targets = [[daemonName, '.']];
  if (full) targets.push([appName, './cmd/config-app']);
  for (const [name, pkg] of targets) {
    const result = spawnSync('go', ['build', '-tags', 'brokerdev', '-o', join(bin, name), pkg], { cwd: clone, stdio: ['ignore', 'inherit', 'inherit'] });
    if (result.status !== 0) throw new Error(`go build -tags brokerdev ${pkg} failed`);
  }
  if (full) buildRecipient(clone, bin);
}

// As tools/build.mjs does: Bun stages native copies in both its temporary and
// output directories, so keep them distinct and discard both.
function buildRecipient(clone, bin) {
  const compiler = mkdtempSync(join(tmpdir(), 'acb-recipient-'));
  try {
    mkdirSync(join(compiler, 'tmp'));
    const result = spawnSync('bun', ['build', '--compile', join(clone, 'service/keeper-recipient.cjs'), '--outfile', join(compiler, 'keeper-recipient')],
      { cwd: compiler, env: { ...process.env, TMPDIR: join(compiler, 'tmp') }, stdio: ['ignore', 'ignore', 'inherit'] });
    if (result.status !== 0) throw new Error('bun build service/keeper-recipient.cjs failed');
    copyFileSync(join(compiler, 'keeper-recipient'), join(bin, 'keeper-recipient'));
    chmodSync(join(bin, 'keeper-recipient'), 0o755);
  } finally {
    rmSync(compiler, { recursive: true, force: true });
  }
}

// Creates the state directory with the broker's directory rule: a real
// directory of this user's, mode 0700.
export function prepareState(state) {
  if (Buffer.byteLength(join(state, 'broker.sock')) > socketLimit) {
    throw new Error(`The socket path under ${state} is longer than ${socketLimit} bytes. Set TMPDIR to a shorter directory.`);
  }
  mkdirSync(state, { recursive: true, mode: 0o700 });
  const info = lstatSync(state);
  if (!info.isDirectory() || info.uid !== process.getuid()) throw new Error(`${state} is not a directory of this user's`);
  chmodSync(state, 0o700);
}

// The children's environment: the account's basics and the isolated state.
// Tokens in the caller's environment stay out.
export function childEnv(state) {
  const env = { [stateEnv]: state };
  for (const key of ['HOME', 'USER', 'LOGNAME', 'PATH', 'TMPDIR', 'LANG']) {
    if (process.env[key] !== undefined) env[key] = process.env[key];
  }
  return env;
}

// Resolves true when a daemon answers status on the socket in state.
export function answers(state) {
  return new Promise(resolve => {
    const req = request({ socketPath: join(state, 'broker.sock'), method: 'POST', path: '/command', headers: { 'content-type': 'application/json' } }, res => {
      let body = '';
      res.setEncoding('utf8');
      res.on('data', chunk => { body += chunk; });
      res.on('end', () => {
        try {
          resolve(res.statusCode === 200 && (JSON.parse(body).code ?? 0) === 0);
        } catch {
          resolve(false);
        }
      });
    });
    req.on('error', () => resolve(false));
    req.setTimeout(2000, () => { req.destroy(); resolve(false); });
    req.end(JSON.stringify({ action: 'status' }));
  });
}

const sleep = ms => new Promise(resolve => setTimeout(resolve, ms));

// Starts a child whose standard input is a pipe that the runner never writes:
// a development build stops when it closes, however the runner ends.
function start(command, args, env) {
  const child = spawn(command, args, { env, stdio: ['pipe', 'inherit', 'inherit'] });
  child.exited = new Promise(resolve => {
    child.on('exit', (code, signal) => resolve({ code, signal }));
    child.on('error', () => resolve({ code: null, signal: null }));
  });
  child.stdin.on('error', () => {});
  return child;
}

async function stop(child) {
  if (child.exitCode !== null || child.signalCode !== null || child.pid === undefined) return;
  child.stdin.end();
  child.kill('SIGTERM');
  // The daemon locks every isle before it exits; that waits at most 10 s.
  if (await Promise.race([child.exited.then(() => true), sleep(15000).then(() => false)])) return;
  child.kill('SIGKILL');
  await child.exited;
}

// Runs the pair and resolves to the exit code. options.state, options.bin,
// options.build, and options.app (a command and its arguments that stand in
// for the app) are for tests.
export async function run({ clone = root, state, bin, build: rebuild = true, app, log = line => console.error(line) } = {}) {
  const l = layout(clone);
  state ??= l.state;
  bin ??= l.bin;
  if (rebuild) build(l.clone, bin, { full: !app });
  prepareState(state);
  const env = childEnv(state);
  const daemon = start(join(bin, daemonName), ['serve'], env);
  let window;
  let stopping;
  const stopAll = () => (stopping ??= Promise.all([window && stop(window), stop(daemon)]));
  const signals = ['SIGINT', 'SIGTERM', 'SIGHUP'];
  let signalled;
  const onSignal = signal => { signalled = signal; stopAll(); };
  for (const signal of signals) process.on(signal, onSignal);
  try {
    let ready = false;
    for (let i = 0; i < 100 && !ready && daemon.exitCode === null && !signalled; i++) {
      ready = await answers(state);
      if (!ready) await sleep(100);
    }
    if (!ready || signalled) {
      if (!signalled) log('The isolated daemon did not answer. Is another runner of this clone running?');
      await stopAll();
      return signalled ? 0 : 1;
    }
    log(`Isolated daemon ${daemon.pid} answers on ${join(state, 'broker.sock')}`);
    window = start(...(app ? [app[0], app.slice(1)] : [join(bin, appName), []]), env);
    log(`Isolated app ${window.pid} started`);
    const first = await Promise.race([daemon.exited.then(() => 'daemon'), window.exited.then(() => 'app')]);
    if (first === 'daemon' && !signalled) log('The isolated daemon stopped.');
    await stopAll();
    return signalled || first === 'app' ? 0 : 1;
  } finally {
    for (const signal of signals) process.off(signal, onSignal);
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(realpathSync(process.argv[1])).href) {
  run().then(code => process.exit(code), error => {
    console.error(error.message);
    process.exit(1);
  });
}

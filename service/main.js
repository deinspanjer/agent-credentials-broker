import http from 'node:http';
import { spawn } from 'node:child_process';
import { lstat, readFile } from 'node:fs/promises';
import { setTimeout as delay } from 'node:timers/promises';
import { homedir } from 'node:os';
import { dirname, join } from 'node:path';
import { bin, daemon, isEntry, state } from '../plugin/paths.js';
import { brokerVersionMismatch, noConfigurationApp, unsafeSocketDirectory } from './diagnostics.js';

// Only the public key, the sealed input and allowlisted state cross this bridge.
const sealedInput = value => typeof value === 'string' && value.length >= 380 && value.length <= 5840 &&
  value.length % 4 === 0 && /^[A-Za-z0-9+/]+={0,2}$/.test(value) && !/\s/.test(value);
const methodID = /^[a-z][a-z0-9-]{0,31}$/;
const shortText = (value, max) => typeof value === 'string' && value.length <= max && !/[\x00-\x1f\x7f]/.test(value);
const isleID = value => typeof value === 'string' && /^[a-z][a-z0-9-]{0,31}\/[^/\x00-\x1f\x7f]+$/.test(value);
const expiry = value => typeof value === 'string' &&
  /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?Z$/.test(value) && Number.isFinite(Date.parse(value))
  ? new Date(value).toISOString() : null;

class UnlockFailure extends Error {}
class UnsafeSocketDirectory extends Error {
  constructor() { super(unsafeSocketDirectory); }
}
class UnsupportedOperation extends Error {
  constructor() { super(brokerVersionMismatch); }
}

const legacyUnsupported = new Set([
  '{"error":"invalid broker request","code":64}\n',
  '{"error":"unknown broker command","code":64}\n',
]);

function unlockMethods(methods) {
  if (!Array.isArray(methods)) return undefined;
  return methods.flatMap(m => {
    if (!m || !isleID(m.isle) || typeof m.id !== 'string' || !methodID.test(m.id) ||
        !shortText(m.label, 80) || !m.label || typeof m.input !== 'boolean' ||
        !shortText(m.prompt, 160) || m.input !== !!m.prompt) return [];
    const { isle, id, label, input, prompt } = m;
    return [{ isle, id, label, input, prompt }];
  });
}

// Every configuration failure, as the daemon's check reports it. An entry
// that does not have the failure shape stands for the whole file.
const invalidConfig = { rule: 'invalid-config', path: '', text: 'invalid broker config.json' };
function configFailures(failures) {
  if (!Array.isArray(failures)) return undefined;
  return failures.map(f => f && /^[a-z][a-z0-9-]{0,63}$/.test(f.rule) && shortText(f.path, 2048) && shortText(f.text, 256) && f.text
    ? { rule: f.rule, path: f.path, text: f.text } : invalidConfig);
}

function unlockedIsles(isles) {
  if (!Array.isArray(isles)) return undefined;
  return isles.flatMap(entry => {
    const expires = expiry(entry?.expires);
    return isleID(entry?.isle) && expires ? [{ isle: entry.isle, expires }] : [];
  });
}

export async function brokerCommand(socketPath, action, args) {
  // Match the Go clients: do not follow a symlink at the state directory.
  const info = await lstat(dirname(socketPath)).catch(error => {
    if (error.code === 'ENOENT') throw error; // The default service can cold-start.
    throw new UnsafeSocketDirectory();
  });
  if (!info.isDirectory() || (info.mode & 0o777) !== 0o700 || info.uid !== process.getuid())
    throw new UnsafeSocketDirectory();
  return new Promise((resolve, reject) => {
    const req = http.request({ socketPath, path: '/command', method: 'POST', agent: false,
      headers: { 'content-type': 'application/json' }, signal: AbortSignal.timeout(125_000) }, (res) => {
      res.on('error', reject);
      if (res.statusCode === 501) {
        res.destroy();
        return reject(new UnsupportedOperation());
      }
      let body = '';
      res.setEncoding('utf8');
      res.on('data', chunk => {
        body += chunk;
        if (body.length > 2 ** 21) res.destroy(new Error('Invalid broker response'));
      });
      res.on('end', () => {
        if (res.statusCode === 200 && !res.headers['x-broker-credential-policy'] &&
            res.headers['content-type'] === 'application/json' && legacyUnsupported.has(body))
          return reject(new UnsupportedOperation());
        try {
          const r = JSON.parse(body);
          if (res.statusCode === 200 && !r.code) {
            if (action === 'input-key' && typeof r.publicKey === 'string' && /^[A-Za-z0-9+/=]{360,448}$/.test(r.publicKey)) {
              return resolve({ publicKey: r.publicKey });
            }
            const methods = action === 'status' ? unlockMethods(r.methods) : undefined;
            const configErrors = configFailures(r.configErrors) ??
              (r.configError ? [{ ...invalidConfig, text: shortText(r.configError, 256) ? r.configError : invalidConfig.text }] : []);
            const flags = methods === undefined ? {} : { methods,
              ...(configErrors?.length ? { configErrors } : {}), ...(r.configMissing === true ? { configMissing: true } : {}) };
            if (r.state === 'locked') return resolve({ state: 'locked', ...flags });
            const expires = expiry(r.expires);
            const isles = unlockedIsles(r.isles);
            if (r.state === 'unlocked' && expires && isles?.length)
              return resolve({ state: 'unlocked', expires, ...flags, isles });
          }
          // Only explicitly marked, fixed daemon diagnostics cross the
          // bridge. Transport errors and unmarked replies stay private.
          if (action === 'unlock' && res.statusCode === 200 && r.code === 69) {
            const text = r.configError ?? (r.unlockFailure === true ? r.error : '');
            if (text && shortText(text, 256)) return reject(new UnlockFailure(text));
          }
        } catch { /* Do not forward provider output. */ }
        reject(new Error('Broker operation failed'));
      });
    });
    req.on('error', reject);
    req.end(JSON.stringify({ ...args, action }));
  });
}

const notSetUp = 'The broker is not set up.';

// The broker's bundle ID, read from its signed bundle beside the daemon, or
// null for an unsigned build, which has no configuration app.
export async function brokerBundleID(binDir) {
  const plist = await readFile(join(binDir, 'AgentCredentialsBroker.app/Contents/Info.plist'), 'utf8').catch(() => '');
  return /<key>CFBundleIdentifier<\/key>\s*<string>([A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+)<\/string>/.exec(plist)?.[1] ?? null;
}

// The command that opens the configuration app by its bundle ID, wherever
// the user moved it.
export const openConfigurationCommand = bundleID => ['/usr/bin/open', ['-b', `${bundleID}.config`]];

export class NoConfigurationApp extends Error {
  constructor() { super(noConfigurationApp); }
}

// Opens the configuration app. It takes no argument from the page.
export async function openConfiguration(binDir = bin, run = runOnce) {
  const id = await brokerBundleID(binDir);
  if (!id) throw new NoConfigurationApp();
  await run(...openConfigurationCommand(id));
}

function runOnce(file, args) {
  return new Promise((resolve, reject) => {
    const child = spawn(file, args, { stdio: 'ignore', env: { HOME: homedir(), PATH: '/usr/bin:/bin' } });
    child.once('error', reject);
    child.once('exit', code => code === 0 ? resolve() : reject(Error('open failed')));
  });
}

export function service(token, command, open = openConfiguration) {
  const unlocks = new Map();
  async function readArgs(req) {
    let body = '';
    req.setEncoding('utf8');
    for await (const chunk of req) {
      body += chunk;
      if (body.length > 8192) return null;
    }
    try {
      const args = body === '' ? {} : JSON.parse(body);
      return args && typeof args === 'object' && !Array.isArray(args) ? args : null;
    } catch { return null; }
  }
  return http.createServer(async (req, res) => {
    function send(status, data) {
      res.writeHead(status, { 'content-type': 'application/json', 'cache-control': 'no-store' });
      res.end(JSON.stringify(data));
    }
    if (req.headers.authorization !== `Bearer ${token}`) return send(401, { error: 'Unauthorized' });
    if (req.method === 'GET' && req.url === '/health') return send(200, { ok: true });
    try {
      if (req.method === 'GET' && req.url === '/state') {
        const current = await command('status');
        const updates = [...unlocks.values()];
        return send(200, { ...current, pending: updates.some(u => u.pending),
          ...(updates.length ? { unlocks: updates } : {}) });
      }
      if (req.method === 'GET' && req.url === '/input-key') return send(200, await command('input-key'));
      if (req.method === 'POST' && req.url === '/unlock') {
        const args = await readArgs(req);
        if (!args || !isleID(args.isle) || typeof args.method !== 'string' || !methodID.test(args.method) ||
            Object.keys(args).some(k => !['isle', 'method', 'sealed'].includes(k)) ||
            Object.hasOwn(args, 'sealed') && !sealedInput(args.sealed)) {
          return send(400, { error: 'Expected an isle, a method, and sealed input where required.' });
        }
        if (unlocks.get(args.isle)?.pending) return send(409, { error: 'Another unlock is in progress.' });
        const { methods, configErrors = [], configMissing } = await command('status');
        if (configMissing || configErrors.length) return send(409, { configError: configErrors[0]?.text ?? notSetUp });
        if (!methods) throw new UnsupportedOperation();
        if (!methods.some(m => m.isle === args.isle && m.id === args.method && m.input === !!args.sealed)) {
          return send(400, { error: 'Select a method for the configured isle.' });
        }
        if (unlocks.get(args.isle)?.pending) return send(409, { error: 'Another unlock is in progress.' });
        const update = { isle: args.isle, pending: true, error: '' };
        unlocks.set(args.isle, update);
        void command('unlock', args).catch(e => {
          update.error = e instanceof UnlockFailure || e instanceof UnsafeSocketDirectory || e instanceof UnsupportedOperation ? e.message
            : 'Could not unlock the isle. Check the configuration and try again.';
        }).finally(() => {
          update.pending = false;
          if (!update.error && unlocks.get(args.isle) === update) unlocks.delete(args.isle);
        });
        return send(202, { pending: true });
      }
      if (req.method === 'POST' && req.url === '/lock') {
        const args = await readArgs(req);
        if (!args || Object.keys(args).some(k => k !== 'isle') || Object.hasOwn(args, 'isle') && !isleID(args.isle)) {
          return send(400, { error: 'Expected an isle or an empty lock request.' });
        }
        const current = await command('lock', args);
        if (args.isle) unlocks.delete(args.isle);
        else unlocks.clear();
        return send(200, current);
      }
      if (req.method === 'POST' && req.url === '/open-configuration') {
        const args = await readArgs(req);
        if (!args || Object.keys(args).length) return send(400, { error: 'Open configuration takes no argument.' });
        try { await open(); }
        catch (e) { return send(409, { error: e instanceof NoConfigurationApp ? e.message : 'The configuration app did not open.' }); }
        return send(200, { ok: true });
      }
      return send(404, { error: 'Unknown request' });
    } catch (e) {
      if (e instanceof UnsafeSocketDirectory || e instanceof UnsupportedOperation) return send(503, { error: e.message });
      return send(503, { error: 'Cannot reach Agent Credentials Broker. Check that the installed daemon can start on the Mac.' });
    }
  });
}

// Only a missing default socket on a status read triggers startup. Never replay
// an unlock request: a share may already have been bound.
export function withStartup(socket, start, dial = brokerCommand) {
  let starting;
  return async (action, args) => {
    try { return await dial(socket, action, args); }
    catch (e) {
      if (action !== 'status' || !['ECONNREFUSED', 'ENOENT'].includes(e.code)) throw e;
      starting ??= (async () => {
        await start();
        for (let i = 0; i < 40; i++) {
          await delay(75);
          try { return await dial(socket, 'status'); }
          catch (e) { if (!['ECONNREFUSED', 'ENOENT'].includes(e.code)) throw e; }
        }
        throw Error('Broker startup failed');
      })().finally(() => { starting = null; });
      return starting;
    }
  };
}

if (isEntry(import.meta.url)) {
  const token = process.env.OPENCHAMBER_SERVICE_TOKEN;
  const port = Number(process.env.OPENCHAMBER_SERVICE_PORT);
  if (!token || !Number.isInteger(port) || port < 1 || port > 65535) throw Error('Start through OpenChamber');
  const standard = join(state, 'broker.sock');
  const socket = JSON.parse(process.env.OPENCHAMBER_SERVICE_SOCKETS || '{}').broker ?? standard;
  const command = socket !== standard ? (...args) => brokerCommand(socket, ...args)
    : withStartup(socket, () => new Promise((resolve, reject) => {
      const child = spawn(daemon, ['serve'], { detached: true, stdio: 'ignore',
        env: { HOME: homedir(), PATH: '/usr/bin:/bin' } });
      child.once('error', reject);
      child.once('spawn', () => { child.unref(); resolve(); });
    }));
  service(token, command).listen(port, '127.0.0.1');
}

import { createHash, randomUUID } from 'node:crypto';
import { execFile } from 'node:child_process';
import { readFileSync, renameSync } from 'node:fs';
import { lstat, mkdir, readFile, readdir, readlink, realpath, stat, unlink, writeFile } from 'node:fs/promises';
import { homedir } from 'node:os';
import { delimiter, dirname, isAbsolute, join } from 'node:path';
import { daemon, state } from '../plugin/paths.js';
import { checkoutGit, normalizeURLs, remoteLists } from '../plugin/remotes.js';
import { containsSecretInJSON } from './config-safety.js';

const diagnostics = JSON.parse(readFileSync(new URL('config-diagnostics.json', import.meta.url)));
export const configRule = value => typeof value === 'string' && /^[a-z0-9-]+$/.test(value) && value.length < 80;
const digest = bytes => bytes === null ? null : createHash('sha256').update(bytes).digest('hex');
const missing = error => error.code === 'ENOENT' ? null : Promise.reject(error);
const object = value => value !== null && typeof value === 'object' && !Array.isArray(value);
const missingOK = promise => promise.catch(error => { if (error.code !== 'ENOENT') throw error; });
const noAnswer = { outcome: 'unavailable' };
const secretDiagnostic = 'A setting has the form of a secret. Replace it with a locator.';
export const standardToolDirs = ['/opt/homebrew/bin', '/usr/local/bin'];
const draftPattern = /^\.config-panel-draft-([1-9][0-9]{0,9})-[a-f0-9-]{36}$/;

async function cleanDrafts(directory) {
  for (const name of await readdir(directory)) {
    const pid = Number(draftPattern.exec(name)?.[1]);
    if (!pid || pid > 0x7fffffff) continue;
    try { process.kill(pid, 0); } // A different host may still be checking this draft.
    catch (error) {
      if (error.code === 'ESRCH') await missingOK(unlink(join(directory, name)));
    }
  }
}

function parseDiagnostic(stderr) {
  const line = stderr.endsWith('\n') ? stderr.slice(0, -1) : stderr;
  const match = /^(.*) \[([^\r\n]*)\]$/.exec(line);
  if (!match || !Object.values(diagnostics).includes(match[1])) {
    return { diagnostic: diagnostics['invalid-config'] };
  }
  const [, diagnostic, rule] = match;
  return { diagnostic, ...(configRule(rule) && diagnostics[rule] === diagnostic ? { rule } : {}) };
}

function makeCLI(broker, home) {
  return (args, input) => new Promise(resolve => {
    const child = execFile(broker, args, {
      cwd: '/', env: { HOME: home, PATH: '/usr/bin:/bin' }, timeout: 5000, maxBuffer: 512_000,
    }, (error, stdout, stderr) => resolve({ code: error?.code ?? (error ? -1 : 0), stdout, stderr }));
    child.stdin.on('error', () => {}); // The exit status owns the result.
    child.stdin.end(input);
  });
}

async function safeDirectory(dir, create) {
  if (create) await mkdir(dir, { mode: 0o700, recursive: true });
  const entry = await lstat(dir).catch(missing);
  if (entry && (!entry.isDirectory() || (entry.mode & 0o777) !== 0o700 || entry.uid !== process.getuid())) {
    throw Error('Unsafe configuration directory');
  }
}

export function configuration({
  directory = state, broker = daemon, home = homedir(), search = process.env.PATH ?? '',
  toolDirs = standardToolDirs, systemApps = '/Applications', systemGit = '/usr/bin/git',
} = {}) {
  const path = join(directory, 'config.json');
  const run = makeCLI(broker, home);
  let pending = Promise.resolve();

  async function validatedDisk() {
    await safeDirectory(directory, false);
    const bytes = await readFile(path).catch(missing);
    if (bytes === null) return { outcome: 'missing', digest: null, path };
    const hash = digest(bytes);
    // Validate and send the same snapshot. Do not put a second copy of a hand
    // edit, which could contain a pasted secret, on disk.
    const checked = await run(['config-check', '/dev/stdin'], bytes);
    if (checked.code === 69) {
      return { outcome: 'invalid', ...parseDiagnostic(checked.stderr), digest: hash, path };
    }
    if (checked.code !== 0) return noAnswer;
    const json = bytes.toString('utf8');
    if (!object(JSON.parse(json))) return noAnswer;
    if (containsSecretInJSON(json)) return { outcome: 'unsafe', digest: hash, path };
    return { outcome: 'loaded', json, digest: hash, path };
  }

  async function load() {
    const result = await run(['config-schema']);
    if (result.code !== 0) return noAnswer;
    const schema = JSON.parse(result.stdout);
    if (!object(schema?.properties?.stores)) return noAnswer;
    return { schema, ...await validatedDisk() };
  }

  async function edit({ draft, digest: revision }, save) {
    if (typeof draft !== 'string' || save && !(revision === null || typeof revision === 'string' && /^[a-f0-9]{64}$/.test(revision)))
      return { outcome: 'bad-request' };
    try { if (!object(JSON.parse(draft))) return { outcome: 'bad-request' }; }
    catch { return { outcome: 'bad-request' }; }
    if (containsSecretInJSON(draft))
      return { outcome: 'rejected', diagnostic: secretDiagnostic, rule: 'secret-shaped-locator' };
    await safeDirectory(directory, true);
    await cleanDrafts(directory);
    const temporary = join(directory, `.config-panel-draft-${process.pid}-${randomUUID()}`);
    try {
      const bytes = Buffer.from(draft);
      await writeFile(temporary, bytes, { mode: 0o600, flag: 'wx' });
      const result = await run(['config-check', temporary]);
      if (result.code === 69) return { outcome: 'rejected', ...parseDiagnostic(result.stderr) };
      if (result.code !== 0) return noAnswer;
      if (!save) return { outcome: 'valid' };
      let current;
      try { current = readFileSync(path); }
      catch (error) { if (error.code !== 'ENOENT') throw error; current = null; }
      if (digest(current) !== revision) return { outcome: 'changed' };
      renameSync(temporary, path);
      return { outcome: 'saved', digest: digest(bytes) };
    } finally {
      await missingOK(unlink(temporary));
    }
  }

  async function scan({ directory: project, tools: configured } = {}) {
    const file = async path => (await stat(path).catch(() => null))?.isFile();
    const app = async path => (await stat(path).catch(() => null))?.isDirectory();
    const binary = await realpath(broker).catch(() => broker);
    const find = async (name, hint) => {
      if (typeof hint === 'string' && isAbsolute(hint)) {
        if (await file(hint) && await realpath(hint) !== binary) return { path: hint, location: 'configured' };
        return { path: hint, location: 'missing' };
      }
      const standard = name === 'git' ? [systemGit, ...toolDirs.map(dir => join(dir, name))] : toolDirs.map(dir => join(dir, name));
      for (const path of standard) {
        if (await file(path) && await realpath(path) !== binary) return { path, location: 'standard' };
      }
      for (const dir of search.split(delimiter).filter(isAbsolute)) {
        const path = join(dir, name);
        if (await file(path) && await realpath(path) !== binary) return { path, location: 'path' };
      }
      return { location: 'missing' };
    };
    const installed = await readlink(broker).catch(() => '');
    const signed = installed === 'AgentCredentialsBroker.app/Contents/MacOS/agent-credentials-broker' &&
      !!await file(join(dirname(broker), 'AgentCredentialsBroker.app/Contents/embedded.provisionprofile')) &&
      !!await file(join(dirname(broker), installed));
    const applications = [join(systemApps, '1Password.app'), join(home, 'Applications/1Password.app')];
    const onepassword = (await Promise.all(applications.map(app))).findIndex(Boolean);
    const tools = Object.fromEntries(await Promise.all(['git', 'gh', 'bkt', 'keeper'].map(async name =>
      [name, await find(name, Object.hasOwn(configured ?? {}, name) ? configured[name] : undefined)])));
    let remotes = [];
    if (typeof project === 'string' && isAbsolute(project)) {
      const env = { PATH: '/usr/bin:/bin', HOME: home, GIT_CONFIG_NOSYSTEM: '1',
        GIT_CONFIG_GLOBAL: '/dev/null', GIT_TERMINAL_PROMPT: '0' };
      const workTree = await checkoutGit(project, env, 'rev-parse', '--is-inside-work-tree').catch(() => '');
      if (workTree.trim() === 'true') {
        const configured = await remoteLists(project, env);
        const urls = [...new Set(configured.flatMap(({ url, pushurl }) => [...url, ...pushurl]))];
        const targets = await normalizeURLs(dirname(broker), urls);
        remotes = [...new Map([...targets.values()].filter(target => target &&
          ['github.com', 'bitbucket.org'].includes(target.host) &&
          /^[A-Za-z0-9][A-Za-z0-9._-]*\/[A-Za-z0-9._-]+$/.test(target.repo))
          .map(target => [`${target.host}/${target.repo.toLowerCase()}`, { host: target.host, repo: target.repo }])).values()];
      }
    }
    return { outcome: 'scanned', keychain: signed, onepassword: applications[onepassword] ?? null, tools, remotes };
  }

  return {
    load, scan,
    edit(args, save) {
      // Save requests through this host compare the on-disk revision in order.
      const result = pending.then(() => edit(args, save));
      pending = result.catch(() => {});
      return result;
    },
  };
}

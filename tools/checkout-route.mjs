import { existsSync, mkdirSync, mkdtempSync, renameSync, rmSync, writeFileSync } from 'node:fs';
import { homedir, tmpdir } from 'node:os';
import { basename, join, resolve } from 'node:path';
import { cleanGitEnv, commonDirArgs, commonFromGit, exec, format, inputs, readResult, resolveGit, routePaths, unsupportedGit } from '../plugin/index.js';
import { bin, isEntry, state } from '../plugin/paths.js';

const runGit = (path, cwd, env, ...args) => exec(path, args, {
  cwd, env, encoding: 'utf8', maxBuffer: 4 << 20, timeout: 3000,
});
const git = (cwd, env, ...args) => runGit('/usr/bin/git', cwd, env, ...args);

export async function commonDir(cwd, env) {
  try {
    const common = commonFromGit(await git(cwd, env, ...commonDirArgs(env)), env);
    if (common) return common;
  } catch { /* Git could not find a working tree. */ }
  throw Error('Expected a Git working tree');
}

async function remoteLists(cwd, env) {
  let entries;
  try { entries = (await git(cwd, env, 'config', '--null', '--get-regexp', '^remote\\..*\\.(url|pushurl)$')).split('\0'); }
  catch (err) { if (err.code === 1) return []; throw err; }
  const remotes = new Map();
  for (const entry of entries) {
    const split = entry.indexOf('\n');
    const match = /^remote\.(.+)\.(url|pushurl)$/.exec(entry.slice(0, split));
    if (!match) continue;
    const [, name, key] = match;
    if (!remotes.has(name)) remotes.set(name, { name, url: [], pushurl: [] });
    const urls = remotes.get(name)[key], value = entry.slice(split + 1);
    if (value === '') urls.length = 0;
    else urls.push(value);
  }
  return [...remotes.values()];
}

const lower = value => value.toLowerCase();
function select(grants, target) {
  if (!target) return;
  const { host, repo } = target, owner = lower(repo.split('/')[0]);
  // A grant names its owner: OWNER/REPO, or OWNER/* for every repository of OWNER.
  const grant = grants.find(g => g.host === host &&
    g.repositories?.some(allowed => lower(allowed) === lower(repo) || lower(allowed) === `${owner}/*`));
  if (grant) return { url: `https://${host}/${repo}.git`, route: grant.route, key: grant.publicKey ?? '',
    commitIdentity: grant.commitIdentity, overrides: grant.overrides, gistGitCredential: grant.gistGitCredential };
}

async function normalizeURLs(binaries, urls) {
  if (urls.length === 0) return new Map();
  const output = await new Promise((resolve, reject) => {
    const child = execFile(join(binaries, 'agent-credentials-broker'), ['normalize-shell-remotes'], {
      env: { PATH: '/usr/bin:/bin' }, encoding: 'utf8', maxBuffer: 4 << 20, timeout: 3000,
    }, (err, stdout) => err ? reject(Error('Could not normalize checkout URLs')) : resolve(stdout));
    child.stdin.on('error', () => reject(Error('Could not normalize checkout URLs')));
    child.stdin.end(JSON.stringify(urls));
  });
  let targets;
  try { targets = JSON.parse(output); } catch { throw Error('Could not normalize checkout URLs'); }
  if (!Array.isArray(targets) || targets.length !== urls.length) throw Error('Could not normalize checkout URLs');
  return new Map(urls.map((url, i) => [url, targets[i]]));
}

const quote = value => `"${value.replace(/[\\\"\n\t\b]/g, ch => ({
  '\\': '\\\\', '"': '\\"', '\n': '\\n', '\t': '\\t', '\b': '\\b',
})[ch])}"`;
const shellQuote = text => `'${text.replaceAll("'", "'\\''")}'`;
const none = reason => ({ kind: 'none', reason });

function credentialBearingPush(url) {
  // A signed URL can carry its credential in the query rather than userinfo.
  const parts = /^([a-z][\w+.-]*):\/\/([^/]*)(.*)$/i.exec(url);
  if (!parts) return url.includes('::'); // An external helper's argument is opaque.
  const [, scheme, authority, path] = parts;
  return /[?#]/.test(path) || (authority.includes('@') &&
    (scheme.toLowerCase() !== 'ssh' || authority.slice(0, authority.lastIndexOf('@')).includes(':')));
}

function gitConfig() {
  const lines = [];
  return {
    lines,
    section: (name, subsection) => lines.push(subsection === undefined ? `[${name}]` : `[${name} ${quote(subsection)}]`),
    add: (key, value) => lines.push(`\t${key} = ${quote(value)}`),
  };
}

// Fetch uses the first URL. Only shell Git gets this include; provider CLIs
// keep the granted remotes and their own authorized credential.
function publicFetchConfig(candidates, githubRoutes, refused, resolveTarget, alias, binaries) {
  const { lines, section, add } = gitConfig();
  const publicReads = [];
  if (!githubRoutes.size) return { lines, publicReads };
  const [[route, forkURL]] = githubRoutes;
  const fork = new URL(forkURL).pathname.slice(1, -4);
  for (const candidate of candidates) {
    if (candidate.fetch[0]) continue;
    const target = resolveTarget(candidate.effectiveFetch ?? candidate.url[0]);
    if (target?.host !== 'github.com') continue;
    const gated = `https://broker-public-read@github.com/${target.repo}.git`;
    const read = { name: candidate.name, repo: target.repo, route: githubRoutes.size === 1 && !refused ? route : null };
    publicReads.push(read);
    section('remote', candidate.name);
    add('url', '');
    add('url', read.route ? alias(gated) : 'agent-credentials-broker-refused::public-read/ambiguous');
    if (!candidate.pushurl.length) {
      // An implicit push follows the fetch URL. Preserve all effective push
      // destinations through aliases, so Git does not rewrite them twice.
      const pushes = candidate.effectivePush;
      if (pushes.some(credentialBearingPush)) {
        add('pushurl', 'agent-credentials-broker-refused::public-read/credentialed-push');
        read.pushRefused = true;
      } else {
        const aliases = pushes.map((_, i) => alias(`push:${publicReads.length}:${i}:`));
        for (const pushAlias of aliases) add('pushurl', pushAlias);
        pushes.forEach((push, i) => {
          section('url', push);
          add('insteadOf', aliases[i]);
        });
      }
    }
    if (!read.route) continue;
    section('url', gated);
    add('insteadOf', alias(gated));
    section('http', gated);
    add('proactiveAuth', 'basic');
    add('extraHeader', '');
    add('extraHeader', 'Authorization:');
    add('extraHeader', 'Cookie:');
    add('cookieFile', '/dev/null');
    add('saveCookies', 'false');
    add('followRedirects', 'false');
    section('credential', gated);
    add('useHttpPath', 'true');
    add('helper', '');
    const command = `${shellQuote(join(binaries, 'agent-credentials-broker'))} credential --public-read ${[route, fork, target.repo].map(shellQuote).join(' ')}`;
    add('helper', `!f() { ${command} "$@" || echo quit=true; }; f`);
  }
  return { lines, publicReads };
}

// Generate in scratch and let the real Git reject a bad interpretation before
// the caller publishes anything. The return value contains no credential.
async function loadGrants(root, binaries, home) {
  try {
    return JSON.parse(await exec(join(binaries, 'agent-credentials-broker'),
      ['shell-grants', join(root, 'config.json'), home],
      { env: { HOME: home, PATH: '/usr/bin:/bin' }, encoding: 'utf8', timeout: 3000 }));
  } catch (err) {
    if (err.code !== 78) throw Error('Could not read broker routing grants from the build');
  }
}

export async function generate(cwd, { root = state, binaries = bin, env = cleanGitEnv(process.env), common, out, selected }) {
  const [grants, configured] = await Promise.all([loadGrants(root, binaries, env.HOME), remoteLists(cwd, env)]);
  if (!grants) return { ...none('cannot validate broker config.json'), invalid: true };
  common ??= await commonDir(cwd, env);
  const remotes = [], keys = new Set();
  const effectiveURLs = async (name, push) =>
    (await git(cwd, env, 'remote', 'get-url', ...(push ? ['--push'] : []), '--all', '--', name)).slice(0, -1).split('\n');
  const normalized = await normalizeURLs(binaries, [...new Set(configured.flatMap(({ url, pushurl }) => [...url, ...pushurl]))]);
  const fallback = [];
  const candidates = [];
  for (const { name, url, pushurl } of configured) {
    if (!url.length) continue;
    const target = raw => select(grants, normalized.get(raw));
    const fetch = url.map(target), push = pushurl.length ? pushurl.map(target) : [...fetch];
    const candidate = { name, fetch, push, url, pushurl };
    for (const [list, pushing] of [[fetch, false], [push, true]]) {
      if (!list.includes(undefined)) continue;
      const rewritten = await effectiveURLs(name, pushing);
      if (pushing) candidate.effectivePush = rewritten;
      else candidate.effectiveFetch = rewritten[0];
      if (list.length === rewritten.length) fallback.push({ list, rewritten });
    }
    candidates.push(candidate);
  }
  const effective = await normalizeURLs(binaries, [...new Set(fallback.flatMap(({ rewritten }) => rewritten))]
    .filter(raw => !normalized.has(raw)));
  const resolveTarget = raw => normalized.get(raw) ?? effective.get(raw);
  for (const { list, rewritten } of fallback)
    for (let i = 0; i < list.length; i++) list[i] ??= select(grants, resolveTarget(rewritten[i]));
  for (const remote of candidates) {
    const { fetch, push } = remote;
    if ([...fetch, ...push].some(target => !target)) continue;
    for (const { key } of [...fetch, ...push]) keys.add(key);
    remotes.push(remote);
  }
  if (!remotes.length) return none('no remote is granted');
  if (!selected) return { kind: 'unsupported-git' };

  const refused = keys.size > 1, targets = new Set();
  const appByURL = new Map();
  const githubRoutes = new Map();
  const { lines, section, add } = gitConfig();
  const alias = target => `agent-credentials-broker-route:${basename(routePaths(root, common).route)}:${target}`;
  const refusedURL = name => `agent-credentials-broker-refused::${name}`;
  const chosenURLs = (remote, list) => refused ? [refusedURL(remote.name)] : list.map(target => target.url);
  for (const remote of remotes) {
    for (const target of [...remote.fetch, ...remote.push]) {
      if (target.commitIdentity) appByURL.set(target.url, target.route.slice('githubApps.'.length));
      if (target.url.startsWith('https://github.com/')) githubRoutes.set(target.route, target.url);
    }
    section('remote', remote.name);
    for (const [setting, list] of [['url', remote.fetch], ['pushurl', remote.push]]) {
      add(setting, ''); // Clear the inherited URL list.
      for (const url of chosenURLs(remote, list)) {
        add(setting, refused ? url : alias(url));
        if (!refused) targets.add(url);
      }
    }
  }
  for (const url of targets) {
    section('url', url);
    add('insteadOf', alias(url));
    for (const target of [url, url.slice(0, -4)]) {
      section('http', target);
      add('proactiveAuth', 'basic'); // A helper credential takes precedence over libcurl netrc.
      section('credential', target);
      add('useHttpPath', 'true');
      add('helper', '');
      const app = appByURL.get(url);
      add('helper', `!${shellQuote(join(binaries, 'agent-credentials-broker'))} credential${app ? ` --github-app ${shellQuote(app)} default` : ''}`);
    }
  }
  const key = refused ? join(root, 'routes/default/refused.pub') : [...keys][0];
  const bot = !refused && remotes[0].fetch[0].commitIdentity;
  if (bot) {
    section('commit'); add('gpgSign', 'false');
    section('tag'); add('gpgSign', 'false');
    section('user'); add('name', bot.name); add('email', bot.email);
  } else if (key) {
    section('commit'); add('gpgSign', 'true');
    section('gpg'); add('format', 'ssh');
    section('gpg', 'ssh'); add('program', join(binaries, 'broker-ssh-keygen'));
    section('user'); add('signingKey', key);
  }
  const content = lines.join('\n') + '\n';
  const { lines: publicLines, publicReads } = publicFetchConfig(candidates, githubRoutes, refused, resolveTarget, alias, binaries);
  const shellContent = publicLines.length ? `[include]\n\tpath = ${quote(routePaths(root, common).route)}\n${publicLines.join('\n')}\n` : undefined;
  writeFileSync(out, content, { mode: 0o600 });
  // Git 2.46 added both http.proactiveAuth and the empty-value reset of a
  // remote's URL list, so this one key proves both.
  try {
    const keys = await runGit(selected.path, cwd, env, 'help', '--config');
    if (!keys.includes('\nhttp.proactiveAuth\n')) return { kind: 'unsupported-git' };
  } catch {
    return { kind: 'unsupported-git' };
  }
  const summaries = remotes.map(({ name, fetch, push }) => ({
    name, targets: [...new Map([...fetch, ...push].map(({ url, route, key, commitIdentity, overrides }) =>
      [`${url} ${route}`, { url, route, signing: key !== '' && !commitIdentity, commitIdentity, overrides }])).values()],
  }));
  if (!refused) {
    const gistGitCredential = remotes.some(({ fetch, push }) => [...fetch, ...push].some(target => target.gistGitCredential));
    return { kind: 'routed', content, shellContent, remotes: summaries, gistGitCredential, publicReads };
  }
  const details = summaries.map(({ name, targets }) =>
    `${JSON.stringify(name)} (${[...new Set(targets.map(({ route, signing, commitIdentity }) => route + (commitIdentity ? ': unsigned bot' : signing ? '' : ': no signer')))].join(', ')})`);
  return { kind: 'refused', content, shellContent, publicReads, remotes: summaries, reason: `different signers: ${details.join(', ')}` };
}

export async function buildRoute(cwd, root, expected, buildID, binaries, env, path) {
  const common = await commonDir(cwd, env);
  if (common !== expected) throw Error('Git checkout changed before routing');
  const paths = routePaths(root, common);
  if (existsSync(paths.exclude)) return;
  const selected = resolveGit(cwd, path);
  // Snapshot the sources before reading the remote URLs. --name-only avoids
  // reading configuration values; keep only the paths that Git consulted.
  const entries = (await git(cwd, env, 'config', '--null', '--show-origin', '--name-only', '--list')).split('\0');
  const files = new Set();
  for (let i = 0; i + 1 < entries.length; i += 2) {
    if (entries[i].startsWith('file:')) files.add(resolve(cwd, entries[i].slice(5)));
  }
  const configFiles = [...files];
  const before = inputs(root, common, buildID, selected, env, configFiles);
  mkdirSync(paths.root, { mode: 0o700, recursive: true });
  const temp = mkdtempSync(join(paths.root, '.build-'));
  const out = join(temp, 'route');
  try {
    const { content, shellContent, invalid, ...result } = await generate(cwd, { root, binaries, env, common, out, selected });
    // Keep any saved route while config.json is being fixed.
    if (invalid && readResult(paths.result)) return;
    if (existsSync(paths.exclude)) return;
    const staged = join(temp, 'result');
    writeFileSync(staged, JSON.stringify({ version: format, inputs: before, configFiles, ...result }), { mode: 0o600 });
    if (content !== undefined) renameSync(out, paths.route);
    if (shellContent || existsSync(paths.shell)) {
      const shell = join(temp, 'shell');
      writeFileSync(shell, shellContent ?? `[include]\n\tpath = ${quote(paths.route)}\n`, { mode: 0o600 });
      renameSync(shell, paths.shell);
    }
    renameSync(staged, paths.result);
  } finally { rmSync(temp, { recursive: true, force: true }); }
}

export async function routeCommand(mode, cwd, { root = state, binaries = bin, env = process.env } = {}) {
  if (!['exclude', 'include', 'show'].includes(mode) || !cwd)
    throw Error('Expected exclude CHECKOUT, include CHECKOUT, or show CHECKOUT');
  const selected = resolveGit(cwd, env.PATH);
  env = cleanGitEnv(env, { useCheckoutOverride: false });
  const common = await commonDir(cwd, env), paths = routePaths(root, common);
  if (mode === 'exclude') {
    mkdirSync(paths.root, { mode: 0o700, recursive: true });
    writeFileSync(paths.exclude, '', { mode: 0o600 });
  } else if (mode === 'include') {
    rmSync(paths.exclude, { force: true });
  } else if (existsSync(paths.exclude)) {
    return 'excluded';
  } else {
    const temp = mkdtempSync(join(tmpdir(), 'agent-credentials-broker-route-show-'));
    try {
      const result = await generate(cwd, { root, binaries, env, common, out: join(temp, 'route'), selected });
      if (result.kind === 'unsupported-git') throw Error(unsupportedGit);
      if (result.kind === 'none') return `not routed: ${result.reason}`;
      if (result.kind === 'refused') return `refused: ${result.reason}`;
      return ['routed', ...result.remotes.flatMap(({ name, targets }) => targets.map(({ url, route, signing, commitIdentity, overrides }) =>
        `${JSON.stringify(name)}: ${url} — ${route}${overrides?.length ? ` (overrides ${overrides.join(', ')})` : ''}` +
         (commitIdentity ? ` (unsigned as ${commitIdentity.name} <${commitIdentity.email}>)` : signing ? '' : ' (no signer)'))),
        ...result.publicReads.map(({ name, repo, route, pushRefused }) =>
          `${JSON.stringify(name)}: https://github.com/${repo}.git — public fetch: ${route ?? 'refused (ambiguous GitHub route)'}${pushRefused ? '; credential-bearing implicit push refused' : ''}`)].join('\n');
    } finally { rmSync(temp, { recursive: true, force: true }); }
  }
}

if (isEntry(import.meta.url)) {
  const [mode, ...args] = process.argv.slice(2);
  try {
    if (args.length !== 1) throw Error('Expected exclude CHECKOUT, include CHECKOUT, or show CHECKOUT');
    const output = await routeCommand(mode, args[0]);
    if (output) console.log(output);
  } catch (err) {
    console.error(err.status === undefined && !err.code ? err.message : 'Git did not confirm the checkout route');
    process.exitCode = 1;
  }
}
import { execFile } from 'node:child_process';

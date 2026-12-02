import { execFile } from 'node:child_process';
import { createHash } from 'node:crypto';
import { accessSync, constants, existsSync, readFileSync, realpathSync, statSync } from 'node:fs';
import { homedir } from 'node:os';
import { basename, dirname, isAbsolute, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { routeBin, state } from './paths.js';
export const exec = (file, args, options) => new Promise((resolve, reject) =>
  execFile(file, args, options, (err, stdout) => err ? reject(err) : resolve(stdout)));
const git = '/usr/bin/git';
const entry = fileURLToPath(import.meta.url);
export const format = 2;
export const unsupportedGit = 'agent-credentials-broker: cannot select supported Git. Put Git 2.46 or newer on PATH and start a new shell.';
const hash = value => createHash('sha256').update(value).digest('hex');
const configEnv = ['GIT_CONFIG_GLOBAL', 'GIT_CONFIG_SYSTEM', 'GIT_CONFIG_NOSYSTEM', 'XDG_CONFIG_HOME'];
const checkoutEnv = ['GIT_DIR', 'GIT_WORK_TREE', 'GIT_COMMON_DIR'];
export const hasGitOverride = env => checkoutEnv.some(key => env[key] !== undefined);
export const cleanGitEnv = (env, { useCheckoutOverride = true } = {}) => Object.fromEntries([
  ['HOME', env.HOME ?? homedir()], ['PATH', '/usr/bin:/bin'],
  ...[...configEnv, ...(useCheckoutOverride ? checkoutEnv : [])]
    .filter(key => env[key] !== undefined).map(key => [key, env[key]]),
]);

export const commonDirArgs = env => ['rev-parse', '--path-format=absolute',
  hasGitOverride(env) ? '--is-bare-repository' : '--is-inside-work-tree', '--git-common-dir'];
export function commonFromGit(stdout, env) {
  const prefix = hasGitOverride(env) ? 'false\n' : 'true\n';
  if (stdout.startsWith(prefix)) return realpathSync(stdout.slice(prefix.length, -1));
}

export function routePaths(state, common) {
  const root = join(state, 'routes/default'), key = hash(common);
  return { root, result: join(root, `${key}.json`), exclude: join(root, `${key}.exclude`),
    route: join(root, `${key}.gitconfig`), shell: join(root, `${key}.shell.gitconfig`) };
}

function stamp(file) {
  try {
    const { dev, ino, size, mtimeNs } = statSync(file, { bigint: true });
    return `${dev}:${ino}:${size}:${mtimeNs}`;
  } catch { return null; }
}

export function resolveGit(cwd, path = '/usr/bin:/bin') {
  for (const dir of path.split(':')) {
    const file = (dir.endsWith('/') ? dir : dir + '/') + 'git';
    const absolute = resolve(cwd, dir, 'git');
    try {
      const info = statSync(absolute, { bigint: true });
      if (!info.isFile()) continue;
      accessSync(absolute, constants.X_OK);
      // Provider CLIs use Go's LookPath, which does not trust relative entries.
      return isAbsolute(dir) ? { path: file, stamp: `${info.dev}:${info.ino}:${info.size}:${info.mtimeNs}` } : null;
    } catch { /* Try the next PATH entry. */ }
  }
  return null;
}

export function inputs(state, common, build, git, env, sources = []) {
  // Include standard locations even when they do not exist yet. A new
  // config can introduce a rewrite where a previous shell saw none.
  const files = new Set(sources);
  if (!env.GIT_CONFIG_NOSYSTEM) files.add(env.GIT_CONFIG_SYSTEM ?? '/etc/gitconfig');
  if (env.GIT_CONFIG_GLOBAL) files.add(env.GIT_CONFIG_GLOBAL);
  else {
    files.add(join(env.HOME, '.gitconfig'));
    files.add(join(env.XDG_CONFIG_HOME ?? join(env.HOME, '.config'), 'git/config'));
  }
  return [build, stamp(join(state, 'config.json')), stamp(join(common, 'config')), git,
    configEnv.map(key => env[key] ?? null), [...files].map(file => [file, stamp(file)])];
}

export function readResult(file) {
  try {
    const saved = JSON.parse(readFileSync(file, 'utf8'));
    if (saved.version === format && ['routed', 'refused', 'none', 'unsupported-git'].includes(saved.kind))
      return saved;
  } catch { /* No readable, compatible result. */ }
}

function walkCommon(cwd) {
  try {
    const start = realpathSync(cwd);
    let dir = start;
    for (;;) {
      const dot = join(dir, '.git');
      let info;
      try { info = statSync(dot); } catch (err) { if (err.code !== 'ENOENT') return; }
      if (info) {
        if (info.isDirectory()) {
          const common = realpathSync(dot);
          if (start === common || start.startsWith(common + '/')) return;
          return statSync(join(common, 'HEAD')).isFile() ? common : undefined;
        }
        if (!info.isFile()) return;
        const match = /^gitdir: ([^\r\n]+)\r?\n?$/.exec(readFileSync(dot, 'utf8'));
        if (!match) return;
        const gitDir = realpathSync(resolve(dir, match[1]));
        if (!statSync(join(gitDir, 'HEAD')).isFile()) return;
        let common;
        try { common = readFileSync(join(gitDir, 'commondir'), 'utf8').replace(/\r?\n$/, ''); }
        catch (err) { if (err.code !== 'ENOENT') return; }
        return realpathSync(common === undefined ? gitDir : resolve(gitDir, common));
      }
      const parent = dirname(dir);
      if (parent === dir) return;
      dir = parent;
    }
  } catch { /* No readable Git directory. */ }
}

function applyRoute(env, common, file, binaries, gistGitCredential) {
  // Git reevaluates both conditions for its actual target, including git -C.
  let n = Number(env.GIT_CONFIG_COUNT ?? 0);
  if (!Number.isSafeInteger(n) || n < 0) throw Error('Invalid inherited Git config count');
  const add = (key, value) => {
    if (Array.from({ length: n }, (_, i) => env[`GIT_CONFIG_KEY_${i}`] === key && env[`GIT_CONFIG_VALUE_${i}`] === value).some(Boolean)) return;
    env[`GIT_CONFIG_KEY_${n}`] = key;
    env[`GIT_CONFIG_VALUE_${n++}`] = value;
  };
  const literal = common.replace(/[*?\[\\]/g, c => '\\' + c);
  for (const condition of [literal, literal + '/worktrees/*']) {
    add(`includeIf.gitdir:${condition}.path`, file);
  }
  // The gist helper is selected by the caller in a separate Git directory.
  if (gistGitCredential === true) add('http.https://gist.github.com/.proactiveAuth', 'basic');
  env.GIT_CONFIG_COUNT = String(n);
  env.PATH = [binaries, ...(env.PATH ?? '/usr/bin:/bin').split(':').filter(p => p !== binaries)].join(':');
}

const pluginBuild = `${entry}:${stamp(entry)}`;
function buildID(binaries) {
  return `${pluginBuild}:${binaries}:${stamp(join(binaries, 'checkout-route.mjs'))}:${stamp(join(binaries, 'agent-credentials-broker'))}`;
}

// A cache miss needs the installed generator, not a module that Bun may
// have cached at this path. A fresh process also works with older builds.
const buildRouteScript = `
  import { pathToFileURL } from 'node:url';
  const [, , tool, cwd, root, common, build, binaries, gitPath] = process.argv;
  const { buildRoute } = await import(pathToFileURL(tool).href);
  await buildRoute(cwd, root, common, build, binaries, { ...process.env, PATH: '/usr/bin:/bin' }, gitPath);
`;

const posixShells = new Set(['sh', 'bash', 'zsh', 'dash', 'ksh']);
const quoteShell = text => `'${text.replaceAll("'", "'\\''")}'`;
const routeFailed = 'agent-credentials-broker: could not build the checkout route.';

// The guard must run in the command's own shell, after startup files, so the
// command sources it. Dash ignores arguments to `.`, so the values travel in
// the environment. Bash and zsh return from a missing file; the others exit.
function providerPrefix(env, binaries, gitPath) {
  const guard = join(binaries, 'routed-shell.sh');
  if (!existsSync(guard)) throw Error(routeFailed);
  env.AGENT_CREDENTIALS_BROKER_BIN = binaries;
  env.AGENT_CREDENTIALS_BROKER_GIT = gitPath;
  return `. ${quoteShell(guard)} || exit 64\n`;
}

export async function routeShell(event, { root = state, binaries = routeBin } = {}) {
  const { cwd, env, shell, command } = event;
  const gitEnv = cleanGitEnv(env);
  let common;
  if (hasGitOverride(gitEnv)) {
    try {
      common = commonFromGit(await exec(git, commonDirArgs(gitEnv), { cwd, env: gitEnv, timeout: 3000 }), gitEnv);
    } catch { return; }
  } else {
    common = walkCommon(cwd);
  }
  if (!common) return;
  const paths = routePaths(root, common);
  if (existsSync(paths.exclude)) return;
  const build = buildID(binaries);
  // The prefix changes lookup for the CLI wrappers, not for Git. Resolve the
  // effective PATH anyway so a stale broker Git link cannot pass the check.
  const gitPath = [binaries, env.PATH ?? '/usr/bin:/bin'].join(':');
  const selected = resolveGit(cwd, gitPath);
  let saved = readResult(paths.result);
  const current = inputs(root, common, build, selected, gitEnv, saved?.configFiles);
  if (JSON.stringify(saved?.inputs) !== JSON.stringify(current) ||
      ['routed', 'refused'].includes(saved?.kind) && (!existsSync(paths.route) || saved.publicReads?.length && !existsSync(paths.shell))) {
    try {
      // OpenCode embeds Bun, so its process.execPath is not a JS runner.
      const node = process.versions.bun ? 'node' : process.execPath;
      await exec(node, ['--input-type=module', '-e', buildRouteScript, '--', 'build-route',
        join(binaries, 'checkout-route.mjs'), cwd, root, common, build, binaries, gitPath], {
        env: { ...gitEnv, PATH: [process.env.PATH, '/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin'].filter(Boolean).join(':') },
        timeout: 10000,
      });
    } catch {
      throw Error(routeFailed);
    }
    if (existsSync(paths.exclude)) return;
    saved = readResult(paths.result);
  }
  if (saved?.kind === 'unsupported-git') throw Error(unsupportedGit);
  if (['routed', 'refused'].includes(saved?.kind)) {
    if (!selected || JSON.stringify(saved.inputs[3]) !== JSON.stringify(selected)) throw Error(unsupportedGit);
    const include = saved.publicReads?.length ? paths.shell : paths.route;
    if (include === paths.shell) env.AGENT_CREDENTIALS_BROKER_SHELL_INCLUDE = include;
    applyRoute(env, common, include, binaries, saved.gistGitCredential);
    if (saved.kind === 'refused') env.AGENT_CREDENTIALS_BROKER_REFUSED_REMOTES = JSON.stringify(saved.remotes);
    if (typeof command === 'string' && typeof shell === 'string' && posixShells.has(basename(shell))) {
      event.command = providerPrefix(env, binaries, selected.path) + command;
    }
  }
}

export default { id: 'agent-credentials-broker-shell', async setup(ctx) {
  await ctx.shell.hook('create.before', event => routeShell(event));
} };

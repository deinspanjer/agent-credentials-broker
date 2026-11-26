// Run with Node. Only the fixture extension and fixture Git repositories are used.
import assert from 'node:assert/strict';
import childProcess from 'node:child_process';
import { createHash } from 'node:crypto';
import { cpSync, existsSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { syncBuiltinESMExports } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const project = fileURLToPath(new URL('..', import.meta.url));
const temp = realpathSync(mkdtempSync(join(tmpdir(), 'agent-credentials-broker-measure-route-')));
const home = join(temp, 'home'), extension = join(temp, 'extension');
const routes = join(home, '.local/state/agent-credentials-broker/routes');
const normal = { HOME: home, PATH: '/usr/bin:/bin', GIT_CONFIG_NOSYSTEM: '1' };
const git = (cwd, ...args) => childProcess.execFileSync('/usr/bin/git', args, { cwd, env: normal, encoding: 'utf8' }).trimEnd();
const stateKey = cwd => createHash('sha256').update(realpathSync(git(cwd, 'rev-parse', '--git-common-dir').replace(/^\.git$/, join(cwd, '.git')))).digest('hex');
// A miss launches a fresh Node generator and waits for its local Git and Go checks.
const firstShellBudgetMs = 1000;
const coldBuilds = new Set(['unrouted', 'routed', 'refused']);
const originalHome = process.env.HOME;
try {
  mkdirSync(routes, { recursive: true });
  mkdirSync(join(extension, 'bin'), { recursive: true });
  cpSync(join(project, 'package.json'), join(extension, 'package.json'));
  cpSync(join(project, 'plugin'), join(extension, 'plugin'), { recursive: true });
  const [, , check, binaries] = process.argv;
  assert.ok(check === '--check' && binaries, 'Pass the scratch build directory after --check');
  for (const name of ['checkout-route.mjs', 'agent-credentials-broker', 'git-remote-agent-credentials-broker-refused', 'gh', 'bkt'])
    symlinkSync(join(binaries, name), join(extension, 'bin', name));
  const cfg = readFileSync(join(project, 'testdata/work/config.json'));
  writeFileSync(join(routes, '../config.json'), cfg);
  const outside = join(temp, 'outside');
  mkdirSync(outside);
  const make = (name, url) => {
    const cwd = join(temp, name);
    mkdirSync(cwd);
    git(cwd, 'init', '-q');
    git(cwd, 'remote', 'add', 'origin', url);
    return cwd;
  };
  const work = 'git@ssh.bitbucket.org:WORKSPACE/repo.git';
  const personal = 'git@github.com:owner/repo.git';
  const none = make('unrouted', 'git@github.com:ungranted/repo.git');
  const routed = make('routed', work);
  const refused = make('refused', personal);
  const excluded = make('excluded', work);
  git(refused, 'remote', 'add', 'work', work);
  git(routed, '-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.com', 'commit', '-qm', 'fixture', '--allow-empty');
  const linked = join(temp, 'linked');
  git(routed, 'worktree', 'add', '-q', '--detach', linked);
  const routedKey = stateKey(routed);
  mkdirSync(join(routes, 'default'));
  writeFileSync(join(routes, 'default', stateKey(excluded) + '.exclude'), '');

  let started = 0;
  // The hook's direct subprocesses, not Git subprocesses inside the generator.
  for (const name of ['execFile', 'execFileSync', 'exec', 'execSync', 'spawn', 'spawnSync', 'fork']) {
    const original = childProcess[name];
    childProcess[name] = function (...args) { started++; return original.apply(this, args); };
  }
  syncBuiltinESMExports();
  process.env.HOME = home;
  const { default: plugin } = await import(pathToFileURL(join(extension, 'plugin/index.js')).href);
  let handler;
  await plugin.setup({ shell: { hook(name, fn) { assert.equal(name, 'create.before'); handler = fn; } } });
  const failures = [];
  for (const [name, cwd, route] of [
    ['outside', outside, false], ['unrouted', none, false], ['routed', routed, true],
    ['linked', linked, true], ['refused', refused, true], ['excluded', excluded, false],
  ]) {
    started = 0;
    const run = async () => {
      const env = { ...normal };
      const event = { cwd, env, shell: '/bin/zsh', command: 'gh pr list' };
      const before = performance.now();
      await handler(event);
      const elapsed = performance.now() - before;
      assert.equal(env.PATH.startsWith(join(extension, 'bin') + ':'), route, name);
      if (route) {
        assert.ok(event.command.startsWith('unset -f gh bkt 2>/dev/null || :\n'), name);
        assert.ok(event.command.endsWith('\ngh pr list'), name);
      } else {
        assert.equal(event.command, 'gh pr list', name);
      }
      return elapsed;
    };
    const first = await run(), firstChildren = started;
    started = 0;
    const samples = [];
    for (let i = 0; i < 500; i++) samples.push(await run());
    samples.sort((a, b) => a - b);
    const p50 = samples[249], p95 = samples[474];
    console.log(`${name}: n=500 p50=${p50.toFixed(3)}ms p95=${p95.toFixed(3)}ms children=${started} first=${first.toFixed(3)}ms firstChildren=${firstChildren}`);
    if (p95 > 2 || started !== 0) failures.push(`${name} warm budget`);
    if (first > firstShellBudgetMs) failures.push(`${name} first shell budget`);
    if (firstChildren !== (coldBuilds.has(name) ? 1 : 0)) failures.push(`${name} first shell subprocess count`);
  }
  assert.ok(existsSync(join(routes, 'default', routedKey + '.json')), 'the routed case must publish a result');
  assert.deepEqual(failures, []);
} finally {
  if (originalHome === undefined) delete process.env.HOME;
  else process.env.HOME = originalHome;
  rmSync(temp, { recursive: true, force: true });
}

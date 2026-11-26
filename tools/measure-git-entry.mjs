// Compare ordinary routed Git and the private gh child shim against direct Git.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { cpSync, existsSync, mkdirSync, mkdtempSync, realpathSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

assert.equal(process.argv.length, 3, 'Pass the scratch build directory');
const binaries = realpathSync(process.argv[2]);
const temp = realpathSync(mkdtempSync(join(tmpdir(), 'broker-git-entry-')));
const home = join(temp, 'home');
const extension = join(temp, 'extension');
const normal = { HOME: home, PATH: '/usr/bin:/bin', GIT_CONFIG_NOSYSTEM: '1' };
const originalHome = process.env.HOME;
const direct = '/usr/bin/git';
function run(file, args, cwd, env = normal) {
  const result = spawnSync(file, args, { cwd, env, encoding: 'utf8', timeout: 5000 });
  assert.equal(result.status, 0, result.stderr || String(result.error));
  return result.stdout;
}
const git = (cwd, ...args) => run(direct, args, cwd);
const sample = (file, args, dir, env) => {
  const start = performance.now();
  run(file, args, dir, env);
  return performance.now() - start;
};
const summarize = values => {
  values.sort((a, b) => a - b);
  return [0.5, 0.95].map(q => values[Math.ceil(values.length * q) - 1].toFixed(2)).join('/');
};

try {
  const state = join(home, '.local/state/agent-credentials-broker');
  mkdirSync(state, { recursive: true });
  mkdirSync(extension);
  symlinkSync(binaries, join(extension, 'bin'));
  cpSync(fileURLToPath(new URL('../plugin', import.meta.url)), join(extension, 'plugin'), { recursive: true });
  cpSync(new URL('../package.json', import.meta.url), join(extension, 'package.json'));
  cpSync(new URL('../testdata/work/config.json', import.meta.url), join(state, 'config.json'));
  process.env.HOME = home;
  const { default: plugin } = await import(pathToFileURL(join(extension, 'plugin/index.js')).href);
  let hook;
  await plugin.setup({ shell: { hook(_name, handler) { hook = handler; } } });
  const make = (name, remote) => {
    const repo = join(temp, name);
    mkdirSync(repo);
    git(repo, 'init', '-qb', 'main');
    writeFileSync(join(repo, 'fixture'), 'ordinary Git invocation\n');
    git(repo, 'add', 'fixture');
    git(repo, '-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.org', 'commit', '-qm', 'fixture');
    git(repo, 'remote', 'add', 'origin', remote);
    return repo;
  };
  const routed = make('routed', 'git@github.com:owner/repo.git');
  const other = make('unrouted', 'git@github.com:outside/repo.git');
  const route = async cwd => {
    const e = { cwd, env: { ...normal } };
    await hook(e);
    return e.env;
  };
  const env = await route(routed);
  const unrouted = await route(other);
  assert.equal(unrouted.PATH, normal.PATH);
  assert.notEqual(env.PATH, normal.PATH);
  assert.ok(!existsSync(join(binaries, 'git')));

  const ghEnv = { ...env, PATH: join(binaries, 'gh-git') + ':' + env.PATH, AGENT_CREDENTIALS_BROKER_GH_GIT: direct,
    AGENT_CREDENTIALS_BROKER_GIT_HELPER: `!'${join(binaries, 'agent-credentials-broker')}' credential` };
  const ghFlags = ['-c', 'credential.helper=', '-c', 'credential.helper=!"fixture-gh" auth git-credential'];
  for (const [label, dir, environment, prefix] of [
    ['routed', routed, env, []],
    ['unrouted', other, unrouted, []],
    ['gh child', routed, ghEnv, ghFlags],
  ]) {
    for (const args of [['status'], ['log', '-1']]) {
      const childArgs = [...prefix, ...args];
      const directArgs = label === 'gh child' ? ['-c', 'credential.helper=',
        '-c', `credential.helper=${ghEnv.AGENT_CREDENTIALS_BROKER_GIT_HELPER}`, '-c', 'credential.useHttpPath=true', ...args] : args;
      assert.equal(run('git', childArgs, dir, environment), run(direct, directArgs, dir, environment));
      for (let i = 0; i < 5; i++) {
        sample(direct, directArgs, dir, environment);
        sample('git', childArgs, dir, environment);
      }
      const base = [], routedPath = [], delta = [];
      for (let i = 0; i < 80; i++) {
        const directSample = () => sample(direct, directArgs, dir, environment);
        const pathSample = () => sample('git', childArgs, dir, environment);
        let a, b;
        if (i % 2 === 0) { a = directSample(); b = pathSample(); }
        else { b = pathSample(); a = directSample(); }
        base.push(a);
        routedPath.push(b);
        delta.push(b - a);
      }
      console.log(`${label} | git ${args.join(' ')} | n=${base.length} | direct ${summarize(base)} ms | entry ${summarize(routedPath)} ms | paired overhead ${summarize(delta)} ms (p50/p95)`);
    }
  }
} finally {
  if (originalHome === undefined) delete process.env.HOME;
  else process.env.HOME = originalHome;
  rmSync(temp, { recursive: true, force: true });
}

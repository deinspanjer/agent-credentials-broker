import { test } from 'bun:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, realpathSync, renameSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { routePaths, routeShell } from '../plugin/index.js';

test('the same Bun hook uses the replacement packaged route generator', async () => {
  const temp = realpathSync(mkdtempSync(join(tmpdir(), 'agent-credentials-broker-route-rebuild-')));
  try {
    const home = join(temp, 'home'), cwd = join(temp, 'checkout'), root = join(temp, 'state');
    const binaries = join(temp, 'installed'), output = process.env.BROKER_TEST_BIN || join(temp, 'output');
    for (const dir of [home, cwd, root, binaries]) mkdirSync(dir);
    if (!process.env.BROKER_TEST_BIN) {
      const env = { ...process.env };
      delete env.BROKER_SIGNING_IDENTITY;
      delete env.BROKER_PROVISIONING_PROFILE;
      execFileSync(process.execPath, ['run', 'build', '--', '--out', output], { env });
    }
    const bot = { name: 'Fixture App[bot]', email: 'fixture-app@example.org' };
    const config = JSON.parse(readFileSync(new URL('../testdata/github-app/config.json', import.meta.url)));
    config.githubApps.bot.commitIdentity = bot;
    writeFileSync(join(root, 'config.json'), JSON.stringify(config));
    const normal = { HOME: home, PATH: '/usr/bin:/bin', GIT_CONFIG_NOSYSTEM: '1' };
    const git = (env, ...args) => execFileSync('/usr/bin/git', args, { cwd, env, encoding: 'utf8' }).trimEnd();
    git(normal, 'init', '-q');
    git(normal, 'remote', 'add', 'origin', 'git@github.com:EXAMPLE-ORG/REPO.git');
    const entry = join(binaries, 'agent-credentials-broker');
    // Compile a previous builder that ignored the App identity.
    const source = join(import.meta.dir, '..', 'route_config.go');
    const old = join(temp, 'old.go'), overlay = join(temp, 'overlay.json');
    writeFileSync(old, readFileSync(source, 'utf8').replace('Commit: &r.Commit,', ''));
    writeFileSync(overlay, JSON.stringify({ Replace: { [source]: old } }));
    // The predecessor is executed, never debugged. Skip linking its debug info.
    execFileSync('go', ['build', '-ldflags=-s', '-overlay', overlay, '-o', entry, '.']);
    const paths = routePaths(root, join(cwd, '.git'));
    const shell = async () => {
      const env = { ...normal };
      await routeShell({ cwd, env }, { root, binaries });
      return { env, saved: JSON.parse(readFileSync(paths.result, 'utf8')) };
    };
    const first = await shell();
    assert.equal(git(first.env, 'config', '--get', 'commit.gpgSign'), 'true');
    assert.equal(first.saved.remotes[0].targets[0].signing, true);

    // Publish at the same path with rename, like tools/build.mjs. Do not
    // change the hook, checkout, config, or process between calls.
    symlinkSync(join(output, 'agent-credentials-broker'), entry + '.next');
    renameSync(entry + '.next', entry);
    const next = await shell();
    assert.notDeepEqual(next.saved.inputs, first.saved.inputs, 'replacement must invalidate the cached route');
    assert.equal(git(next.env, 'config', '--get', 'commit.gpgSign'), 'false', 'replacement tool must disable signing');
    assert.equal(git(next.env, 'config', '--get', 'user.name'), bot.name);
    assert.equal(git(next.env, 'config', '--get', 'user.email'), bot.email);
    assert.match(git(next.env, 'config', '--get', 'credential.https://github.com/EXAMPLE-ORG/REPO.git.helper'),
      /credential --github-app 'bot' default$/);
    assert.deepEqual(next.saved.remotes[0].targets[0].commitIdentity, bot);
    assert.equal(next.saved.remotes[0].targets[0].signing, false);
  } finally {
    rmSync(temp, { recursive: true, force: true });
  }
}, 30_000);

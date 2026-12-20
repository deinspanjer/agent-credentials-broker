// Run the installed hook against a disposable checkout in each host.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, writeFileSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';

const [home, current] = process.argv.slice(2);
const { default: plugin } = await import(pathToFileURL(join(current, 'plugin/index.js')).href);
let hook;
await plugin.setup({ shell: { hook(name, handler) {
  assert.equal(name, 'create.before');
  hook = handler;
} } });
const cwd = join(home, 'repo'), root = join(home, '.local/state/agent-credentials-broker');
mkdirSync(root, { recursive: true });
mkdirSync(cwd);
writeFileSync(join(root, 'config.json'), readFileSync(new URL('../testdata/work/config.json', import.meta.url)));
writeFileSync(join(home, 'node'), `#!/bin/sh\ntouch '${home}/called'\nexit 1\n`, { mode: 0o700 });
const env = { HOME: home, PATH: `${home}:/usr/bin:/bin`, GIT_CONFIG_NOSYSTEM: '1' };
const run = (env, file, ...args) => execFileSync(file, args, { cwd, env, encoding: 'utf8' }).trimEnd();
run(env, 'git', 'init', '-q');
run(env, 'git', 'remote', 'add', 'origin', 'git@github.com:owner/repo.git');
async function shell() {
  const event = { cwd, command: 'pwd', shell: '/bin/sh', env: { ...env } };
  await hook(event);
  assert.equal(event.env.AGENT_CREDENTIALS_BROKER_BIN, join(current, 'bin'));
  assert.match(event.command, /routed-shell\.sh/);
  assert.equal(run(event.env, event.shell, '-c', event.command), cwd);
  assert.equal(run(event.env, 'git', 'remote', 'get-url', 'origin'), 'https://github.com/owner/repo.git');
}
await shell();
assert.equal(existsSync(join(home, 'called')), false);
await shell();
run(env, 'git', 'remote', 'set-url', 'origin', 'git@github.com:other/repo.git');
const next = { cwd, command: 'pwd', shell: '/bin/sh', env: { ...env } };
await hook(next);
assert.equal(existsSync(join(home, 'called')), false);
assert.deepEqual(next.env, env);
assert.equal(next.command, 'pwd');

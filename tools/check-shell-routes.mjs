// Read effective routing without invoking credential helpers or contacting a provider.
import { execFileSync } from 'node:child_process';
import { copyFileSync, mkdirSync, mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { cleanGitEnv, routeShell } from '../plugin/index.js';
import { bin, state } from '../plugin/paths.js';

const args = process.argv.slice(2);
const binaries = args[0] === '--bin' ? resolve(args.splice(0, 2)[1]) : bin;
const [cwd, remote, ...other] = args;
if (!cwd || !remote) throw Error('Expected [--bin DIR] CHECKOUT REMOTE [OTHER_CHECKOUT ...]');
const home = mkdtempSync(join(tmpdir(), 'agent-credentials-broker-check-routes-'));
const root = join(home, '.local/state/agent-credentials-broker');
try {
  mkdirSync(root, { recursive: true, mode: 0o700 });
  copyFileSync(join(state, 'config.json'), join(root, 'config.json'));
  const normal = cleanGitEnv(process.env, { useCheckoutOverride: false });
  const git = (cwd, env, ...args) => execFileSync('/usr/bin/git', args, { cwd, env, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] }).trimEnd();
  const effective = (d, e) => git(d, e, 'config', '--get-regexp', '^(credential\\.|user\\.signingkey|gpg\\.|commit\\.gpgsign|remote\\.|url\\.)');
  const before = effective(cwd, normal);
  const active = { ...normal };
  await routeShell({ cwd, env: active }, { root, binaries });
  const push = git(cwd, active, 'remote', 'get-url', '--push', '--all', '--', remote).split('\n');
  if (active.PATH.split(':')[0] !== binaries || push.some(url => !/^https:\/\/(?:github\.com|bitbucket\.org)\/[^/]+\/[^/]+\.git$/.test(url)))
    throw Error('Routed remote did not use HTTPS');
  for (const d of other) {
    if (effective(d, active) !== effective(d, normal)) throw Error('The route changed another checkout');
  }
  execFileSync(join(binaries, 'agent-credentials-broker'), ['checkout-route', 'exclude', cwd], { env: { ...normal, HOME: home } });
  const after = { ...normal };
  await routeShell({ cwd, env: after }, { root, binaries });
  if (after.PATH !== normal.PATH || after.GIT_CONFIG_COUNT !== undefined || effective(cwd, after) !== before)
    throw Error('The exclusion did not restore the checkout configuration');
  console.log(`HTTPS route and exclusion confirmed; ${other.length} other checkout(s) unchanged.`);
} finally { rmSync(home, { recursive: true, force: true }); }

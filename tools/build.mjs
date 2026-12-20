import { spawnSync } from 'node:child_process';
import { copyFile, mkdir, mkdtemp, readFile, readlink, rename, rm, symlink, writeFile } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import { homedir } from 'node:os';
import { fileURLToPath } from 'node:url';
import { buildStatus, removeOldControls } from './build-status.mjs';

const root = fileURLToPath(new URL('..', import.meta.url));
const app = 'AgentCredentialsBroker.app';
const broker = 'agent-credentials-broker';
const appExecutable = `${app}/Contents/MacOS/${broker}`;
export const configApp = 'Agent Credentials Broker.app';
const configExecutable = 'agent-credentials-broker-config';
const commandNames = ['gh', 'bkt', 'gh-agent', 'broker-ssh-keygen', 'git-remote-agent-credentials-broker-refused'];
export const defaultPrefix = join(homedir(), '.local/opt/agent-credentials-broker');
const systemTools = { security: '/usr/bin/security', codesign: '/usr/bin/codesign' };

function run(command, args, { capture = false, cwd = root, env } = {}) {
  const result = spawnSync(command, args, { cwd, env, encoding: 'utf8', stdio: ['ignore', capture ? 'pipe' : 'inherit', 'inherit'] });
  if (result.status !== 0) throw new Error(`${command} failed`);
  return result.stdout;
}

const xmlText = value => value.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;');

async function writeTemplate(template, dest, values) {
  let text = await readFile(join(root, 'tools', template), 'utf8');
  for (const [key, value] of Object.entries(values)) text = text.replaceAll(`__${key}__`, xmlText(value));
  await writeFile(dest, text);
}

// Decode a copy of a provisioning profile, so the profile that is checked is
// the one that the bundle embeds, and check that it is a Developer ID profile
// for an explicit App ID of its team.
async function readProfile(stage, name, label, source, tools) {
  const copy = join(stage, `${name}.provisionprofile`);
  const decoded = join(stage, `${name}-profile.plist`);
  await copyFile(source, copy);
  await writeFile(decoded, run(tools.security, ['cms', '-D', '-i', copy], { capture: true }));
  const plist = (key) => run('/usr/libexec/PlistBuddy', ['-c', `Print :${key}`, decoded], { capture: true }).trim();
  const raw = (key, type) => run('/usr/bin/plutil', ['-extract', key, 'raw', '-expect', type, '-o', '-', decoded], { capture: true }).trim();
  const team = plist('TeamIdentifier:0');
  const application = plist('Entitlements:com.apple.application-identifier');
  const bundleID = application.slice(team.length + 1);
  if (!/^[A-Z0-9]{10}$/.test(team) || plist('Entitlements:com.apple.developer.team-identifier') !== team ||
      !application.startsWith(`${team}.`) || !/^[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+$/.test(bundleID)) {
    throw new Error(`The ${label} profile must authorize an explicit App ID for its team`);
  }
  const groups = plist('Entitlements:keychain-access-groups').split(/\r?\n/).map(line => line.trim());
  if (raw('ProvisionsAllDevices', 'bool') !== 'true' ||
      !(Date.parse(raw('ExpirationDate', 'date')) > Date.now())) {
    throw new Error(`The ${label} profile must be an unexpired Developer ID provisioning profile`);
  }
  const certificates = Array.from({ length: Number(raw('DeveloperCertificates', 'array')) },
    (_, i) => raw(`DeveloperCertificates.${i}`, 'data'));
  const authorizes = group => groups.includes(group) || groups.includes(`${team}.*`);
  return { copy, team, application, bundleID, authorizes, certificates };
}

// The broker's profile names the broker's App ID, whose ID is also its access
// group. The app's profile names BROKER_BUNDLE_ID.config of the same team and
// must authorize that same group, so the app saves items that the daemon reads.
async function readProfiles(stage, brokerSource, configSource, tools) {
  const brokerProfile = await readProfile(stage, 'broker', 'broker', brokerSource, tools);
  const group = brokerProfile.application;
  if (!brokerProfile.authorizes(group)) {
    throw new Error('The broker profile does not authorize the broker keychain access group');
  }
  const configProfile = await readProfile(stage, 'config', 'configuration app', configSource, tools);
  if (configProfile.team !== brokerProfile.team || configProfile.bundleID !== `${brokerProfile.bundleID}.config`) {
    throw new Error('The configuration app profile must be for the broker\'s App ID with .config added, in the same team');
  }
  if (!configProfile.authorizes(group)) {
    throw new Error('The configuration app profile does not authorize the broker keychain access group');
  }
  return { broker: brokerProfile, config: configProfile, group };
}

async function sign(stage, bundle, identity, profile, group, tools) {
  const entitlements = join(stage, `${profile.bundleID}.entitlements`);
  await copyFile(profile.copy, join(bundle, 'Contents/embedded.provisionprofile'));
  await writeTemplate('entitlements.plist', entitlements,
    { APPLICATION_ID: profile.application, TEAM_ID: profile.team, ACCESS_GROUP: group });
  run(tools.codesign, ['--force', '--sign', identity, '--entitlements', entitlements, bundle]);
  const requirement = `anchor apple generic and certificate leaf[field.1.2.840.113635.100.6.1.13] exists and certificate leaf[subject.OU] = "${profile.team}"`;
  run(tools.codesign, ['--verify', '--strict', '-R', `=${requirement}`, bundle]);
  const certPrefix = join(stage, `${profile.bundleID}-cert-`);
  run(tools.codesign, ['--display', `--extract-certificates=${certPrefix}`, bundle], { capture: true });
  if (!profile.certificates.includes((await readFile(`${certPrefix}0`)).toString('base64'))) {
    throw new Error('The signing identity is not in the provisioning profile');
  }
}

async function publishBundle(stage, out, name, signed) {
  // Rename the previous bundle aside so we can replace a nonempty directory.
  const destination = join(out, name);
  const previous = join(stage, `previous-${name}`);
  let saved = false;
  try {
    await rename(destination, previous);
    saved = true;
  } catch (error) {
    if (error.code !== 'ENOENT') throw error;
  }
  try {
    if (signed) await rename(join(stage, name), destination);
  } catch (error) {
    if (saved) await rename(previous, destination);
    throw error;
  }
}

// Build into output, or the checkout's bin/ and status/. With all signing
// variables set, the broker goes into its bundle and the configuration app is
// built for PREFIX, the installation that its launch agent and starter use.
// tools replaces the signing programs, for tests with fixture profiles.
export async function build(output, { prefix = defaultPrefix, tools = systemTools } = {}) {
  const identity = process.env.BROKER_SIGNING_IDENTITY;
  const profile = process.env.BROKER_PROVISIONING_PROFILE;
  const configProfile = process.env.BROKER_CONFIG_PROVISIONING_PROFILE;
  const set = [identity, profile, configProfile].filter(Boolean).length;
  if (set !== 0 && set !== 3) {
    throw new Error('Set BROKER_SIGNING_IDENTITY, BROKER_PROVISIONING_PROFILE, and BROKER_CONFIG_PROVISIONING_PROFILE, or none of them');
  }
  const signed = set === 3;
  const { version } = JSON.parse(await readFile(join(root, 'package.json'), 'utf8'));
  const out = output ? resolve(output) : join(root, 'bin');
  const status = output ? join(out, 'status') : join(root, 'status');
  await mkdir(dirname(out), { recursive: true });
  const stage = await mkdtemp(join(dirname(out), '.broker-build-'));
  try {
    const profiles = signed ? await readProfiles(stage, resolve(profile), resolve(configProfile), tools) : null;
    const executable = join(stage, signed ? appExecutable : broker);
    await mkdir(dirname(executable), { recursive: true });
    run('go', ['build', '-o', executable, '.']);
    if (signed) {
      const bundle = join(stage, app);
      await writeTemplate('Info.plist', join(bundle, 'Contents/Info.plist'), { BUNDLE_ID: profiles.broker.bundleID });
      await sign(stage, bundle, identity, profiles.broker, profiles.group, tools);
      await symlink(appExecutable, join(stage, broker));

      const config = join(stage, configApp);
      await mkdir(join(config, 'Contents/MacOS'), { recursive: true });
      run('go', ['build', '-tags=', '-o', join(config, 'Contents/MacOS', configExecutable), './cmd/config-app']);
      await writeTemplate('config-app-Info.plist', join(config, 'Contents/Info.plist'), {
        BUNDLE_ID: profiles.config.bundleID, VERSION: version, PREFIX: resolve(prefix), ACCESS_GROUP: profiles.group,
      });
      await sign(stage, config, identity, profiles.config, profiles.group, tools);
    }
    // Verify the new offline entry point with fixture config before publication.
    const fixture = join(stage, 'fixture');
    const state = join(fixture, '.local/state/agent-credentials-broker');
    await mkdir(state, { recursive: true, mode: 0o700 });
    await copyFile(join(root, 'testdata/work/config.json'), join(state, 'config.json'));
    const options = { capture: true, env: { HOME: fixture, PATH: '/usr/bin:/bin', GIT_CONFIG_NOSYSTEM: '1' }, cwd: fixture };
    run('/usr/bin/git', ['init', '-q'], options);
    run('/usr/bin/git', ['remote', 'add', 'origin', 'git@github.com:owner/repo.git'], options);
    options.env.PATH = process.env.PATH || '/usr/bin:/bin';
    if (!run(executable, ['checkout-route', 'show', fixture], options).startsWith('routed\n')) {
      throw new Error('Could not route the fixture checkout');
    }
    for (const name of commandNames) await symlink(broker, join(stage, name));
    // Bun stages native copies in both its temp and output directories.
    // Keep those directories distinct, and discard both after compilation.
    const compiler = join(stage, 'compiler');
    const compilerTemp = join(compiler, 'tmp');
    const recipient = join(compiler, 'keeper-recipient');
    await mkdir(compilerTemp, { recursive: true });
    run('bun', ['build', '--compile', join(root, 'service/keeper-recipient.cjs'), '--outfile', recipient],
      { cwd: compiler, env: { ...process.env, TMPDIR: compilerTemp } });
    await rename(recipient, join(stage, 'keeper-recipient'));
    await copyFile(join(root, 'plugin/routed-shell.sh'), join(stage, 'routed-shell.sh'));
    const statusStage = join(stage, 'status');
    await mkdir(statusStage);
    const controls = await buildStatus(statusStage);

    // Nothing in either destination changes before the full build verifies.
    await mkdir(out, { recursive: true });
    await mkdir(status, { recursive: true });
    if (signed) {
      await publishBundle(stage, out, app, true);
      await publishBundle(stage, out, configApp, true);
    }
    for (const name of [broker, ...commandNames, 'keeper-recipient', 'routed-shell.sh']) {
      await rename(join(stage, name), join(out, name));
    }
    await rm(join(out, 'checkout-route.mjs'), { force: true });
    // Remove the old shell-wide wrapper, but never remove a user-installed Git.
    const obsoleteGit = join(out, 'git');
    if (await readlink(obsoleteGit).catch(() => '') === broker) await rm(obsoleteGit);
    if (!signed) {
      await publishBundle(stage, out, app, false);
      await publishBundle(stage, out, configApp, false);
    }
    for (const name of [controls, 'index.html']) await rename(join(statusStage, name), join(status, name));
    await removeOldControls(status, controls);
  } finally {
    await rm(stage, { recursive: true, force: true });
  }
}

if (import.meta.main) {
  try {
    const args = process.argv.slice(2);
    if (args[0] === '--') args.shift();
    const options = {};
    while (args.length) {
      const [flag, value] = args.splice(0, 2);
      if (!['--out', '--prefix'].includes(flag) || !value || value.startsWith('--') || flag.slice(2) in options) {
        throw new Error('Usage: bun run build -- [--out DIR] [--prefix DIR]');
      }
      options[flag.slice(2)] = value;
    }
    await build(options.out, { prefix: options.prefix });
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
}

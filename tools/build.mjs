import { spawnSync } from 'node:child_process';
import { copyFile, mkdir, mkdtemp, readFile, readlink, rename, rm, symlink, writeFile } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import { homedir } from 'node:os';
import { fileURLToPath } from 'node:url';
import { buildStatus, removeOldControls } from './build-status.mjs';
import { buildConfig, removeOldConfig } from './build-config.mjs';

const root = fileURLToPath(new URL('..', import.meta.url));
const app = 'AgentCredentialsBroker.app';
const broker = 'agent-credentials-broker';
const appExecutable = `${app}/Contents/MacOS/${broker}`;
const commandNames = ['gh', 'bkt', 'gh-agent', 'broker-ssh-keygen', 'git-remote-agent-credentials-broker-refused'];

function run(command, args, { capture = false, cwd = root, env } = {}) {
  const result = spawnSync(command, args, { cwd, env, encoding: 'utf8', stdio: ['ignore', capture ? 'pipe' : 'inherit', 'inherit'] });
  if (result.status !== 0) throw new Error(`${command} failed`);
  return result.stdout;
}

async function sign(stage, identity, profile) {
  const bundle = join(stage, app);
  const embedded = join(bundle, 'Contents/embedded.provisionprofile');
  const decoded = join(stage, 'profile.plist');
  await copyFile(profile, embedded);
  await writeFile(decoded, run('/usr/bin/security', ['cms', '-D', '-i', embedded], { capture: true }));
  const plist = (key) => run('/usr/libexec/PlistBuddy', ['-c', `Print :${key}`, decoded], { capture: true }).trim();
  const raw = (key, type) => run('/usr/bin/plutil', ['-extract', key, 'raw', '-expect', type, '-o', '-', decoded], { capture: true }).trim();
  const team = plist('TeamIdentifier:0');
  const application = plist('Entitlements:com.apple.application-identifier');
  const bundleID = application.slice(team.length + 1);
  if (!/^[A-Z0-9]{10}$/.test(team) || plist('Entitlements:com.apple.developer.team-identifier') !== team ||
      !application.startsWith(`${team}.`) || !/^[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+$/.test(bundleID)) {
    throw new Error('The profile must authorize an explicit App ID for its team');
  }
  const groups = plist('Entitlements:keychain-access-groups').split(/\r?\n/).map(line => line.trim());
  if (!groups.includes(application) && !groups.includes(`${team}.*`)) {
    throw new Error('The profile does not authorize the broker keychain access group');
  }
  if (raw('ProvisionsAllDevices', 'bool') !== 'true' ||
      !(Date.parse(raw('ExpirationDate', 'date')) > Date.now())) {
    throw new Error('The profile must be an unexpired Developer ID provisioning profile');
  }
  const certificates = Array.from({ length: Number(raw('DeveloperCertificates', 'array')) },
    (_, i) => raw(`DeveloperCertificates.${i}`, 'data'));
  for (const [template, dest] of [
    ['Info.plist', join(bundle, 'Contents/Info.plist')],
    ['entitlements.plist', join(stage, 'entitlements.plist')],
  ]) {
    const text = await readFile(join(root, 'tools', template), 'utf8');
    await writeFile(dest, text.replaceAll('__TEAM_ID__', team).replaceAll('__BUNDLE_ID__', bundleID));
  }
  run('/usr/bin/codesign', ['--force', '--sign', identity, '--entitlements', join(stage, 'entitlements.plist'), bundle]);
  const requirement = `anchor apple generic and certificate leaf[field.1.2.840.113635.100.6.1.13] exists and certificate leaf[subject.OU] = "${team}"`;
  run('/usr/bin/codesign', ['--verify', '--strict', '-R', `=${requirement}`, bundle]);
  const certPrefix = join(stage, 'signing-cert-');
  run('/usr/bin/codesign', ['--display', `--extract-certificates=${certPrefix}`, bundle], { capture: true });
  if (!certificates.includes((await readFile(`${certPrefix}0`)).toString('base64'))) {
    throw new Error('The signing identity is not in the provisioning profile');
  }
}

async function publishBundle(stage, out, signed) {
  // Rename the previous bundle aside so we can replace a nonempty directory.
  const destination = join(out, app);
  const previous = join(stage, 'previous.app');
  let saved = false;
  try {
    await rename(destination, previous);
    saved = true;
  } catch (error) {
    if (error.code !== 'ENOENT') throw error;
  }
  try {
    if (signed) await rename(join(stage, app), destination);
  } catch (error) {
    if (saved) await rename(previous, destination);
    throw error;
  }
}

async function build(output) {
  const identity = process.env.BROKER_SIGNING_IDENTITY;
  const profile = process.env.BROKER_PROVISIONING_PROFILE;
  if (Boolean(identity) !== Boolean(profile)) {
    throw new Error('Set both BROKER_SIGNING_IDENTITY and BROKER_PROVISIONING_PROFILE, or neither');
  }
  const out = output ? resolve(output) : join(root, 'bin');
  const status = output ? join(out, 'status') : join(root, 'status');
  const panel = output ? join(out, 'panel') : join(root, 'panel');
  await mkdir(dirname(out), { recursive: true });
  const stage = await mkdtemp(join(dirname(out), '.broker-build-'));
  try {
    const executable = join(stage, identity ? appExecutable : broker);
    await mkdir(dirname(executable), { recursive: true });
    run('go', ['build', '-o', executable, '.']);
    if (identity) {
      await sign(stage, identity, resolve(profile));
      await symlink(appExecutable, join(stage, broker));
    }
    // Verify the new offline entry point with fixture config before publication.
    run(executable, ['shell-grants', join(root, 'testdata/work/config.json'), homedir()],
      { capture: true, env: { HOME: homedir(), PATH: '/usr/bin:/bin' } });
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
    run('bun', ['build', '--target=node', '--define', '__BROKER_PACKAGED_ROUTE__=true',
      join(root, 'tools/checkout-route.mjs'), '--outfile', join(stage, 'checkout-route.mjs')], { cwd: stage });
    const statusStage = join(stage, 'status');
    const panelStage = join(stage, 'panel');
    await Promise.all([mkdir(statusStage), mkdir(panelStage)]);
    const [controls, config] = await Promise.all([buildStatus(statusStage), buildConfig(panelStage)]);

    // Nothing in either destination changes before the full build verifies.
    await mkdir(out, { recursive: true });
    await mkdir(status, { recursive: true });
    await mkdir(panel, { recursive: true });
    if (identity) await publishBundle(stage, out, true);
    for (const name of [broker, ...commandNames, 'keeper-recipient', 'checkout-route.mjs']) {
      await rename(join(stage, name), join(out, name));
    }
    // Remove the old shell-wide wrapper, but never remove a user-installed Git.
    const obsoleteGit = join(out, 'git');
    if (await readlink(obsoleteGit).catch(() => '') === broker) await rm(obsoleteGit);
    if (!identity) await publishBundle(stage, out, false);
    for (const name of [controls, 'index.html']) await rename(join(statusStage, name), join(status, name));
    await removeOldControls(status, controls);
    for (const name of [config, 'index.html']) await rename(join(panelStage, name), join(panel, name));
    await removeOldConfig(panel, config);
  } finally {
    await rm(stage, { recursive: true, force: true });
  }
}

if (import.meta.main) {
  try {
    const args = process.argv.slice(2);
    if (args[0] === '--') args.shift();
    if (args.length && (args.length !== 2 || args[0] !== '--out' || !args[1] || args[1].startsWith('--'))) {
      throw new Error('Usage: bun run build -- [--out DIR]');
    }
    await build(args[1]);
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
}

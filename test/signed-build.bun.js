// The signed build with fixture provisioning profiles. Stub security and
// codesign programs stand in for Apple's: security decodes a fixture profile,
// which is a plain plist, and codesign records its calls and hands back the
// fixture certificate. No identity, keychain, or real profile is used.
import { afterAll, expect, test } from 'bun:test';
import { createHash } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import { chmodSync, lstatSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, readlinkSync, realpathSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { build, configApp } from '../tools/build.mjs';

const team = 'ABCDE12345';
const brokerID = 'com.example.broker';
const group = `${team}.${brokerID}`;
const certificate = 'fixture certificate';
const scratch = realpathSync(mkdtempSync(join(tmpdir(), 'agent-credentials-broker-signed-build-')));
afterAll(() => rmSync(scratch, { recursive: true, force: true }));
const out = join(scratch, 'out');
const prefix = join(scratch, 'prefix with & space');
const calls = join(scratch, 'codesign-calls');
const { version } = JSON.parse(readFileSync(new URL('../package.json', import.meta.url), 'utf8'));

function profile(name, bundleID, groups, profileTeam = team) {
  const path = join(scratch, `${name}.provisionprofile`);
  writeFileSync(path, `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>TeamIdentifier</key><array><string>${profileTeam}</string></array>
<key>ProvisionsAllDevices</key><true/>
<key>ExpirationDate</key><date>2099-01-01T00:00:00Z</date>
<key>DeveloperCertificates</key><array><data>${Buffer.from(certificate).toString('base64')}</data></array>
<key>Entitlements</key><dict>
<key>com.apple.application-identifier</key><string>${profileTeam}.${bundleID}</string>
<key>com.apple.developer.team-identifier</key><string>${profileTeam}</string>
<key>keychain-access-groups</key><array>${groups.map(g => `<string>${g}</string>`).join('')}</array>
</dict></dict></plist>
`);
  return path;
}

const profiles = {
  broker: profile('broker', brokerID, [`${team}.*`]),
  // A Developer ID profile lists TEAM_ID.* by default.
  config: profile('config', `${brokerID}.config`, [`${team}.*`]),
  configNamed: profile('config-named', `${brokerID}.config`, [group]),
  configNarrow: profile('config-narrow', `${brokerID}.config`, [`${team}.${brokerID}.config`]),
  configOtherApp: profile('config-other-app', `${brokerID}.settings`, [`${team}.*`]),
  configOtherTeam: profile('config-other-team', `${brokerID}.config`, ['ZYXWV98765.*'], 'ZYXWV98765'),
};

const stubs = join(scratch, 'stubs');
mkdirSync(stubs);
const tools = { security: join(stubs, 'security'), codesign: join(stubs, 'codesign') };
writeFileSync(tools.security, '#!/bin/sh\n[ "$1 $2 $3" = "cms -D -i" ] && exec /bin/cat "$4"\nexit 64\n');
writeFileSync(tools.codesign, `#!/bin/sh
printf 'codesign' >> '${calls}'
for arg in "$@"; do printf ' [%s]' "$arg" >> '${calls}'; done
printf '\\n' >> '${calls}'
prev=
for arg in "$@"; do
  case "$arg" in --extract-certificates=*) printf '${certificate}' > "\${arg#--extract-certificates=}0" ;; esac
  [ "$prev" = --entitlements ] && /bin/cat "$arg" >> '${calls}'
  prev=$arg
done
`);
chmodSync(tools.security, 0o755);
chmodSync(tools.codesign, 0o755);

function signingEnv(config, { identity = 'Developer ID Application: Fixture (ABCDE12345)', broker = profiles.broker } = {}) {
  for (const [key, value] of Object.entries({
    BROKER_SIGNING_IDENTITY: identity, BROKER_PROVISIONING_PROFILE: broker, BROKER_CONFIG_PROVISIONING_PROFILE: config,
  })) {
    if (value) process.env[key] = value;
    else delete process.env[key];
  }
}

// Every path under dir with its kind, content hash, or link target.
function snapshot(dir) {
  const entries = {};
  const walk = path => {
    for (const name of readdirSync(path).sort()) {
      const full = join(path, name);
      const info = lstatSync(full);
      if (info.isSymbolicLink()) entries[full] = `-> ${readlinkSync(full)}`;
      else if (info.isDirectory()) { entries[full] = `dir ${info.ino}`; walk(full); }
      else entries[full] = `${info.ino} ${createHash('sha256').update(readFileSync(full)).digest('hex')}`;
    }
  };
  walk(dir);
  return entries;
}

const plist = (path, key) => execFileSync('/usr/bin/plutil', ['-extract', key, 'raw', '-o', '-', path], { encoding: 'utf8' }).trim();
const leftovers = () => readdirSync(scratch).filter(name => name.startsWith('.broker-build-'));

test('a configuration app profile that covers the broker group builds and signs both bundles', async () => {
  signingEnv(profiles.config);
  const flags = process.env.GOFLAGS;
  const path = process.env.PATH;
  const probe = join(scratch, 'git-probe');
  writeFileSync(join(stubs, 'git'), `#!/bin/sh
if [ "$*" = "help --config" ]; then
  echo checked > '${probe}'
  printf '\\nhttp.proactiveAuth\\n'
  exit 0
fi
exec /usr/bin/git "$@"
`, { mode: 0o755 });
  try {
    process.env.PATH = `${stubs}:${path}`;
    process.env.GOFLAGS = '-tags=studio';
    await build(out, { prefix, tools });
    expect(readFileSync(probe, 'utf8')).toBe('checked\n');
  } finally {
    process.env.PATH = path;
    if (flags === undefined) delete process.env.GOFLAGS;
    else process.env.GOFLAGS = flags;
  }
  const info = join(out, configApp, 'Contents/Info.plist');
  expect(plist(info, 'CFBundleIdentifier')).toBe(`${brokerID}.config`);
  expect(plist(info, 'CFBundleExecutable')).toBe('agent-credentials-broker-config');
  expect(plist(info, 'CFBundleShortVersionString')).toBe(version);
  expect(plist(info, 'BrokerPrefix')).toBe(prefix);
  expect(plist(info, 'BrokerAccessGroup')).toBe(group);
  expect(lstatSync(join(out, configApp, 'Contents/MacOS/agent-credentials-broker-config')).isFile()).toBe(true);
  expect(readFileSync(join(out, configApp, 'Contents/embedded.provisionprofile'), 'utf8'))
    .toBe(readFileSync(profiles.config, 'utf8'));
  expect(plist(join(out, 'AgentCredentialsBroker.app/Contents/Info.plist'), 'CFBundleIdentifier')).toBe(brokerID);
  expect(readlinkSync(join(out, 'agent-credentials-broker'))).toBe('AgentCredentialsBroker.app/Contents/MacOS/agent-credentials-broker');

  // Each bundle is signed with its own App ID and exactly the broker's group.
  const log = readFileSync(calls, 'utf8');
  const signed = [...log.matchAll(/codesign \[--force\] \[--sign\] \[([^\]]+)\] \[--entitlements\] \[[^\]]+\] \[([^\]]+)\]\n([\s\S]*?<\/plist>)/g)];
  expect(signed.map(([, identity, bundle]) => [identity, bundle.split('/').pop()])).toEqual([
    ['Developer ID Application: Fixture (ABCDE12345)', 'AgentCredentialsBroker.app'],
    ['Developer ID Application: Fixture (ABCDE12345)', configApp],
  ]);
  for (const [[, , , entitlements], application] of signed.map((m, i) => [m, [group, `${group}.config`][i]])) {
    expect(entitlements).toContain(`<string>${application}</string>`);
    expect([...entitlements.matchAll(/<array>([\s\S]*?)<\/array>/g)].map(m => m[1].trim()))
      .toEqual([`<string>${group}</string>`]);
  }
  expect(log.match(/codesign \[--verify\] \[--strict\] \[-R\]/g)).toHaveLength(2);
  expect(leftovers()).toEqual([]);
}, 300_000);

test('the build output holds no guide studio', () => {
  // The previous test built and signed both bundles into out.
  const files = Object.keys(snapshot(out));
  expect(files.filter(file => /guide-?studio/i.test(file))).toEqual([]);
  const configProgram = join(out, configApp, 'Contents/MacOS/agent-credentials-broker-config');
  const studioProgram = join(scratch, 'guide-studio');
  execFileSync('go', ['build', '-tags=studio', '-o', studioProgram, './cmd/guide-studio'], { stdio: 'inherit' });
  const app = readFileSync(configProgram);
  const studio = readFileSync(studioProgram);
  const studioHTML = readFileSync(new URL('../cmd/guide-studio/ui/index.html', import.meta.url));
  const markers = [
    studioHTML, 'internal/studio', 'cmd/guide-studio',
    'broker-panel',
    'guideStudioPage', 'guideStudioListen', 'guideStudioRedact',
    'studio.playOutline?.detach()',
    'studio.point.start', 'The guide has no reliable way to find that control.', 'studio.pickOutline?.detach()',
    'StudioWindow', 'StudioGuideWindow', 'OpenGuideInStudio',
    'StudioAddressBar', 'The studio opens only HTTPS addresses, such as https://example.com/settings.',
    'This guide has no steps yet.', 'No guide yet.',
    'The studio leaves this click to you.', 'The studio reads no token.',
    'goGuideRun', 'initWithSource:injectionTime:forMainFrameOnly:inContentWorld:',
    'guide.(*Host).NoRelay', 'guide.(*Host).Seen', 'guide.(*Host).TrackPlay', 'webkit.(*GuideWindow).Run',
    'webkit.(*GuideWindow).Reload', 'webkit.(*GuideWindow).LoadOpening',
    'guide.(*Host).Reload', 'guide.ParseDraft', 'guidePanel?.changed',
  ];
  for (const marker of markers) {
    const label = typeof marker === 'string' ? marker : 'studio HTML';
    expect(studio.includes(marker), `studio contains ${label}`).toBe(true);
    expect(app.includes(marker), `signed app excludes ${label}`).toBe(false);
  }
  // A text that the app does carry is found the same way.
  expect(app.includes('Agent Credentials Broker')).toBe(true);
  // Check the executable's Go build settings as well as its contents.
  const tags = program => execFileSync('go', ['version', '-m', program], { encoding: 'utf8' })
    .match(/^\tbuild\t-tags=(.*)$/m)?.[1] ?? '';
  expect(tags(studioProgram)).toBe('studio');
  expect(tags(configProgram)).toBe('');
}, 300_000);

test('a profile that names the broker group explicitly also builds', async () => {
  signingEnv(profiles.configNamed);
  await build(out, { prefix, tools });
  expect(plist(join(out, configApp, 'Contents/Info.plist'), 'BrokerAccessGroup')).toBe(group);
}, 300_000);

test('a profile that does not cover the group, or is for another app, fails and leaves the previous output', async () => {
  const before = snapshot(out);
  for (const [config, message] of [
    [profiles.configNarrow, 'The configuration app profile does not authorize the broker keychain access group'],
    [profiles.configOtherApp, 'The configuration app profile must be for the broker\'s App ID with .config added, in the same team'],
    [profiles.configOtherTeam, 'The configuration app profile must be for the broker\'s App ID with .config added, in the same team'],
  ]) {
    signingEnv(config);
    await expect(build(out, { prefix, tools })).rejects.toThrow(message);
    expect(snapshot(out)).toEqual(before);
    expect(leftovers()).toEqual([]);
  }
}, 300_000);

test('only some signing variables fail the build before it builds anything', async () => {
  const before = snapshot(out);
  for (const env of [[null], [profiles.config, { broker: null }], [profiles.config, { identity: null }]]) {
    signingEnv(...env);
    await expect(build(out, { prefix, tools })).rejects.toThrow(
      'Set BROKER_SIGNING_IDENTITY, BROKER_PROVISIONING_PROFILE, and BROKER_CONFIG_PROVISIONING_PROFILE, or none of them');
    expect(snapshot(out)).toEqual(before);
  }
}, 300_000);

test('a build without signing variables removes both bundles', async () => {
  signingEnv(null, { identity: null, broker: null });
  await build(out, { prefix, tools });
  const names = readdirSync(out);
  expect(names).not.toContain(configApp);
  expect(names).not.toContain('AgentCredentialsBroker.app');
  expect(lstatSync(join(out, 'agent-credentials-broker')).isFile()).toBe(true);
}, 300_000);

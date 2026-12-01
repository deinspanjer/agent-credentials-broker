import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, readdirSync, realpathSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import test from 'node:test';
import { configApp } from '../tools/build.mjs';
import { installApp } from '../tools/install.mjs';

test('the signed build with fixture profiles runs under Bun', () => {
  execFileSync('bun', ['test', './test/signed-build.bun.js'], { stdio: 'inherit' });
});

function bundle(dir, content) {
  const info = join(dir, configApp, 'Contents/Info.plist');
  mkdirSync(dirname(info), { recursive: true });
  writeFileSync(info, content);
  return join(dir, configApp);
}

function fixture(t) {
  const temp = realpathSync(mkdtempSync(join(tmpdir(), 'agent-credentials-broker-install-app-')));
  t.after(() => rmSync(temp, { recursive: true, force: true }));
  const applications = join(temp, 'home/Applications');
  const installed = () => readFileSync(join(applications, configApp, 'Contents/Info.plist'), 'utf8');
  return { temp, applications, installed, built: bundle(join(temp, 'build'), 'new app') };
}

test('the app replaces the installed one only after its copy verifies', async t => {
  const f = fixture(t);
  await installApp(f.built, f.applications, () => {});
  assert.equal(f.installed(), 'new app', 'a first install creates ~/Applications and the app');

  bundle(f.applications, 'previous app');
  const verified = [];
  await installApp(f.built, f.applications, path => {
    verified.push(path);
    assert.equal(readFileSync(join(path, 'Contents/Info.plist'), 'utf8'), 'new app');
    assert.equal(f.installed(), 'previous app', 'the installed app is unchanged while the copy verifies');
  });
  assert.equal(verified.length, 1);
  assert.notEqual(verified[0], f.built, 'the copy in ~/Applications is what verifies');
  assert.equal(f.installed(), 'new app');
  assert.deepEqual(readdirSync(f.applications), [configApp]);
});

test('an app that does not verify leaves the installed app', async t => {
  const f = fixture(t);
  bundle(f.applications, 'previous app');
  await assert.rejects(installApp(f.built, f.applications, () => { throw Error('The configuration app did not verify'); }),
    /The configuration app did not verify/);
  assert.equal(f.installed(), 'previous app');
  assert.deepEqual(readdirSync(f.applications), [configApp]);
  await assert.rejects(installApp(join(f.temp, 'missing.app'), f.applications, () => {}), /Could not copy the configuration app/);
  assert.equal(f.installed(), 'previous app');
  assert.deepEqual(readdirSync(f.applications), [configApp]);
});

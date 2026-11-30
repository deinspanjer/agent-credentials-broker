import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { commanderPython, helper, supportedVersions } from '../tools/keeper-test-env.mjs';

const harness = fileURLToPath(new URL('keeper-items/harness.py', import.meta.url));

async function scratchHome(t) {
  const home = await mkdtemp(join(tmpdir(), 'keeper-items-'));
  t.after(() => rm(home, { recursive: true, force: true }));
  return home;
}

for (const version of supportedVersions()) {
  test(`keeper-items.py with Commander ${version} modules and a stubbed server`, async t => {
    const python = await commanderPython(version);
    const env = { HOME: await scratchHome(t), PATH: '/usr/bin:/bin' };
    const result = spawnSync(python, [harness, helper, version], { env, encoding: 'utf8', timeout: 120_000 });
    assert.equal(result.status, 0, result.stderr);
  });

  test(`keeper-items.py with Commander ${version} replies one line on standard output`, async t => {
    // As internal/items starts it: -I, the helper read from a pipe on
    // descriptor 3, and a minimal environment. With no saved login, the helper
    // replies before it would contact Keeper.
    const python = await commanderPython(version);
    const env = { HOME: await scratchHome(t), PATH: '/usr/bin:/bin' };
    const input = '{"op": "save-field", "record": "RVhBTVBMRS1SRUNPUkQtMQ", "field": {"standard": "password"}}\n' +
      'EXAMPLE-NEW-TOKEN-VALUE';
    const viaPipe = 'exec 4<&0; /bin/cat "$1" | "$0" -I /dev/fd/3 3<&0 0<&4 4<&-';
    const result = spawnSync('/bin/sh', ['-c', viaPipe, python, helper], { env, input, encoding: 'utf8', timeout: 60_000 });
    assert.equal(result.status, 0, result.stderr);
    assert.equal(result.stdout, '{"status": "login-required"}\n');
  });
}

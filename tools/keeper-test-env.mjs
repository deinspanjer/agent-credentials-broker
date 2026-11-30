// Virtual environments with each Keeper Commander version that
// internal/items/keeper-items.py supports, for its test. Each version is
// installed from PyPI once into .keeper-test-env/VERSION, which is gitignored.
// Run directly to create them ahead of `bun run test`.
import { spawnSync } from 'node:child_process';
import { existsSync, readFileSync } from 'node:fs';
import { mkdir, rename, rm } from 'node:fs/promises';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('..', import.meta.url));
export const helper = join(root, 'internal/items/keeper-items.py');
const envs = join(root, '.keeper-test-env');

export function supportedVersions() {
  const match = readFileSync(helper, 'utf8').match(/^SUPPORTED_VERSIONS = \(([^)]*)\)$/m);
  const versions = match ? [...match[1].matchAll(/'(\d+\.\d+\.\d+)'/g)].map(m => m[1]) : [];
  if (versions.length === 0) throw new Error('keeper-items.py names no supported version');
  return versions;
}

function run(command, args) {
  const result = spawnSync(command, args, { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] });
  if (result.status !== 0) throw new Error(`${command} ${args.join(' ')} failed\n${result.stdout}${result.stderr}`);
}

// Returns the interpreter of VERSION's environment, creating it if needed.
export async function commanderPython(version) {
  const dir = join(envs, version);
  const python = join(dir, 'bin/python');
  if (existsSync(python)) return python;
  await mkdir(envs, { recursive: true });
  const stage = join(envs, `.${version}-${process.pid}`);
  await rm(stage, { recursive: true, force: true });
  try {
    run('python3', ['-m', 'venv', stage]);
    run(join(stage, 'bin/python'), ['-m', 'pip', 'install', '--quiet', '--disable-pip-version-check',
      `keepercommander==${version}`]);
    await rename(stage, dir).catch(error => { if (!existsSync(python)) throw error; });
  } finally {
    await rm(stage, { recursive: true, force: true });
  }
  return python;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  for (const version of supportedVersions()) console.log(await commanderPython(version));
}

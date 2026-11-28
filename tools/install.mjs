import { randomBytes } from 'node:crypto';
import { copyFile, mkdir, mkdtemp, readFile, readdir, readlink, realpath, rename, rm, stat, symlink, writeFile } from 'node:fs/promises';
import { homedir } from 'node:os';
import { isAbsolute, join, relative, resolve, sep } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('..', import.meta.url));
const versionPattern = /^\d+\.\d+\.\d+(?:[-+][a-zA-Z0-9.+-]+)?$/;
const releasePattern = /^\d+\.\d+\.\d+(?:[-+][a-zA-Z0-9.+-]+)?-[a-f0-9]{12}$/;
const checkoutRelative = value => value === '' || !isAbsolute(value) && value !== '..' && !value.startsWith(`..${sep}`);

function runBun(args, failure) {
  const result = Bun.spawnSync([process.execPath, ...args], { cwd: root, stdout: 'inherit', stderr: 'inherit' });
  if (!result.success) throw Error(failure);
}

async function prune(prefix) {
  const target = await readlink(join(prefix, 'current'));
  const versions = join(prefix, 'versions');
  if (await realpath(versions) !== versions) throw Error('The versions directory must not be a symlink');
  const entries = (await readdir(versions, { withFileTypes: true }))
    .filter(e => e.isDirectory() && releasePattern.test(e.name));
  if (!entries.some(e => join('versions', e.name) === target)) {
    throw Error('current does not point at an installed release');
  }
  const superseded = await Promise.all(entries.filter(e => join('versions', e.name) !== target).map(async e => {
    const path = join(versions, e.name);
    return { path, published: (await stat(path)).mtimeMs };
  }));
  superseded.sort((a, b) => b.published - a.published || b.path.localeCompare(a.path));
  for (const release of superseded.slice(1)) {
    if (await readlink(join(prefix, 'current')) !== target) throw Error('current changed during pruning');
    await rm(release.path, { recursive: true });
    console.log(`Pruned ${release.path}`);
  }
}

async function install(prefix) {
  const { name, version, private: unpublished, license, type, openchamber } =
    JSON.parse(await readFile(join(root, 'package.json'), 'utf8'));
  if (!versionPattern.test(version)) throw Error('Invalid package version');
  runBun(['install', '--frozen-lockfile'], 'Could not install the locked build dependencies');
  const versions = join(prefix, 'versions');
  await mkdir(versions, { recursive: true });
  if (await realpath(versions) !== versions) throw Error('The versions directory must not be a symlink');
  const release = join('versions', `${version}-${randomBytes(6).toString('hex')}`);
  const stage = await mkdtemp(join(prefix, '.install-'));
  const pkg = join(stage, 'package');
  let published = false;
  try {
    await mkdir(pkg);
    // Start Bun after dependency installation so its module resolution sees a
    // fresh clone's new node_modules.
    runBun(['tools/build.mjs', '--out', join(pkg, 'bin')], 'Could not build the extension');
    await rename(join(pkg, 'bin/status'), join(pkg, 'status'));
    await rename(join(pkg, 'bin/panel'), join(pkg, 'panel'));
    await writeFile(join(pkg, 'package.json'), JSON.stringify({ name, version, private: unpublished, license, type, openchamber }, null, 2) + '\n');
    for (const file of ['plugin/index.js', 'plugin/paths.js', 'plugin/remotes.js', 'service/main.js',
      'service/diagnostics.js', 'service/config.js', 'service/config-diagnostics.json', 'service/config-safety.js']) {
      const [dir] = file.split('/');
      await mkdir(join(pkg, dir), { recursive: true });
      await copyFile(join(root, file), join(pkg, file));
    }
    await symlink(release, join(stage, 'current'));
    await rename(pkg, join(prefix, release));
    published = true;
    await rename(join(stage, 'current'), join(prefix, 'current'));
  } catch (error) {
    if (published) await rm(join(prefix, release), { recursive: true });
    throw error;
  } finally {
    await rm(stage, { recursive: true, force: true });
  }
  console.log(`Installed ${join(prefix, release)}\nExtension folder: ${join(prefix, 'current')}`);
}

try {
  const args = process.argv.slice(2);
  if (args[0] === '--') args.shift();
  const pruning = args[0] === '--prune';
  if (pruning) args.shift();
  if (args.length && (args.length !== 2 || args[0] !== '--prefix' || !args[1] || args[1].startsWith('--'))) {
    throw Error('Usage: bun run install-extension -- [--prune] [--prefix DIR]');
  }
  let prefix = resolve(args[1] ?? join(homedir(), '.local/opt/agent-credentials-broker'));
  if (checkoutRelative(relative(root, prefix))) throw Error('Install outside the source checkout');
  if (!pruning) await mkdir(prefix, { recursive: true });
  prefix = await realpath(prefix);
  if (checkoutRelative(relative(root, prefix))) throw Error('Install outside the source checkout');
  if (pruning) await prune(prefix);
  else await install(prefix);
} catch (error) {
  console.error(error.message);
  process.exitCode = 1;
}

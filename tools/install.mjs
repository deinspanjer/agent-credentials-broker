import { randomBytes } from 'node:crypto';
import { spawnSync } from 'node:child_process';
import { copyFile, lstat, mkdir, mkdtemp, readFile, readdir, readlink, realpath, rename, rm, stat, symlink, writeFile } from 'node:fs/promises';
import { homedir } from 'node:os';
import { isAbsolute, join, relative, resolve, sep } from 'node:path';
import { fileURLToPath } from 'node:url';
// build.mjs imports no dependency, so it loads before they are installed.
import { configApp, defaultPrefix } from './build.mjs';

const root = fileURLToPath(new URL('..', import.meta.url));
const versionPattern = /^\d+\.\d+\.\d+(?:[-+][a-zA-Z0-9.+-]+)?$/;
const releasePattern = /^\d+\.\d+\.\d+(?:[-+][a-zA-Z0-9.+-]+)?-[a-f0-9]{12}$/;
const checkoutRelative = value => value === '' || !isAbsolute(value) && value !== '..' && !value.startsWith(`..${sep}`);

function runBun(args, failure) {
  const result = Bun.spawnSync([process.execPath, ...args], { cwd: root, stdout: 'inherit', stderr: 'inherit' });
  if (!result.success) throw Error(failure);
}

function verifyApp(bundle) {
  const result = spawnSync('/usr/bin/codesign', ['--verify', '--strict', bundle], { stdio: 'ignore' });
  if (result.status !== 0) throw Error('The configuration app did not verify');
}

// Copy the app into APPLICATIONS beside its destination, verify the copy, and
// only then replace the installed app. A failed copy or verification leaves
// the installed app as it was.
export async function installApp(bundle, applications, verify = verifyApp) {
  await mkdir(applications, { recursive: true });
  const destination = join(applications, configApp);
  const stage = await mkdtemp(join(applications, '.agent-credentials-broker-'));
  try {
    const next = join(stage, configApp);
    const copy = spawnSync('/usr/bin/ditto', [bundle, next], { stdio: 'ignore' });
    if (copy.status !== 0) throw Error('Could not copy the configuration app');
    verify(next);
    const previous = join(stage, 'previous.app');
    let saved = false;
    try {
      await rename(destination, previous);
      saved = true;
    } catch (error) {
      if (error.code !== 'ENOENT') throw error;
    }
    try {
      await rename(next, destination);
    } catch (error) {
      if (saved) await rename(previous, destination);
      throw error;
    }
  } finally {
    await rm(stage, { recursive: true, force: true });
  }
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

async function install(prefix, starter) {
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
  let app = '';
  try {
    await mkdir(pkg);
    // Start Bun after dependency installation so its module resolution sees a
    // fresh clone's new node_modules.
    runBun(['tools/build.mjs', '--out', join(pkg, 'bin'), '--prefix', prefix], 'Could not build the extension');
    await rename(join(pkg, 'bin/status'), join(pkg, 'status'));
    // The app lives in ~/Applications, not in the package.
    const built = join(pkg, 'bin', configApp);
    if (await lstat(built).then(() => true, () => false)) {
      await rename(built, join(stage, configApp));
      app = join(stage, configApp);
    }
    await writeFile(join(pkg, 'package.json'), JSON.stringify({ name, version, private: unpublished, license, type, openchamber }, null, 2) + '\n');
    for (const file of ['plugin/index.js', 'plugin/paths.js', 'service/main.js', 'service/diagnostics.js']) {
      const [dir] = file.split('/');
      await mkdir(join(pkg, dir), { recursive: true });
      await copyFile(join(root, file), join(pkg, file));
    }
    if (app) await installApp(app, join(homedir(), 'Applications'));
    // Record the starter before publishing, so no failure after current
    // switches can leave current at a removed release.
    await writeFile(join(stage, 'starter'), `${starter}\n`);
    await rename(join(stage, 'starter'), join(prefix, 'starter'));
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
  console.log(`Installed ${join(prefix, release)}\nExtension folder: ${join(prefix, 'current')}\nDaemon starter: ${starter}`);
  if (app) console.log(`Configuration app: ${join(homedir(), 'Applications', configApp)}`);
}

if (import.meta.main) {
  try {
    const args = process.argv.slice(2);
    if (args[0] === '--') args.shift();
    const pruning = args[0] === '--prune';
    if (pruning) args.shift();
    const standalone = !pruning && args[0] === '--standalone';
    if (standalone) args.shift();
    if (args.length && (args.length !== 2 || args[0] !== '--prefix' || !args[1] || args[1].startsWith('--'))) {
      throw Error('Usage: bun run install-extension -- [--prune | --standalone] [--prefix DIR]');
    }
    let prefix = resolve(args[1] ?? defaultPrefix);
    if (checkoutRelative(relative(root, prefix))) throw Error('Install outside the source checkout');
    if (!pruning) await mkdir(prefix, { recursive: true });
    prefix = await realpath(prefix);
    if (checkoutRelative(relative(root, prefix))) throw Error('Install outside the source checkout');
    if (pruning) await prune(prefix);
    else await install(prefix, standalone ? 'launch-agent' : 'harness');
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
}

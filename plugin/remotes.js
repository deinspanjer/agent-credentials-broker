import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { join } from 'node:path';

const exec = promisify(execFile);

export function checkoutGit(cwd, env, ...args) {
  return exec('/usr/bin/git', args, { cwd, env, encoding: 'utf8', maxBuffer: 4 << 20, timeout: 3000 })
    .then(result => result.stdout);
}

export async function remoteLists(cwd, env) {
  let entries;
  try { entries = (await checkoutGit(cwd, env, 'config', '--null', '--get-regexp', '^remote\\..*\\.(url|pushurl)$')).split('\0'); }
  catch (err) { if (err.code === 1) return []; throw err; }
  const remotes = new Map();
  for (const entry of entries) {
    const split = entry.indexOf('\n');
    const match = /^remote\.(.+)\.(url|pushurl)$/.exec(entry.slice(0, split));
    if (!match) continue;
    const [, name, key] = match;
    if (!remotes.has(name)) remotes.set(name, { name, url: [], pushurl: [] });
    const urls = remotes.get(name)[key], value = entry.slice(split + 1);
    if (value === '') urls.length = 0;
    else urls.push(value);
  }
  return [...remotes.values()];
}

export async function normalizeURLs(binaries, urls) {
  if (urls.length === 0) return new Map();
  const output = await new Promise((resolve, reject) => {
    const child = execFile(join(binaries, 'agent-credentials-broker'), ['normalize-shell-remotes'], {
      env: { PATH: '/usr/bin:/bin' }, encoding: 'utf8', maxBuffer: 4 << 20, timeout: 3000,
    }, (err, stdout) => err ? reject(Error('Could not normalize checkout URLs')) : resolve(stdout));
    child.stdin.on('error', () => reject(Error('Could not normalize checkout URLs')));
    child.stdin.end(JSON.stringify(urls));
  });
  let targets;
  try { targets = JSON.parse(output); } catch { throw Error('Could not normalize checkout URLs'); }
  if (!Array.isArray(targets) || targets.length !== urls.length) throw Error('Could not normalize checkout URLs');
  return new Map(urls.map((url, i) => [url, targets[i]]));
}

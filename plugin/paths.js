import { realpathSync } from 'node:fs';
import { homedir } from 'node:os';
import { basename, dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const moduleFile = realpathSync(fileURLToPath(import.meta.url));
const packageRoot = dirname(dirname(moduleFile));
const releases = dirname(packageRoot);

// A standalone scratch build puts the bundled route tool next to the
// daemon, not under a package root.
export const bin = typeof __BROKER_PACKAGED_ROUTE__ === 'undefined' ? join(packageRoot, 'bin') : dirname(moduleFile);
export const daemon = join(bin, 'agent-credentials-broker');
export const state = join(homedir(), '.local/state/agent-credentials-broker');

// Route files can outlive a build, including when a bad config edit prevents
// a refresh. They name the stable command path, not a prunable directory.
export const routeBin = basename(releases) === 'versions' && /^\d+\.\d+\.\d+.*-[a-f0-9]{12}$/.test(basename(packageRoot))
  ? join(dirname(releases), 'current', 'bin') : bin;

export function isEntry(url) {
  try { return realpathSync(process.argv[1]) === realpathSync(fileURLToPath(url)); }
  catch { return false; }
}

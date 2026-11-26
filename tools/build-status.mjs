import { createHash } from 'node:crypto';
import { mkdtemp, readFile, readdir, rename, rm, unlink, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const source = fileURLToPath(new URL('../status/', import.meta.url));

export async function buildStatus(dir) {
  const build = await Bun.build({ entrypoints: [join(source, 'ui.js')], target: 'browser', format: 'iife', minify: true });
  if (!build.success) throw new AggregateError(build.logs, 'Status bundle failed');
  const bytes = Buffer.from(await build.outputs[0].arrayBuffer());
  const name = `controls-${createHash('sha256').update(bytes).digest('hex').slice(0, 16)}.js`;
  await writeFile(join(dir, name), bytes);
  const html = (await readFile(join(source, 'frame.template.html'), 'utf8')).replace('__STATUS_BUNDLE__', name);
  await writeFile(join(dir, 'index.html'), html);
  return name;
}

export async function removeOldControls(dir, name) {
  for (const file of await readdir(dir)) {
    if (file !== name && /^controls-[0-9a-f]{16}\.js$/.test(file)) await unlink(join(dir, file));
  }
}

if (import.meta.main) {
  // Publish controls before the entry page that names them.
  const temp = await mkdtemp(join(source, '.build-'));
  try {
    const name = await buildStatus(temp);
    for (const file of [name, 'index.html']) await rename(join(temp, file), join(source, file));
    await removeOldControls(source, name);
  } finally {
    await rm(temp, { recursive: true, force: true });
  }
}

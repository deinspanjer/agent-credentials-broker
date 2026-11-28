import { createHash } from 'node:crypto';
import { readFile, readdir, unlink, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const source = fileURLToPath(new URL('../panel/', import.meta.url));
const compat = {
  react: 'preact/compat',
  'react-dom': 'preact/compat',
  'react/jsx-runtime': 'preact/jsx-runtime',
  'react/jsx-dev-runtime': 'preact/jsx-dev-runtime',
};

export async function buildConfig(dir, entry = join(source, 'entry.js')) {
  const build = await Bun.build({
    entrypoints: [entry], target: 'browser', format: 'iife', minify: true,
    plugins: [{ name: 'preact-compat', setup(builder) {
      builder.onResolve({ filter: /^(react|react-dom|react\/jsx-runtime|react\/jsx-dev-runtime)$/ },
        ({ path }) => ({ path: Bun.resolveSync(compat[path], source) }));
    } }],
  });
  if (!build.success) throw new AggregateError(build.logs, 'Configuration panel bundle failed');
  const bytes = Buffer.from(await build.outputs[0].arrayBuffer());
  const name = `config-${createHash('sha256').update(bytes).digest('hex').slice(0, 16)}.js`;
  await writeFile(join(dir, name), bytes);
  const html = (await readFile(join(source, 'frame.template.html'), 'utf8')).replace('__CONFIG_BUNDLE__', name);
  await writeFile(join(dir, 'index.html'), html);
  return name;
}

export async function removeOldConfig(dir, name) {
  for (const file of await readdir(dir)) {
    if (file !== name && /^config-[0-9a-f]{16}\.js$/.test(file)) await unlink(join(dir, file));
  }
}

if (import.meta.main) await buildConfig(process.argv[2], process.argv[3]);

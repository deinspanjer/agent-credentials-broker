// List the copy from the same schema and string definitions the panel uses.
import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { text } from '../panel/text.js';

const schema = JSON.parse(execFileSync(fileURLToPath(new URL('../bin/agent-credentials-broker', import.meta.url)),
  ['config-schema'], { env: { PATH: '/usr/bin:/bin' }, maxBuffer: 1 << 20 }));
const variants = {
  count: [[1], [2]],
  changes: [[0], [1], [2]],
  outerSpace: ['keeper', 'other'].flatMap(store => [text.starts, text.ends, text.both].map(edge => [store, edge])),
};
function walk(value, path, leaf) {
  if (value && typeof value === 'object') {
    for (const [key, child] of Object.entries(value)) walk(child, [...path, key], leaf);
  } else leaf(value, path);
}
walk(text, ['panel'], (value, path) => {
  const versions = typeof value === 'function'
    ? (variants[path.at(-1)] ?? [Array.from({ length: value.length }, (_, i) => `[VALUE ${i + 1}]`)]).map(values => value(...values))
    : [value];
  for (const copy of versions) console.log(`${path.join('.')}: ${copy}`);
});
walk(schema, ['schema'], (value, path) => {
  if (['title', 'description'].includes(path.at(-1))) console.log(`${path.join('.')}: ${value}`);
});

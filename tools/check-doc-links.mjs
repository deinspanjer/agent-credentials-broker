import { existsSync, readFileSync, readdirSync } from 'node:fs';
import { dirname, extname, join } from 'node:path';

const files = ['README.md', 'AGENTS.md', ...readdirSync('docs', { recursive: true })
  .filter(path => path.endsWith('.md')).map(path => join('docs', path))];
const markdown = path => readFileSync(path, 'utf8').replace(/^([`~]{3,}).*\n[\s\S]*?^\1\s*$/gm, '');
const slug = heading => heading.toLowerCase().replace(/[^\p{L}\p{N}_ -]/gu, '').replaceAll(' ', '-');
let checked = 0;
for (const file of files) {
  for (const [, link] of markdown(file).matchAll(/\]\(<?([^\s)>]+)>?(?:\s+"[^"]*")?\)/g)) {
    if (/^(?:[a-z][a-z0-9+.-]*:|\/\/)/i.test(link)) continue;
    const [destination, fragment] = link.split('#').map(decodeURIComponent);
    const target = destination ? join(dirname(file), destination) : file;
    checked++;
    if (!existsSync(target) || fragment && extname(target) === '.md' &&
        ![...markdown(target).matchAll(/^#{1,6}\s+(.+)$/gm)].some(([, heading]) => slug(heading) === fragment)) {
      console.error(`${file}: unresolved link ${link}`);
      process.exitCode = 1;
    }
  }
}
if (!process.exitCode) console.log(`${checked} local links and anchors checked in ${files.length} Markdown files.`);

// The app's small Markdown renderer for the stores' setup steps
// (app/setup/STORE.md): headings, paragraphs, ordered and unordered lists
// whose items may hold indented paragraphs and code blocks, fenced code
// blocks, and inline code, bold text, and https links. It builds DOM nodes
// and never parses HTML, so a file cannot add markup or script.

const el = (tag, children = []) => {
  const node = document.createElement(tag);
  node.append(...children);
  return node;
};

const inlinePattern = /`([^`]+)`|\*\*([^*]+)\*\*|\[([^\]]+)\]\((https:\/\/[^\s)]+)\)/g;

// Inline text: `code`, **bold**, and [text](https://...). Anything else is text.
export function inline(text) {
  const out = [];
  let last = 0;
  for (const match of text.matchAll(inlinePattern)) {
    if (match.index > last) out.push(text.slice(last, match.index));
    const [, code, bold, label, href] = match;
    if (code !== undefined) out.push(el('code', [code]));
    else if (bold !== undefined) out.push(el('strong', [bold]));
    else {
      const link = el('a', [label]);
      link.href = href;
      out.push(link);
    }
    last = match.index + match[0].length;
  }
  if (last < text.length) out.push(text.slice(last));
  return out;
}

const listItem = /^(\d+\.|[-*])\s+(.*)$/;

// Renders Markdown into a document fragment.
export function render(markdown) {
  const lines = markdown.replace(/\r\n?/g, '\n').split('\n');
  return blocks(lines);
}

function blocks(lines) {
  const out = document.createDocumentFragment();
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    if (!line.trim()) { i++; continue; }
    if (line.startsWith('```')) {
      const code = [];
      for (i++; i < lines.length && !lines[i].startsWith('```'); i++) code.push(lines[i]);
      i++;
      out.append(el('pre', [el('code', [code.join('\n')])]));
      continue;
    }
    const heading = /^(#{1,3})\s+(.*)$/.exec(line);
    if (heading) {
      out.append(el(`h${heading[1].length + 1}`, inline(heading[2])));
      i++;
      continue;
    }
    const item = listItem.exec(line);
    if (item) {
      const ordered = /\d/.test(item[1][0]);
      const list = el(ordered ? 'ol' : 'ul');
      while (i < lines.length) {
        const start = listItem.exec(lines[i]);
        if (!start || /\d/.test(start[1][0]) !== ordered) break;
        // The item's own lines: its first line, then indented or blank lines.
        const body = [start[2]];
        for (i++; i < lines.length && (!lines[i].trim() || /^\s{2,}/.test(lines[i])); i++) {
          body.push(lines[i].replace(/^ {1,4}/, ''));
        }
        while (body.length && !body[body.length - 1].trim()) body.pop();
        list.append(el('li', [blocks(body)]));
      }
      out.append(list);
      continue;
    }
    const text = [];
    for (; i < lines.length && lines[i].trim() && !lines[i].startsWith('```') &&
      !/^#{1,3}\s/.test(lines[i]) && !listItem.test(lines[i]); i++) text.push(lines[i].trim());
    out.append(el('p', inline(text.join(' '))));
  }
  return out;
}

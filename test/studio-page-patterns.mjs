// Test helper called by TestPageUsesSharedFieldExpressions on the actual
// embedded scripts. Each exception is one occurrence, not an exempt region.
import { readFileSync } from 'node:fs';
import { parse } from 'acorn';

const exceptions = new Map([
  ["new RegExp(String.raw`[A-Za-z0-9._%+-]+${AT}[A-Za-z0-9-]+(?:\\.[A-Za-z0-9-]+)*\\.(?!(?:png|jpe?g|gif|svg|webp|avif|ico|m?js|css|map|json|html?|woff2?|ttf)\\b)[A-Za-z]{2,}`, 'gi')", 'Find personal email addresses and exclude asset filenames.'],
  ["/(?<!\\w|\\d\\.)(?:(?:25[0-5]|2[0-4]\\d|1?\\d?\\d)\\.){3}(?:25[0-5]|2[0-4]\\d|1?\\d?\\d)(?!\\w|\\.\\d)/g", 'Replace IPv4 addresses in the page.'],
  ["/[.*+?^${}()|[\\]\\\\]/g", 'Escape a literal personal value before building its matcher.'],
  ["/\\s+/u", 'Split collected personal names into words.'],
  ["/^\\d+$/", 'Choose digit boundaries for a numeric personal identifier.'],
  ["new RegExp(`(?<!\\\\d)${words}(?!\\\\d)`, 'g')", 'Match a specific numeric personal identifier.'],
  ["new RegExp(`(?:(?<![${word}])|(?<=<!--))${words}(?:(?![${word}])|(?=-->))`, 'giu')", 'Match the words of a specific personal value, also in compound locators when pointing.'],
  ['new RegExp(rule.pattern)', 'Apply a guide-supplied personal-value collection rule.'],
  ["/[\\s/·@:,()?=&#]+/u", 'Offer selectable parts of a displayed personal value.'],
]);

function inspect(file, source) {
  function visit(node, parent) {
    if (!node || typeof node.type !== 'string') return;
    let expression;
    if (node.regex) expression = node;
    if (node.type === 'Identifier' && node.name === 'RegExp') {
      expression = parent.callee === node ? parent : node;
    }
    if (node.type === 'MemberExpression' && node.computed && node.property.value === 'RegExp') {
      expression = node;
    }
    if (expression) {
      const text = source.slice(expression.start, expression.end);
      if (file !== 'capture.js' || !exceptions.delete(text)) {
        throw new Error(`${file}:${expression.loc.start.line}: unapproved page regex: ${text}`);
      }
    }
    for (const child of Object.values(node)) {
      if (Array.isArray(child)) child.forEach(item => visit(item, node));
      else visit(child, node);
    }
  }
  visit(parse(source, { ecmaVersion: 'latest', locations: true }), null);
}

const pages = JSON.parse(readFileSync(0, 'utf8'));
for (const [file, source] of Object.entries(pages)) inspect(file, source);
if (exceptions.size) throw new Error(`Unused capture.js regex exceptions: ${[...exceptions.values()].join(' ')}`);

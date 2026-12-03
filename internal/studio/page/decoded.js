// Match decoded text, edit the original spans. Thus an encoded slash can
// delimit a login without turning that slash into a path separator on disk.
function guideStudioRedact(text, visit) {
  const edits = [];
  let view = text;
  let origins = null;
  const original = i => origins ? origins[i] : i;
  // Most DOM names and values contain no escapes. Only construct the HTML
  // entity decoder for a value that actually contains a reference.
  let entity;
  function decode(raw) {
    if (raw[0] === '&') {
      entity ??= document.createElement('textarea');
      entity.innerHTML = raw;
      return entity.value;
    }
    if (raw[0] === '<') return '';
    try {
      return raw[0] === '%' ? decodeURIComponent(raw) : JSON.parse('"' + raw + '"');
    } catch {
      return raw;
    }
  }
  for (let depth = 0; ; depth++) {
    visit(view, (start, end, replacement, kind) => {
      edits.push({ start: original(start), end: original(end), replacement, kind });
    });
    let cursor = 0;
    const parts = [], offsets = [];
    function copy(end) {
      parts.push(view.slice(cursor, end));
      for (let i = cursor; i < end; i++) offsets.push(original(i));
    }
    for (const match of view.matchAll(encodedUnit)) {
      const decoded = decode(match[0]);
      if (decoded === match[0]) continue;
      if (depth >= 8) throw new Error('Nested encoding');
      copy(match.index);
      parts.push(decoded);
      for (let i = 0; i < decoded.length; i++) offsets.push(original(match.index));
      cursor = match.index + match[0].length;
    }
    if (!cursor) break;
    copy(view.length);
    offsets.push(text.length);
    view = parts.join('');
    origins = offsets;
  }
  return guideStudioApplyEdits(text, edits);
}

function guideStudioApplyEdits(text, edits) {
  // Merge overlapping matches across views. Even a partial overlap must
  // not leave the tail of either sensitive value behind.
  edits.sort((a, b) => a.start - b.start || b.end - a.end);
  const merged = [];
  for (const edit of edits) {
    const last = merged.at(-1);
    if (last && (edit.start < last.end || edit.start === last.start)) {
      // The writer requires a credential mask even when another detector
      // identifies the very same bytes as an email or personal value.
      if (edit.kind === 'session' && last.kind !== 'session') {
        last.replacement = edit.replacement;
        last.kind = edit.kind;
      }
      last.end = Math.max(last.end, edit.end);
    }
    else merged.push(edit);
  }
  let cursor = 0;
  const parts = [];
  for (const edit of merged) {
    parts.push(text.slice(cursor, edit.start), edit.replacement);
    cursor = edit.end;
  }
  parts.push(text.slice(cursor));
  return { text: parts.join(''), edits: merged };
}

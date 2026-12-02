// Match decoded text, edit the original spans. Thus an encoded slash can
// delimit a login without turning that slash into a path separator on disk.
function guideStudioRedact(text, visit) {
  const edits = [];
  let view = text;
  let origins = null;
  const original = i => origins ? origins[i] : i;
  const entity = document.createElement('textarea');
  const unit = /&(?:#\d+|#x[\da-f]+|[a-z][a-z\d]+);|%(?:f[0-4](?:%[89ab][\da-f]){3}|e[\da-f](?:%[89ab][\da-f]){2}|[cd][\da-f]%[89ab][\da-f]|[\da-f]{2})|\\u[dD][89ab][\da-f]{2}\\u[dD][cdef][\da-f]{2}|\\u[\da-f]{4}|\\["\\/bfnrt]|<wbr\s*\/?>/gi;
  function decode(raw) {
    if (raw[0] === '&') {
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
    for (const match of view.matchAll(unit)) {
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
  // Merge overlapping matches across views. Even a partial overlap must
  // not leave the tail of either sensitive value behind.
  edits.sort((a, b) => a.start - b.start || b.end - a.end);
  const merged = [];
  for (const edit of edits) {
    const last = merged.at(-1);
    if (last && edit.start < last.end) last.end = Math.max(last.end, edit.end);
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

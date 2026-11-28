// Keep this independent of the host so the form rejects before it updates.
export function secretKind(value) {
  if (typeof value !== 'string') return '';
  const text = value.trim();
  if (/^(?:gh[pousr]_|github_pat_)/i.test(text)) return 'github';
  if (/^ops_/i.test(text)) return 'onepassword';
  if (/-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----/i.test(text)) return 'pem';
  if (/^https:\/\/[^/]+\/vault\/share\/#/i.test(text)) return 'keeper';
  if (/^ATATT[A-Za-z0-9_+/=-]+$/.test(text)) return 'bitbucket';
  if (/^[A-Za-z0-9+/]+={0,2}$/.test(text) && text.length % 4 === 0) {
    const decoded = atob(text);
    if (btoa(decoded) === text && /^[^:\r\n\x00]+@[^:\r\n\x00]+:[^\r\n\x00]+$/.test(decoded)) return 'bitbucket';
  }
  return '';
}

// Inspect every quoted token, not a parsed object: a duplicate key can hide
// an earlier value from JSON.parse before the broker rejects the draft.
export function containsSecretInJSON(raw) {
  for (const [token] of raw.matchAll(/"(?:[^"\\]|\\[\s\S])*"/g)) {
    if (secretKind(JSON.parse(token))) return true;
  }
  return false;
}

export function containsSecretShape(value) {
  if (typeof value === 'string') return !!secretKind(value);
  return value !== null && typeof value === 'object' &&
    Object.entries(value).some(([key, entry]) => secretKind(key) || containsSecretShape(entry));
}

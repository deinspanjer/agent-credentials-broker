// Keep this independent of the host so the form rejects before it updates.
export function secretKind(value) {
  if (typeof value !== 'string') return '';
  const text = value.trim();
  if (/^(?:gh[pousr]_|github_pat_)/i.test(text)) return 'github';
  if (/^ops_/i.test(text)) return 'onepassword';
  if (/-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----/i.test(text)) return 'pem';
  if (/^https:\/\/[^/]+\/vault\/share\/#/i.test(text)) return 'keeper';
  return '';
}

export function containsSecretShape(value) {
  if (typeof value === 'string') return !!secretKind(value);
  return value !== null && typeof value === 'object' &&
    Object.entries(value).some(([key, entry]) => secretKind(key) || containsSecretShape(entry));
}

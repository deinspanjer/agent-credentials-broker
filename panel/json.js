// Keep integers outside JavaScript's safe range exact through a form edit.
export function configurationJSON(raw) {
  return JSON.parse(raw, (_key, value, source) => {
    if (typeof value !== 'number' || !Number.isInteger(value) || Number.isSafeInteger(value)) return value;
    if (/^-?\d+$/.test(source?.source ?? '')) return BigInt(source.source);
    throw Error('Cannot read an exact configuration number');
  });
}

export function writeConfigurationJSON(value, spaces) {
  return JSON.stringify(value, (_key, current) => typeof current === 'bigint'
    ? JSON.rawJSON(String(current)) : current, spaces);
}

export function exactInteger(value) {
  const number = Number(value);
  return Number.isSafeInteger(number) ? number : BigInt(value);
}

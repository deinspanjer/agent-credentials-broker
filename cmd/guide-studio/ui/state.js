import { call } from './bridge.js';

const input = new Map();

export function readState() {
  return call('studio.state');
}

export function typedValue(key, fallback) {
  return input.get(key) ?? fallback;
}

export function rememberValue(key, value) {
  input.set(key, value);
}

export function forgetValues(...keys) {
  for (const key of keys) input.delete(key);
}

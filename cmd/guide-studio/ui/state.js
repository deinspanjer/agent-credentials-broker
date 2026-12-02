import { call } from './bridge.js';

export function readState() {
  return call('studio.state');
}

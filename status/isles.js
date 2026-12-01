export const isleName = id => id.slice(id.indexOf('/') + 1);

// What Work Status shows about config.json: that the broker is not set up,
// or each failure as RULE-ID PATH TEXT.
export function configView(state) {
  return {
    notSetUp: state?.configMissing ? 'The broker is not set up.' : '',
    lines: (state?.configErrors ?? []).map(f => [f.rule, f.path, f.text].filter(Boolean).join(' ')),
  };
}

export function workStatus(state, now, formatTime) {
  const methods = new Map();
  for (const method of state?.methods ?? []) {
    if (!methods.has(method.isle)) methods.set(method.isle, []);
    methods.get(method.isle).push(method);
  }
  const active = (state?.isles ?? []).filter(i => Date.parse(i.expires) > now);
  const unlocked = new Set(active.map(i => i.isle));
  const soonest = active.reduce((first, { expires }) =>
    !first || Date.parse(expires) < Date.parse(first) ? expires : first, '');
  const deadline = soonest;
  const hasLease = !!deadline;
  const multiple = methods.size > 1;
  const menu = [];
  let detail = !state ? 'Broker unavailable' : hasLease ? `Unlocked until ${formatTime(deadline)}` : 'Locked';
  let primary = hasLease ? { label: 'Lock now', action: 'lock' } : null;

  if (multiple) {
    const locked = [...methods.keys()].filter(id => !unlocked.has(id));
    const local = locked.map(id => methods.get(id).find(m => !m.input));
    detail = `${methods.size - locked.length} of ${methods.size} isles unlocked${hasLease ? ` · ${formatTime(deadline)}` : ''}`;
    primary = locked.length === 0 ? { label: 'Lock now', action: 'lock' }
      : local.every(Boolean) ? { label: 'Unlock all on this Mac', action: 'all', methods: local }
      : { label: 'Unlock…', action: 'menu' };
    for (const [id, choices] of methods) {
      const name = isleName(id);
      const verb = unlocked.has(id) ? 'Renew' : 'Unlock';
      for (const method of choices) {
        menu.push({ label: `${name}: ${verb} w/ ${method.label}`, action: 'unlock', method });
      }
      if (unlocked.has(id)) menu.push({ label: `${name}: Lock`, action: 'lock', isle: id });
    }
  } else if (methods.size === 1) {
    const [id, choices] = methods.entries().next().value;
    const isUnlocked = unlocked.has(id);
    const until = active.find(i => i.isle === id)?.expires;
    detail = until ? `Unlocked until ${formatTime(until)}` : 'Locked';
    const first = choices.find(m => !m.input) ?? choices[0];
    if (!isUnlocked) primary = { label: `Unlock w/ ${first.label}`, action: 'unlock', method: first };
    for (const method of choices) {
      if (isUnlocked || method !== first) {
        menu.push({ label: `${isUnlocked ? 'Renew' : 'Unlock'} w/ ${method.label}`, action: 'unlock', method });
      }
    }
  }
  return { detail, primary, menu, multiple, hasLease };
}

export async function unlockInOrder(methods, attempt) {
  const failures = [];
  for (const method of methods) {
    const error = await attempt(method);
    if (error) failures.push(`${isleName(method.isle)}: ${error}`);
  }
  return failures;
}

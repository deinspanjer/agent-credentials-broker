// The guide's page script. It is one fixed script: the host passes the
// recipe's tables as data with each call, so the same script serves every
// recipe. It reads states, counts, and dates, never a field's text, except
// the token field on the call that reads the token. It acts on a control
// only when exactly one matches, and it never presses a button except the
// one relayed click.
async function guidePage(input) {
  const { find, exactlyOne, norm, role, accessibleName, textOf } = guideMatcher;
  const tables = input.tables;

  function routeMatches(path) {
    const got = path.split('/');
    return tables.routes.some(route => {
      const want = route.split('/');
      return want.length === got.length && want.every((part, i) => part === got[i] || (part === '*' && got[i] !== ''));
    });
  }
  // The host checked the address before the call; check it again here.
  const onPage = () => location.protocol === 'https:' && location.origin === tables.origin && routeMatches(location.pathname);
  if (!onPage()) return { page: 'outside' };

  const stepOf = id => tables.steps.find(step => step.id === id);
  const one = matcher => {
    const found = find(matcher);
    return exactlyOne(found) ? found[0] : null;
  };
  // An action finds its control only while the page still shows its step.
  const target = (step, matcher) => {
    if (!exactlyOne(find(step.recognize))) return { stopped: 'step' };
    const found = find(matcher);
    if (!exactlyOne(found)) return { stopped: found.length > 1 || found.ambiguous ? 'many' : 'none' };
    return { el: found[0] };
  };
  const isInput = (el, ...types) => el instanceof HTMLInputElement && types.includes((el.getAttribute('type') || 'text').toLowerCase());
  const textInput = el => isInput(el, 'text', 'search', 'email', 'url', 'tel', 'password', 'number') || el instanceof HTMLTextAreaElement;
  const disabled = el => el.matches(':disabled') || !!el.closest('[aria-disabled="true"], [inert]');

  function valueOf(el) {
    if (el instanceof HTMLSelectElement) return el.selectedIndex < 0 ? '' : textOf(el.options[el.selectedIndex]);
    if (textInput(el)) return norm(el.value);
    return textOf(el);
  }

  function isSet(el) {
    if (isInput(el, 'checkbox', 'radio')) return el.checked;
    if (el instanceof HTMLSelectElement) return el.selectedIndex >= 0 && el.value !== '';
    if (textInput(el)) return el.value !== '';
    if (el.hasAttribute('aria-checked')) return el.getAttribute('aria-checked') === 'true';
    return null;
  }

  const months = ['jan', 'feb', 'mar', 'apr', 'may', 'jun', 'jul', 'aug', 'sep', 'oct', 'nov', 'dec'];
  function isoDate(year, month, dayOfMonth) {
    const date = new Date(Date.UTC(year, month - 1, dayOfMonth));
    if (date.getUTCFullYear() !== year || date.getUTCMonth() !== month - 1 || date.getUTCDate() !== dayOfMonth) return null;
    return date.toISOString().slice(0, 10);
  }
  function dateOf(el) {
    const text = el.getAttribute('datetime') || (el instanceof HTMLInputElement ? el.value : '') || textOf(el);
    let m = /\b(\d{4})-(\d{2})-(\d{2})\b/.exec(text);
    if (m) return isoDate(+m[1], +m[2], +m[3]);
    m = /\b([A-Za-z]{3})[a-z]*\.? (\d{1,2}),? (\d{4})\b/.exec(text);
    if (m && months.includes(m[1].toLowerCase())) return isoDate(+m[3], months.indexOf(m[1].toLowerCase()) + 1, +m[2]);
    m = /\b(\d{1,2}) ([A-Za-z]{3})[a-z]*\.? (\d{4})\b/.exec(text);
    if (m && months.includes(m[2].toLowerCase())) return isoDate(+m[3], months.indexOf(m[2].toLowerCase()) + 1, +m[1]);
    return null;
  }

  // selectionOf returns the key of the selected option among the reading's
  // options, or '' when none of them is selected. Never the page's text.
  function selectionOf(el, options) {
    let label = '';
    if (el instanceof HTMLSelectElement) {
      label = el.selectedIndex < 0 ? '' : textOf(el.options[el.selectedIndex]);
    } else {
      const radios = isInput(el, 'radio') || role(el) === 'radio' ? [el] : [...el.querySelectorAll('input[type=radio], [role=radio]')];
      const checked = radios.find(radio => radio.checked === true || radio.getAttribute('aria-checked') === 'true');
      label = checked ? accessibleName(checked) : '';
    }
    if (label === '') return '';
    return Object.keys(options).find(key => norm(options[key]) === label) ?? '';
  }

  function reading(r) {
    if (r.kind === 'count') {
      const found = find(r.control);
      return found.ambiguous ? null : found.length;
    }
    if (r.kind === 'match' && r.list) {
      const found = find(r.control);
      if (found.ambiguous) return null;
      const items = new Set(found.map(valueOf));
      return { missing: r.value.filter(item => !items.has(item)) };
    }
    const el = one(r.control);
    if (!el) return null;
    switch (r.kind) {
      case 'set': return isSet(el);
      case 'date': return dateOf(el);
      case 'selection': return selectionOf(el, r.options);
      case 'match': return { equal: valueOf(el) === norm(r.value ?? '') };
    }
    return null;
  }

  function read() {
    const lang = (document.documentElement.lang || '').toLowerCase().split('-')[0];
    const states = tables.states.filter(state => exactlyOne(find(state.recognize))).map(state => state.id);
    const steps = {};
    for (const step of tables.steps) {
      if (!exactlyOne(find(step.recognize))) continue;
      const readings = {};
      for (const [name, r] of Object.entries(step.read)) readings[name] = reading(r);
      steps[step.id] = readings;
    }
    return { page: 'ok', lang: /^[a-z]{0,8}$/.test(lang) ? lang : '', states, steps };
  }

  function setValue(el, prototype, property, value) {
    Object.getOwnPropertyDescriptor(prototype, property).set.call(el, value);
    el.dispatchEvent(new Event('input', { bubbles: true }));
    el.dispatchEvent(new Event('change', { bubbles: true }));
  }

  // apply sets one control. It clicks only a checkbox or radio input, which
  // submits nothing. It returns why it stopped, or null.
  function apply(el, set, value) {
    switch (set) {
      case 'text':
        if (!textInput(el) || el.readOnly) return 'kind';
        setValue(el, Object.getPrototypeOf(el), 'value', value);
        return null;
      case 'option': {
        if (el instanceof HTMLSelectElement) {
          const options = [...el.options].filter(option => textOf(option) === norm(value));
          if (options.length !== 1) return options.length ? 'many' : 'option';
          if (options[0].disabled) return 'disabled';
          setValue(el, HTMLSelectElement.prototype, 'selectedIndex', options[0].index);
          return null;
        }
        const radios = [...el.querySelectorAll('input[type=radio]')].filter(radio => guideMatcher.rendered(radio) && accessibleName(radio) === norm(value));
        if (radios.length !== 1) return radios.length ? 'many' : 'option';
        if (disabled(radios[0])) return 'disabled';
        if (!radios[0].checked) radios[0].click();
        return null;
      }
      case 'check':
        if (!isInput(el, 'checkbox', 'radio')) return 'kind';
        if (!el.checked) el.click();
        return null;
    }
    return 'kind';
  }

  async function fill(step, field, value) {
    const f = step && step.fill[field];
    if (!f) return { stopped: 'call' };
    const { el, stopped: missing } = target(step, f.control);
    if (missing) return { stopped: missing };
    if (disabled(el)) return { stopped: 'disabled' };
    let left = false;
    const leave = () => { left = true; };
    addEventListener('pagehide', leave);
    addEventListener('beforeunload', leave);
    try {
      const stopped = apply(el, f.set, value);
      if (stopped) return { stopped };
      // Let the page react before the result counts.
      await new Promise(resolve => setTimeout(resolve, 50));
      if (left || !onPage()) return { stopped: 'navigated' };
      return { ok: true };
    } finally {
      removeEventListener('pagehide', leave);
      removeEventListener('beforeunload', leave);
    }
  }

  function relay(step) {
    if (!step || !step.next) return { stopped: 'call' };
    const { el, stopped } = target(step, step.next);
    if (stopped) return { stopped };
    if (!['button', 'link'].includes(role(el))) return { stopped: 'kind' };
    if (disabled(el)) return { stopped: 'disabled' };
    el.click();
    return { ok: true };
  }

  function token(step) {
    if (!step || !step.token) return { stopped: 'call' };
    const { el, stopped } = target(step, step.token);
    if (stopped) return { stopped };
    return { token: textInput(el) ? el.value.trim() : textOf(el) };
  }

  switch (input.call) {
    case 'read': return read();
    case 'fill': return fill(stepOf(input.step), input.field, input.value);
    case 'relay': return relay(stepOf(input.step));
    case 'token': return token(stepOf(input.step));
  }
  return { stopped: 'call' };
}

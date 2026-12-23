// The guide's page script. It is one fixed script: the host passes the
// recipe's tables as data with each call, so the same script serves every
// recipe. It reads states, counts, and dates, never a field's text, except
// the token field on the call that reads the token. It acts on a control
// only when exactly one matches, and it never presses a button except the
// one relayed click.
async function guidePage(input) {
  const { find, exactlyOne, norm, role, accessibleName, textOf, rendered, disabled } = guideMatcher;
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
  if (!onPage()) return input.call === 'fill' ? { stopped: 'navigated' } : { page: 'outside' };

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
  const pause = ms => new Promise(resolve => setTimeout(resolve, ms));

  // waitFor polls check until it returns something, for at most ms: a menu
  // that the page draws after its button's click.
  async function waitFor(check, ms = 1500) {
    const start = performance.now();
    for (;;) {
      const found = check();
      if (found || performance.now() - start >= ms) return found;
      await pause(50);
    }
  }

  // labelScore says how well a control's text names an option's label:
  // 3 alike; 2 the label, then a space or a bracket, as in "90 days (Mar 01,
  // 2027)"; 1 the label after a colon or a space, as in "Access: Read and
  // write"; 0 not at all.
  function labelScore(text, label) {
    text = norm(text);
    label = norm(label);
    if (!label) return 0;
    if (text === label) return 3;
    if (text.startsWith(label) && /^[\s(]/.test(text.slice(label.length))) return 2;
    if (text.endsWith(label) && /[\s:]$/.test(text.slice(0, text.length - label.length))) return 1;
    return 0;
  }

  // best returns the items whose text names label best, or none.
  function best(items, textOfItem, label) {
    const scored = items.map(item => ({ item, score: labelScore(textOfItem(item), label) })).filter(x => x.score > 0);
    const top = Math.max(0, ...scored.map(x => x.score));
    return scored.filter(x => x.score === top).map(x => x.item);
  }

  // A popup button opens a menu, a list, or a dialog of choices that the
  // page draws, such as GitHub's expiry and permission menus.
  const isPopupButton = el => role(el) === 'button' && !['', 'false'].includes(norm(el.getAttribute('aria-haspopup')));
  function popupButtonOf(el) {
    if (isPopupButton(el)) return el;
    const inside = [...el.querySelectorAll('[aria-haspopup]')].filter(b => isPopupButton(b) && rendered(b));
    return inside.length === 1 ? inside[0] : null;
  }
  const itemRoles = ['menuitemradio', 'menuitemcheckbox', 'menuitem', 'option'];
  // menuItems returns the choices of the menu that button opened: the
  // menu it controls, or the one labelled by it, or, failing both, every
  // open menu or list on the page.
  function menuItems(button) {
    const open = [...document.querySelectorAll('[role=menu], [role=listbox]')].filter(rendered);
    const controlled = norm(button.getAttribute('aria-controls')).split(' ').filter(Boolean)
      .map(id => document.getElementById(id)).filter(el => el && rendered(el));
    const labelled = button.id ? open.filter(menu => norm(menu.getAttribute('aria-labelledby')).split(' ').includes(button.id)) : [];
    const menus = controlled.length ? controlled : labelled.length ? labelled : open;
    return menus.flatMap(menu => [...menu.querySelectorAll('*')].filter(item => itemRoles.includes(role(item)) && rendered(item)));
  }

  // submits reports whether a click on el could submit a form or leave the
  // page: a form's button without type="button", a submit or image input,
  // or a link.
  const submits = el => (el instanceof HTMLButtonElement && el.type === 'submit' && !!el.form) ||
    isInput(el, 'submit', 'image') || !!el.closest('a[href]');

  // choose opens a popup button's menu and clicks the one choice that
  // label names. It never clicks anything that submits or leaves the page.
  async function choose(button, label) {
    if (submits(button)) return 'kind';
    if (disabled(button)) return 'disabled';
    if (button.getAttribute('aria-expanded') !== 'true') button.click();
    const items = await waitFor(() => {
      const found = best(menuItems(button), accessibleName, label);
      return found.length ? found : null;
    });
    if (!items || items.length !== 1) {
      if (button.getAttribute('aria-expanded') === 'true') button.click();
      return items ? 'many-options' : 'option';
    }
    const item = items[0];
    if (submits(item)) {
      if (button.getAttribute('aria-expanded') === 'true') button.click();
      return 'kind';
    }
    if (disabled(item)) return 'disabled';
    // A choice that is already chosen stays chosen: in a list that chooses
    // several, such as GitHub's Add permissions, a click would unchoose it.
    const chosen = ['aria-selected', 'aria-checked'].some(name => item.getAttribute(name) === 'true');
    if (!chosen) item.click();
    // A list that chooses several stays open; close it as a person would.
    await pause(50);
    if (button.getAttribute('aria-expanded') === 'true' && rendered(button)) button.click();
    return null;
  }

  const dateInputsOf = el => [...el.querySelectorAll('input[type=date]')].filter(rendered);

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
  // dateOf reads a date: a date field's value, the one date field that an
  // element shows, its datetime, or the first date in its text.
  function dateOf(el) {
    if (!(el instanceof HTMLInputElement)) {
      const inputs = dateInputsOf(el);
      if (inputs.length === 1 && inputs[0].value) el = inputs[0];
    }
    if (isInput(el, 'date') && !el.validity.valid) return null;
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
  // options, or '' when none of them is selected. Never the page's text. A
  // popup button shows its choice in its own text, which the option's
  // label names alone or with more, as in "Access: Read and write".
  function selectionOf(el, options) {
    let label = '';
    if (el instanceof HTMLSelectElement) {
      label = el.selectedIndex < 0 ? '' : textOf(el.options[el.selectedIndex]);
    } else {
      const radios = isInput(el, 'radio') || role(el) === 'radio' ? [el] : [...el.querySelectorAll('input[type=radio], [role=radio]')];
      const popup = radios.length === 0 ? popupButtonOf(el) : null;
      if (popup) {
        const shown = accessibleName(popup);
        const scored = Object.keys(options).map(key => ({ key, score: labelScore(shown, options[key]) })).filter(x => x.score > 0);
        const top = Math.max(0, ...scored.map(x => x.score));
        const winners = scored.filter(x => x.score === top);
        return winners.length === 1 ? winners[0].key : '';
      }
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

  // apply sets one control. It clicks only a checkbox or radio input, a
  // popup button, and the menu choice it opens, none of which submits. It
  // returns why it stopped, or null.
  async function apply(el, set, value, option) {
    switch (set) {
      case 'text':
        if (!textInput(el)) return 'kind';
        if (el.readOnly) return 'disabled';
        setValue(el, Object.getPrototypeOf(el), 'value', value);
        return null;
      case 'option': {
        if (el instanceof HTMLSelectElement) {
          const options = [...el.options].filter(option => textOf(option) === norm(value));
          if (options.length !== 1) return options.length ? 'many-options' : 'option';
          if (options[0].disabled || options[0].parentElement?.matches('optgroup:disabled')) return 'disabled';
          setValue(el, HTMLSelectElement.prototype, 'selectedIndex', options[0].index);
          return null;
        }
        const all = [...el.querySelectorAll('input[type=radio]')].filter(radio => rendered(radio));
        const popup = all.length === 0 ? popupButtonOf(el) : null;
        if (popup) return choose(popup, value);
        const radios = all.filter(radio => accessibleName(radio) === norm(value));
        if (radios.length !== 1) return radios.length ? 'many-options' : 'option';
        if (disabled(radios[0])) return 'disabled';
        if (!radios[0].checked) radios[0].click();
        return null;
      }
      case 'check':
        if (!isInput(el, 'checkbox', 'radio')) return 'kind';
        if (!el.checked) el.click();
        return null;
      case 'date': {
        // A date field, or the one that the control shows, once its option
        // is chosen when it shows none yet, as GitHub's Custom expiry.
        const one = () => {
          if (isInput(el, 'date')) return el;
          const inputs = dateInputsOf(el);
          return inputs.length === 1 ? inputs[0] : null;
        };
        let input = one();
        if (!input && option && !isInput(el, 'date')) {
          const stopped = await apply(el, 'option', option);
          if (stopped) return stopped;
          input = await waitFor(one);
        }
        if (!input) return 'kind';
        if (input.readOnly || disabled(input)) return 'disabled';
        setValue(input, HTMLInputElement.prototype, 'value', value);
        if (input.value !== value || input.validity.rangeUnderflow || input.validity.rangeOverflow) return 'invalid';
        return null;
      }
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
      const stopped = await apply(el, f.set, value, f.option);
      if (left || !onPage()) return { stopped: 'navigated' };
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

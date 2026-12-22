// Runs only in the guide content world. Only a capture serializes the document.
async function guideStudioPage(input) {
  const { accessibleName, find, labelTexts, norm, rendered, role, textOf, disabled } = guideMatcher;
  if (location.protocol !== 'https:' || location.origin !== input.origin) return { page: 'outside' };
  const state = guideStudioListen();
  const mark = 'data-guide-studio';

  const placeholder = { token: 'TOKEN_PLACEHOLDER', email: 'email-placeholder', session: 'SCRUBBED', ip: '192.0.2.1' };
  const maskInControl = new Set();
  // An email's @ may also be written %40, &#64;, &#x40;, or \u0040. A
  // domain that ends in a file extension is an asset name such as
  // octocat@2x.png.
  const AT = String.raw`(?:[@＠]|%40|&(?:amp;)?#0*64;|&(?:amp;)?#x0*40;|&(?:amp;)?commat;|\\u0040)`;
  const emailPattern = () => new RegExp(String.raw`[A-Za-z0-9._%+-]+${AT}[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.(?!(?:png|jpe?g|gif|svg|webp|avif|ico|m?js|css|map|json|html?|woff2?|ttf)\b)[A-Za-z]{2,}`, 'gi');
  const holdsToken = text => text.search(providerToken) !== -1;
  // An IPv4 address, not part of a longer dotted number; a sentence may
  // end after it.
  const IPV4 = /(?<!\w|\d\.)(?:(?:25[0-5]|2[0-4]\d|1?\d?\d)\.){3}(?:25[0-5]|2[0-4]\d|1?\d?\d)(?!\w|\.\d)/g;

  const interactive = 'button, a[href], select, summary, [role=button], [role=link], [role=checkbox], [role=radio], [role=tab], [role=menuitem], [role=option], [role=switch], [role=combobox]';

  function subject(el) {
    return el instanceof Element ? el.closest('label')?.control ?? el.closest(interactive) ?? el : null;
  }
  const hovered = ['pointermove', 'pointerover', 'mousemove', 'mouseover'];

  function pick(take, target = subject, outline = el => el) {
    finishPick(null);
    state.selection = null;
    state.playOutline?.clear();
    const address = location.href;
    const shield = input.call === 'point' ? pickShield() : null;
    if (shield && !shield.attach()) return { page: 'changed' };
    return new Promise(resolve => {
      const block = event => {
        event.stopImmediatePropagation();
        event.preventDefault();
      };
      const leave = () => finishPick(null);
      addEventListener('pagehide', leave, { once: true });
      state.pick = {
        purpose: input.call,
        shield,
        revision: input.revision,
        // handle takes each event of guideStudioTypes while pick mode is on.
        handle(event) {
          if (location.href !== address) {
            this.finish(null);
            return;
          }
          if (event.type.startsWith('key')) {
            if (input.call === 'point' || event.key === 'Escape') block(event);
            if (event.type === 'keydown' && event.key === 'Escape') this.finish(null);
            return;
          }
          block(event);
          if (hovered.includes(event.type)) {
            const el = target(shield ? shield.target(event) : event.target);
            if (el !== this.hovered) {
              this.hovered = el;
              state.pickOutline?.clear();
              if (el) drawOutlines([outline(el)], 'pick');
            }
          } else if (event.type === 'click') this.finish(target(shield ? shield.target(event) : event.target));
        },
        finish(el) {
          removeEventListener('pagehide', leave);
          shield?.close();
          state.pickOutline?.clear();
          state.pick = null;
          try {
            resolve(el ? Promise.resolve(take(el)).catch(() => ({ page: 'changed' })) : { page: 'ok', cancelled: true });
          } catch {
            resolve({ page: 'changed' });
          }
        },
      };
    });
  }
  function finishPick(el) {
    if (state.pick) state.pick.finish(el);
  }

  // An iframe's input events never reach our listeners, including an
  // iframe inside a closed shadow root. Intercept the physical gesture in
  // the top layer, then hit-test underneath for a main-document element.
  function pickShield() {
    const box = document.createElement('div');
    box.setAttribute(mark, 'pick-shield');
    box.popover = 'manual';
    box.style.cssText = 'position:fixed;inset:0;margin:0;width:100%;height:100%;max-width:none;max-height:none;' +
      'padding:0;border:0;background:transparent;overflow:hidden;pointer-events:auto';
    const modals = new MutationObserver(() => {
      if (state.pick?.shield === shield && !shield.attach()) finishPick(null);
    });
    const shield = {
      attach() {
        box.remove();
        const hosts = [...document.querySelectorAll('dialog:modal')].reverse();
        if (hosts.length === 0) hosts.push(document.documentElement);
        for (const host of hosts) {
          host.append(box);
          try {
            box.showPopover();
            // A popover can be open but inert if it is outside the active
            // native modal. Prove it receives the gesture before arming.
            if (document.elementFromPoint(innerWidth / 2, innerHeight / 2) === box) {
              modals.observe(document, { subtree: true, attributes: true, attributeFilter: ['open'] });
              return true;
            }
          } catch {}
          box.remove();
        }
        return false;
      },
      detach() { box.remove(); },
      close() {
        modals.disconnect();
        this.detach();
      },
      target(event) {
        if (event.target !== box) return event.target;
        box.style.pointerEvents = 'none';
        try {
          const el = document.elementFromPoint(event.clientX, event.clientY);
          return el?.matches('iframe, frame') ? null : el;
        } finally {
          box.style.pointerEvents = 'auto';
        }
      },
    };
    return shield;
  }

  function withoutPickShield(read) {
    const shield = state.pick?.shield;
    shield?.detach();
    try {
      return read();
    } finally {
      if (shield && !shield.attach()) finishPick(null);
    }
  }

  // ---- Pointing ----

  const testIDAttributes = ['data-testid', 'data-test-id', 'data-test'];
  const stableID = el => pointID.test(el.id) ? el.id : '';
  const stableTestID = el => testIDAttributes.find(attr => {
    const value = el.getAttribute(attr);
    return value && pointTestID.test(value) && !numberedPart.test(value);
  });
  const stable = el => stableID(el) || stableTestID(el);
  const inputIs = (el, ...types) => el instanceof HTMLInputElement &&
    types.includes((el.getAttribute('type') || 'text').toLowerCase());
  const textInput = el => inputIs(el, 'text', 'search', 'email', 'url', 'tel', 'password', 'number') || el instanceof HTMLTextAreaElement;
  const popup = el => role(el) === 'button' && !['', 'false'].includes(norm(el.getAttribute('aria-haspopup')));
  const radios = (el, fill) => [...el.querySelectorAll(fill ? 'input[type=radio]' : 'input[type=radio], [role=radio]')].filter(rendered);
  const popups = el => [...el.querySelectorAll('[aria-haspopup]')].filter(b => popup(b) && rendered(b));
  const submits = el => !!el.closest('a[href]') || inputIs(el, 'submit', 'image') ||
    el instanceof HTMLButtonElement && el.type === 'submit' && !!el.form;
  const hasOptionControl = (el, fill) => {
    if (radios(el, fill).length) return true;
    const buttons = popups(el);
    return buttons.length === 1 && (!fill || !submits(buttons[0]));
  };

  function pointTarget(raw, jobs) {
    if (jobs[0] === 'marker') return raw instanceof Element ? raw : null;
    const el = subject(raw);
    if (!el || !['choose', 'dateOption'].includes(jobs[0])) return el;
    const ancestors = [];
    for (let at = el; at && at !== document.body && at !== document.documentElement; at = at.parentElement) ancestors.push(at);
    if (jobs[0] === 'dateOption') {
      return ancestors.find(at => stable(at) && hasOptionControl(at, true) && at.querySelector('input[type=date]')) ?? el;
    }
    if (popup(el)) {
      return ancestors.slice(1).find(at => stable(at) && popups(at).length === 1) ?? el;
    }
    if (inputIs(el, 'radio') || role(el) === 'radio') {
      const name = el.getAttribute('name');
      const complete = name && [...document.querySelectorAll('input[type=radio], [role=radio]')]
        .filter(radio => radio.getAttribute('name') === name && rendered(radio));
      if (complete) {
        const groups = ancestors.slice(1).filter(at => {
          const members = radios(at, false);
          return members.length === complete.length && members.every(radio => complete.includes(radio));
        });
        return groups.find(stable) ?? groups.find(at => ['group', 'radiogroup'].includes(role(at))) ?? el;
      }
    }
    return el;
  }

  function serves(el, job) {
    if (disabled(el) && (['dateOption', 'check', 'text', 'date', 'next'].includes(job) ||
        job === 'choose' && input.chooseFill)) return false;
    switch (job) {
      case 'dateOption': return stable(el) && hasOptionControl(el, true) && !!el.querySelector('input[type=date]');
      case 'choose':
        return el instanceof HTMLSelectElement ||
          (!input.chooseFill && (inputIs(el, 'radio') || role(el) === 'radio')) ||
          (popup(el) ? !input.chooseFill || !submits(el) : hasOptionControl(el, input.chooseFill));
      case 'check': return inputIs(el, 'checkbox', 'radio');
      case 'text': return textInput(el) && !el.readOnly;
      case 'date': {
        const dates = inputIs(el, 'date') ? [el] : [...el.querySelectorAll('input[type=date]')].filter(rendered);
        return dates.length === 1 && !dates[0].readOnly && !disabled(dates[0]);
      }
      case 'next': return ['button', 'link'].includes(role(el));
      case 'set': return inputIs(el, 'checkbox', 'radio') || el instanceof HTMLSelectElement || textInput(el) || el.hasAttribute('aria-checked');
      default: return true;
    }
  }

  async function point(el) {
    const jobs = input.jobs ?? [];
    const refused = jobs.find(job => !serves(el, job));
    if (refused) return { page: 'ok', refused };
    // A scrub source may have changed since Go collected at the start of
    // the pick. Use its current values here without returning them.
    await collect();
    preparePersonal();
    const candidates = [];
    const changed = (s, address = false) => scrub(s, personal, {}, 0, address) !== s;
    const quoteable = s => s && !pointBadQuote.test(s);
    const held = (shape, reason) => candidates.push({ shape, held: reason });
    function add(shape, matcher, parts = [], target = el) {
      if (parts.some(s => changed(s)) || changed(JSON.stringify(matcher))) {
        held(shape, 'value');
        return;
      }
      const found = find(matcher);
      candidates.push({ shape, matcher, count: Math.min(found.length, 100),
        ambiguous: !!found.ambiguous, target: found.length === 1 && found[0] === target });
    }
    function addressMatcher(tag, attr, raw) {
      if (!quoteable(raw)) return {};
      const beforeQuery = raw.split('?')[0].split('#')[0];
      const authority = pointAuthority.exec(beforeQuery)?.[0] ?? '';
      let path = beforeQuery.slice(authority.length);
      let prefix = beforeQuery !== raw;
      let cut = 0;
      for (const part of path.split('/')) {
        if (digitSegment.test(part) || changed(part)) {
          path = path.slice(0, cut);
          prefix = true;
          if (!path || path === '/') return { reason: digitSegment.test(part) ? 'number' : 'value' };
          break;
        }
        cut += part.length + 1;
      }
      const address = authority + path;
      if (!address || prefix && (!path || path === '/')) return { reason: 'value' };
      if (changed(address, true)) return { reason: 'value' };
      return { matcher: { css: `${tag}[${attr}${prefix ? '^=' : '='}"${address}"]` }, address };
    }
    const form = el.form && addressMatcher('form', 'action', el.form.getAttribute('action'));
    function scoped(shape, matcher, parts) {
      if (form?.reason) held(shape, form.reason);
      if (form?.matcher) add(shape, { ...matcher, within: form.matcher }, [...parts, form.address]);
    }
    function id() {
      const value = stableID(el);
      if (value) add('id', { css: '#' + value }, [value]);
    }
    function testID() {
      const attr = stableTestID(el);
      if (!attr) return;
      const value = el.getAttribute(attr);
      add('testId', { css: `[${attr}="${value}"]` }, [value]);
    }
    const privateName = jobs.includes('token') || protectedPointName(el);
    const elementRole = knownRoles.has(role(el)) ? role(el) : '';
    const name = privateName ? '' : spokenName(el);
    function text() {
      if (elementRole && name && Array.from(name).length <= 80) add('text', { role: elementRole, text: name }, [name]);
    }
    function fieldLabel() {
      if (privateName) return;
      const label = labelTexts(el).find(s => s && Array.from(s).length <= 80);
      if (label) add('label', { label }, [label]);
    }
    const control = el.matches('input, textarea, select');
    const field = el.getAttribute('name');
    const sharedChoice = inputIs(el, 'radio') ||
      inputIs(el, 'checkbox') && field && find({ named: field }).length > 1;
    const job = jobs[0];
    if (job === 'marker') {
      const markerForm = el.closest('form');
      const action = addressMatcher('form', 'action', markerForm?.getAttribute('action'));
      if (action.reason) held('form', action.reason);
      if (action.matcher) add('form', action.matcher, [action.address], markerForm);
      testID();
      if (control && quoteable(field)) add('field', { named: field }, [field]);
      if (!popup(el) && !el.matches('time') && !inputIs(el, 'date')) text();
    } else if (job === 'next') {
      if (el.matches('a[href]')) {
        const link = addressMatcher('a', 'href', el.getAttribute('href'));
        if (link.reason) held('link', link.reason);
        if (link.matcher) add('link', link.matcher, [link.address]);
      } else if (el.matches('[type="submit"]')) {
        scoped('submit', { css: '[type="submit"]' }, []);
      }
      testID(); id(); text();
    } else if (job === 'dateOption' || job === 'choose' && !(el instanceof HTMLSelectElement)) {
      id(); testID();
      // A popup's name is its current value, even when it has no container.
      if (!popup(el) && !control && role(el) !== 'radio') text();
    } else if (control) {
      if (quoteable(field)) {
        if (sharedChoice && ['check', 'set'].includes(job)) {
          const value = el.getAttribute('value');
          if (protectedAttribute(el, 'value', credentialCarrier(el))) {
            held('nameValue', 'value');
          } else if (quoteable(value)) {
            const matcher = { css: `input[name="${field}"][value="${value}"]` };
            scoped('formNameValue', matcher, [field, value]);
            add('nameValue', matcher, [field, value]);
          }
        } else {
          scoped('formField', { named: field }, [field]);
          add('field', { named: field }, [field]);
        }
      }
      id(); testID(); fieldLabel();
    } else {
      testID(); id();
    }
    const words = pageWords(el, name);
    const kind = textInput(el) ? 'text' : inputIs(el, 'date') ? 'date' :
      el instanceof HTMLSelectElement ? 'select' : popup(el) ? 'popup' :
      ['checkbox', 'radio', 'button', 'link'].includes(elementRole) ? elementRole :
      hasOptionControl(el, false) ? 'choices' : 'other';
    return { page: 'ok', element: { ...words, kind }, candidates };
  }

  // ---- Fixtures ----

  // serialize returns the document as rendered: each control's live value,
  // checked state, and selection as attributes, without scripts, frames,
  // inline handlers, the studio's outlines, or a password's value.
  function serialize(personal, tally) {
    const clone = document.documentElement.cloneNode(true);
    const live = [...document.documentElement.querySelectorAll('input, textarea, select')];
    const copies = [...clone.querySelectorAll('input, textarea, select')];
    live.forEach((el, i) => {
      const copy = copies[i];
      if (el instanceof HTMLInputElement && (state.isPassword(el) || el.type === 'file')) {
        copy.removeAttribute('value');
        return;
      }
      if (el instanceof HTMLInputElement) {
        const type = (el.getAttribute('type') || 'text').toLowerCase();
        if (type === 'checkbox' || type === 'radio') copy.toggleAttribute('checked', el.checked);
        else copy.setAttribute('value', maskInControl.has(el) ? conceal(el.value, tally) : el.value);
      } else if (el instanceof HTMLTextAreaElement) {
        copy.textContent = maskInControl.has(el) ? conceal(el.value, tally) : el.value;
      } else if (el instanceof HTMLSelectElement) {
        [...el.options].forEach((option, j) => copy.options[j].toggleAttribute('selected', option.selected));
      }
    });
    for (const el of clone.querySelectorAll(`script, iframe, frame, template, [${mark}]`)) el.remove();
    for (const br of clone.querySelectorAll('wbr')) br.remove();
    clone.normalize();
    scrubTree(clone, personal, tally, 0);
    return '<!DOCTYPE html>\n' + clone.outerHTML + '\n';
  }

  const escapeRegExp = value => value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  function patternFor(value) {
    const words = value.trim().split(/\s+/u).map(escapeRegExp).join('[\\s+]+');
    if (/^\d+$/.test(value)) return new RegExp(`(?<!\\d)${words}(?!\\d)`, 'g');
    const word = ['point', 'inspect'].includes(input.call) ? 'A-Za-z0-9' : 'A-Za-z0-9_-';
    return new RegExp(`(?:(?<![${word}])|(?<=<!--))${words}(?:(?![${word}])|(?=-->))`, 'giu');
  }

  const controls = new Set(['input', 'textarea', 'select', 'button', 'option']);
  const masked = value => value === '' || value === placeholder.session || value === placeholder.token;
  function matchesKey(key, whole) {
    return decodedKeyMatches(key, name => whole ? credentialKey.exec(name)?.[0] === name : credentialKey.test(name));
  }
  function decodedKeyMatches(key, matches) {
    if (!key) return false;
    if (!encodingStart.test(key)) return matches(key);
    let sensitive = false;
    guideStudioRedact(key, view => { if (matches(view)) sensitive = true; });
    return sensitive;
  }
  const isCredentialKey = key => matchesKey(key, false);
  function credentialAttribute(name) {
    return decodedKeyMatches(name, s => {
      const lower = s.toLowerCase();
      const key = lower.startsWith('data-') ? lower.slice(5) : lower;
      const suffix = key.slice(Math.max(key.lastIndexOf('-'), key.lastIndexOf('_')) + 1);
      return wholeCredentialKey.test(s) || wholeCredentialKey.test(key) || wholeCredentialKey.test(suffix);
    });
  }
  function credentialCarrier(el) {
    if (el.localName === 'clipboard-copy' || (el.localName === 'input' && el.type === 'hidden')) return 'all';
    const marked = controls.has(el.localName) && el.getAttributeNames().some(credentialAttribute);
    if (el.localName === 'option') {
      const select = el.closest('select');
      return (select && credentialCarrier(select)) || (marked && 'opaque');
    }
    if (el.localName === 'select' || (el.localName === 'input' && ['checkbox', 'radio'].includes(el.type))) {
      // Choice IDs describe the permission or setting, not a secret.
      // A credential field name (e.g. sid) identifies its own payload.
      return matchesKey(el.name, true) ? 'all' : marked && 'opaque';
    }
    return (marked || ['name', 'id', 'property', 'http-equiv'].some(name => isCredentialKey(el.getAttribute(name))) ||
      (el instanceof HTMLInputElement && state.isPassword(el))) && 'all';
  }
  const protects = (carrier, value) => carrier === 'all' || (carrier === 'opaque' && !plainChoice.test(value));
  function protectedAttribute(el, name, carrier) {
    if (credentialAttribute(name)) return true;
    if (!carrier) return false;
    if (el.localName === 'meta') return name === 'content';
    return name === 'value' && (controls.has(el.localName) || el.localName === 'clipboard-copy') && protects(carrier, el.getAttribute(name));
  }
  function credentialParameters(view, found, address, personalSpans, offset = 0) {
    for (const m of view.matchAll(bearer)) {
      if (!masked(m[1])) found(m.index + m[0].length - m[1].length, m.index + m[0].length);
    }
    // A typed URL supplies a boundary only for matches starting inside it.
    // A CSS url() appearing *inside* a password cannot truncate that password.
    const urls = address ? [] : [...view.matchAll(embeddedURL)].map(m => m.indices.slice(1).find(Boolean));
    function urlEnd(start) {
      if (address) return view.length;
      return urls.find(([a, b]) => a <= start && start <= b)?.[1];
    }
    function valueAt(start, path, endOfURL) {
      const rest = view.slice(start, endOfURL);
      if (endOfURL !== undefined) return (path ? urlPathValue : urlParameterValue).exec(rest)[0];
      if (path) return textPathValue.exec(rest)[0];
      let end = start + assignmentValue.exec(rest)[0].length;
      // A known name can carry the credential past its first space. Finish
      // the last word as well, so punctuation cannot become mask residue.
      for (const span of personalSpans) {
        if (span.start < offset + end && span.end > offset + end && span.end <= offset + view.length) {
          end = span.end - offset;
          end += unquotedValue.exec(view.slice(end))[0].length;
        }
      }
      return view.slice(start, end);
    }
    for (const m of view.matchAll(parameter)) {
      if (!isCredentialKey(m[1])) continue;
      const start = m.index + m[0].length;
      const endOfURL = urlEnd(start);
      if (endOfURL === undefined && parameterOperator.test(view.slice(start - 2, start + 1))) continue;
      const value = valueAt(start, false, endOfURL);
      const quoted = value.length >= 2 && (value[0] === '"' || value[0] === "'") && value.at(-1) === value[0];
      const payload = quoted ? value.slice(1, -1) : value;
      if (payload !== placeholder.session && payload !== placeholder.token) found(start, start + value.length);
    }
    for (const m of view.matchAll(resetPath)) {
      const start = m.index + m[0].length;
      const value = valueAt(start, true, urlEnd(start));
      if (!masked(value)) found(start, start + value.length);
    }
  }
  function conceal(value, tally) {
    if (masked(value)) return value;
    tally.session = (tally.session ?? 0) + 1;
    return placeholder.session;
  }

  function scrubOption(option, carrier, tally) {
    const value = option.value;
    if (!protects(carrier, value)) return;
    const text = option.textContent;
    // The label normally stays public. Remove a copy of the payload from
    // it too; with no value attribute the text itself supplies the payload.
    const label = option.getAttribute('label');
    if (!masked(value) && label?.includes(value)) {
      option.setAttribute('label', label.replaceAll(value, () => conceal(value, tally)));
    }
    const needle = carrier === 'all' || !option.hasAttribute('value') ? text : value;
    if (masked(needle) || !text.includes(needle)) return;
    // Keep the option's elements intact even if a match crosses text nodes.
    const walker = document.createTreeWalker(option, NodeFilter.SHOW_TEXT);
    let offset = 0, start = text.indexOf(needle);
    while (start >= 0 && walker.nextNode()) {
      const node = walker.currentNode;
      const end = offset + node.length;
      let from = 0, clean = '';
      while (start >= 0 && start < end) {
        if (start >= offset) clean += node.data.slice(from, start - offset) + conceal(needle, tally);
        from = Math.min(start + needle.length, end) - offset;
        if (start + needle.length > end) break;
        start = text.indexOf(needle, start + needle.length);
      }
      node.data = clean + node.data.slice(from);
      offset = end;
    }
  }

  // Only an inert clone or template is edited. Reuse the same carrier
  // semantics for markup inside a decoded attribute, never a live page.
  function scrubTree(root, personal, tally, depth) {
    if (depth > 8) throw new Error('Nested markup');
    const elements = [...root.querySelectorAll('*')];
    if (root.nodeType === Node.ELEMENT_NODE) elements.unshift(root);
    for (const el of elements) {
      const carrier = credentialCarrier(el);
      if (el.localName === 'template') scrubTree(el.content, personal, tally, depth + 1);
      if (carrier && el.localName === 'textarea') el.textContent = conceal(el.textContent, tally);
      if (carrier && el.localName === 'option') scrubOption(el, carrier, tally);
      for (const name of el.getAttributeNames()) {
        if (!depth && name.toLowerCase().startsWith('on')) {
          el.removeAttribute(name);
          continue;
        }
        const raw = el.getAttribute(name);
        let clean = scrub(raw, personal, tally, depth, addressAttribute.test(name));
        if (protectedAttribute(el, name, carrier)) clean = conceal(clean, tally);
        if (clean !== raw) el.setAttribute(name, clean);
      }
    }
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_COMMENT);
    while (walker.nextNode()) {
      const node = walker.currentNode;
      const clean = scrub(node.data, personal, tally, depth);
      if (clean !== node.data) node.data = clean;
    }
  }
  // Walk the literals, including duplicate members. Editing the original
  // spans keeps unrelated whitespace and integers beyond Number precision.
  function isJSON(view) {
    const first = view.trimStart()[0];
    if (first !== '{' && first !== '[') return false;
    try { JSON.parse(view); return true; } catch { return false; }
  }
  function inspectJSON(view, personal, depth, replace) {
    const tokens = [...view.matchAll(jsonToken)];
    const protectedAt = new Set();
    const containers = [];
    const ends = new Map();
    for (const m of tokens) {
      const raw = m[0];
      if (raw === '{' || raw === '[') {
        containers.push({start: m.index, sensitive: false, values: []});
      } else if (raw === '}' || raw === ']') {
        const parent = containers.pop();
        ends.set(parent.start, m.index + 1);
        if (parent.sensitive) for (const pos of parent.values) protectedAt.add(pos);
      } else if (raw[0] === '"') {
        const end = m.index + raw.length;
        const colon = jsonColon.exec(view.slice(end));
        if (!colon) continue;
        const pos = end + colon[0].length;
        const key = JSON.parse(raw);
        if (isCredentialKey(key)) protectedAt.add(pos);
        const parent = containers.at(-1);
        if (key === 'value') parent.values.push(pos);
        if (key === 'name') {
          const name = jsonStringStart.exec(view.slice(pos));
          if (name && isCredentialKey(JSON.parse(name[0]))) parent.sensitive = true;
        }
      }
    }
    for (const m of tokens) {
      const raw = m[0];
      if (protectedAt.has(m.index)) {
        if (raw[0] === '"') {
          if (!masked(JSON.parse(raw))) replace(m.index + 1, m.index + raw.length - 1, placeholder.session, 'session');
        } else {
          replace(m.index, ends.get(m.index) ?? m.index + raw.length, JSON.stringify(placeholder.session), 'session');
        }
      }
      if (raw[0] !== '"') continue;
      // Keep offsets in the original JSON. A child can only contribute
      // additional edits; it cannot rewrite a parent or discard plain hits.
      for (const edit of redactions(raw.slice(1, -1), personal, depth + 1).edits) {
        replace(m.index + 1 + edit.start, m.index + 1 + edit.end, edit.replacement, edit.kind);
      }
    }
  }
  // Walk HTML start tags to EOF. Quotes start a quoted attribute only
  // after '='; an apostrophe inside an unquoted value is literal. The
  // closing characters exist only in the parser's inspection copy.
  function completeForInspection(view, handlerValue) {
    const start = exampleStart, attr = exampleAttribute;
    start.lastIndex = 0;
    while (start.exec(view)) {
      attr.lastIndex = start.lastIndex;
      while (attr.lastIndex < view.length && view[attr.lastIndex] !== '>') {
        const m = attr.exec(view);
        if (!m) break;
        if (!m[2]) continue;
        const at = attr.lastIndex;
        const quote = view[at];
        const handler = exampleHandler.test(m[1]);
        let from = at, end;
        if (quote === '"' || quote === "'") {
          from++;
          const close = view.indexOf(quote, from);
          end = close < 0 ? view.length : close;
          attr.lastIndex = end + 1;
          if (handler && end > from) handlerValue?.(from, end);
          if (close < 0) return view + quote + '>';
        } else {
          if (handler && quote === '{') {
            end = expressionEnd(view, at);
            from++;
            const close = view[end - 1] === '}' ? end - 1 : end;
            if (close > from) handlerValue?.(from, close);
          } else {
            const unquoted = exampleUnquoted;
            unquoted.lastIndex = at;
            unquoted.exec(view);
            end = unquoted.lastIndex;
            if (handler && end > from) handlerValue?.(from, end);
          }
          attr.lastIndex = end;
        }
      }
      if (attr.lastIndex === view.length) return view + '>';
      start.lastIndex = Math.max(start.lastIndex, attr.lastIndex + 1);
    }
    return view;
  }
  // A JSX handler's braces include nested blocks, whitespace and arrows.
  // Skip quoted strings and comments when looking for its closing brace.
  function expressionEnd(view, start) {
    const token = jsxToken;
    token.lastIndex = start;
    let depth = 0, match;
    while ((match = token.exec(view))) {
      if (match[0] === '{') depth++;
      if (match[0] === '}' && --depth === 0) return token.lastIndex;
    }
    return view.length;
  }
  function scrub(text, personal, tally, depth = 0, address = false, limit = Infinity) {
    let result = redactions(text, personal, depth, address);
    if (text.length > limit) {
      // Keep the full field's findings (even if a later JSON member supplied
      // the credential context), and check the new end of the prefix too.
      const prefix = text.slice(0, limit);
      const edits = result.edits.filter(edit => edit.start < limit);
      result = guideStudioApplyEdits(prefix, edits.concat(redactions(prefix, personal, depth, address).edits));
    }
    // Inserting a mask at an empty assignment removed no source bytes.
    for (const edit of result.edits) if (edit.start < edit.end) tally[edit.kind] = (tally[edit.kind] ?? 0) + 1;
    return result.text;
  }
  function plainEditsCoverMarkup(view, edits, scrubbed) {
    // A template's content is a separate document fragment: isEqualNode
    // on its enclosing tree does not establish equality inside it.
    if (!edits.length || scrubbed.querySelector('template')) return false;
    const candidate = document.createElement('template');
    // In the markup interpretation a text node stops at '<'. Compare
    // the portion of the plain edit visible in that node, leaving the tag
    // available for the structural check. The actual edit keeps its tail.
    const textEdits = edits.map(edit => {
      const tag = view.slice(edit.start, edit.end).indexOf('<');
      return tag > 0 ? {...edit, end: edit.start + tag} : edit;
    });
    candidate.innerHTML = completeForInspection(guideStudioApplyEdits(view, textEdits).text);
    return candidate.content.isEqualNode(scrubbed);
  }
  function plainDetections(view, personal, address, json, replace) {
    const hide = (a, b) => replace(a, b, placeholder.session, 'session');
    const personalSpans = [];
    function matches(pattern, replacement, kind, personal = false) {
      for (const m of view.matchAll(pattern)) {
        const end = m.index + m[0].length;
        if (personal) personalSpans.push({start: m.index, end});
        replace(m.index, end, replacement, kind);
      }
    }
    matches(providerToken, placeholder.token, 'token');
    matches(emailPattern(), placeholder.email, 'email');
    for (const p of personal) matches(personalPatterns.get(p), p.placeholder, p.placeholder, true);
    matches(IPV4, placeholder.ip, 'ip');
    if (json) {
      // Punctuation outside a JSON string cannot belong to its assignment.
      for (const m of view.matchAll(jsonString)) {
        const start = m.index + 1;
        credentialParameters(m[1], (a, b) => hide(start + a, start + b), false, personalSpans, start);
      }
    } else {
      credentialParameters(view, hide, address, personalSpans);
    }
  }
  function redactions(text, personal, depth, address = false) {
    if (depth > 8) throw new Error('Nested encoding');
    return guideStudioRedact(text, (view, replace) => {
      const hide = (start, end) => replace(start, end, placeholder.session, 'session');
      const json = isJSON(view);
      // JSON string fields are inspected recursively. Markup in one string
      // has no authority over a neighboring member or its delimiters.
      const markup = !json && markupStart.test(view);
      const plainEdits = [];
      plainDetections(view, personal, address, json, markup ? (a, b, replacement, kind) => {
        plainEdits.push({start: a, end: b, replacement, kind});
        replace(a, b, replacement, kind);
      } : replace);
      // Structured interpretations only add edits to the same source spans.
      if (json) inspectJSON(view, personal, depth, replace);
      if (markup) {
        const template = document.createElement('template');
        template.innerHTML = completeForInspection(view, (a, b) => {
          if (!masked(view.slice(a, b))) hide(a, b);
        });
        const nested = {};
        scrubTree(template.content, personal, nested, depth + 1);
        if (Object.keys(nested).length) {
          // Keep surrounding prose when the plain edits alone produce the
          // fully scrubbed tree. Calculate carriers on the original tree.
          if (!plainEditsCoverMarkup(view, plainEdits, template.content)) hide(0, view.length);
        }
      }
      if (json) return; // Its members were inspected without consuming adjacent JSON.
      for (const m of view.matchAll(jsonMember)) {
        let key;
        try { key = JSON.parse(m[1]); } catch { continue; }
        if (!isCredentialKey(key)) continue;
        const start = m.index + m[0].length;
        const string = jsonStringStart.exec(view.slice(start));
        if (string) {
          if (!masked(string[1])) hide(start + 1, start + 1 + string[1].length);
        } else {
          // A sensitive key can hold a number, map or array. Omit the
          // containing value rather than returning a partial object.
          hide(0, view.length);
          break;
        }
      }
    });
  }

  function findWhole(matcher) {
    try {
      if (matcher.css && !matcher.within) return [...document.querySelectorAll(matcher.css)];
      return find(matcher, document, { all: true });
    } catch {
      return [];
    }
  }

  // collectRules returns the values that the recipe's scrub rules name on
  // this page, each with its rule's kind, except a token form. A rule's CSS
  // matcher also finds elements that are not rendered, such as a meta tag,
  // and every rule looks behind an open dialog too. A rule's pattern takes
  // the value out of part of the text or attribute: its group's text.
  function collectRules(rules) {
    const out = [];
    for (const rule of rules ?? []) {
      let found = findWhole(rule.control);
      let pattern = null;
      try {
        if (rule.pattern) pattern = new RegExp(rule.pattern);
      } catch {
        found = [];
      }
      for (const el of found) {
        // A control's live value too, which the fixture's serializer writes:
        // a description edited on the page is no longer its text.
        const carrier = credentialCarrier(el);
        if ((controls.has(el.localName) && carrier) || el.matches('input[type=hidden],input[type=file]') || protectedAttribute(el, rule.attribute, carrier)) continue;
        const raw = rule.attribute ? [el.getAttribute(rule.attribute)] : [textOf(el)];
        if ((!rule.attribute || rule.attribute === 'value') && (el instanceof HTMLTextAreaElement || el instanceof HTMLInputElement)) raw.push(shownValue(el));
        for (const text of new Set(raw)) {
          const source = norm(text);
          const scrubbed = scrub(source, [], {});
          if (pattern && scrubbed !== source) continue;
          const value = pattern ? norm(pattern.exec(source)?.[1]) : source;
          if (scrubbed !== source || Array.from(value).length < 2 || labels.includes(value.toLowerCase()) || isPlaceholder(value) || holdsToken(value)) {
            // A whole-value rule still protects the control when its live
            // value can't join the session (an initial or a bio containing
            // an email). Keep complete generic masks and their report kinds.
            if (!pattern && rule.attribute === 'value' && text === el.value && value && !Object.values(placeholder).includes(scrubbed)) {
              maskInControl.add(el);
            }
            continue;
          }
          out.push({ kind: rule.kind, value });
        }
      }
    }
    return out;
  }

  const ignored = new Set(input.ignored);
  const labels = location.hostname.toLowerCase().split('.');
  const personal = (input.personal ?? []).filter(p => !labels.includes(p.value.toLowerCase()));
  const personalPatterns = new Map();
  const collected = [];
  function preparePersonal() {
    personal.sort((a, b) => b.value.length - a.value.length);
    for (const p of personal) personalPatterns.set(p, patternFor(p.value));
  }
  async function collect() {
    const next = new Map(Object.entries(input.next ?? {}));
    const known = new Set(personal.map(p => p.value.toLowerCase()));
    // Like a guide read, a scrub-rule lookup uses the provider's child
    // order. A capture dropping the boxes from its clone is too late.
    const playOutline = state.playOutline;
    playOutline?.detach();
    let values;
    try {
      values = withoutPickShield(() => collectRules(input.collect));
    } finally {
      if (!state.guideCalls) playOutline?.attach();
    }
    for (const {kind, value} of values) {
      const key = value.toLowerCase();
      if (known.has(key)) continue;
      if (ignored.size) {
        const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(key));
        const hex = Array.from(new Uint8Array(digest), b => b.toString(16).padStart(2, '0')).join('');
        if (ignored.has(hex)) continue;
      }
      known.add(key);
      const label = isCredentialKey(kind + '-placeholder') ? 'label' : kind;
      const n = next.get(label) ?? 1;
      next.set(label, n + 1);
      const item = { kind, value, placeholder: `${label}-placeholder${n === 1 ? '' : '-' + n}` };
      collected.push(item);
      personal.push(item);
    }
  }
  function isPlaceholder(value) {
    return placeholderPattern.test(value);
  }
  const sourceAttributes = ['alt', 'title', 'aria-label', 'href', 'src', 'value', 'content', 'datetime'];

  // readable reports whether an attribute of el may leave the page: not
  // one that the fixture's scrub treats as a session value, and not the
  // value of a password, a hidden input, or a session input.
  function readable(el, name) {
    if (!el.hasAttribute(name) || protectedAttribute(el, name, credentialCarrier(el))) return false;
    if (name === 'value' && el.matches('input[type=hidden],input[type=file]')) return false;
    return true;
  }

  function valueSources(el, personal) {
    const out = [];
    function add(from, text) {
      const value = norm(scrub(String(text ?? ''), personal, {}));
      if (value.length < 2 || value.length > 300 || out.some(s => s.value === value)) return;
      out.push({ from, value, parts: value.split(/[\s/·@:,()?=&#]+/u).filter(Boolean) });
    }
    add('text', shownValue(el));
    for (const name of sourceAttributes) if (readable(el, name)) {
      const raw = el.getAttribute(name);
      add(name, raw);
    }
    return out;
  }
  function shownValue(el) {
    if (controls.has(el.localName) && credentialCarrier(el)) return '';
    if (el instanceof HTMLInputElement) return state.isPassword(el) || ['file', 'hidden'].includes(el.type) ? '' : el.value;
    if (el instanceof HTMLTextAreaElement) return el.value;
    if (el instanceof HTMLSelectElement) return el.selectedIndex < 0 ? '' : textOf(el.options[el.selectedIndex]);
    return textOf(el);
  }

  function drawOutlines(elements, purpose) {
    const boxes = [];
    for (const el of elements) {
      const host = document.createElement('span');
      host.setAttribute(mark, purpose);
      host.style.cssText = 'display:contents !important;pointer-events:none !important';
      const box = document.createElement('div');
      box.style.cssText = 'position:fixed;pointer-events:none;z-index:2147483647;box-sizing:border-box;' +
        `border:2px ${purpose === 'pick' ? 'solid' : 'dashed'} #236975;border-radius:4px;box-shadow:0 0 0 1px white`;
      host.attachShadow({ mode: 'closed' }).append(box);
      boxes.push({el, host, box});
    }
    if (!boxes.length) return;
    function position() {
      for (const {el, host, box} of boxes) {
        if (!host.isConnected) continue;
        const rect = el.getBoundingClientRect();
        box.hidden = !el.isConnected || el.getClientRects().length === 0;
        box.style.left = '0px';
        box.style.top = '0px';
        const base = box.getBoundingClientRect();
        box.style.left = `${rect.left - base.left - 3}px`;
        box.style.top = `${rect.top - base.top - 3}px`;
        box.style.width = `${rect.width + 6}px`;
        box.style.height = `${rect.height + 6}px`;
      }
    }
    addEventListener('scroll', position, true);
    addEventListener('resize', position);
    const slot = purpose + 'Outline';
    state[slot] = {
      revision: input.revision,
      attach() {
        for (const {el, host} of boxes) {
          if (!el.isConnected) continue;
          const modal = el.closest('dialog:modal,dialog[open][aria-modal=true],[role=dialog][aria-modal=true],[role=alertdialog][aria-modal=true]');
          (modal ?? document.documentElement).append(host);
        }
        position();
      },
      detach() {
        for (const {host} of boxes) host.remove();
      },
      clear() {
        this.detach();
        removeEventListener('scroll', position, true);
        removeEventListener('resize', position);
        state[slot] = null;
      },
    };
    if (!state.guideCalls) state[slot].attach();
  }

  // An explicit ARIA role is an arbitrary string from the page.
  const knownRoles = new Set(['textbox', 'combobox', 'menu', 'listbox', 'list', 'listitem', 'option', 'radio',
    'menuitemradio', 'menuitemcheckbox', 'checkbox', 'switch', 'button', 'link', 'heading', 'group', 'radiogroup',
    'form', 'dialog', 'alertdialog', 'region', 'tab', 'menuitem', 'cell', 'row', 'img']);

  function protectedName(el, privateText, privateName) {
    if (privateName.has(el)) return true;
    const refs = norm(el.getAttribute('aria-labelledby')).split(' ').filter(Boolean);
    const sources = [el, ...(el.labels ?? []), ...refs.map(id => document.getElementById(id)).filter(Boolean)];
    const protectedOption = option => option instanceof HTMLOptionElement && protects(credentialCarrier(option), option.value);
    if (sources.some(source => protectedOption(source) || [...source.querySelectorAll('option')].some(protectedOption))) {
      return true;
    }
    for (const protectedElement of privateText) {
      if (sources.some(source => protectedElement.contains(source) || source.contains(protectedElement))) return true;
    }
    return false;
  }

  function protectName(el, attribute, privateText, privateName) {
    if (attribute === '' || (attribute === 'value' && el.matches('textarea, option'))) {
      privateText.add(el);
    } else if (['aria-label', 'alt', 'title'].includes(attribute) ||
               (attribute === 'value' && el.matches('input:is([type=button],[type=submit],[type=reset])'))) {
      privateName.add(el);
    }
  }

  function protectedPointName(el) {
    const privateText = new Set((input.tokens ?? []).flatMap(matcher => find(matcher)));
    const privateName = new Set();
    for (const rule of input.collect ?? []) {
      for (const source of findWhole(rule.control)) protectName(source, rule.attribute ?? '', privateText, privateName);
    }
    return protectedName(el, privateText, privateName);
  }

  function spokenName(el) {
    const buttonValue = el instanceof HTMLInputElement && ['button', 'submit', 'reset'].includes(el.type);
    if (buttonValue && (state.isPassword(el) || credentialCarrier(el))) return '';
    return norm(accessibleName(el, label => {
      const text = textOf(label);
      if (!(el instanceof HTMLSelectElement) || !label.contains(el)) return text;
      // Only subtract from the rendered text: raw label text can include
      // content WebKit excludes from the visible name.
      const options = textOf(el);
      const offset = text.indexOf(options);
      if (!options || offset < 0 || offset !== text.lastIndexOf(options)) return text;
      return norm(text.slice(0, offset) + ' ' + text.slice(offset + options.length));
    }));
  }

  function pageWords(el, name) {
    const tally = Object.create(null);
    const clean = scrub(name, personal, tally);
    const hidden = [...new Set([
      ...personal.filter(p => tally[p.placeholder]).map(p => p.kind),
      ...Object.keys(placeholder).filter(kind => tally[kind]),
    ])];
    const elementRole = role(el);
    return { role: knownRoles.has(elementRole) ? elementRole : '', name: Array.from(clean).slice(0, 80).join(''), hidden };
  }

  function inspect() {
    const address = typeof documentURL === 'string' ? documentURL : location.href;
    if (input.address && address !== input.address) return { page: 'changed' };
    state.playOutline?.clear();
    const outline = new Set(input.outline);
    const elements = new Set();
    const privateText = new Set();
    const privateName = new Set();
    const matches = input.probes.map(probe => {
      const found = probe.whole ? findWhole(probe.matcher) : find(probe.matcher);
      if (!probe.words) {
        for (const el of found) {
          for (const attribute of probe.privateSources ?? ['']) {
            protectName(el, attribute, privateText, privateName);
          }
        }
      }
      if (outline.has(probe.id) && (!probe.outlineMany || found.length > 1 || found.ambiguous)) {
        for (const el of found) {
          if (elements.size === 10) break;
          elements.add(el);
        }
      }
      return found;
    });
    const probes = Object.create(null);
    for (const [i, {id, words}] of input.probes.entries()) {
      const found = matches[i];
      const names = [];
      if (words) for (const el of found.slice(0, 3)) {
        if (!protectedName(el, privateText, privateName)) names.push(pageWords(el, spokenName(el)));
      }
      probes[id] = { count: Math.min(100, found.length), ambiguous: !!found.ambiguous, words: names };
    }
    if (!state.pick) drawOutlines(elements, 'play');
    return { page: 'ok', probes };
  }

  if (input.call === 'cancel') {
    finishPick(null);
    state.selection = null;
    return { page: 'ok' };
  }
  const inspectEpoch = state.inspectEpoch;
  if (document.readyState === 'loading') {
    await new Promise(resolve => document.addEventListener('DOMContentLoaded', resolve, { once: true }));
  }
  if (input.call === 'inspect' && state.inspectEpoch !== inspectEpoch) return { page: 'changed' };
  if (input.call === 'point' && input.address && (typeof documentURL === 'string' ? documentURL : location.href) !== input.address) {
    return { page: 'changed' };
  }
  if (!['pick', 'point', 'inspect'].includes(input.call)) await collect();
  preparePersonal();
  switch (input.call) {
    case 'inspect': return withoutPickShield(inspect);
    case 'collect': return { page: 'ok', collected };
    case 'pick': return pick(el => {
      const sources = valueSources(el, personal);
      state.selection = { el, sources, revision: input.revision };
      return { page: 'ok', sources };
    });
    case 'point': return pick(point, el => pointTarget(el, input.jobs ?? []),
      el => input.jobs?.[0] === 'marker' ? el.closest('form') ?? el : el);
    case 'take': {
      const selection = state.selection;
      if (!selection?.el.isConnected) return { page: 'changed' };
      const source = valueSources(selection.el, personal)[input.source];
      const before = selection.sources[input.source];
      if (!source || source.from !== before?.from || source.value !== before.value) return { page: 'changed' };
      const value = input.part == null ? source.value : source.parts[input.part];
      return { page: 'ok', value: value ?? '', collected };
    }
    case 'capture': {
      const tally = Object.create(null);
      const html = serialize(personal, tally);
      const address = scrub(location.href, personal, tally, 0, true);
      const heading = document.title || document.querySelector('h1,h2,h3,h4,h5,h6')?.textContent || '';
      const title = scrub(heading, personal, tally, 0, false, 80);
      const report = [];
      for (const [kind, replacement] of Object.entries(placeholder)) {
        if (tally[kind]) report.push({ kind, placeholder: replacement, count: tally[kind] });
      }
      for (const p of personal) {
        if (tally[p.placeholder]) report.push({ kind: p.kind, placeholder: p.placeholder, count: tally[p.placeholder] });
      }
      return { page: 'ok', html, address, title, report, collected };
    }
  }
  return { page: 'changed' };
}

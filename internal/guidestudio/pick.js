// The guide studio's pick script. Only the studio injects it. It runs in
// the guide's content world on any HTTPS page of the recipe's origin, after
// the page script's matcher code (guideMatcher), so that it counts matches
// as the guide does. It counts matchers, picks an element without letting
// the click reach the page, and builds a scrubbed fixture of the page, so
// that an unscrubbed page never leaves the page's process.
async function guideStudio(input) {
  const { find, exactlyOne, norm, role, accessibleName, labelTexts, textOf, controls } = guideMatcher;
  if (location.protocol !== 'https:' || location.origin !== input.origin) return { page: 'outside' };
  // The listeners are in place from the document's start in the studio's
  // window; registering here covers a page that loaded without them.
  const state = guideStudioListen();
  const mark = 'data-guide-studio';

  // ---- Outlines: boxes of the studio's own over the page ----

  function outline(el, kind) {
    for (const box of document.querySelectorAll(`[${mark}="${kind}"]`)) box.remove();
    if (!el) return;
    const rect = el.getBoundingClientRect();
    const box = document.createElement('div');
    box.setAttribute(mark, kind);
    const color = kind === 'pick' ? '#2a6672' : '#f0a630';
    box.style.cssText = `position:fixed;left:${rect.left - 3}px;top:${rect.top - 3}px;width:${rect.width + 2}px;height:${rect.height + 2}px;` +
      `border:2px solid ${color};border-radius:3px;pointer-events:none;z-index:2147483647;box-sizing:content-box`;
    document.documentElement.append(box);
  }

  // ---- Counting ----

  function count(m) {
    const found = find(m);
    return { count: found.length, one: exactlyOne(found) };
  }

  // ---- Tokens, emails, and session values: the scrub's rules ----

  const placeholder = { token: 'TOKEN_PLACEHOLDER', email: 'email-placeholder', session: 'SCRUBBED', ip: '192.0.2.1' };
  const tokenPattern = () => /github_pat_[A-Za-z0-9_]+|ghp_[A-Za-z0-9]+|gh[ousr]_[A-Za-z0-9]{20,}|AT(?:ATT|BB|CTT)[A-Za-z0-9_=-]{20,}/g;
  // An email's @ may also be written %40, &#64;, &#x40;, or \u0040. A
  // domain that ends in a file extension is an asset name such as
  // octocat@2x.png.
  const AT = String.raw`(?:@|%40|&#0*64;|&#x0*40;|\\u0040)`;
  const emailPattern = () => new RegExp(String.raw`[A-Za-z0-9._%+-]+${AT}[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.(?!(?:png|jpe?g|gif|svg|webp|avif|ico|m?js|css|map|json|html?|woff2?|ttf)\b)[A-Za-z]{2,}`, 'g');
  const holdsToken = text => tokenPattern().test(text);

  // ---- Picking ----

  const containerRoles = ['region', 'group', 'radiogroup', 'row', 'listitem', 'list', 'cell', 'form', 'dialog'];
  const interactive = 'button, a[href], select, summary, [role=button], [role=link], [role=checkbox], [role=radio], [role=tab], [role=menuitem], [role=option], [role=switch], [role=combobox]';

  // subject is the element a click picks: a label's control, the button
  // or link around the clicked text, or, for a container, the nearest
  // ancestor that groups controls: one with a container's role or tag, or
  // an id of its own that the page did not generate, such as GitHub's
  // token-expiration around its expiry menu and date field.
  function subject(el, container) {
    if (!(el instanceof Element)) return null;
    if (container) {
      for (let node = el; node && node !== document.documentElement; node = node.parentElement) {
        if (containerRoles.includes(role(node)) || ['section', 'fieldset', 'tr', 'li', 'form', 'table', 'ul', 'ol', 'dialog'].includes(node.localName)) return node;
        if (node.id && !generatedId(node.id) && node.querySelector(interactive + ', input, textarea')) return node;
      }
      return el;
    }
    const label = el.closest('label');
    if (label && label.control) return label.control;
    return el.closest(interactive) ?? el;
  }

  // A generated id changes from one load of the page to the next, or holds
  // a number such as a token's ID: a UUID, a framework's id such as _r_6_,
  // or a run of four digits.
  const generatedId = id => /[0-9a-f]{8}-[0-9a-f]{4}|^_?r_|^:r|\d{4,}/i.test(id);

  // cssPath is a selector from the nearest ancestor with a unique id that
  // the page did not generate, or from the document's root.
  function cssPath(el) {
    const parts = [];
    for (let node = el; node && node.nodeType === 1; node = node.parentElement) {
      if (node.id && !generatedId(node.id) && document.querySelectorAll('#' + CSS.escape(node.id)).length === 1) {
        parts.unshift('#' + CSS.escape(node.id));
        return parts.join(' > ');
      }
      if (node === document.documentElement) {
        parts.unshift('html');
        break;
      }
      let index = 1;
      for (let sibling = node.previousElementSibling; sibling; sibling = sibling.previousElementSibling) {
        if (sibling.localName === node.localName) index++;
      }
      parts.unshift(`${CSS.escape(node.localName)}:nth-of-type(${index})`);
    }
    return parts.join(' > ');
  }

  // proposals lists matchers for el, in the order of preference: its
  // label, its role and name, its name attribute; the same scoped to each
  // scope that finds one element around el, when no unscoped one finds el
  // alone; and a CSS path as the last resort. Each has its count.
  function proposals(el, scopes, roles) {
    const kinds = [];
    if (el.matches(controls)) for (const text of labelTexts(el)) kinds.push({ label: text });
    const name = accessibleName(el);
    const r = role(el);
    if (r && roles.includes(r) && name) kinds.push({ role: r, text: name });
    const named = el.getAttribute('name');
    if (named) kinds.push({ named });
    const seen = new Set();
    const out = [];
    const tryMatcher = matcher => {
      const key = JSON.stringify(matcher);
      // A matcher that holds a token form never leaves the page.
      if (seen.has(key) || holdsToken(key)) return;
      seen.add(key);
      const found = find(matcher);
      out.push({ matcher, count: found.length, one: exactlyOne(found) && found[0] === el });
    };
    kinds.forEach(tryMatcher);
    if (!out.some(p => p.one)) {
      for (const scope of scopes) {
        const around = find(scope);
        if (!exactlyOne(around) || !around[0].contains(el) || around[0] === el) continue;
        kinds.forEach(kind => tryMatcher({ ...kind, within: scope }));
      }
    }
    if (!out.some(p => p.one)) tryMatcher({ css: cssPath(el) });
    return out;
  }

  // optionsOf lists the labels a select or a group of radios offers.
  function optionsOf(el) {
    if (el instanceof HTMLSelectElement) return [...el.options].map(option => textOf(option));
    return [...el.querySelectorAll('input[type=radio], [role=radio]')].map(radio => accessibleName(radio));
  }

  const hovered = ['pointermove', 'pointerover', 'mousemove', 'mouseover'];

  function pick(input) {
    finishPick(null);
    return new Promise(resolve => {
      const block = event => {
        event.stopImmediatePropagation();
        event.preventDefault();
      };
      state.pick = {
        // handle takes each event of guideStudioTypes while pick mode is on.
        handle(event) {
          if (event.type === 'keydown') {
            if (event.key !== 'Escape') return;
            block(event);
            this.finish(null);
            return;
          }
          block(event);
          if (hovered.includes(event.type)) outline(subject(event.target, input.container), 'pick');
          else if (event.type === 'click') this.finish(subject(event.target, input.container));
        },
        finish(el) {
          outline(null, 'pick');
          state.pick = null;
          if (!el) return resolve({ page: 'ok', cancelled: true });
          const options = el instanceof HTMLSelectElement || (input.container && el.querySelector('input[type=radio], [role=radio]')) ? optionsOf(el) : [];
          resolve({
            page: 'ok',
            picked: {
              tag: el.localName,
              role: role(el),
              proposals: proposals(el, input.scopes ?? [], input.roles ?? []),
              options: options.filter(option => !holdsToken(option)).slice(0, 50),
            },
          });
        },
      };
    });
  }

  function finishPick(el) {
    if (state.pick) state.pick.finish(el);
  }

  // ---- Fixtures ----

  // serialize returns the document as rendered: each control's live value,
  // checked state, and selection as attributes, without scripts, frames,
  // inline handlers, the studio's outlines, or a password's value.
  function serialize() {
    const clone = document.documentElement.cloneNode(true);
    const live = [...document.documentElement.querySelectorAll('input, textarea, select')];
    const copies = [...clone.querySelectorAll('input, textarea, select')];
    live.forEach((el, i) => {
      const copy = copies[i];
      if (el instanceof HTMLInputElement) {
        const type = (el.getAttribute('type') || 'text').toLowerCase();
        if (type === 'checkbox' || type === 'radio') copy.toggleAttribute('checked', el.checked);
        else if (type === 'password') copy.removeAttribute('value');
        else if (type !== 'file') copy.setAttribute('value', el.value);
      } else if (el instanceof HTMLTextAreaElement) {
        copy.textContent = el.value;
      } else if (el instanceof HTMLSelectElement) {
        [...el.options].forEach((option, j) => copy.options[j].toggleAttribute('selected', option.selected));
      }
    });
    for (const el of clone.querySelectorAll(`script, iframe, frame, [${mark}]`)) el.remove();
    for (const el of [clone, ...clone.querySelectorAll('*')]) {
      for (const name of el.getAttributeNames()) if (/^on/i.test(name)) el.removeAttribute(name);
    }
    return '<!DOCTYPE html>\n' + clone.outerHTML + '\n';
  }

  const escapeRegExp = value => value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const escapeHtml = value => value.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;').replace(/'/g, '&#39;');

  // The forms in which a page carries a value: as written, in HTML, in a
  // URL, and in a JSON string, which may itself sit in an HTML attribute.
  function variants(value) {
    const json = JSON.stringify(value).slice(1, -1);
    const url = encodeURIComponent(value);
    return [...new Set([value, escapeHtml(value), url, url.replace(/%20/g, '+'), json, escapeHtml(json)])]
      .filter(Boolean).sort((a, b) => b.length - a.length);
  }

  // A personal value matches only whole, in any case: a number not inside
  // a longer number, any other value not inside a longer word, class name,
  // or URL segment.
  function patternFor(value) {
    const alternatives = variants(value).map(escapeRegExp).join('|');
    if (/^\d+$/.test(value)) return new RegExp(`(?<!\\d)(?:${alternatives})(?!\\d)`, 'g');
    return new RegExp(`(?<![A-Za-z0-9_-])(?:${alternatives})(?![A-Za-z0-9_-])`, 'gi');
  }

  const SESSION_META = /nonce|hmac|csrf|token|actor|visitor|request-id|hovercard-subject|octolytics|session|client-id|analytics/i;
  const SESSION_ATTRIBUTE = /csrf|authenticity|nonce|hmac|visitor|session|^data-hydro/i;
  const SESSION_INPUT = /^(?:authenticity_token|timestamp|timestamp_secret)$|csrf|nonce|secret|session/i;
  const QUOTE = String.raw`(?:"|&quot;)`;
  const SESSION_JSON = new RegExp(
    String.raw`(${QUOTE}[A-Za-z_]*(?:csrf|authenticity|nonce|hmac|secret|visitor|session)[A-Za-z_]*${QUOTE}\s*:\s*${QUOTE})((?:(?!&quot;)[^"\\]|\\.){8,})(?=${QUOTE})`, 'gi');
  // A session value in a query string, in a link or in the page address.
  const SESSION_QUERY = /((?:[?&]|&amp;)[A-Za-z_-]*(?:csrf|authenticity|nonce|hmac|secret|visitor|session)[A-Za-z_-]*=)([^&#"'\s<>]{8,})/gi;
  const CSRF_TOKENS = new RegExp(String.raw`(${QUOTE}csrf_tokens${QUOTE}\s*:\s*)\{(?:[^{}]|\{[^{}]*\})*\}`, 'g');
  // An IPv4 address, not part of a longer dotted number; a sentence may
  // end after it.
  const IPV4 = /(?<!\w|\d\.)(?:(?:25[0-5]|2[0-4]\d|1?\d?\d)\.){3}(?:25[0-5]|2[0-4]\d|1?\d?\d)(?!\w|\.\d)/g;
  const TAG = /<([a-zA-Z][\w:-]*)((?:\s+[^\s=>/]+(?:\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>"']+))?)*)\s*(\/?)>/g;
  const ATTRIBUTE = /([^\s=>/]+)(?:\s*=\s*("[^"]*"|'[^']*'|[^\s>"']+))?/g;

  // scrub replaces, in text, token forms, email addresses, session values
  // in query strings, and, unless session is false, in attributes, meta
  // tags, hidden inputs, and inline JSON, the personal values, and IPv4
  // addresses, and counts each replacement in tally.
  function scrub(text, personal, tally, { session = true } = {}) {
    // session: whether text is markup, whose tags and JSON hold session values.
    const counted = (kind, replacement) => () => {
      tally[kind] = (tally[kind] ?? 0) + 1;
      return replacement;
    };
    text = text.replace(tokenPattern(), counted('token', placeholder.token));
    text = text.replace(emailPattern(), counted('email', placeholder.email));
    text = text.replace(SESSION_QUERY, (match, head) => {
      counted('session')();
      return head + placeholder.session;
    });
    if (session) {
      text = text.replace(TAG, (tag, name, attributes, close) => scrubTag(tag, name, attributes, close, counted('session', `"${placeholder.session}"`)));
      text = text.replace(CSRF_TOKENS, (match, head) => {
        counted('session')();
        return `${head}{}`;
      });
      text = text.replace(SESSION_JSON, (match, head) => {
        counted('session')();
        return head + placeholder.session;
      });
    }
    for (const p of personal) text = text.replace(patternFor(p.value), counted(p.key, p.placeholder));
    return text.replace(IPV4, counted('ip', placeholder.ip));
  }

  function scrubTag(tag, name, attributes, close, replacement) {
    const parsed = [...attributes.matchAll(ATTRIBUTE)].map(([, key, raw]) => ({ key, raw }));
    const unquote = raw => raw?.replace(/^["']|["']$/g, '');
    const get = key => unquote(parsed.find(attribute => attribute.key.toLowerCase() === key)?.raw);
    const element = name.toLowerCase();
    let changed = false;
    for (const attribute of parsed) {
      const value = unquote(attribute.raw);
      const key = attribute.key.toLowerCase();
      const session = (SESSION_ATTRIBUTE.test(key) && value !== undefined && !['', 'true', 'false'].includes(value))
        || (element === 'meta' && key === 'content' && SESSION_META.test(get('name') ?? get('property') ?? ''))
        || (element === 'input' && key === 'value' && get('type') === 'hidden' && SESSION_INPUT.test(get('name') ?? ''));
      if (session && value !== placeholder.session) {
        attribute.raw = replacement();
        changed = true;
      }
    }
    if (!changed) return tag;
    return `<${name}${parsed.map(({ key, raw }) => (raw === undefined ? ` ${key}` : ` ${key}=${raw}`)).join('')}${close ? ' /' : ''}>`;
  }

  // collectRules returns the values that the recipe's scrub rules name on
  // this page, each with its rule's kind, except a token form. A rule's CSS
  // matcher also finds elements that are not rendered, such as a meta tag,
  // and every rule looks behind an open dialog too. A rule's pattern takes
  // the value out of part of the text or attribute: its group's text.
  function collectRules(rules) {
    const out = [];
    for (const rule of rules ?? []) {
      let found;
      let pattern = null;
      try {
        found = rule.control.css && !rule.control.within ? [...document.querySelectorAll(rule.control.css)] : find(rule.control, document, { all: true });
        if (rule.pattern) pattern = new RegExp(rule.pattern);
      } catch {
        found = [];
      }
      for (const el of found) {
        // A control's live value too, which the fixture's serializer writes:
        // a description edited on the page is no longer its text.
        const raw = rule.attribute ? [el.getAttribute(rule.attribute)] : [textOf(el)];
        if ((!rule.attribute || rule.attribute === 'value') && (el instanceof HTMLTextAreaElement || el instanceof HTMLInputElement)) raw.push(shownValue(el));
        for (const text of new Set(raw)) {
          let value = norm(text);
          if (pattern) value = norm(pattern.exec(value)?.[1]);
          if (value.length >= 2 && !holdsToken(value)) out.push({ kind: rule.kind, value });
        }
      }
    }
    return out;
  }

  // collect returns the session's personal values and the values that the
  // recipe's scrub rules name on this page, each once, with a placeholder
  // named for its kind.
  function collect(input) {
    const values = [];
    const numbers = {};
    const add = (kind, value, session) => {
      value = norm(value);
      if (value.length < 2 || values.some(v => v.value.toLowerCase() === value.toLowerCase())) return;
      numbers[kind] = (numbers[kind] ?? 0) + 1;
      const placeholderText = numbers[kind] === 1 ? `${kind}-placeholder` : `${kind}-placeholder-${numbers[kind]}`;
      values.push({ kind, value, session, placeholder: placeholderText, key: `personal-${values.length}` });
    };
    (input.personal ?? []).forEach((p, i) => add(p.kind, p.value, i));
    for (const found of collectRules(input.collect)) add(found.kind, found.value);
    return values.sort((a, b) => b.value.length - a.value.length);
  }

  // The attributes that may hold a personal value where an element shows
  // none, such as an avatar's alt text or a profile link.
  const sourceAttributes = ['alt', 'title', 'aria-label', 'href', 'src', 'value', 'content', 'datetime'];

  // readable reports whether an attribute of el may leave the page: not
  // one that the fixture's scrub treats as a session value, and not the
  // value of a password, a hidden input, or a session input.
  function readable(el, name) {
    if (!el.hasAttribute(name) || SESSION_ATTRIBUTE.test(name)) return false;
    if (name === 'value' && el instanceof HTMLInputElement) {
      const type = (el.getAttribute('type') || 'text').toLowerCase();
      return type !== 'password' && type !== 'hidden' && !SESSION_INPUT.test(el.getAttribute('name') ?? '');
    }
    if (name === 'content' && el.localName === 'meta') return !SESSION_META.test(el.getAttribute('name') ?? el.getAttribute('property') ?? '');
    return true;
  }

  // valueSources lists where the element that the developer marks as a
  // personal value holds one: its text, as it shows with its children's
  // text, and each readable attribute of sourceAttributes, so that the
  // developer can take a value, or the part of one, without typing it.
  // Each is scrubbed of token forms, email addresses, session values in a
  // query, IPv4 addresses, and the personal values that the session already
  // knows, which come back only as placeholders.
  function valueSources(el, personal) {
    const out = [];
    const add = (from, text) => {
      const value = norm(scrub(String(text ?? ''), personal, {}, { session: false }));
      if (value.length >= 2 && value.length <= 300 && !out.some(source => source.value === value)) out.push({ from, value });
    };
    add('text', shownValue(el));
    for (const name of sourceAttributes) if (readable(el, name)) add(name, el.getAttribute(name));
    return out;
  }

  // partOf returns part as the element shows it, in its text or one of its
  // attributes, ignoring case; '' when the element holds no such part.
  function partOf(el, part) {
    part = norm(part);
    if (part.length < 2) return '';
    for (const text of [shownValue(el), ...sourceAttributes.map(name => (readable(el, name) ? el.getAttribute(name) : ''))].map(norm)) {
      const at = text.toLowerCase().indexOf(part.toLowerCase());
      if (at >= 0) return text.slice(at, at + part.length);
    }
    return '';
  }

  // shownValue is the text that an element shows: a control's value, a
  // select's chosen option, or its text; never a password's value.
  function shownValue(el) {
    if (el instanceof HTMLInputElement) return el.type === 'password' ? '' : el.value;
    if (el instanceof HTMLTextAreaElement) return el.value;
    if (el instanceof HTMLSelectElement) return el.selectedIndex < 0 ? '' : textOf(el.options[el.selectedIndex]);
    return textOf(el);
  }

  function fixture(input) {
    const personal = collect(input);
    const tally = {};
    const html = scrub(serialize(), personal, tally);
    const address = scrub(location.href, personal, tally, { session: false });
    const report = [];
    for (const kind of ['token', 'email', 'session', 'ip']) {
      if (tally[kind]) report.push({ kind, placeholder: placeholder[kind], count: tally[kind] });
    }
    for (const p of personal) {
      const count = tally[p.key] ?? 0;
      // A value of the session goes back by its index; only a value that a
      // rule collected on this page alone travels, and never a token form.
      if (p.session !== undefined) report.push({ kind: p.kind, session: p.session, placeholder: p.placeholder, count });
      else if (!holdsToken(p.value)) report.push({ kind: p.kind, value: p.value, placeholder: p.placeholder, count });
    }
    return { page: 'ok', html, address, report };
  }

  // ---- Calls ----

  switch (input.call) {
    case 'count': {
      const counts = {};
      for (const [key, m] of Object.entries(input.matchers ?? {})) counts[key] = count(m);
      const target = input.outline ? find(input.outline) : [];
      outline(exactlyOne(target) ? target[0] : null, 'next');
      return { page: 'ok', counts, collected: collectRules(input.collect) };
    }
    case 'values': {
      // Where the element that the developer is marking holds a value; only
      // for that answer, never with an ordinary pick.
      const found = find(input.matcher);
      return { page: 'ok', values: exactlyOne(found) ? valueSources(found[0], collect(input)) : [] };
    }
    case 'personal': {
      // The text of the one element that the developer marked as a
      // personal value, or the part of its text or an attribute that the
      // developer took; it joins the session's values in memory.
      const found = find(input.matcher);
      let value = '';
      if (exactlyOne(found)) value = input.part === undefined ? norm(shownValue(found[0])) : partOf(found[0], input.part);
      return { page: 'ok', value: holdsToken(value) ? '' : value };
    }
    case 'visit': {
      const address = new URL(input.address);
      if (address.protocol !== 'https:' || address.origin !== input.origin) return { page: 'outside' };
      location.assign(address.href);
      return { page: 'ok' };
    }
    case 'pick':
      return pick(input);
    case 'cancel':
      finishPick(null);
      return { page: 'ok' };
    case 'fixture':
      outline(null, 'next');
      return fixture(input);
  }
  return { page: 'ok' };
}

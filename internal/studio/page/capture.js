// Runs only in the guide content world. Only a capture serializes the document.
async function guideStudioPage(input) {
  const { find, norm, textOf } = guideMatcher;
  if (location.protocol !== 'https:' || location.origin !== input.origin) return { page: 'outside' };
  const state = guideStudioListen();
  const mark = 'data-guide-studio';
  function outline(el) {
    for (const box of document.querySelectorAll(`[${mark}="pick"]`)) box.remove();
    if (!el) return;
    const rect = el.getBoundingClientRect();
    const box = document.createElement('div');
    box.setAttribute(mark, 'pick');
    box.style.cssText = `position:fixed;left:${rect.left - 3}px;top:${rect.top - 3}px;width:${rect.width + 2}px;height:${rect.height + 2}px;` +
      `border:2px solid #2a6672;border-radius:3px;pointer-events:none;z-index:2147483647;box-sizing:content-box`;
    document.documentElement.append(box);
  }

  const placeholder = { token: 'TOKEN_PLACEHOLDER', email: 'email-placeholder', session: 'SCRUBBED', ip: '192.0.2.1' };
  const tokenPattern = () => /github_pat_[A-Za-z0-9_]+|(?:gh[pousr]_|GHSAT)[A-Za-z0-9_]+|AT(?:ATT|BB|CTT)[A-Za-z0-9_=-]{20,}/g;
  // An email's @ may also be written %40, &#64;, &#x40;, or \u0040. A
  // domain that ends in a file extension is an asset name such as
  // octocat@2x.png.
  const AT = String.raw`(?:[@＠]|%40|&(?:amp;)?#0*64;|&(?:amp;)?#x0*40;|&(?:amp;)?commat;|\\u0040)`;
  const emailPattern = () => new RegExp(String.raw`[A-Za-z0-9._%+-]+${AT}[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.(?!(?:png|jpe?g|gif|svg|webp|avif|ico|m?js|css|map|json|html?|woff2?|ttf)\b)[A-Za-z]{2,}`, 'gi');
  const holdsToken = text => tokenPattern().test(text);

  const interactive = 'button, a[href], select, summary, [role=button], [role=link], [role=checkbox], [role=radio], [role=tab], [role=menuitem], [role=option], [role=switch], [role=combobox]';

  function subject(el) {
    return el instanceof Element ? el.closest('label')?.control ?? el.closest(interactive) ?? el : null;
  }
  const hovered = ['pointermove', 'pointerover', 'mousemove', 'mouseover'];

  function pick(personal) {
    finishPick(null);
    state.selection = null;
    const address = location.href;
    return new Promise(resolve => {
      const block = event => {
        event.stopImmediatePropagation();
        event.preventDefault();
      };
      state.pick = {
        revision: input.revision,
        // handle takes each event of guideStudioTypes while pick mode is on.
        handle(event) {
          if (location.href !== address) {
            this.finish(null);
            return;
          }
          if (event.type === 'keydown') {
            if (event.key !== 'Escape') return;
            block(event);
            this.finish(null);
            return;
          }
          block(event);
          if (hovered.includes(event.type)) outline(subject(event.target));
          else if (event.type === 'click') this.finish(subject(event.target));
        },
        finish(el) {
          outline(null);
          state.pick = null;
          if (!el) return resolve({ page: 'ok', cancelled: true });
          const sources = valueSources(el, personal);
          state.selection = { el, sources, revision: input.revision };
          resolve({ page: 'ok', sources });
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
  function serialize(tally) {
    const clone = document.documentElement.cloneNode(true);
    const live = [...document.documentElement.querySelectorAll('input, textarea, select')];
    const copies = [...clone.querySelectorAll('input, textarea, select')];
    live.forEach((el, i) => {
      const copy = copies[i];
      if (el instanceof HTMLInputElement && (state.isPassword(el) || el.type === 'file')) {
        copy.removeAttribute('value');
        return;
      }
      if (credentialKey.test(el.name) && el.value) {
        tally.session = (tally.session ?? 0) + 1;
        if (el instanceof HTMLInputElement) copy.setAttribute('value', placeholder.session);
        else if (el instanceof HTMLTextAreaElement) copy.textContent = placeholder.session;
        else copy.replaceChildren();
        return;
      }
      if (el instanceof HTMLSelectElement && credentialKey.test(el.name)) {
        copy.replaceChildren();
        return;
      }
      if (el instanceof HTMLInputElement) {
        const type = (el.getAttribute('type') || 'text').toLowerCase();
        if (type === 'checkbox' || type === 'radio') copy.toggleAttribute('checked', el.checked);
        else copy.setAttribute('value', el.value);
      } else if (el instanceof HTMLTextAreaElement) {
        copy.textContent = el.value;
      } else if (el instanceof HTMLSelectElement) {
        [...el.options].forEach((option, j) => copy.options[j].toggleAttribute('selected', option.selected));
      }
    });
    for (const el of clone.querySelectorAll(`script, iframe, frame, template, [${mark}]`)) el.remove();
    for (const el of [clone, ...clone.querySelectorAll('*')]) {
      for (const name of el.getAttributeNames()) {
        if (/^on/i.test(name)) el.removeAttribute(name);
        else if (urlAttributes.has(name)) {
          const raw = el.getAttribute(name);
          const clean = scrubURL(raw, tally);
          if (raw !== clean) el.setAttribute(name, clean);
        }
      }
    }
    return '<!DOCTYPE html>\n' + clone.outerHTML + '\n';
  }

  const escapeRegExp = value => value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  function patternFor(value) {
    const words = value.trim().split(/\s+/u).map(escapeRegExp).join('[\\s+]+');
    if (/^\d+$/.test(value)) return new RegExp(`(?<!\\d)${words}(?!\\d)`, 'g');
    return new RegExp(`(?:(?<![A-Za-z0-9_-])|(?<=<!--))${words}(?:(?![A-Za-z0-9_-])|(?=-->))`, 'giu');
  }

  const SESSION_META = /nonce|hmac|csrf|token|actor|visitor|request-id|hovercard-subject|octolytics|session|client-id|analytics/i;
  const SESSION_ATTRIBUTE = /csrf|authenticity|nonce|hmac|visitor|session|^data-hydro/i;
  const credentialKey = /token|secret|nonce|csrf|authenticity|session|visitor|hmac|password|^(?:code|jwt|signature|sig|key|api[_-]?key|access[_-]?key|sid|credential|authorization|timestamp)$/i;
  const urlAttributes = new Set(['href', 'src', 'action', 'formaction', 'poster', 'cite']);
  function isCredentialKey(key) {
    try { key = decodeURIComponent(key); } catch { /* inspect the literal key */ }
    return credentialKey.test(key);
  }
  // Here the field is an actual address, before HTML or JSON quoting.
  // A semicolon, apostrophe or encoded ampersand can belong to its value.
  function scrubURL(address, tally) {
    return address.replace(/([?&])([^?&#=]+)=([^&#]*)/g, (all, sep, key, value) => {
      if (!value || value === placeholder.session || !isCredentialKey(key)) return all;
      tally.session = (tally.session ?? 0) + 1;
      return sep + key + '=' + placeholder.session;
    });
  }
  const QUOTE = String.raw`(?:"|&quot;)`;
  const sessionKey = String.raw`[A-Za-z_]*(?:csrf|authenticity|nonce|hmac|secret|visitor|session)[A-Za-z_]*`;
  const SESSION_JSON = new RegExp(
    String.raw`(${QUOTE}${sessionKey}${QUOTE}\s*:\s*${QUOTE})((?:(?!&quot;)[^"\\]|\\.)+)(?=${QUOTE})`, 'gi');
  const numericSession = new RegExp(
    String.raw`((${QUOTE})${sessionKey}${QUOTE}\s*:\s*)-?\d+(?:\.\d+)?(?:e[+-]?\d+)?(?=\s*[,}])`, 'gi');
  // A session value in a query string, in a link or in the page address.
  const queryKey = /(?:^|[?&;"'>\s])([a-z\d_.%-]+)=/gi;
  function credentialParameters(view, found) {
    for (const m of view.matchAll(queryKey)) {
      if (!isCredentialKey(m[1])) continue;
      const start = m.index + m[0].length;
      const value = /^[^&#"'\s<>]*/.exec(view.slice(start))[0];
      if (value && value !== placeholder.session) found(start, start + value.length);
    }
  }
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
    const patterns = personal.map(p => [patternFor(p.value), p.placeholder]);
    const result = guideStudioRedact(text, (view, replace) => {
      credentialParameters(view, (start, end) => replace(start, end, placeholder.session, 'session'));
      function matches(pattern, replacement, kind) {
        for (const m of view.matchAll(pattern)) replace(m.index, m.index + m[0].length, replacement, kind);
      }
      matches(tokenPattern(), placeholder.token, 'token');
      matches(emailPattern(), placeholder.email, 'email');
      for (const [pattern, replacement] of patterns) matches(pattern, replacement, replacement);
      matches(IPV4, placeholder.ip, 'ip');
    });
    for (const edit of result.edits) counted(edit.kind)();
    text = result.text;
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
      text = text.replace(numericSession, (match, head, quote) => {
        counted('session')();
        return head + quote + placeholder.session + quote;
      });
    }
    return text;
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
        || (element === 'input' && key === 'value' && credentialKey.test(get('name') ?? ''));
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
        if ((el.matches('input,textarea,select') && credentialKey.test(el.name)) || (el instanceof HTMLInputElement && state.isPassword(el)) || el.matches('input[type=hidden],input[type=file]') || SESSION_ATTRIBUTE.test(rule.attribute ?? '')) continue;
        const raw = rule.attribute ? [el.getAttribute(rule.attribute)] : [textOf(el)];
        if ((!rule.attribute || rule.attribute === 'value') && (el instanceof HTMLTextAreaElement || el instanceof HTMLInputElement)) raw.push(shownValue(el));
        for (const text of new Set(raw)) {
          let value = norm(text);
          if (pattern) value = norm(pattern.exec(value)?.[1]);
          if (Array.from(value).length < 2) continue;
          // A rule can return a whole href, not just its matched group.
          // Do not return a credential to Go as a new personal value.
          let sensitive = false;
          guideStudioRedact(value, view => {
            if (holdsToken(view)) sensitive = true;
            credentialParameters(view, () => { sensitive = true; });
          });
          if (!sensitive) out.push({ kind: rule.kind, value });
        }
      }
    }
    return out;
  }

  const ignored = new Set(input.ignored);
  const labels = location.hostname.toLowerCase().split('.');
  const personal = (input.personal ?? []).filter(p => !labels.includes(p.value.toLowerCase()));
  const collected = [];
  async function collect() {
    const next = new Map(Object.entries(input.next ?? {}));
    const known = new Set(personal.map(p => p.value.toLowerCase()));
    for (const {kind, value} of collectRules(input.collect)) {
      const key = value.toLowerCase();
      if (known.has(key) || labels.includes(key) || isPlaceholder(value)) continue;
      if (ignored.size) {
        const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(key));
        const hex = Array.from(new Uint8Array(digest), b => b.toString(16).padStart(2, '0')).join('');
        if (ignored.has(hex)) continue;
      }
      known.add(key);
      const n = next.get(kind) ?? 1;
      next.set(kind, n + 1);
      const item = { kind, value, placeholder: `${kind}-placeholder${n === 1 ? '' : '-' + n}` };
      collected.push(item);
      personal.push(item);
    }
  }
  function isPlaceholder(value) {
    return /(?:[a-z]+-placeholder(?:-\d+)?|TOKEN_PLACEHOLDER|SCRUBBED|192\.0\.2\.1)/i.test(value);
  }
  const sourceAttributes = ['alt', 'title', 'aria-label', 'href', 'src', 'value', 'content', 'datetime'];

  // readable reports whether an attribute of el may leave the page: not
  // one that the fixture's scrub treats as a session value, and not the
  // value of a password, a hidden input, or a session input.
  function readable(el, name) {
    if (!el.hasAttribute(name) || SESSION_ATTRIBUTE.test(name)) return false;
    if (name === 'value' && el instanceof HTMLInputElement) {
      const type = (el.getAttribute('type') || 'text').toLowerCase();
      return !state.isPassword(el) && type !== 'hidden' && !credentialKey.test(el.getAttribute('name') ?? '');
    }
    if (name === 'content' && el.localName === 'meta') return !SESSION_META.test(el.getAttribute('name') ?? el.getAttribute('property') ?? '');
    return true;
  }

  function valueSources(el, personal) {
    const out = [];
    function add(from, text) {
      const value = norm(scrub(String(text ?? ''), personal, {}, { session: false }));
      if (value.length < 2 || value.length > 300 || out.some(s => s.value === value)) return;
      out.push({ from, value, parts: value.split(/[\s/·@:,()?=&#]+/u).filter(Boolean) });
    }
    add('text', shownValue(el));
    for (const name of sourceAttributes) if (readable(el, name)) {
      const raw = el.getAttribute(name);
      add(name, urlAttributes.has(name) ? scrubURL(raw, {}) : raw);
    }
    return out;
  }
  function shownValue(el) {
    if (el.matches('input,textarea,select') && credentialKey.test(el.name)) return '';
    if (el instanceof HTMLInputElement) return state.isPassword(el) || ['file', 'hidden'].includes(el.type) || credentialKey.test(el.name) ? '' : el.value;
    if (el instanceof HTMLTextAreaElement) return el.value;
    if (el instanceof HTMLSelectElement) return el.selectedIndex < 0 ? '' : textOf(el.options[el.selectedIndex]);
    return textOf(el);
  }

  if (input.call === 'cancel') {
    finishPick(null);
    state.selection = null;
    return { page: 'ok' };
  }
  if (document.readyState === 'loading') {
    await new Promise(resolve => document.addEventListener('DOMContentLoaded', resolve, { once: true }));
  }
  if (input.call !== 'pick') await collect();
  personal.sort((a, b) => b.value.length - a.value.length);
  switch (input.call) {
    case 'collect': return { page: 'ok', collected };
    case 'pick': return pick(personal);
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
      const html = scrub(serialize(tally), personal, tally);
      const address = scrub(scrubURL(location.href, tally), personal, tally, { session: false });
      const heading = document.title || document.querySelector('h1,h2,h3,h4,h5,h6')?.textContent || '';
      const title = scrub(heading, personal, tally, { session: false }).slice(0, 80);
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

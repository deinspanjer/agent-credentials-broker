// The page script's matchers. The guide studio's pick script carries this
// file too, so that both count matches the same way.
//
// A matcher has exactly one of label, role (with text), named, or css, and
// may be scoped with within. Only rendered elements match, and while a
// modal dialog is open, only the elements inside it: what the user can
// reach, as a screen reader sees the page.
const guideMatcher = (() => {
  const norm = text => String(text ?? '').replace(/\s+/g, ' ').trim();
  const controls = 'input:not([type=hidden]), select, textarea, [role=checkbox], [role=radio], [role=switch], [role=textbox], [role=combobox]';

  function rendered(el) {
    if (el instanceof HTMLOptionElement) {
      const list = el.closest('select, datalist');
      return !!list && rendered(list);
    }
    if (el.getClientRects().length === 0) return false;
    const visibility = getComputedStyle(el).visibility;
    return visibility !== 'hidden' && visibility !== 'collapse';
  }

  function textOf(el) {
    return norm(typeof el.innerText === 'string' ? el.innerText : el.textContent);
  }

  function labelledBy(el, labelText = textOf) {
    const ids = norm(el.getAttribute('aria-labelledby'));
    if (!ids) return '';
    return norm(ids.split(' ').map(id => document.getElementById(id)).filter(Boolean).map(labelText).join(' '));
  }

  // labelTexts returns each text that labels a form control.
  function labelTexts(el) {
    const out = [];
    const aria = norm(el.getAttribute('aria-label'));
    if (aria) out.push(aria);
    const by = labelledBy(el);
    if (by) out.push(by);
    for (const label of el.labels ?? []) out.push(textOf(label));
    return out;
  }

  const nameFromContent = ['button', 'link', 'heading', 'option', 'tab', 'menuitem', 'menuitemradio', 'menuitemcheckbox', 'cell', 'listitem', 'checkbox', 'radio', 'row'];

  function role(el) {
    const explicit = norm(el.getAttribute('role')).split(' ')[0];
    if (explicit) return explicit;
    switch (el.localName) {
      case 'button': return 'button';
      case 'a': case 'area': return el.hasAttribute('href') ? 'link' : '';
      case 'h1': case 'h2': case 'h3': case 'h4': case 'h5': case 'h6': return 'heading';
      case 'select': return el.multiple || el.size > 1 ? 'listbox' : 'combobox';
      case 'textarea': return 'textbox';
      case 'option': return 'option';
      case 'fieldset': return 'group';
      case 'section': return el.hasAttribute('aria-label') || el.hasAttribute('aria-labelledby') ? 'region' : '';
      case 'form': return 'form';
      case 'tr': return 'row';
      case 'td': case 'th': return 'cell';
      case 'ul': case 'ol': return 'list';
      case 'li': return 'listitem';
      case 'dialog': return 'dialog';
      case 'input': {
        const type = (el.getAttribute('type') || 'text').toLowerCase();
        if (['button', 'submit', 'reset', 'image'].includes(type)) return 'button';
        if (type === 'checkbox') return 'checkbox';
        if (type === 'radio') return 'radio';
        if (['text', 'search', 'email', 'url', 'tel', 'password'].includes(type)) return 'textbox';
        return '';
      }
    }
    return '';
  }

  function accessibleName(el, labelText = textOf) {
    const aria = norm(el.getAttribute('aria-label'));
    if (aria) return aria;
    const by = labelledBy(el, labelText);
    if (by) return by;
    if (el.labels && el.labels.length > 0) return norm([...el.labels].map(labelText).join(' '));
    if (el.localName === 'fieldset') {
      const legend = el.querySelector(':scope > legend');
      if (legend) return textOf(legend);
    }
    if (el.localName === 'input' && ['button', 'submit', 'reset'].includes(el.type)) return norm(el.value);
    if (el.localName === 'img') return norm(el.getAttribute('alt'));
    if (nameFromContent.includes(role(el))) return textOf(el);
    return norm(el.getAttribute('title'));
  }

  // openModals returns each open modal dialog: a dialog shown with
  // showModal, or a rendered dialog marked aria-modal.
  function openModals() {
    return [...document.querySelectorAll('dialog, [role=dialog], [role=alertdialog]')].filter(el => {
      if (!rendered(el)) return false;
      if (el.getAttribute('aria-modal') === 'true') return true;
      try {
        return el.localName === 'dialog' && el.matches(':modal');
      } catch {
        return false;
      }
    });
  }

  function candidates(root, m) {
    let list = [];
    if (m.css) {
      try {
        list = [...root.querySelectorAll(m.css)];
      } catch {
        return [];
      }
    } else if (m.named) {
      list = [...root.querySelectorAll('[name]')].filter(el => el.getAttribute('name') === m.named);
    } else if (m.label) {
      const want = norm(m.label);
      list = [...root.querySelectorAll(controls)].filter(el => labelTexts(el).includes(want));
    } else if (m.role) {
      const want = norm(m.text);
      list = [...root.querySelectorAll('*')].filter(el => role(el) === m.role && accessibleName(el) === want);
    }
    return list.filter(rendered);
  }

  // find returns every rendered element that the matcher finds, inside the
  // open modal dialog when one is open; with all, on the whole page. A
  // scoped matcher looks only inside the one element that its scope finds;
  // when the scope finds several, the result is marked ambiguous, so that
  // no action and no reading trusts it.
  function find(m, root = document, { all = false } = {}) {
    if (!m) return [];
    const modals = all ? [] : openModals();
    const reachable = el => modals.length === 0 || modals.some(modal => modal.contains(el));
    if (m.within) {
      const scopes = find(m.within, root, { all });
      const inner = { ...m, within: undefined };
      const found = [...new Set(scopes.flatMap(scope => candidates(scope, inner)))].filter(reachable);
      if (scopes.length !== 1 || scopes.ambiguous) found.ambiguous = scopes.length > 0;
      return found;
    }
    return candidates(root, m).filter(reachable);
  }

  // exactlyOne reports whether found is one element and not ambiguous.
  const exactlyOne = found => found.length === 1 && !found.ambiguous;

  const disabled = el => el.matches(':disabled') || !!el.closest('[aria-disabled="true"], [inert]');
  return { find, exactlyOne, norm, role, accessibleName, labelTexts, textOf, rendered, controls, disabled };
})();

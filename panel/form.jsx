/** @jsxImportSource preact */
import { render } from 'preact';
import { useEffect, useRef, useState } from 'preact/hooks';
import Form from '@rjsf/core';
import { ADDITIONAL_PROPERTY_FLAG, canExpand, englishStringTranslator, TranslatableString } from '@rjsf/utils';
import { customizeValidator } from '@rjsf/validator-ajv8';
import Ajv2020 from 'ajv/dist/2020.js';
import { containsSecretShape, secretKind } from '../service/config-safety.js';
import {
  credentialNames, credentialOptions, diffConfig, discovery, formIntegers, generatedUISchema, get,
  isleSchema, rejectionAction, renewalIsles, resolveSchema, routeKeys, routeTitle, set, signingKeys, suggestions,
} from './model.js';
import { text } from './text.js';
import { writeConfigurationJSON } from './json.js';

const empty = { stores: {} };
const overview = { kind: 'overview' };
const separator = '·';
const validator = customizeValidator({ AjvClass: Ajv2020, ajvOptionsOverrides: { validateFormats: false } });
const errorFallback = { outcome: 'unavailable' };
const asJSON = value => writeConfigurationJSON(value, 2);
const attempt = async operation => {
  try { return await operation(); } catch { return errorFallback; }
};

function Button({ look, children, ...props }) {
  return <button type="button" class={look === 'primary' ? 'primary' : undefined} {...props}>{children}</button>;
}

function FieldTemplate(props) {
  const { id, hidden, displayLabel, label, required, children, description, errors, help, registry, schema } = props;
  if (hidden) return <div hidden>{children}</div>;
  const Wrap = registry.templates.WrapIfAdditionalTemplate;
  return <Wrap {...props}>
    {displayLabel && !ADDITIONAL(schema) && <label for={id}>{label}{required ? ' *' : ''}</label>}
    {displayLabel && description}
    {children}{errors}{help}
  </Wrap>;
}
const ADDITIONAL = schema => ADDITIONAL_PROPERTY_FLAG in schema;

function MapEntry(props) {
  const { id, label, schema, children, onKeyRenameBlur, onRemoveProperty, disabled, readonly, registry } = props;
  const [message, setMessage] = useState('');
  if (!ADDITIONAL(schema)) return <div class="field">{children}</div>;
  const path = id.split(separator).slice(1);
  const parent = get(registry.formContext.value, path.slice(0, -1));
  const credential = path.at(-2) === 'fields';
  const fixedLabel = credential ? text.credentialName : text.name;
  return <div class={`map-entry${credential ? ' mapping' : ''}`}>
    <label for={`${id}-key`}>{fixedLabel}</label>
    <input id={`${id}-key`} key={label} defaultValue={label} disabled={disabled || readonly} spellcheck={false}
      onInput={event => {
        const refused = secretKind(event.currentTarget.value);
        if (refused) event.currentTarget.value = label;
        setMessage(refused ? text.locatorRefusal[refused] : '');
      }}
      onBlur={event => {
        const next = event.currentTarget.value;
        if (next === label) return;
        if (!next.trim() || parent && Object.hasOwn(parent, next) || next.includes(separator) ||
            next === '__proto__' || next === 'constructor' || next === 'prototype') {
          event.currentTarget.value = label;
          setMessage(text.fixedName);
          return;
        }
        onKeyRenameBlur(event);
      }} />
    {message && <p role="alert">{message}</p>}
    {children}
    <Button disabled={disabled || readonly} onClick={onRemoveProperty}>{text.remove}</Button>
  </div>;
}

function ObjectTemplate(props) {
  const { disabled, description, fieldPathId, formData, onAddProperty, properties, readonly, schema, title, uiSchema } = props;
  return <fieldset id={fieldPathId.$id} class={fieldPathId.path.length ? 'nested' : 'form-root'}>
    {!!fieldPathId.path.length && title && <legend>{title}</legend>}
    {description}
    {properties.map(property => property.content)}
    {canExpand(schema, uiSchema, formData) && <Button disabled={disabled || readonly} onClick={onAddProperty}>
      {uiSchema?.['ui:options']?.addLabel ?? text.addEntry}
    </Button>}
  </fieldset>;
}

function ListTemplate({ canAdd, description, disabled, fieldPathId, items, onAddClick, readonly, schema, title }) {
  return <fieldset id={fieldPathId.$id} class="nested list">
    {title && <legend>{title}</legend>}
    {(description || schema.description) && <p class="muted">{description || schema.description}</p>}
    {items}
    {canAdd && <Button disabled={disabled || readonly} onClick={onAddClick}>{text.addItem}</Button>}
  </fieldset>;
}

function ListItemTemplate({ children, buttonsProps }) {
  const b = buttonsProps;
  return <div class="list-item">
    {children}
    <div class="actions">
      {b.hasMoveUp && <Button disabled={b.disabled || b.readonly} onClick={b.onMoveUpItem}>{text.up}</Button>}
      {b.hasMoveDown && <Button disabled={b.disabled || b.readonly} onClick={b.onMoveDownItem}>{text.down}</Button>}
      {b.hasRemove && <Button disabled={b.disabled || b.readonly} onClick={b.onRemoveItem}>{text.remove}</Button>}
    </div>
  </div>;
}
const templates = {
  FieldTemplate, WrapIfAdditionalTemplate: MapEntry, ObjectFieldTemplate: ObjectTemplate,
  ArrayFieldTemplate: ListTemplate, ArrayFieldItemTemplate: ListItemTemplate,
};

function Credential({ id, value, required, disabled, readonly, onChange, registry }) {
  const { schema, draft, prefix } = registry.formContext;
  const path = [...prefix, ...id.split(separator).slice(1)];
  const options = credentialOptions(schema, draft, path);
  const reasons = options.filter(item => item.why);
  return <>
    <select id={id} value={value ?? ''} disabled={disabled || readonly}
      aria-describedby={reasons.length || !options.length ? `${id}-why` : undefined}
      onChange={event => onChange(event.currentTarget.value || undefined)}>
      <option value="" disabled={required}>{text.chooseCredential}</option>
      {value && !options.some(item => item.name === value) && <option value={value} disabled>{text.unmapped(value)}</option>}
      {options.map(option => <option key={option.name} value={option.name} disabled={!!option.why}>
        {text.credentialEntry(option.name, option.isle)}
      </option>)}
    </select>
    {!options.length && <p id={`${id}-why`} class="muted">{text.noCredentials}</p>}
    {!!reasons.length && <ul id={`${id}-why`} class="muted reasons">
      {reasons.map(item => <li key={item.name}><code>{item.name}</code>: {item.why}</li>)}
    </ul>}
  </>;
}

function Locator({ id, value, disabled, readonly, onChange, options }) {
  const [refused, setRefused] = useState('');
  const input = value ?? '';
  const start = input.startsWith(' '), end = input.endsWith(' ');
  const ok = next => { setRefused(''); onChange(next); };
  return <>
    <input id={id} value={input} type="text" disabled={disabled || readonly}
      autocomplete="off" spellcheck={false} autocapitalize="none"
      aria-describedby={refused || start || end ? `${id}-notice` : undefined}
      onInput={event => {
        const next = event.currentTarget.value;
        const kind = secretKind(next);
        if (!kind) ok(next);
        else {
          event.currentTarget.value = input;
          setRefused(kind);
        }
      }} />
    {refused && <p id={`${id}-notice`} role="alert">{text.locatorRefusal[refused]}</p>}
    {!refused && (start || end) && <div id={`${id}-notice`} class="notice">
      <p>{text.outerSpace(options.store, start && end ? text.both : start ? text.starts : text.ends)}</p>
      <Button onClick={() => ok(input.replace(/^ +| +$/g, ''))}>{start && end ? text.trim : text.removeSpaces}</Button>
    </div>}
  </>;
}
const widgets = { BrokerCredential: Credential, BrokerLocator: Locator };

function Integer({ fieldPathId, formData, disabled, readonly, required, onChange, schema }) {
  const id = fieldPathId.$id;
  return <>
    <label for={id}>{schema.title}{required ? ' *' : ''}</label>
    <p id={`${id}-hint`} class="muted">{schema.description}</p>
    <input id={id} type="text" inputMode="numeric" value={formData ?? ''}
      aria-describedby={`${id}-hint`} disabled={disabled || readonly}
      onInput={event => onChange(event.currentTarget.value || undefined, fieldPathId.path)} />
  </>;
}
const fields = { BrokerInteger: Integer };

function SectionForm({ root, schema, prefix, draft, current, update, disabled, error }) {
  const names = [...credentialNames(draft).keys()];
  const optional = [null, '', ...names];
  const enrich = value => Array.isArray(value) ? value.map(enrich) :
    value && typeof value === 'object' ? {
      ...Object.fromEntries(Object.entries(value).map(([key, child]) => [key, enrich(child)])),
      ...(value.format === 'broker-credential' ? {
        enum: Array.isArray(value.type) ? optional : names.length ? names : [''],
      } : {}),
      ...(value.format === 'broker-integer' ? { type: 'string' } : {}),
    } : value;
  const document = enrich({ $schema: root.$schema, $defs: root.$defs, ...resolveSchema(root, schema) });
  const uiSchema = { ...generatedUISchema(root, schema, prefix), 'ui:submitButtonOptions': { norender: true } };
  const extraErrors = error ? set({}, [...error.path, '__errors'], [error.message]) : undefined;
  return <section onKeyDown={event => {
    if (event.key === 'Enter' && event.target instanceof HTMLInputElement) {
      event.preventDefault();
      event.target.blur();
    }
  }}>
    <Form schema={document} validator={validator} templates={templates} widgets={widgets} fields={fields}
      formData={formIntegers(root, schema, current, true)}
      formContext={{ schema: root, draft, prefix, value: current }} uiSchema={uiSchema}
      idPrefix="cfg" idSeparator={separator} extraErrors={extraErrors} showErrorList={false} noHtml5Validate
      translateString={(value, args) => value === TranslatableString.NewStringDefault ? '' : englishStringTranslator(value, args)}
      experimental_defaultFormStateBehavior={{ constAsDefaults: 'never' }}
      disabled={disabled} onChange={({ formData }) => update(formIntegers(root, schema, formData, false))}>
      <span hidden />
    </Form>
  </section>;
}

function IsleName({ value, rename, disabled }) {
  const [message, setMessage] = useState('');
  return <div class="field">
    <label for="isle-name">{text.isleName}</label>
    <input id="isle-name" key={value} defaultValue={value} disabled={disabled} spellcheck={false}
      onInput={event => {
        const kind = secretKind(event.currentTarget.value);
        if (kind) event.currentTarget.value = value;
        setMessage(kind ? text.locatorRefusal[kind] : '');
      }}
      onBlur={event => {
        if (event.currentTarget.value !== value && !rename(event.currentTarget.value)) {
          event.currentTarget.value = value;
          setMessage(text.fixedName);
        }
      }}
      onKeyDown={event => { if (event.key === 'Enter') event.currentTarget.blur(); }} />
    {message && <p role="alert">{message}</p>}
  </div>;
}

function App({ adapter, lease, directory, copy }) {
  const [loaded, setLoaded] = useState(null);
  const [baseline, setBaseline] = useState(empty);
  const [draft, setDraft] = useState(empty);
  const [screen, setScreen] = useState(overview);
  const [scan, setScan] = useState(null);
  const [notice, setNotice] = useState(null);
  const [busy, setBusy] = useState('');
  const [copyFallback, setCopyFallback] = useState(false);
  const [localError, setLocalError] = useState(null);
  const active = useRef(false);
  const currentScan = useRef(0);
  const schema = loaded?.schema;
  const changes = diffConfig(baseline, draft);
  const renew = renewalIsles(baseline, draft);
  const routeSchema = schema?.properties ?? {};
  const labelFor = key => key === 'signing' ? text.signing : resolveSchema(schema, routeSchema[key]).title ?? key;
  const storesSchema = schema?.properties?.stores?.properties ?? {};
  const blocked = !!busy;

  async function refreshScan(config) {
    const requestID = ++currentScan.current;
    const result = await attempt(() => adapter.scan({ directory, tools: config.tools }));
    if (requestID === currentScan.current) setScan(result);
  }

  async function load(discard) {
    if (active.current) return;
    active.current = true;
    setBusy(text.loading);
    const result = await attempt(() => adapter.load());
    active.current = false;
    setBusy('');
    if (!result.schema || result.outcome === 'unavailable') {
      setNotice(errorFallback);
      return;
    }
    setLoaded(result);
    setLocalError(null);
    if (discard || !schema) {
      const config = result.config ?? empty;
      setDraft(config);
      setBaseline(config);
    }
    if (['invalid', 'unsafe'].includes(result.outcome)) setNotice(result);
    else {
      setNotice(null);
      setScreen(result.outcome === 'missing' ? { kind: 'discovery' } : overview);
    }
    void refreshScan(result.config ?? empty);
  }

  useEffect(() => { void load(true); }, []);
  useEffect(() => {
    if (!schema) return;
    setScan(null);
    void refreshScan(draft);
  }, [directory]);

  function change(next) {
    if (containsSecretShape(next)) return;
    setDraft(next);
    setLocalError(null);
    if (!['invalid', 'unsafe', 'changed'].includes(notice?.outcome)) setNotice(null);
  }

  function browse() {
    setScreen({ kind: 'discovery' });
    void refreshScan(draft);
  }

  function editRoute(key) {
    setScreen({ kind: 'route', key });
    if (routeKeys.includes(key)) void refreshScan(draft);
  }

  function addIsle(store) {
    const isles = draft.stores[store]?.isles ?? {};
    let name = 'new-isle', i = 1;
    while (Object.hasOwn(isles, name)) name = `new-isle-${++i}`;
    change(set(draft, ['stores', store, 'isles', name], {}));
    setScreen({ kind: 'isle', store, name });
  }

  function renameIsle(store, name, next) {
    const path = ['stores', store, 'isles'], isles = get(draft, path);
    if (!next || /[/\x00-\x1f\x7f]/.test(next) || secretKind(next) || Object.hasOwn(isles, next)) return false;
    const renamed = Object.fromEntries(Object.entries(isles).map(([key, value]) => [key === name ? next : key, value]));
    change(set(draft, path, renamed));
    setScreen({ kind: 'isle', store, name: next });
    return true;
  }

  function removeIsle(store, name) {
    const path = ['stores', store, 'isles'];
    const isles = set(get(draft, path), [name], undefined);
    change(Object.keys(isles).length ? set(draft, path, isles) : set(draft, ['stores', store], undefined));
    setScreen(overview);
  }

  async function checkOrSave(save) {
    if (active.current || !changes.length || containsSecretShape(draft)) return;
    active.current = true;
    setBusy(save ? text.saving : text.checking);
    setNotice(null);
    const result = await attempt(() => save ? adapter.save(draft, loaded.digest) : adapter.check(draft));
    active.current = false;
    setBusy('');
    if (result.outcome === 'saved') {
      setLoaded({ ...loaded, digest: result.digest, outcome: 'loaded' });
      setBaseline(draft);
      setNotice({ ...result, renew });
      setScreen(overview);
    } else setNotice({ ...result, wasSave: save });
  }

  async function retry() {
    if (!schema || screen.kind !== 'review') return load(false);
    if (!notice.wasSave) { setNotice(null); return; }
    if (active.current) return;
    active.current = true;
    setBusy(text.loading);
    const result = await attempt(() => adapter.load());
    active.current = false;
    setBusy('');
    if (!result.schema || result.outcome === 'unavailable') return;
    setNotice(result.digest === loaded.digest ? null : { outcome: 'changed' });
  }

  async function copyDraft() {
    if (containsSecretShape(draft)) return;
    const json = asJSON(draft);
    try {
      await copy(json);
      setNotice(previous => ({ ...previous, copyMessage: text.copied }));
    } catch {
      setCopyFallback(true);
    }
  }

  function actionForRejection() {
    const action = rejectionAction(schema, draft, notice.rule);
    const caption = action.key ? text.editTarget(labelFor(action.key)) :
      action.store ? text.editTarget(storesSchema[action.store]?.title ?? action.store) : text.back;
    return { ...action, caption };
  }

  function goToSetting(action) {
    if (action.key) editRoute(action.key);
    else if (action.store) {
      const name = Object.keys(draft.stores[action.store]?.isles ?? {})[0];
      if (name) setScreen({ kind: 'isle', store: action.store, name });
      else setScreen(overview);
    } else setScreen(overview);
    setLocalError({ path: action.path ?? [], message: notice.diagnostic });
    setNotice(null);
  }

  const back = () => { setScreen(overview); setLocalError(null); };
  const showReview = () => {
    setScreen({ kind: 'review' });
    if (notice?.outcome !== 'changed') setNotice(null);
  };
  const badDisk = ['invalid', 'unsafe'].includes(loaded?.outcome);
  const needsIsle = ['missing', 'replacing'].includes(loaded?.outcome) && !Object.keys(draft.stores).length;

  function statusMessage() {
    switch (notice?.outcome) {
      case 'rejected': {
        const action = actionForRejection();
        return <aside class="notice" role="alert">
          <p>{text.rejected}</p><p>{notice.diagnostic}</p>{action.detail && <p>{action.detail}</p>}
          <Button onClick={() => goToSetting(action)}>{action.caption}</Button>
        </aside>;
      }
      case 'changed': return <aside class="notice" role="alert">
        <p>{text.changed}</p><div class="actions">
          <Button onClick={() => load(true)} disabled={blocked}>{text.discard}</Button>
          <Button onClick={copyDraft}>{text.copy}</Button>
        </div>
        {notice.copyMessage && <p>{notice.copyMessage}</p>}
        {copyFallback && <><p>{text.copyFailed}</p><textarea readonly aria-label={text.copy} value={asJSON(draft)} /></>}
      </aside>;
      case 'invalid':
      case 'unsafe': return <aside class="notice" role="alert">
        <p>{notice.outcome === 'unsafe' ? text.unsafe(notice.path) : text.invalid(notice.path)}</p>
        <p>{notice.outcome === 'unsafe' ? text.unsafeAction : notice.diagnostic}</p>
        <div class="actions">
          <Button onClick={() => load(true)} disabled={blocked}>{text.checkAgain}</Button>
          <Button onClick={() => {
            setLoaded({ ...loaded, outcome: 'replacing' }); setNotice(null); browse();
          }} disabled={blocked}>{text.replace}</Button>
        </div>
      </aside>;
      case 'unavailable':
      case 'bad-request':
      case 'too-large': return <aside class="notice" role="alert">
        <p>{notice.outcome === 'too-large' ? text.tooLarge : text.noAnswer}</p>
        <div class="actions">
          <Button disabled={blocked} onClick={retry}>{text.tryAgain}</Button>
          <Button onClick={copyDraft}>{text.copy}</Button>
        </div>
        {notice.copyMessage && <p>{notice.copyMessage}</p>}
        {copyFallback && <><p>{text.copyFailed}</p><textarea readonly aria-label={text.copy} value={asJSON(draft)} /></>}
      </aside>;
      case 'saved': return <aside class="notice" role="status">
        <p>{text.saved}</p>{notice.renew.map(isle => <p key={isle}>{text.renewAfter(isle)}</p>)}
      </aside>;
      case 'valid': return <aside class="notice" role="status"><p>{text.checked}</p></aside>;
      default: return null;
    }
  }

  function overviewScreen() {
    return <>
      <section aria-label={text.stores}>
        <h2>{text.stores}</h2>
        {!Object.keys(draft.stores).length && <p class="muted">{text.noIsles}</p>}
        {Object.entries(draft.stores).map(([store, value]) => <section key={store} class="group">
          <h3>{storesSchema[store]?.title ?? store}</h3>
          {Object.entries(value.isles ?? {}).map(([name, setting]) => {
            const id = `${store}/${name}`, at = lease?.isles?.find(item => item.isle === id)?.expires;
            const time = at ? new Date(at).toLocaleString() : '';
            return <div class="entry" key={name}>
              <div><strong>{name}</strong><p>{text.count(Object.keys(setting.fields ?? {}).length)}</p>
                <p class="muted">{time ? text.unlockedUntil(time) : lease ? text.locked : text.leaseUnavailable}</p></div>
              <Button aria-label={text.editTarget(id)} onClick={() => setScreen({ kind: 'isle', store, name })}>{text.edit}</Button>
            </div>;
          })}
        </section>)}
        <Button onClick={browse}>{text.showDiscovery}</Button>
      </section>
      <section aria-label={text.routes}>
        <h2>{text.routes}</h2>
        {routeKeys.filter(key => routeSchema[key]).map(key => <div class="entry" key={key}>
          <div><strong>{labelFor(key)}</strong><p><code>{key}</code></p></div>
          <Button aria-label={text.editTarget(key)} onClick={() => editRoute(key)}>{draft[key] ? text.edit : text.configure}</Button>
        </div>)}
      </section>
      <section aria-label={text.settings}>
        <h2>{text.settings}</h2>
        {['signing', 'tools', 'leaseHours'].map(key => <div class="entry" key={key}>
          <div><strong>{labelFor(key)}</strong><p><code>{key === 'signing' ? signingKeys.join(', ') : key}</code></p></div>
          <Button aria-label={text.editTarget(key)} onClick={() => editRoute(key)}>{text.edit}</Button>
        </div>)}
      </section>
    </>;
  }

  function discoveryScreen() {
    return <>
      {loaded.outcome === 'missing' && <p>{text.noFile}</p>}
      {scan?.outcome === 'unavailable' && <aside class="notice" role="alert">
        <p>{text.scanFailed}</p><Button onClick={() => refreshScan(draft)}>{text.checkAgain}</Button>
      </aside>}
      {discovery(schema, scan).map(([title, offerings]) => <section key={title}>
        <h2>{title}</h2>
        {offerings.map(entry => <div class="entry" key={`${entry.type}-${entry.key}`}>
          <div><strong>{entry.title}</strong><p>{entry.type}</p><p class="muted">{entry.detail}</p></div>
          {entry.add && <Button aria-label={`${text.addIsle}: ${entry.title}`} onClick={() => addIsle(entry.key)}>{text.addIsle}</Button>}
          {entry.override && <Button onClick={() => {
            change(set(draft, ['tools', entry.key], entry.override));
            setScan({ ...scan, tools: { ...scan.tools, [entry.key]: { path: entry.override, location: 'configured' } } });
          }}>{text.setTool(entry.key, entry.override)}</Button>}
          {entry.type === text.route && <Button onClick={() => editRoute(entry.key)}>{text.configure}</Button>}
        </div>)}
      </section>)}
      <Button onClick={back}>{text.back}</Button>
    </>;
  }

  function isleScreen() {
    const { store, name } = screen;
    const path = ['stores', store, 'isles', name];
    const title = storesSchema[store]?.title ?? store;
    return <>
      <h2>{title}</h2>
      <IsleName value={name} disabled={blocked} rename={next => renameIsle(store, name, next)} />
      <SectionForm key={store} root={schema} schema={isleSchema(schema, store)} prefix={path} current={get(draft, path)}
        draft={draft} update={value => change(set(draft, path, value))} disabled={blocked}
        error={localError ? { path: [], message: localError.message } : undefined} />
      <div class="actions"><Button onClick={back}>{text.back}</Button>
        <Button onClick={() => removeIsle(store, name)}>{text.removeIsle}</Button></div>
    </>;
  }

  function routeScreen() {
    const { key } = screen;
    const sign = key === 'signing', scalar = key === 'leaseHours';
    const sub = sign || scalar ? {
      type: 'object', properties: Object.fromEntries((sign ? signingKeys : [key]).map(k => [k, routeSchema[k]])),
    } : routeSchema[key];
    const current = sign || scalar ? Object.fromEntries((sign ? signingKeys : [key]).filter(k => Object.hasOwn(draft, k)).map(k => [k, draft[k]]))
      : draft[key] ?? {};
    const update = value => {
      if (sign || scalar) change((sign ? signingKeys : [key]).reduce((next, k) => set(next, [k], value?.[k]), draft));
      else change(set(draft, [key], value));
    };
    const options = suggestions(draft, key, scan?.remotes);
    const relative = localError?.path[0] === key ? localError.path.slice(sign || scalar ? 0 : 1) : [];
    return <>
      <h2>{labelFor(key)}</h2>
      <p class="muted"><code>{sign ? signingKeys.join(', ') : key}</code></p>
      <SectionForm key={key} root={schema} schema={sub} prefix={sign || scalar ? [] : [key]} current={current}
        draft={draft} update={update} disabled={blocked}
        error={localError ? { path: relative, message: localError.message } : undefined} />
      {!!options.length && <section>
        <h3>{text.projectRepositories}</h3>
        {options.map(({ path, repo, value }) => <div class="entry" key={JSON.stringify([path, repo])}>
          <div><code>{repo}</code><p class="muted"><code>{path.join('.')}</code></p></div>
          <Button aria-label={text.useFor(`${path.join('.')}: ${repo}`)} onClick={() => change(set(draft, path, value))}>{text.grant(repo)}</Button>
        </div>)}
      </section>}
      <div class="actions"><Button onClick={back}>{text.back}</Button>
        {!sign && !scalar && Object.hasOwn(draft, key) &&
          <Button onClick={() => { change(set(draft, [key], undefined)); back(); }}>{text.removeSetting}</Button>}</div>
    </>;
  }

  function reviewScreen() {
    return <>
      <h2>{text.review}</h2>
      {changes.map(({ path, before, after }) => <section class="group" key={JSON.stringify(path)}>
        <h3><code>{path.join('.')}</code></h3>
        <dl><dt>{text.earlier}</dt><dd>{before === undefined ? text.notSet : <pre>{asJSON(before)}</pre>}</dd>
          <dt>{text.newer}</dt><dd>{after === undefined ? text.notSet : <pre>{asJSON(after)}</pre>}</dd></dl>
      </section>)}
      {renew.map(isle => <p key={isle}>{text.renewBefore(isle)}</p>)}
      {needsIsle && <aside class="notice"><p>{text.firstIsle}</p>
        <Button onClick={browse}>{text.showDiscovery}</Button></aside>}
      <div class="actions">
        <Button disabled={blocked} onClick={back}>{text.back}</Button>
        <Button disabled={blocked || !changes.length || notice?.outcome === 'changed'} onClick={() => checkOrSave(false)}>{text.check}</Button>
        <Button look="primary" disabled={blocked || !changes.length || needsIsle ||
          ['rejected', 'changed', 'unavailable', 'too-large', 'bad-request'].includes(notice?.outcome)}
          onClick={() => checkOrSave(true)}>{busy === text.saving ? text.saving : text.save}</Button>
      </div>
    </>;
  }

  return <main>
    <header><h1>{text.title}</h1><div class="actions">
      <span>{text.changes(changes.length)}</span>
      {!!schema && !badDisk && screen.kind !== 'review' && changes.length > 0 &&
        <Button look="primary" disabled={blocked} onClick={showReview}>{text.review}</Button>}
    </div></header>
    {busy && <p role="status">{busy}</p>}
    {statusMessage()}
    {schema && !badDisk && <>
      {screen.kind === 'overview' && overviewScreen()}
      {screen.kind === 'discovery' && discoveryScreen()}
      {screen.kind === 'isle' && isleScreen()}
      {screen.kind === 'route' && routeScreen()}
      {screen.kind === 'review' && reviewScreen()}
    </>}
  </main>;
}

// Host adapters supply only load, check, save, and scan. Lease and directory
// are presentation inputs; the form can run without an OpenChamber import.
export function mountConfig(element, adapter, initial = {}) {
  let context = { copy: value => navigator.clipboard.writeText(value), ...initial };
  const draw = () => render(<App adapter={adapter} {...context} />, element);
  draw();
  return update => { context = { ...context, ...update }; draw(); };
}

import { text } from './text.js';
import { exactInteger, writeConfigurationJSON } from './json.js';

export const routeKeys = ['githubIdentity', 'githubIdentities', 'githubUpstream', 'githubApps', 'bitbucketGit', 'bitbucketRead'];
export const signingKeys = ['gitSigningCredential', 'gitSigningKey'];
const lower = value => (value ?? '').toLowerCase();
const entries = value => Object.entries(value ?? {});
const obj = value => value !== null && typeof value === 'object' && !Array.isArray(value);
export const get = (value, path) => path.reduce((current, key) => current && Object.hasOwn(current, key) ? current[key] : undefined, value);

export function set(value, path, replacement) {
  const [key, ...rest] = path;
  if (rest.length) return { ...value, [key]: set(get(value, [key]), rest, replacement) };
  if (replacement !== undefined) return { ...value, [key]: replacement };
  const result = { ...value };
  delete result[key];
  return result;
}

export function resolveSchema(schema, node) {
  while (node?.$ref?.startsWith('#/')) {
    const { $ref, ...local } = node;
    const resolved = get(schema, $ref.slice(2).split('/').map(key => key.replaceAll('~1', '/').replaceAll('~0', '~')));
    node = { ...resolved, ...local };
  }
  return node ?? {};
}

export function isleSchema(schema, type) {
  const store = resolveSchema(schema, get(schema, ['properties', 'stores', 'properties', type]));
  return resolveSchema(schema, resolveSchema(schema, store.properties?.isles).additionalProperties);
}

export function credentialNames(draft) {
  const result = new Map();
  for (const [store, setting] of entries(draft.stores)) {
    for (const [isle, configuration] of entries(setting?.isles)) {
      for (const [name, locator] of entries(configuration?.fields)) {
        const scope = store === 'keeper' ? configuration.record || isle : store === 'onepassword' ? '' : isle;
        const kind = store === 'keeper' && !configuration.record ? 'keeper-share' : store;
        const alias = locator && ['keeper', 'onepassword', 'keychain'].includes(store) ? JSON.stringify([kind, scope, locator]) : '';
        result.set(name, { isle: `${store}/${isle}`, alias });
      }
    }
  }
  return result;
}

function bindings(draft) {
  const result = [];
  const add = (path, value, role, account, key) => result.push({ path, value, role, account: lower(account), key });
  const token = (path, route, provider, account) => add([...path, 'credential'], route?.credential, provider, account);
  const signer = (path, route) => add([...path, 'signingCredential'], route?.signingCredential, 'work-signing', '', route?.signingKey);
  token(['githubIdentity'], draft.githubIdentity, 'github', draft.githubIdentity?.login);
  token(['githubUpstream'], draft.githubUpstream, 'upstream');
  for (const [name, route] of entries(draft.githubIdentities)) {
    const path = ['githubIdentities', name];
    token(path, route, 'github', route?.login);
    signer(path, route);
  }
  for (const [name, route] of entries(draft.githubApps)) token(['githubApps', name], route, 'app');
  for (const key of ['bitbucketGit', 'bitbucketRead']) token([key], draft[key], 'bitbucket', draft[key]?.email);
  signer(['bitbucketGit'], draft.bitbucketGit);
  add(['gitSigningCredential'], draft.gitSigningCredential, 'personal-signing', '', draft.gitSigningKey);
  return result;
}

const samePath = (a, b) => a.length === b.length && a.every((key, i) => key === b[i]);
const workSigner = entry => entry.role === 'work-signing';
const provider = entry => ['github', 'bitbucket'].includes(entry.role);
const normalizedKey = key => key.split('/').reduce((parts, item) => {
  if (item === '..' && parts.length > 1) parts.pop();
  else if (item !== '.' && (item || !parts.length)) parts.push(item);
  return parts;
}, []).join('/');

function roleConflict(a, b) {
  if (provider(a) && provider(b)) {
    if (a.role !== b.role) return text.crossProvider;
    if (a.account && b.account && a.account !== b.account) return text.differentAccount;
    return '';
  }
  if (workSigner(a) && workSigner(b)) {
    if (!a.key || !b.key || a.key.startsWith('~/') !== b.key.startsWith('~/')) return '';
    return normalizedKey(a.key) === normalizedKey(b.key) ? '' : text.distinctSigner;
  }
  if (a.role.includes('signing') && b.role.includes('signing')) return text.distinctSigner;
  return text.distinctRole;
}

export function routeTitle(schema, path) {
  const key = signingKeys.includes(path[0]) ? 'gitSigningCredential' : path[0];
  const label = resolveSchema(schema, schema.properties?.[key]).title ?? key;
  return ['githubIdentities', 'githubApps'].includes(key) && path.length > 1 ? `${label}: ${path[1]}` : label;
}

export function credentialOptions(schema, draft, path) {
  const names = credentialNames(draft);
  const routes = bindings(draft);
  const target = routes.find(entry => samePath(path, entry.path));
  return [...names].map(([name, { isle, alias }]) => {
    for (const route of routes) {
      if (!target || !route.value || samePath(path, route.path)) continue;
      if (route.value !== name && (!alias || names.get(route.value)?.alias !== alias)) continue;
      const conflict = roleConflict(target, route) ||
        (workSigner(target) && workSigner(route) && route.value !== name ? text.distinctSigner : '');
      if (conflict) return { name, isle, why: text.roleReason(routeTitle(schema, route.path), conflict) };
    }
    return { name, isle };
  });
}

export function diffConfig(before, after, path = []) {
  if (Object.is(before, after)) return [];
  if (obj(before) && obj(after)) {
    const keys = new Set([...Object.keys(before), ...Object.keys(after)]);
    return [...keys].flatMap(key => diffConfig(get(before, [key]), get(after, [key]), [...path, key]));
  }
  if (Array.isArray(before) && Array.isArray(after) && writeConfigurationJSON(before) === writeConfigurationJSON(after)) return [];
  return [{ path, before, after }];
}

export function renewalIsles(before, after) {
  const result = [];
  for (const [type, store] of entries(after.stores)) {
    for (const [name, current] of entries(store.isles)) {
      if (diffConfig(get(before, ['stores', type, 'isles', name]), current).length) result.push(`${type}/${name}`);
    }
  }
  return result;
}

export function discovery(schema, scan) {
  const { keychain, onepassword, tools = {} } = scan ?? {};
  const always = [], found = [], other = [];
  const store = (key, title, detail, add = true) => ({ key, title, detail, type: text.store, add });
  const tool = (key, title, state) => ({
    key, title, type: text.tool,
    detail: state?.location === 'path' && key !== 'git' ? text.outsidePath(state.path)
      : !state?.path || state?.location === 'missing' ? key === 'git' ? text.needsGit : text.needsCLI : text.pathFound(state.path),
    override: state?.location === 'path' && key !== 'git' ? state.path : null,
  });
  for (const [key, node] of entries(schema.properties?.stores?.properties)) {
    const { title = key } = resolveSchema(schema, node);
    if (key === 'keychain') always.push(store(key, title, keychain ? text.keychainFound : text.needsSigned, !!keychain));
    else if (key === 'keeper') {
      const available = ['standard', 'configured'].includes(tools.keeper?.location);
      (available ? found : other).push(store(key, title, available ? text.keeperFound(tools.keeper.path) : text.needsKeeper));
    } else if (key === 'onepassword') {
      (onepassword ? found : other).push(store(key, title, onepassword ? text.opFound : text.needsOP));
    } else other.push(store(key, title, text.needsOther));
  }
  always.push(tool('git', text.git, tools.git));
  for (const key of ['gh', 'bkt', 'keeper']) {
    const state = tools[key];
    (state && state.location !== 'missing' ? found : other).push(tool(key, text[key], state));
  }
  other.push({ key: 'githubApps', title: text.githubApp, detail: text.appNeedsIsle, type: text.route });
  for (const planned of schema['x-planned-stores'] ?? []) other.push(store(planned.key, planned.title, text.notAvailable, false));
  return [[text.always, always], [text.found, found], [text.other, other]];
}

export function suggestions(draft, key, remotes) {
  const result = [];
  function suggest(path, host, owners, list, scalar = false) {
    for (const remote of remotes ?? []) {
      const repo = lower(remote.repo), owner = repo.split('/')[0];
      if (host !== remote.host || !owners.includes(owner) || list.some(grant =>
        lower(grant) === repo || lower(grant) === `${owner}/*`)) continue;
      result.push({ path, repo: remote.repo, value: scalar ? remote.repo : [...list, remote.repo] });
    }
  }
  const gh = 'github.com', bb = 'bitbucket.org';
  const github = (path, route, owner) => {
    for (const field of ['gitCredentialRepositories', 'gitRepositories'])
      suggest([...path, field], gh, [lower(owner)], route?.[field] ?? []);
  };
  if (key === 'githubIdentity') github([key], draft[key], draft[key]?.login);
  if (key === 'githubIdentities') {
    for (const [name, identity] of entries(draft[key])) github([key, name], identity, identity.owner || identity.login);
  }
  if (key === 'githubApps' || key === 'bitbucketGit') {
    for (const [path, route] of key === 'githubApps' ? entries(draft[key]).map(([name, route]) => [[key, name], route]) : [[[key], draft[key]]]) {
      const list = route?.repositories ?? [];
      suggest([...path, 'repositories'], key === 'githubApps' ? gh : bb, list.map(repo => lower(repo).split('/')[0]), list);
    }
  }
  if (key === 'bitbucketRead' && draft[key]?.repository) {
    const list = [draft[key].repository];
    suggest([key, 'repository'], bb, [lower(list[0]).split('/')[0]], list, true);
  }
  return result;
}

export function rejectionAction(schema, draft, rule) {
  if (rule === 'credential-role-conflict' || rule === 'locator-role-conflict') {
    const names = credentialNames(draft), all = bindings(draft).filter(entry => entry.value);
    for (const a of [...all].sort((a, b) => Number(b.role === 'upstream') - Number(a.role === 'upstream'))) {
      for (const b of all) {
        if (a === b) continue;
        const alias = names.get(a.value)?.alias;
        if ((a.value === b.value || rule === 'locator-role-conflict' && alias && alias === names.get(b.value)?.alias) &&
            (roleConflict(a, b) || workSigner(a) && workSigner(b) && a.value !== b.value)) {
          return { key: a.path[0], path: a.path, detail: text.conflictingRoutes(
            [a, b].map(({ path }) => `${routeTitle(schema, path)} (${path.join('.')})`).join(', ')) };
        }
      }
    }
  }
  const key = [
    [/^github-upstream/, 'githubUpstream', 'credential'],
    [/^github-app/, 'githubApps'], [/^github-(?:named|identities)/, 'githubIdentities'],
    [/^github-(?:identity|personal|gist)/, 'githubIdentity', 'credential'],
    [/^bitbucket-read/, 'bitbucketRead', 'credential'], [/^bitbucket-git/, 'bitbucketGit', 'credential'],
    [/^personal-signing/, 'signing'], [/^(?:unknown-tool|(?:keeper|gh|bkt)-path)/, 'tools'],
    [/^lease-hours$/, 'leaseHours'],
  ].find(([match]) => match.test(rule ?? ''));
  if (key) return { key: key[1], path: key[2] ? [key[1], key[2]] : [key[1]] };
  if (/^(?:keeper|keychain|onepassword|mapping|isle|store)/.test(rule ?? '')) {
    const store = /^(keeper|keychain|onepassword)/.exec(rule)?.[1] ?? Object.keys(draft.stores ?? {})[0];
    if (store) return { store, path: ['stores', store] };
  }
  if (/^(?:work-signing|signing-)/.test(rule ?? '')) {
    if (draft.bitbucketGit?.signingCredential || draft.bitbucketGit?.signingKey)
      return { key: 'bitbucketGit', path: ['bitbucketGit', 'signingCredential'] };
    return { key: 'githubIdentities', path: ['githubIdentities'] };
  }
  return {};
}

export function generatedUISchema(root, node, prefix = []) {
  const schema = resolveSchema(root, node);
  if (schema.format === 'broker-credential') return { 'ui:widget': 'BrokerCredential' };
  if (schema.format === 'broker-integer') return { 'ui:field': 'BrokerInteger', 'ui:options': { label: false } };
  if (schema['x-locator']) return { 'ui:widget': 'BrokerLocator', 'ui:options': { store: prefix[1] } };
  if (schema.const !== undefined) return { 'ui:widget': 'select' };
  const ui = {};
  for (const [key, value] of entries(schema.properties)) ui[key] = generatedUISchema(root, value, [...prefix, key]);
  if (obj(schema.additionalProperties)) ui.additionalProperties = generatedUISchema(root, schema.additionalProperties, [...prefix, '*']);
  if (obj(schema.items)) ui.items = generatedUISchema(root, schema.items, [...prefix, '*']);
  if (prefix.at(-1) === 'fields') ui['ui:options'] = { keyLabel: text.credentialName, addLabel: text.addMapping };
  return ui;
}

// RJSF's conditional-field processing only handles JSON-safe form state.
// Present broker integers as strings, then restore the exact numeric values
// at the form boundary. The published schema still validates the numbers.
export function formIntegers(root, node, value, toForm) {
  const schema = resolveSchema(root, node);
  if (schema.format === 'broker-integer') {
    if (toForm && (typeof value === 'number' || typeof value === 'bigint')) return String(value);
    if (!toForm && typeof value === 'string' && /^-?(?:0|[1-9]\d*)$/.test(value)) return exactInteger(value);
    return value;
  }
  if (Array.isArray(value) && obj(schema.items)) return value.map(item => formIntegers(root, schema.items, item, toForm));
  if (!obj(value)) return value;
  return Object.fromEntries(Object.entries(value).map(([key, child]) => [
    key, formIntegers(root, get(schema.properties, [key]) ?? schema.additionalProperties, child, toForm),
  ]));
}

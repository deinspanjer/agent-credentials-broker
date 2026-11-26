import test, { after } from 'node:test';
import assert from 'node:assert/strict';
import childProcess from 'node:child_process';
import { once } from 'node:events';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, realpathSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { createServer as createHTTPServer } from 'node:http';
import { createServer as createHTTPSServer } from 'node:https';
import { syncBuiltinESMExports } from 'node:module';
import { connect, createServer } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { cleanGitEnv, routePaths, routeShell } from '../plugin/index.js';
import { commonDir } from '../tools/checkout-route.mjs';
import { checkProviderGit } from '../tools/check-provider-git.mjs';

const base = realpathSync(mkdtempSync(join(tmpdir(), 'agent-credentials-broker-routing-test-')));
after(() => rmSync(base, { recursive: true, force: true }));
const scratch = process.env.BROKER_TEST_BIN || join(base, 'bin');
if (!process.env.BROKER_TEST_BIN) {
  const env = { ...process.env };
  delete env.BROKER_SIGNING_IDENTITY;
  delete env.BROKER_PROVISIONING_PROFILE;
  childProcess.execFileSync('bun', ['run', 'build', '--', '--out', scratch], { env, stdio: 'pipe' });
}
const github = 'git@github.com:EXAMPLE-ORG/repo.git';
const personal = 'git@github.com:owner/repo.git';
const bitbucket = 'git@ssh.bitbucket.org:WORKSPACE/repo.git';
const canonical = 'https://bitbucket.org/WORKSPACE/repo.git';
const originalGit = '/usr/bin/git';
const configURL = new URL('../testdata/work/config.json', import.meta.url);

test('built gh and bkt symlinks give Git the broker credential', async () => {
  await checkProviderGit(scratch);
  await checkProviderGit(scratch, routeShell, { bundle: true });
});

test('routed remotes strip embedded HTTPS credentials, including a rewrite', async t => {
  const f = fixture(t);
  const secretURL = 'https://fixture-user:fixture-password@github.com/owner/repo.git';
  for (const remote of [secretURL, 'fixture:owner/repo.git']) {
    f.git(f.normal, 'config', 'url.https://fixture-user:fixture-password@github.com/.insteadOf', 'fixture:');
    f.git(f.normal, 'config', 'remote.origin.url', remote);
    const env = await f.shell();
    assert.equal(f.git(env, 'remote', 'get-url', 'origin'), 'https://github.com/owner/repo.git');
    assert.equal(f.git(env, 'remote', 'get-url', '--push', 'origin'), 'https://github.com/owner/repo.git');
    const show = f.command('show');
    assert.match(show, /^routed/);
    assert.doesNotMatch(show, /fixture-password/);
  }
});

test('equivalent GitHub and Bitbucket remote spellings route to HTTPS', async t => {
  const f = fixture(t, cfg => { delete cfg.gitSigningCredential; });
  for (const [host, repo, ssh] of [
    ['github.com', 'OwNeR/RePo', 'github.com'],
    ['bitbucket.org', 'WORKSPACE/RePo', 'ssh.bitbucket.org'],
  ]) {
    for (const remote of [
      `https://${host}/${repo}`, `https://${host}/${repo}.git`,
      `https://${host.toUpperCase()}/${repo}/`, `https://${host}/${repo}.git///`,
      `https://${host}:443/${repo}.GIT/`,
      `git@${ssh}:${repo}.git`, `ssh://git@${ssh}:22/${repo}/`,
      `https://${host}/${repo.replace(/e/g, '%65')}%2Egit/`,
    ]) {
      await t.test(remote, async () => {
        f.git(f.normal, 'config', 'remote.origin.url', remote);
        const env = await f.shell();
        assert.match(f.command('show'), /^routed/);
        assert.equal(f.git(env, 'remote', 'get-url', 'origin'), `https://${host}/${repo}.git`);
      });
    }
  }
  f.git(f.normal, 'config', 'remote.origin.url', 'https://github.com/owner%2Frepo.git');
  assert.match(f.command('show'), /^not routed: no remote is granted/);
});

test('route checks Git on PATH and rebuilds after a Git upgrade or PATH change', async t => {
  const f = fixture(t);
  f.git(f.normal, 'remote', 'add', 'origin', personal);
  const alternate = join(f.temp, 'alternate'), marker = join(f.temp, 'git-checks');
  mkdirSync(alternate);
  const git = join(alternate, 'git');
  const path = alternate + ':/usr/bin:/bin';
  const shell = () => f.shell(f.cwd, { ...f.normal, PATH: path });
  const refused = /cannot select supported Git.*Put Git 2\.54 or newer on PATH/;
  await f.shell();
  writeFileSync(git, '#!/bin/sh\nprintf "fixture older Git\\n"\n', { mode: 0o700 });
  await assert.rejects(shell, refused);
  writeFileSync(git, `#!/bin/sh
if [ "$*" = 'help --config' ]; then /usr/bin/git "$@" | /usr/bin/grep -v '^hook\\.'; exit; fi
exec /usr/bin/git "$@"
`);
  await assert.rejects(shell, /cannot select supported Git/);
  const unrelated = f.make('unrelated', 'git@github.com:other/repo.git');
  assert.equal((await f.shell(unrelated, { ...f.normal, PATH: path })).PATH, path);
  writeFileSync(git, `#!/bin/sh
case "$*" in *'remote get-url --push'*) printf '%s\\n' 'https://fixture-user:fixture-password@github.com/owner/repo.git'; exit ;; esac
exec /usr/bin/git "$@"
`);
  await assert.rejects(shell, err => refused.test(err.message) && !err.message.includes('fixture-password'));
  writeFileSync(git, `#!/bin/sh\nprintf '%s\\n' "$*" >> '${marker}'\nexec /usr/bin/git "$@"\n`);
  const env = await shell();
  const checks = readFileSync(marker, 'utf8');
  assert.match(checks, /^help --config$/m);
  assert.match(checks, /remote get-url --all -- origin/);
  assert.match(checks, /remote get-url --push --all -- origin/);
  await shell();
  assert.equal(readFileSync(marker, 'utf8'), checks);
  assert.equal(env.PATH.split(':')[1], alternate);
  assert.equal(existsSync(join(scratch, 'git')), false);
  assert.equal(childProcess.execFileSync('git', ['remote', 'get-url', 'origin'], { cwd: f.cwd, env, encoding: 'utf8' }).trim(),
    'https://github.com/owner/repo.git');
});

test('private gh shim replaces only the injected helper pair', t => {
  const f = fixture(t);
  const target = join(f.temp, 'git probe');
  writeFileSync(target, `#!${process.execPath}
console.log(JSON.stringify({args: process.argv.slice(2), path: process.env.PATH, data: process.env.FIXTURE_DATA}));
`, { mode: 0o700 });
  const helper = '!"fixture path/broker" credential';
  const env = { ...f.normal, AGENT_CREDENTIALS_BROKER_GH_GIT: target, AGENT_CREDENTIALS_BROKER_GIT_HELPER: helper, FIXTURE_DATA: 'spaces\\n*' };
  const run = args => JSON.parse(childProcess.execFileSync(join(scratch, 'gh-git/git'), args, { cwd: f.cwd, env, encoding: 'utf8' }));
  const rest = ['-C', '.', '-c', 'protocol.version=0', 'fetch', '--', 'spaces and *', ''];
  const added = ['-c', 'credential.helper=', '-c', 'credential.helper=' + helper, '-c', 'credential.useHttpPath=true'];
  for (const key of ['credential.helper', 'credential.https://github.com.helper']) {
    const reset = key + '=';
    const pair = ['-c', reset, '-c', reset + '!"fixture path/gh" auth git-credential'];
    assert.deepEqual(run([...pair, ...rest]), { args: [...added, ...rest], path: env.PATH, data: env.FIXTURE_DATA });
  }
  const unrelated = ['-c', 'credential.helper=', '-c', 'credential.helper=!owner-helper', ...rest];
  assert.deepEqual(run(unrelated).args, [...added, ...unrelated]);
});

test('ordinary routed Git preserves aliases and local submodule update', async t => {
  const f = fixture(t);
  const git = (...args) => f.git(f.normal, ...args);
  const identity = ['-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.org'];
  git('remote', 'add', 'origin', personal);
  git('config', 'alias.find-branch', 'branch --show-current');
  const env = await f.shell();
  const run = (...args) => childProcess.execFileSync('git', args, { cwd: f.cwd, env, encoding: 'utf8', stdio: 'pipe' }).trimEnd();
  await t.test('alias', () => assert.equal(run('find-branch'), 'main'));
  await t.test('submodule update --init --recursive', () => {
    const source = f.make('submodule-source');
    writeFileSync(join(source, 'hello'), 'submodule fixture');
    f.gitAt(source, f.normal, 'add', 'hello');
    f.gitAt(source, f.normal, ...identity, 'commit', '-qm', 'fixture');
    git('-c', 'protocol.file.allow=always', 'submodule', 'add', source, 'sub');
    git(...identity, 'commit', '-qm', 'add submodule');
    git('submodule', 'deinit', '-f', '--', 'sub');
    run('-c', 'protocol.file.allow=always', 'submodule', 'update', '--init', '--recursive');
    assert.equal(readFileSync(join(f.cwd, 'sub/hello'), 'utf8'), 'submodule fixture');
  });
});

test('real Git sends only the broker credential to routed HTTPS URLs', async t => {
  const f = fixture(t, cfg => {
    delete cfg.gitSigningCredential;
    delete cfg.githubIdentities.work.signingCredential;
    delete cfg.githubIdentities.work.signingKey;
  });
  const url = 'https://github.com/owner/repo.git';
  const forkURL = 'https://github.com/EXAMPLE-ORG/fork.git';
  const unrelated = 'https://github.com/other/repo.git';
  const global = 'Bearer fixture-global', local = 'Bearer fixture-local';
  const broker = 'Basic ' + Buffer.from('x-access-token:fixture-broker').toString('base64');
  const seen = [], proxyAuth = [];
  let serveObjects = false;
  const pkt = data => (Buffer.byteLength(data) + 4).toString(16).padStart(4, '0') + data;
  const key = join(f.temp, 'key.pem'), cert = join(f.temp, 'cert.pem');
  const sslConfig = join(f.temp, 'openssl.cnf');
  writeFileSync(sslConfig, '[req]\ndistinguished_name = dn\n[dn]\n[tls]\nsubjectAltName = DNS:github.com,DNS:bitbucket.org\n');
  childProcess.execFileSync('/usr/bin/openssl', ['req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '1',
    '-config', sslConfig, '-extensions', 'tls', '-subj', '/CN=github.com', '-keyout', key, '-out', cert], { env: f.normal, stdio: 'pipe' });
  const endpoint = createHTTPSServer({ key: readFileSync(key), cert: readFileSync(cert) }, (req, res) => {
    const headers = req.headersDistinct.authorization ?? [];
    seen.push(headers);
    if (!headers.length) {
      res.writeHead(401, { 'WWW-Authenticate': 'Basic realm="fixture"' }).end();
      return;
    }
    if (serveObjects) {
      const target = new URL(req.url, 'https://fixture.invalid');
      const backend = childProcess.spawn(originalGit, ['http-backend'], { env: {
        ...f.normal, GIT_PROJECT_ROOT: f.temp, GIT_HTTP_EXPORT_ALL: '1',
        PATH_INFO: target.pathname.replace(/^\/owner\/repo\.git/, '/partial-source'),
        QUERY_STRING: target.search.slice(1), REQUEST_METHOD: req.method,
        CONTENT_TYPE: req.headers['content-type'] ?? '', HTTP_GIT_PROTOCOL: req.headers['git-protocol'] ?? '',
      }, stdio: ['pipe', 'pipe', 'ignore'] });
      const chunks = [];
      backend.stdout.on('data', chunk => chunks.push(chunk));
      backend.stdin.on('error', () => {});
      backend.on('close', () => {
        const out = Buffer.concat(chunks);
        const split = out.indexOf('\r\n\r\n');
        if (split < 0) return res.writeHead(500).end();
        for (const line of out.subarray(0, split).toString().split('\r\n')) {
          const [header, value] = line.split(': ');
          if (header.toLowerCase() === 'status') res.statusCode = Number.parseInt(value, 10);
          else res.setHeader(header, value);
        }
        res.end(out.subarray(split + 4));
      });
      req.pipe(backend.stdin);
      return;
    }
    // Any credential can authenticate at the fixture, including the wrong one.
    // Advertise no refs. A dry-run push needs the empty receive-pack capability line.
    const service = new URL(req.url, 'https://fixture.invalid').searchParams.get('service');
    if (!['git-upload-pack', 'git-receive-pack'].includes(service)) return res.writeHead(400).end();
    const refs = service === 'git-receive-pack' ? pkt(`${'0'.repeat(40)} capabilities^{}\0report-status object-format=sha1\n`) : '';
    res.writeHead(200, { 'Content-Type': `application/x-${service}-advertisement` })
      .end(pkt(`# service=${service}\n`) + '0000' + refs + '0000');
  });
  const proxy = createHTTPServer();
  const sockets = new Set();
  for (const server of [endpoint, proxy]) {
    server.on('connection', socket => {
      sockets.add(socket);
      socket.once('close', () => sockets.delete(socket));
      socket.on('error', () => {});
    });
    server.listen(0, '127.0.0.1');
  }
  t.after(() => {
    for (const socket of sockets) socket.destroy();
    proxy.close();
    endpoint.close();
  });
  await Promise.all([once(endpoint, 'listening'), once(proxy, 'listening')]);
  // Keep Git's real target and URL matching intact. The proxy can only open a
  // tunnel to the loopback fixture; it never resolves or contacts GitHub.
  proxy.on('connect', (req, socket, head) => {
    if (!['github.com:443', 'bitbucket.org:443'].includes(req.url)) return socket.destroy();
    proxyAuth.push(req.headers['proxy-authorization']);
    const upstream = connect(endpoint.address().port, '127.0.0.1', () => {
      socket.write('HTTP/1.1 200 Connection Established\r\n\r\n');
      upstream.write(head);
      socket.pipe(upstream).pipe(socket);
    });
    socket.on('close', () => upstream.destroy());
    upstream.on('error', () => socket.destroy());
  });
  const git = (...args) => f.git(f.normal, ...args);
  git('remote', 'add', 'origin', personal);
  git('remote', 'add', 'unrelated', unrelated);
  git('-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.org', 'commit', '-qm', 'fixture', '--allow-empty');
  git('config', '--global', 'http.proxy', `http://127.0.0.1:${proxy.address().port}`);
  git('config', '--global', 'http.sslCAInfo', cert);
  git('config', '--global', 'credential.helper', '!printf "username=unexpected\\npassword=fixture-fallback\\n"');
  const binaries = join(f.temp, 'bin');
  mkdirSync(binaries);
  symlinkSync(join(scratch, 'checkout-route.mjs'), join(binaries, 'checkout-route.mjs'));
  writeFileSync(join(binaries, 'agent-credentials-broker'), `#!/bin/sh
case "$1" in shell-grants|normalize-shell-remotes) exec '${scratch}/agent-credentials-broker' "$@" ;; esac
 if [ "$2" != get ]; then exit 0; fi
 if [ ! -f '${f.temp}/unlocked' ]; then printf 'quit=true\\n\\n'; exit 0; fi
 while IFS= read -r line; do
   case "$line" in path=EXAMPLE-ORG/fork.git) printf 'username=x-access-token\\npassword=fixture-fork\\n\\n'; exit 0 ;; esac
 done
 printf 'username=x-access-token\\npassword=fixture-broker\\n\\n'
`, { mode: 0o700 });

  const run = (file, env, ...args) => new Promise((resolve, reject) => {
    childProcess.execFile(file, args, { cwd: f.cwd, env, timeout: 5000 },
      (err, stdout, stderr) => err?.killed ? reject(err) : resolve({ code: err?.code ?? 0, stdout, stderr }));
  });
  const operation = (env, ...args) => run(originalGit, env, '-c', 'protocol.version=0', ...args);
  await t.test('a locked routed command runs neither an inherited helper nor askpass', async () => {
    const marker = join(f.temp, 'ambient-program');
    const askpass = join(f.temp, 'askpass');
    writeFileSync(askpass, `#!/bin/sh\nprintf called > '${marker}'\nprintf 'fixture-secret\\n'\n`, { mode: 0o700 });
    git('config', '--local', `credential.${url}.helper`, `!${askpass}`);
    git('config', '--local', 'core.askPass', askpass);
    try {
      const env = await f.shell(f.cwd, { ...f.normal, GIT_ASKPASS: askpass, SSH_ASKPASS: askpass }, binaries);
      seen.length = 0;
      const result = await run('git', env, 'fetch', 'origin');
      assert.notEqual(result.code, 0);
      assert.deepEqual(seen, []);
      assert.equal(existsSync(marker), false);
    } finally {
      git('config', '--local', '--unset-all', `credential.${url}.helper`);
      git('config', '--local', '--unset-all', 'core.askPass');
    }
  });
  await t.test('an authenticated ungranted remote does not block a granted fetch', async () => {
    git('remote', 'set-url', 'unrelated', 'https://fixture-user:fixture-password@github.com/other/repo.git');
    writeFileSync(join(f.temp, 'unlocked'), '');
    try {
      const env = await f.shell(f.cwd, { ...f.normal }, binaries);
      seen.length = 0;
      const result = await run('git', env, '-c', 'protocol.version=0', 'fetch', 'origin');
      assert.equal(result.code, 0, result.stderr);
      assert.deepEqual(seen, [[broker]]);
      const other = await run('git', env, 'remote', 'get-url', 'unrelated');
      assert.equal(other.code, 0, other.stderr);
    } finally {
      rmSync(join(f.temp, 'unlocked'));
      git('remote', 'set-url', 'unrelated', unrelated);
    }
  });
  for (const [name, scoped, args] of [
    ['fetch with global only', false, ['fetch', 'origin']],
    ['fetch with global and checkout', true, ['fetch', 'origin']],
    ['push with global and checkout', true, ['push', '--dry-run', 'origin', 'HEAD']],
  ]) {
    await t.test(name, async () => {
      git('config', '--global', '--replace-all', 'http.extraHeader', `Authorization: ${global}`);
      if (scoped) git('config', '--local', `http.${url}.extraHeader`, `Authorization: ${local}`);
      const env = await f.shell(f.cwd, { ...f.normal }, binaries);
      seen.length = 0;
      const locked = await operation(env, ...args);
      assert.deepEqual(seen, [], `unexpected authorization while locked (Git exit ${locked.code})`);
      assert.notEqual(locked.code, 0);
      writeFileSync(join(f.temp, 'unlocked'), '');
      try {
        seen.length = 0;
        const unlocked = await operation(env, ...args);
        assert.equal(unlocked.code, 0, unlocked.stderr);
        assert.deepEqual(seen, [[broker]]);
        seen.length = 0;
        const other = await operation(env, 'fetch', 'unrelated');
        assert.equal(other.code, 0, other.stderr);
        assert.deepEqual(seen, [[global]]);
      } finally { rmSync(join(f.temp, 'unlocked')); }
    });
  }
  git('config', '--global', '--unset-all', 'http.extraHeader');
  git('config', '--local', '--unset-all', `http.${url}.extraHeader`);
  const appDir = join(f.temp, 'app-bin');
  mkdirSync(appDir);
  const app = join(appDir, 'app-fixture');
  childProcess.execFileSync('go', ['test', '-c', '-o', app, '.'], { stdio: 'pipe' });
  symlinkSync(join(scratch, 'gh-git'), join(appDir, 'gh-git'));
  const gh = join(f.temp, 'fixture-gh');
  const ghHelperRan = join(f.temp, 'gh-helper-ran');
  writeFileSync(gh, `#!/bin/sh
 case "$1/$2/$3" in
   auth/git-credential/get)
     printf called > '${ghHelperRan}'
     printf 'username=x-access-token\\npassword=%s\\n' "$GH_TOKEN"
     exit ;;
   auth/git-credential/*) exit 0 ;;
 esac
 if [ "$2" = clone ]; then set -- clone -- "$FIXTURE_CLONE_URL" "$FIXTURE_DEST"; else set -- fetch "$FIXTURE_REMOTE"; fi
 exec git -c 'credential.helper=' -c "credential.helper=!\\"$0\\" auth git-credential" -c protocol.version=0 "$@"
 `, { mode: 0o700 });
  const bkt = join(f.temp, 'fixture-bkt');
  writeFileSync(bkt, `#!/bin/sh
 [ "$(command -v git)" = /usr/bin/git ] || exit 98
 if [ "$2" = clone ]; then set -- clone -- "$FIXTURE_CLONE_URL" "$FIXTURE_DEST"; else set -- fetch "\${FIXTURE_BKT_REMOTE:-origin}"; fi
 exec git -c protocol.version=0 "$@"
 `, { mode: 0o700 });
  const socketDir = mkdtempSync(join(tmpdir(), 'acb-'));
  let appLocked = false, calls = 0;
  const helperRequests = [];
  const socket = createHTTPServer(async (req, res) => {
    let raw = '';
    for await (const chunk of req) raw += chunk;
    const requestURL = new URL(req.url, 'http://fixture.invalid');
    if (requestURL.pathname === '/git-credential') {
      if (requestURL.searchParams.has('erase')) return res.writeHead(204).end();
      const fields = Object.fromEntries(raw.trim().split('\n').map(line => line.split('=')));
      const { host, path } = fields;
      helperRequests.push([host, path, requestURL.searchParams.get('app')]);
      let token, user = 'x-access-token';
      if (host === 'github.com') token = {
        'owner/repo.git': 'fixture-broker', 'owner/repo.git/info/lfs': 'fixture-broker',
        'EXAMPLE-ORG/fork.git': 'fixture-fork', 'owner/new-app.git': 'fixture-default-app',
      }[path];
      if (host === 'bitbucket.org' && path === 'workspace/new.git') {
        token = 'fixture-bitbucket';
        user = 'x-bitbucket-api-token-auth';
      }
      if (!token) return res.writeHead(403).end();
      return res.end(`username=${user}\npassword=${token}\n\n`);
    }
    calls++;
    if (appLocked) return res.end(JSON.stringify({ code: 75, isle: 'keeper/work', operation: 'github-app' }));
    const request = JSON.parse(raw);
    res.end(JSON.stringify({ token: req.url === '/github-app/command' ? 'fixture-broker' : 'fixture-base-cli', account: 'fixture@example.org',
      repositories: ['owner/repo', 'owner/new-app', 'owner/my-repo'], repository: 'owner/repo', path: request.tool === 'bkt' ? bkt : gh,
      commitIdentity: { name: 'Fixture Bot', email: 'bot@example.org' } }));
  }).listen(join(socketDir, 'broker.sock'));
  t.after(() => { socket.close(); rmSync(socketDir, { recursive: true, force: true }); });
  await once(socket, 'listening');
  const appGitWithEnv = (env, ...args) => run(app, { ...f.normal, OC_FIXTURE_APP_SOCKET: socketDir, ...env },
    'github-app', 'run', 'bot', 'workflows', '--', 'git', '-c', 'protocol.version=0', ...args);
  const appGit = (...args) => appGitWithEnv({}, ...args);
  await t.test('direct App Git refuses a URL saved as the implicit fetch destination', async () => {
    const cwd = join(f.temp, 'implicit-remote');
    git('init', '-qb', 'main', cwd);
    const local = (...args) => git('-C', cwd, ...args);
    const passwordURL = 'https://fixture-user:fixture-password@github.com/owner/repo.git';
    local('config', 'branch.main.remote', passwordURL);
    local('config', 'branch.main.merge', 'refs/heads/main');
    assert.equal(local('remote'), '');
    assert.equal(local('ls-remote', '--get-url'), passwordURL);
    const result = await appGit('-C', cwd, 'ls-remote', '--get-url');
    assert.equal(result.code, 64);
    assert.equal(result.stdout, '');
    assert.equal(result.stderr, 'agent-credentials-broker: cannot isolate Git authentication.\n');
  });
  await t.test('direct App Git resolves implicit destination rewrites for every branch', async group => {
    const cwd = join(f.temp, 'implicit-rewrites');
    git('init', '-qb', 'main', cwd);
    const local = (...args) => git('-C', cwd, ...args);
    local('-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.org', 'commit', '-qm', 'fixture', '--allow-empty');
    local('branch', 'other.topic');
    // Neither the rewrite key nor the destination contains a complete URL
    // with a provider password. Only Git's rewrite joins the two.
    const dirty = 'https://fixture-user:fixture-password@github.com/owner/repo.git';
    const candidate = 'fixture:github.com/owner/repo.git';
    for (const [destination, rewrite] of [
      ['branch.main.remote', 'insteadOf'],
      ['branch.main.pushRemote', 'pushInsteadOf'],
      ['remote.pushDefault', 'pushInsteadOf'],
      ['branch.other.topic.remote', 'insteadOf'],
      ['branch.other.topic.pushRemote', 'pushInsteadOf'],
    ]) await group.test(destination, async () => {
      const rule = `url.https://fixture-user:fixture-password@.${rewrite}`;
      local('config', rule, 'fixture:');
      local('config', destination, candidate);
      try {
        if (destination === 'branch.main.remote') assert.equal(local('ls-remote', '--get-url'), dirty);
        if (rewrite === 'pushInsteadOf') {
          const ref = destination.includes('other.topic') ? 'other.topic' : 'main';
          assert.equal(local('for-each-ref', '--format=%(push:remotename)', `refs/heads/${ref}`), candidate);
        }
        assert.equal(local('remote'), '');
        const result = await appGit('-C', cwd, 'status');
        assert.equal(result.code, 64, result.stderr);
        assert.equal(result.stdout, '');
        assert.equal(result.stderr, 'agent-credentials-broker: cannot isolate Git authentication.\n');
      } finally {
        local('config', '--unset-all', destination);
        local('config', '--unset-all', rule);
      }
    });
    local('config', 'branch.other.topic.pushRemote', 'https://github.com/owner/repo.git');
    const clean = await appGit('-C', cwd, 'status');
    assert.equal(clean.code, 0, clean.stderr);
  });
  await t.test('direct App Git scans configuration keys and values for provider passwords', async group => {
    const ungranted = 'https://fixture-user:fixture-password@GITHUB.COM:443/other/repo.git';
    for (const [name, key, value, code] of [
      ['an ungranted submodule URL', 'submodule.fixture.url', ungranted, 64],
      ['a URL inside an arbitrary value', 'fixture.note', `See https://example.org first\nThen "${ungranted}"`, 64],
      ['a URL before trailing prose punctuation', 'fixture.note', '(https://fixture-user:fixture-password@github.com)', 64],
      ['a URL in a setting key without a path', 'fixture.https://fixture-user:fixture-password@github.com.note', 'enabled', 64],
      ['a URL for another host', 'submodule.fixture.url', ungranted.replace('GITHUB.COM', 'github.com.example.org'), 0],
      ['a username without a password', 'fixture.note', 'https://fixture-user@github.com/other/repo.git', 0],
      ['an unrelated host with the provider in its path', 'fixture.note', 'https://fixture-user:fixture-password@example.org/github.com/repo.git', 0],
    ]) await group.test(name, async () => {
      git('config', key, value);
      try {
        const result = await appGit('status');
        assert.equal(result.code, code, result.stderr);
        if (code === 64) {
          assert.equal(result.stdout, '');
          assert.equal(result.stderr, 'agent-credentials-broker: cannot isolate Git authentication.\n');
        }
      } finally { git('config', '--unset-all', key); }
    });
  });
  await t.test('direct App Git checks the selected checkout and normalizes escaped URLs', async group => {
    const other = join(f.temp, 'other-checkout');
    git('init', '-q', other);
    const passwordURL = 'https://fixture-user:fixture-password@github.com/owner/repo.git';
    const refusal = 'agent-credentials-broker: cannot isolate Git authentication.\n';
    const refused = async (result) => {
      assert.equal(result.code, 64);
      assert.equal(result.stderr, refusal);
      assert.equal(result.stdout, '');
    };
    await group.test('--no-advice before -C selects the password-bearing checkout', async () => {
      git('-C', other, 'remote', 'add', 'origin', passwordURL);
      try { await refused(await appGit('--no-advice', '-C', other, 'status')); }
      finally { git('-C', other, 'remote', 'remove', 'origin'); }
    });
    await group.test('--no-advice before -C selects the clean checkout', async () => {
      git('remote', 'set-url', 'origin', passwordURL);
      try { assert.equal((await appGit('--no-advice', '-C', other, 'status')).code, 0); }
      finally { git('remote', 'set-url', 'origin', personal); }
    });
    await group.test('escaped hyphen in a granted remote does not hide its password', async () => {
      git('remote', 'set-url', 'origin', 'https://fixture-user:fixture-password@GITHUB.COM:443/OWNER/my%2Drepo%2EGIT///');
      try { await refused(await appGit('status')); }
      finally { git('remote', 'set-url', 'origin', personal); }
    });
    await group.test('encoded separator in a password-bearing provider URL is ambiguous', async () => {
      git('remote', 'set-url', 'origin', passwordURL.replace('/owner/repo', '/owner%2Frepo'));
      try { await refused(await appGit('status')); }
      finally { git('remote', 'set-url', 'origin', personal); }
    });
    await group.test('explicit git-dir, work-tree, environment and bare contexts', async () => {
      const bare = join(f.temp, 'bare');
      const gitDir = join(other, '.git');
      git('init', '--bare', '-q', bare);
      git('-C', other, 'remote', 'add', 'origin', passwordURL);
      git('-C', bare, 'remote', 'add', 'origin', passwordURL);
      for (const args of [
        ['--no-pager', '--work-tree', other, '--no-advice', '--git-dir', gitDir],
        [`--git-dir=${gitDir}`, '-C', f.temp, `--work-tree=${other}`],
        ['--no-optional-locks', '-C', f.temp, '--bare', '-C', 'bare'],
      ]) await refused(await appGit(...args, 'rev-parse', '--absolute-git-dir'));
      await refused(await appGitWithEnv({ GIT_DIR: gitDir }, 'rev-parse', '--absolute-git-dir'));
      git('-C', other, 'remote', 'remove', 'origin');
      const clean = await appGit(`--git-dir=${gitDir}`, `--work-tree=${other}`, 'rev-parse', '--absolute-git-dir');
      assert.equal(clean.code, 0, clean.stderr);
      assert.equal(clean.stdout.trim(), gitDir);
      await refused(await appGitWithEnv({ FIXTURE_REMOTE_URL: passwordURL },
        '--config-env=remote.origin.url=FIXTURE_REMOTE_URL', 'status'));
      await refused(await appGitWithEnv({ LC_ALL: passwordURL },
        '--config-env=remote.origin.url=LC_ALL', 'status'));
    });
    await group.test('unknown option and invalid checkout stop the command', async () => {
      await refused(await appGit('--fixture-unknown=ignored', '-C', other, 'status'));
      await refused(await appGit('--git-dir=' + join(other, 'absent'), 'rev-parse', '--absolute-git-dir'));
      const outside = await appGit('-C', f.temp, 'version');
      assert.equal(outside.code, 0, outside.stderr);
      assert.match(outside.stdout, /^git version /);
    });
    await group.test('a multiline Git argument can mention a URL without being one', async () => {
      const result = await appGit('log', '-1', '--format=format:Fixture\nSee https://example.org/docs');
      assert.equal(result.code, 0, result.stderr);
      assert.match(result.stdout, /See https:\/\/example\.org\/docs/);
    });
    await group.test('offline query failures and malformed output are redacted', async () => {
      const bin = join(f.temp, 'fixture-probe-git');
      mkdirSync(bin);
      const fake = join(bin, 'git');
      for (const script of [
        `printf 'fixture-secret\\n' >&2; exit 79`,
        `printf 'fixture-secret'`,
      ]) {
        writeFileSync(fake, `#!/bin/sh\nif [ "$3" = remote ]; then ${script}; else exec /usr/bin/git "$@"; fi\n`, { mode: 0o700 });
        await refused(await appGitWithEnv({ PATH: bin + ':/usr/bin:/bin' }, 'status'));
      }
    });
    for (const [directory, contents] of [
      ['remotes', `URL: ${passwordURL}\n`],
      ['branches', `${passwordURL}#main\n`],
    ]) await group.test(`legacy ${directory} remote is resolved by Git`, async () => {
      const dir = git('rev-parse', '--path-format=absolute', '--git-path', directory);
      mkdirSync(dir, { recursive: true });
      const legacy = join(dir, 'legacy-fixture');
      writeFileSync(legacy, contents);
      try {
        assert.doesNotMatch(git('remote'), /legacy-fixture/);
        assert.equal(git('remote', 'get-url', 'legacy-fixture'), passwordURL);
        await refused(await appGit('ls-remote', '--get-url', 'legacy-fixture'));
        await refused(await appGit('status'));
      } finally { rmSync(legacy); }
    });
    await group.test('Git resolves empty fetch and push resets before the check', async () => {
      const rule = 'url.https://fixture-user:fixture-password@.insteadOf';
      git('config', rule, 'fixture-reset:');
      for (const key of ['remote.origin.url', 'remote.origin.pushurl']) {
        git('config', '--replace-all', key, 'fixture-reset:github.com/owner/repo.git');
        for (const value of ['', url]) git('config', '--add', key, value);
      }
      try { assert.equal((await appGit('status')).code, 0); }
      finally {
        git('config', '--unset-all', rule);
        git('config', '--unset-all', 'remote.origin.pushurl');
        git('config', '--unset-all', 'remote.origin.url');
        git('config', 'remote.origin.url', personal);
      }
    });
  });
  await t.test('App gh uses its broker Git helper and clears the checkout authorization header', async () => {
    const old = join(f.temp, 'old-git');
    mkdirSync(old);
    writeFileSync(join(old, 'git'), '#!/bin/sh\nprintf "unexpected Git\\n" >&2\nexit 98\n', { mode: 0o700 });
    git('remote', 'set-url', 'origin', url);
    git('config', '--local', 'http.proxy', `http://127.0.0.1:${proxy.address().port}`);
    git('config', '--local', 'http.sslCAInfo', cert);
    git('config', '--local', `http.${url}.extraHeader`, `Authorization: ${local}`);
    try {
      seen.length = 0;
      const env = { ...f.normal, OC_FIXTURE_APP_SOCKET: socketDir, FIXTURE_REMOTE: 'origin' };
      const before = calls;
      const refused = await run(app, { ...env, PATH: old + ':/usr/bin:/bin' },
        'github-app', 'run', 'bot', 'workflows', '--', 'gh', 'pr', 'checkout', '7');
      assert.equal(refused.code, 64, refused.stderr);
      assert.equal(calls, before);
      const result = await run(app, env,
        'github-app', 'run', 'bot', 'workflows', '--', 'gh', 'pr', 'checkout', '7');
      assert.equal(result.code, 0, result.stderr);
      assert.deepEqual(seen, [[broker]]);
      assert.equal(existsSync(ghHelperRan), false);
    } finally {
      git('config', '--local', '--unset-all', `http.${url}.extraHeader`);
      git('config', '--local', '--unset-all', 'http.proxy');
      git('config', '--local', '--unset-all', 'http.sslCAInfo');
      git('remote', 'set-url', 'origin', personal);
    }
  });
  await t.test('provider CLI Git children do not fall back to the system helper outside the route', async group => {
    const system = join(f.temp, 'system-gitconfig');
    const keychain = join(f.temp, 'git-credential-fixture-keychain');
    const keychainCalls = join(f.temp, 'keychain-calls');
    writeFileSync(keychain, `#!/bin/sh
if [ "$1" = get ]; then
  printf called > '${keychainCalls}'
  printf 'username=desktop\\npassword=fixture-desktop\\n\\n'
fi
`, { mode: 0o700 });
    // Apple Git can read its bundled helper before GIT_CONFIG_SYSTEM. Clear
    // that entry in the test file, then install only the fake system helper.
    writeFileSync(system, `[credential]\n\thelper =\n\thelper = ${keychain}\n[credential "https://bitbucket.org"]\n\thelper = ${keychain}\n[http]\n\tproxy = http://127.0.0.1:${proxy.address().port}\n\tsslCAInfo = ${cert}\n\tproactiveAuth = basic\n`);
    git('remote', 'add', 'foreign-fork', unrelated.replace('/other/repo.git', '/outside/fork.git'));
    git('remote', 'add', 'bb-foreign-fork', 'https://bitbucket.org/outside/fork.git');
    try {
      const commonEnv = { ...f.normal, GIT_CONFIG_NOSYSTEM: '0', GIT_CONFIG_SYSTEM: system };
      const routeEnv = await f.shell(f.cwd, { ...commonEnv }, binaries);
      const routes = await f.paths();
      mkdirSync(join(socketDir, 'routes/default'), { recursive: true });
      for (const file of [routes.route, routes.result])
        writeFileSync(join(socketDir, 'routes/default', file.split('/').at(-1)), readFileSync(file));
      // The fixture must actually offer a desktop credential to unguarded Git.
      const control = childProcess.execFileSync(originalGit, ['credential', 'fill'], {
        cwd: f.cwd, env: commonEnv, encoding: 'utf8', input: 'protocol=https\nhost=github.com\npath=outside/fork.git\n\n',
      });
      assert.match(control, /password=fixture-desktop/);
      for (const mode of ['routed gh', 'App gh', 'routed bkt']) {
        const bb = mode === 'routed bkt', isApp = mode === 'App gh';
        const host = bb ? 'bitbucket.org' : 'github.com';
        const path = bb ? 'workspace/new.git' : 'owner/new-app.git';
        const token = bb ? 'fixture-bitbucket' : isApp ? 'fixture-broker' : 'fixture-default-app';
        for (const operation of ['granted clone', 'ungranted clone', 'ungranted fork fetch']) {
          await group.test(`${mode}: ${operation}`, async () => {
            rmSync(keychainCalls, { force: true });
            seen.length = helperRequests.length = 0;
            const clone = operation.endsWith('clone'), granted = operation === 'granted clone';
            const target = granted ? path : 'outside/fork.git';
            const repoArgs = bb ? ['--workspace', 'workspace', '--repo', 'repo'] : ['--repo', 'owner/repo'];
            const args = [...(clone ? ['repo', 'clone', target] : ['pr', 'checkout', '7']), ...repoArgs];
            const fixtureEnv = { ...routeEnv, FIXTURE_CLONE_URL: `https://${host}/${target}`,
              FIXTURE_DEST: join(f.temp, `clone-${mode}-${operation}`),
              FIXTURE_REMOTE: 'foreign-fork', FIXTURE_BKT_REMOTE: 'bb-foreign-fork' };
            const child = isApp
              ? run(app, { ...fixtureEnv, OC_FIXTURE_APP_SOCKET: socketDir },
                'github-app', 'run', 'bot', 'workflows', '--', 'gh', ...args)
              : run(app, { ...fixtureEnv, FIXTURE_BROKER: socketDir },
                '-test.run=^TestProviderCLIProcess$', '--', bb ? 'bkt' : 'gh', ...args);
            const result = await child.finally(() => {
              assert.equal(existsSync(keychainCalls), false, 'Git used the system credential helper');
            });
            const auth = 'Basic ' + Buffer.from(`${bb ? 'x-bitbucket-api-token-auth' : 'x-access-token'}:${token}`).toString('base64');
            if (granted) {
              assert.equal(result.code, 0, result.stderr);
              assert.ok(existsSync(join(fixtureEnv.FIXTURE_DEST, '.git')));
              assert.deepEqual(seen.filter(headers => headers.length), [[auth]]);
            } else {
              assert.notEqual(result.code, 0);
              assert.match(result.stderr, /credential helper .* told us to quit/);
              assert.deepEqual(seen.filter(headers => headers.length), []);
            }
            assert.deepEqual(helperRequests, isApp ? [] : [[host, target, null]]);
          });
        }
      }
    } finally {
      git('remote', 'remove', 'foreign-fork');
      git('remote', 'remove', 'bb-foreign-fork');
    }
  });
  await t.test('routed CLI Git children retain the route even without the shell hook environment', async group => {
    git('remote', 'add', 'fork', forkURL);
    git('config', '--local', 'http.proxy', `http://127.0.0.1:${proxy.address().port}`);
    git('config', '--local', 'http.sslCAInfo', cert);
    git('config', '--local', `http.${url}.extraHeader`, `Authorization: ${local}`);
    writeFileSync(join(f.temp, 'unlocked'), '');
    try {
      await f.shell(f.cwd, { ...f.normal }, binaries);
      const routes = await f.paths();
      mkdirSync(join(socketDir, 'routes/default'), { recursive: true });
      for (const file of [routes.route, routes.result]) {
        writeFileSync(join(socketDir, 'routes/default', file.split('/').at(-1)), readFileSync(file));
      }
      for (const args of [['gh', 'pr', 'checkout', '7', '--repo', 'owner/repo'], ['bkt', 'pr', 'list', '--workspace', 'workspace', '--repo', 'repo']]) {
        await group.test(args[0], async () => {
          seen.length = 0;
          const env = { ...f.normal, FIXTURE_BROKER: socketDir, FIXTURE_REMOTE: 'fork' };
          const before = calls;
          const refused = await run(app, { ...env, PATH: join(f.temp, 'old-git') + ':/usr/bin:/bin' },
            '-test.run=^TestProviderCLIProcess$', '--', ...args);
          assert.equal(refused.code, 64, refused.stderr);
          assert.equal(calls, before);
          const result = await run(app, env,
            '-test.run=^TestProviderCLIProcess$', '--', ...args);
          assert.equal(result.code, 0, result.stderr);
          const fork = 'Basic ' + Buffer.from('x-access-token:fixture-fork').toString('base64');
          assert.deepEqual(seen, [[args[0] === 'gh' ? fork : broker]]);
          assert.equal(existsSync(ghHelperRan), false);
        });
      }
    } finally {
      rmSync(join(f.temp, 'unlocked'));
      git('remote', 'remove', 'fork');
      git('config', '--local', '--unset-all', `http.${url}.extraHeader`);
      git('config', '--local', '--unset-all', 'http.proxy');
      git('config', '--local', '--unset-all', 'http.sslCAInfo');
    }
  });
  await t.test('cookie files and authenticated forwarding proxies do not replace origin authorization', async () => {
    const cookies = join(f.temp, 'fixture.cookies');
    writeFileSync(cookies, '# Netscape HTTP Cookie File\nunrelated.example\tFALSE\t/\tTRUE\t2147483647\tsession\tfixture-other\n');
    git('config', '--local', 'http.cookieFile', cookies);
    git('config', '--local', 'http.proxy', `http://proxy-user:proxy-password@127.0.0.1:${proxy.address().port}`);
    git('config', '--local', 'http.proxyAuthMethod', 'basic');
    git('config', '--local', 'http.sslCert', cert);
    git('config', '--local', 'http.sslKey', key);
    writeFileSync(join(f.temp, 'unlocked'), '');
    try {
      const env = await f.shell(f.cwd, { ...f.normal, GIT_TRACE: '1' }, binaries);
      seen.length = 0;
      proxyAuth.length = 0;
      const result = await run('git', env, '-c', 'protocol.version=0', 'fetch', '--recurse-submodules', 'origin');
      assert.equal(result.code, 0, result.stderr);
      assert.match(result.stderr, /built-in: git fetch/);
      assert.deepEqual(seen, [[broker]]);
      assert.deepEqual(proxyAuth, ['Basic ' + Buffer.from('proxy-user:proxy-password').toString('base64')]);
    } finally {
      rmSync(join(f.temp, 'unlocked'));
      for (const setting of ['http.cookieFile', 'http.proxy', 'http.proxyAuthMethod', 'http.sslCert', 'http.sslKey'])
        git('config', '--local', '--unset-all', setting);
    }
  });
  await t.test('a missing blob in a partial checkout lazy-fetches through the broker route', async () => {
    const source = f.make('partial-source');
    const repoGit = (...args) => f.gitAt(source, f.normal, ...args);
    writeFileSync(join(source, 'lazy-blob'), 'fixture lazy blob\n');
    repoGit('add', 'lazy-blob');
    repoGit('-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.org', 'commit', '-qm', 'partial source');
    repoGit('config', 'uploadpack.allowFilter', 'true');
    repoGit('config', 'uploadpack.allowAnySHA1InWant', 'true');
    const remoteBlob = repoGit('rev-parse', 'HEAD:lazy-blob');
    git('config', 'remote.origin.promisor', 'true');
    git('config', 'remote.origin.partialclonefilter', 'blob:none');
    writeFileSync(join(f.temp, 'unlocked'), '');
    serveObjects = true;
    try {
      const env = await f.shell(f.cwd, { ...f.normal }, binaries);
      const fetch = await run('git', env, 'fetch', '--filter=blob:none', 'origin', 'main:refs/heads/partial');
      assert.equal(fetch.code, 0, fetch.stderr);
      assert.notEqual(childProcess.spawnSync(originalGit, ['--no-lazy-fetch', 'cat-file', '-e', remoteBlob],
        { cwd: f.cwd, env: f.normal }).status, 0, 'fixture must really omit the blob');
      seen.length = 0;
      const checkout = await run('git', env, 'checkout', 'partial');
      assert.equal(checkout.code, 0, checkout.stderr);
      assert.equal(readFileSync(join(f.cwd, 'lazy-blob'), 'utf8'), 'fixture lazy blob\n');
      assert.ok(seen.length > 0);
      for (const headers of seen) assert.deepEqual(headers, [broker]);
      git('checkout', 'main');
    } finally {
      serveObjects = false;
      rmSync(join(f.temp, 'unlocked'));
      git('config', '--unset-all', 'remote.origin.promisor');
      git('config', '--unset-all', 'remote.origin.partialclonefilter');
    }
  });
  await t.test('git lfs can call the selected Git credential helper', async () => {
    const dir = join(f.temp, 'lfs-bin');
    mkdirSync(dir);
    writeFileSync(join(dir, 'git-lfs'), `#!/bin/sh
printf 'protocol=https\\nhost=github.com\\npath=owner/repo.git/info/lfs\\n\\n' | git credential fill
`, { mode: 0o700 });
    writeFileSync(join(f.temp, 'unlocked'), '');
    try {
      const env = await f.shell(f.cwd, { ...f.normal, PATH: dir + ':/usr/bin:/bin',
        OC_FIXTURE_APP_SOCKET: socketDir }, binaries);
      // Use the production Go parser and the fixture socket, not the shell
      // helper used by the header tests.
      env.GIT_CONFIG_KEY_2 = 'credential.helper';
      env.GIT_CONFIG_VALUE_2 = '';
      env.GIT_CONFIG_KEY_3 = 'credential.helper';
      env.GIT_CONFIG_VALUE_3 = `!'${app}' credential`;
      env.GIT_CONFIG_COUNT = '4';
      const result = await run('git', env, 'lfs', 'fetch');
      assert.equal(result.code, 0, result.stderr);
      assert.match(result.stdout, /password=fixture-broker/);
    } finally { rmSync(join(f.temp, 'unlocked')); }
  });
  await t.test('direct App Git checks all selected fetch and remote-update targets', async group => {
    const passwordURL = 'https://fixture-user:fixture-password@github.com/owner/repo.git/';
    git('remote', 'add', 'second', passwordURL);
    git('remote', 'set-url', 'origin', 'https://github.com/owner/repo.git');
    git('config', '--add', 'remotes.bundle', 'origin');
    git('config', '--add', 'remotes.bundle', 'second');
    git('config', 'remotes.default', 'origin second');
    try {
      for (const args of [['fetch', '--multiple', 'origin', 'second'], ['fetch', 'bundle'],
        ['fetch', '--multiple', 'bundle'], ['remote', 'update', 'origin', 'second'],
        ['remote', '-v', 'update', 'bundle'], ['remote', 'update']]) {
        await group.test(args.join(' '), async () => {
          seen.length = 0;
          const result = await appGit(...args);
          assert.equal(result.code, 64, result.stderr);
          assert.match(result.stderr, /cannot isolate Git authentication/);
          assert.doesNotMatch(result.stderr, /fixture-password/);
          assert.deepEqual(seen, []);
        });
      }
    } finally {
      git('remote', 'remove', 'second');
      git('remote', 'set-url', 'origin', personal);
      git('config', '--unset-all', 'remotes.bundle');
      git('config', '--unset-all', 'remotes.default');
    }
  });
  await t.test('explicit App refuses an embedded HTTP password', async () => {
    git('remote', 'set-url', 'origin', 'https://fixture-user:fixture-password@github.com/owner/repo.git');
    try {
      seen.length = 0;
      const result = await appGit('fetch', 'origin');
      assert.equal(result.code, 64);
      assert.match(result.stderr, /cannot isolate Git authentication/);
      assert.doesNotMatch(result.stderr, /fixture-password/);
      assert.deepEqual(seen, []);
    } finally { git('remote', 'set-url', 'origin', personal); }
  });
  await t.test('direct App Git refuses password-bearing URLs regardless of subcommand', async group => {
    const passwordURL = 'https://fixture-user:fixture-password@github.com/owner/repo.git/';
    const rewrite = `url.${passwordURL}.pushInsteadOf`;
    const refused = async (...args) => {
      seen.length = 0;
      const result = await appGit(...args);
      assert.equal(result.code, 64, result.stderr);
      assert.match(result.stderr, /cannot isolate Git authentication/);
      assert.doesNotMatch(result.stdout + result.stderr, /fixture-password/);
      assert.deepEqual(seen, []);
    };
    git('remote', 'set-url', 'origin', passwordURL);
    try {
      for (const args of [['remote', 'prune', '--dry-run', 'origin'], ['ls-remote', 'origin'],
        ['remote', 'show', 'origin'], ['remote', 'set-head', 'origin', '--auto'], ['pull', 'origin', 'main'],
        ['push', '--dry-run', 'origin', 'HEAD'], ['status']]) {
        await group.test(args.join(' '), () => refused(...args));
      }
    } finally { git('remote', 'set-url', 'origin', personal); }

    await group.test('a rewritten push URL also blocks a local query', async () => {
      git('config', rewrite, url);
      git('remote', 'set-url', 'origin', url);
      try { await refused('status'); }
      finally {
        git('config', '--unset-all', rewrite);
        git('remote', 'set-url', 'origin', personal);
      }
    });
    await group.test('a literal password-bearing argument is refused even on a local command', () =>
      refused('status', '--', passwordURL));
    await group.test('a positional rewrite shortcut with an equals sign keeps its full spelling', async () => {
      const rhs = 'github.com/owner/repo.git';
      const shortcut = `project=${rhs}`;
      const dirty = 'url.https://fixture-user:fixture-password@.insteadOf';
      const clean = 'url.https://example.org/clean.git.insteadOf';
      git('config', dirty, 'project=');
      git('config', clean, rhs);
      try {
        assert.equal(git('ls-remote', '--get-url', '--', shortcut), passwordURL.slice(0, -1));
        assert.equal(git('ls-remote', '--get-url', '--', rhs), 'https://example.org/clean.git');
        await refused('ls-remote', '--get-url', '--', shortcut);
      } finally {
        git('config', '--unset-all', dirty);
        git('config', '--unset-all', clean);
      }
    });
    await group.test('an upload-pack option still checks its attached rewrite shortcut', async () => {
      const rewrite = 'url.https://fixture-user:fixture-password@.insteadOf';
      git('config', rewrite, 'project=');
      try {
        await refused('ls-remote', '--get-url', '--upload-pack=project=github.com/owner/repo.git', 'origin');
        const clean = await appGit('ls-remote', '--get-url', '--upload-pack=git-upload-pack', 'origin');
        assert.equal(clean.code, 0, clean.stderr);
        assert.equal(clean.stdout.trim(), url);
      } finally { git('config', '--unset-all', rewrite); }
    });
    await group.test('a repo option still checks its attached literal URL', async () => {
      await refused('push', '--dry-run', `--repo=${passwordURL}`, 'HEAD');
    });
    await group.test('an empty positional argument is not dropped when a rewrite can match it', async () => {
      const target = 'https://fixture-user:fixture-password@example.org/repo.git';
      const dirty = `url.${target}.insteadOf`;
      const clean = 'url.https://example.org/clean/.insteadOf';
      git('config', dirty, '');
      // All nonempty arguments match a longer, clean rule.
      for (const prefix of ['-', 'protocol.version', '0', 'ls-remote']) git('config', '--add', clean, prefix);
      try {
        assert.equal(git('ls-remote', '--get-url', '--', ''), target);
        await refused('ls-remote', '--get-url', '--', '');
      } finally {
        git('config', '--unset-all', dirty);
        git('config', '--unset-all', clean);
      }
    });
    await group.test('an argument rewritten only for push is refused', async () => {
      git('config', '--global', rewrite, 'fixture-push-url');
      const conditional = join(f.temp, 'rewrite-include');
      const include = 'includeIf.hasconfig:remote.*.url:fixture-push-url.path';
      writeFileSync(conditional, `[url "${url}"]\n\tpushInsteadOf = fixture-push-url\n`);
      git('config', include, conditional);
      try {
        await refused('push', '--dry-run', 'fixture-push-url', 'HEAD');
        await refused('-C', f.temp, 'push', '--dry-run', 'fixture-push-url', 'HEAD');
      } finally {
        git('config', '--global', '--unset-all', rewrite);
        git('config', '--unset-all', include);
      }
    });
    await group.test('a later fetch URL in a global-only remote is refused', async () => {
      const key = 'remote.global-only.url';
      git('config', '--global', '--add', key, url);
      git('config', '--global', '--add', key, passwordURL);
      try { await refused('status'); }
      finally { git('config', '--global', '--unset-all', key); }
    });
    await group.test('an ungranted configured URL on the provider host blocks a local command', async () => {
      git('remote', 'set-url', 'unrelated', passwordURL.replace('/owner/', '/other/'));
      try { await refused('status'); }
      finally { git('remote', 'set-url', 'unrelated', unrelated); }
    });
  });
  await t.test('explicit App refuses a direct target rewritten to a credential URL', async () => {
    const setting = 'url.https://fixture-user:fixture-password@github.com/owner/repo.git.insteadOf';
    git('config', '--local', setting, 'shortcut');
    try {
      seen.length = 0;
      const result = await appGit('fetch', 'shortcut');
      assert.equal(result.code, 64);
      assert.match(result.stderr, /cannot isolate Git authentication/);
      assert.doesNotMatch(result.stderr, /fixture-password/);
      assert.deepEqual(seen, []);
    } finally { git('config', '--local', '--unset-all', setting); }
  });
  for (const target of [url, url.slice(0, -4), 'https://github.com/Owner/REPO.git', 'https://github.com/owner/r%65po.git']) {
    await t.test(`explicit App resets repository header for ${target}`, async () => {
      git('remote', 'set-url', 'origin', target);
      git('config', '--local', `http.${target}.extraHeader`, `Authorization: ${local}`);
      try {
        seen.length = 0;
        const appResult = await appGit('fetch', 'origin');
        assert.equal(appResult.code, 0, appResult.stderr);
        assert.deepEqual(seen.filter(headers => headers.length), [[broker]]);
      } finally { git('config', '--local', '--unset-all', `http.${target}.extraHeader`); }
    });
  }
  git('remote', 'set-url', 'origin', personal);
  const netrc = join(f.home, '.netrc');
  for (const entry of ['machine github.com', 'default']) {
    writeFileSync(netrc, `${entry} login fixture-netrc password fixture-netrc-password\n`, { mode: 0o600 });
    await t.test(`routed Git does not use ${entry} from netrc`, async () => {
      const env = await f.shell(f.cwd, { ...f.normal }, binaries);
      for (const args of [['fetch', 'origin'], ['push', '--dry-run', 'origin', 'HEAD']]) {
        seen.length = 0;
        const locked = await operation(env, ...args);
        assert.deepEqual(seen, [], `locked Git exit ${locked.code}`);
        assert.notEqual(locked.code, 0);
        writeFileSync(join(f.temp, 'unlocked'), '');
        try {
          const unlocked = await operation(env, ...args);
          assert.equal(unlocked.code, 0, unlocked.stderr);
          assert.deepEqual(seen, [[broker]]);
        } finally { rmSync(join(f.temp, 'unlocked')); }
      }
    });
    await t.test(`explicit App Git does not use ${entry} from netrc`, async () => {
      git('remote', 'set-url', 'origin', url);
      try {
        seen.length = 0;
        appLocked = true;
        assert.equal((await appGit('fetch', 'origin')).code, 75);
        assert.deepEqual(seen, []);
        appLocked = false;
        const result = await appGit('fetch', 'origin');
        assert.equal(result.code, 0, result.stderr);
        assert.deepEqual(seen, [[broker]]);
      } finally {
        appLocked = false;
        git('remote', 'set-url', 'origin', personal);
      }
    });
  }
});

test('tool replacement regression runs under Bun', () => {
  childProcess.execFileSync('bun', ['test', './test/checkout-route-rebuild.bun.js'], {
    env: { ...process.env, BROKER_TEST_BIN: scratch }, stdio: 'inherit',
  });
});

function fixture(t, edit = () => {}) {
  const temp = mkdtempSync(join(base, 'repo-')), home = join(temp, 'home');
  const root = join(home, '.local/state/agent-credentials-broker');
  mkdirSync(root, { recursive: true, mode: 0o700 });
  const normal = { HOME: home, PATH: '/usr/bin:/bin', GIT_CONFIG_NOSYSTEM: '1', GIT_TERMINAL_PROMPT: '0' };
  const cfg = JSON.parse(readFileSync(configURL));
  edit(cfg);
  const configPath = join(root, 'config.json');
  const save = () => writeFileSync(configPath, JSON.stringify(cfg));
  save();
  const gitAt = (cwd, env, ...args) => childProcess.execFileSync(originalGit, args, { cwd, env, encoding: 'utf8', stdio: 'pipe' }).trimEnd();
  const make = (name, url, args = []) => {
    const cwd = join(temp, name);
    mkdirSync(cwd);
    gitAt(cwd, normal, 'init', '-qb', 'main', ...args);
    if (url) gitAt(cwd, normal, 'remote', 'add', 'origin', url);
    return cwd;
  };
  const cwd = make('checkout', undefined, ['--separate-git-dir', join(temp, 'git directory [*?]')]);
  const git = (env, ...args) => gitAt(cwd, env, ...args);
  git(normal, 'config', '--global', 'url.ssh://git@ssh.bitbucket.org/.insteadOf', 'https://bitbucket.org/');
  const shell = async (directory = cwd, env = { ...normal }, binaries = scratch) => {
    await routeShell({ cwd: directory, env }, { root, binaries });
    return env;
  };
  const paths = async () => routePaths(root, await commonDir(cwd, cleanGitEnv(normal)));
  const command = (mode, dir = cwd) => childProcess.execFileSync(process.execPath,
    [join(scratch, 'checkout-route.mjs'), mode, dir], { env: normal, encoding: 'utf8', stdio: 'pipe' }).trimEnd();
  const worktree = () => {
    git(normal, '-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.com', 'commit', '-qm', 'fixture', '--allow-empty');
    const linked = join(temp, 'linked');
    git(normal, 'worktree', 'add', '-q', '--detach', linked);
    return linked;
  };
  return { temp, home, root, normal, cfg, save, configPath, cwd, make, git, gitAt, shell, paths, command, worktree };
}

test('first shell routes an exact grant outside HOME; linked and owner shells retain their scope', async t => {
  const f = fixture(t, cfg => { cfg.gitSigningKey = '~/.ssh/personal-fixture'; });
  f.git(f.normal, 'remote', 'add', 'origin', personal);
  f.git(f.normal, 'config', 'user.signingKey', 'owner.pub');
  const linked = f.worktree(), other = f.make('other-owner', 'git@github.com:other-owner/repo.git');
  f.git(f.normal, 'config', 'credential.helper', 'owner-helper');
  const file = (await f.paths()).result;
  assert.ok(!existsSync(file));
  const gitDir = await commonDir(f.cwd, f.normal);
  const original = readFileSync(join(gitDir, 'config'));
  const starting = { ...f.normal, GIT_CONFIG_COUNT: '1', GIT_CONFIG_KEY_0: 'user.name', GIT_CONFIG_VALUE_0: 'Inherited' };
  const env = await f.shell(f.cwd, { ...starting });
  assert.ok(existsSync(file));
  assert.equal(env.GIT_CONFIG_COUNT, '3');
  assert.equal(f.git(env, 'config', 'user.name'), 'Inherited');
  assert.equal(f.git(env, 'remote', 'get-url', '--push', 'origin'), 'https://github.com/owner/repo.git');
  assert.equal(f.git(env, 'config', 'user.signingKey'), join(f.home, '.ssh/personal-fixture.pub'));
  assert.equal(f.git(env, 'config', 'gpg.ssh.program'), join(scratch, 'broker-ssh-keygen'));
  assert.match(f.git(env, 'config', '--get-all', 'credential.https://github.com/owner/repo.git.helper'), /^\n!.*agent-credentials-broker' credential$/);
  assert.equal(f.git(f.normal, 'remote', 'get-url', 'origin'), personal);
  assert.equal(f.git(f.normal, 'config', 'credential.helper'), 'owner-helper');
  assert.equal(f.git(f.normal, 'config', 'user.signingKey'), 'owner.pub');
  assert.deepEqual(readFileSync(join(await commonDir(f.cwd, f.normal), 'config')), original);
  assert.equal(f.git(env, '-C', other, 'remote', 'get-url', 'origin'), 'git@github.com:other-owner/repo.git');
  assert.deepEqual(await f.shell(other), f.normal);
  assert.deepEqual(await f.shell(f.make('other-repo', 'git@github.com:owner/other.git')), f.normal);
  assert.deepEqual(await f.shell(f.temp), f.normal);
  assert.equal(f.gitAt(linked, await f.shell(linked), 'remote', 'get-url', 'origin'), 'https://github.com/owner/repo.git');
  assert.deepEqual(await f.shell(f.cwd, { ...env }), env);

  let calls = 0;
  const originalExec = childProcess.execFile;
  childProcess.execFile = function (...args) { calls++; return originalExec.apply(this, args); };
  syncBuiltinESMExports();
  try {
    await f.shell();
    await f.shell(linked);
    assert.equal(calls, 0, 'warm shells must not start Git');
    const bare = f.make('bare', undefined, ['--bare']);
    assert.deepEqual(await f.shell(bare), f.normal);
    mkdirSync(join(f.temp, 'broken'));
    writeFileSync(join(f.temp, 'broken/.git'), 'not a gitdir');
    assert.deepEqual(await f.shell(join(f.temp, 'broken')), f.normal);
    assert.equal(calls, 0);
    const forced = await f.shell(f.temp, { ...f.normal, GIT_DIR: gitDir, GIT_WORK_TREE: f.cwd });
    assert.equal(f.gitAt(f.temp, forced, 'remote', 'get-url', 'origin'), 'https://github.com/owner/repo.git');
    assert.equal(calls, 1, 'explicit Git environment goes through rev-parse');
    const commonOverride = await f.shell(f.cwd, { ...f.normal, GIT_COMMON_DIR: gitDir });
    assert.equal(f.git(commonOverride, 'remote', 'get-url', 'origin'), 'https://github.com/owner/repo.git');
    assert.equal(calls, 2, 'an explicit common directory also goes through rev-parse');
  } finally {
    childProcess.execFile = originalExec;
    syncBuiltinESMExports();
  }
});

test('App route overrides work, commits and tags unsigned as the bot, and refuses mixed signers', async t => {
  const bot = { name: 'fixture-app[bot]', email: '123+fixture-app[bot]@users.noreply.github.com' };
  const f = fixture(t, cfg => {
    cfg.stores.keeper.isles.work.fields['work.app-key'] = 'Test key label';
    cfg.githubApps = { bot: {
      credential: 'work.app-key', appId: 123, installationId: 456, repositories: ['EXAMPLE-ORG/repo'],
      permissionSets: { default: { contents: 'write', metadata: 'read' } }, commitIdentity: bot,
    } };
  });
  const git = (...args) => f.git(f.normal, ...args);
  git('remote', 'add', 'origin', github);
  const key = join(f.temp, 'fixture-signing-key');
  const signer = join(f.temp, 'signer');
  const calls = join(f.temp, 'signing-calls');
  childProcess.execFileSync('/usr/bin/ssh-keygen', ['-q', '-t', 'ed25519', '-N', '', '-f', key], { env: f.normal });
  writeFileSync(signer, `#!/bin/sh\nprintf 'sign\\n' >> '${calls}'\nexec /usr/bin/ssh-keygen "$@"\n`, { mode: 0o700 });
  for (const [name, value] of Object.entries({
    'commit.gpgSign': 'true', 'tag.gpgSign': 'true', 'gpg.format': 'ssh', 'gpg.ssh.program': signer, 'user.signingKey': key,
    'user.name': 'Fixture Owner', 'user.email': 'owner@example.com',
  })) git('config', '--global', name, value);
  git('config', '--local', 'commit.gpgSign', 'true');
  git('config', '--local', 'user.name', 'Checkout Owner');
  const env = await f.shell();
  const saved = JSON.parse(readFileSync((await f.paths()).result));
  assert.equal(saved.kind, 'routed');
  assert.equal(saved.remotes[0].targets[0].route, 'githubApps.bot');
  assert.match(f.git(env, 'config', '--get-all', 'credential.https://github.com/EXAMPLE-ORG/repo.git.helper'),
    /credential --github-app 'bot' default$/);
  const show = f.command('show');
  assert.match(show, /"origin": https:\/\/github.com\/EXAMPLE-ORG\/repo\.git.*githubApps\.bot \(overrides githubIdentities\.work\)/);
  assert.ok(show.includes(`unsigned as ${bot.name} <${bot.email}>`));
  f.git(env, 'commit', '--allow-empty', '-m', 'Fixture commit');
  const commit = git('cat-file', '-p', 'HEAD');
  assert.doesNotMatch(commit, /^gpgsig /m);
  assert.ok(commit.includes(`author ${bot.name} <${bot.email}>`));
  assert.ok(commit.includes(`committer ${bot.name} <${bot.email}>`));
  f.git(env, 'tag', '-a', 'v0.0.0', '-m', 'Fixture tag');
  const tag = git('cat-file', '-p', 'v0.0.0');
  assert.doesNotMatch(tag, /BEGIN SSH SIGNATURE/);
  assert.ok(tag.includes(`tagger ${bot.name} <${bot.email}>`));
  assert.equal(existsSync(calls), false, 'the routed commit or tag ran a signer');
  git('commit', '--allow-empty', '-m', 'Fixture commit');
  assert.match(git('cat-file', '-p', 'HEAD'), /^gpgsig -----BEGIN SSH SIGNATURE-----/m);
  assert.equal(readFileSync(calls, 'utf8'), 'sign\n');
  git('remote', 'add', 'work', bitbucket);
  await f.shell();
  assert.equal(JSON.parse(readFileSync((await f.paths()).result)).kind, 'refused');
  delete f.cfg.bitbucketGit.signingKey;
  delete f.cfg.bitbucketGit.signingCredential;
  f.save();
  await f.shell();
  assert.equal(JSON.parse(readFileSync((await f.paths()).result)).kind, 'refused');
});

test('Bitbucket spellings and the GitHub wildcard route to canonical HTTPS despite rewrites', async t => {
  const f = fixture(t);
  const forms = ['git@bitbucket.org:', 'git@ssh.bitbucket.org:', 'ssh://git@bitbucket.org/',
    'ssh://git@ssh.bitbucket.org/', 'https://bitbucket.org/', 'https://USER@bitbucket.org/'];
  for (const prefix of forms) {
    for (const suffix of ['', '.git']) {
      f.git(f.normal, 'config', 'remote.origin.url', `${prefix}WORKSPACE/repo${suffix}`);
      const env = await f.shell();
      assert.equal(f.git(env, 'remote', 'get-url', 'origin'), canonical, prefix + suffix);
      assert.equal(f.git(env, 'remote', 'get-url', '--push', 'origin'), canonical, prefix + suffix);
      assert.match(f.git(env, 'config', '--get-all', `credential.${canonical}.helper`), /agent-credentials-broker' credential$/);
    }
  }
  const second = f.make('second', 'git@bitbucket.org:WORKSPACE/another.git');
  const org = f.make('org', github);
  assert.equal(f.gitAt(second, await f.shell(second), 'remote', 'get-url', 'origin'), 'https://bitbucket.org/WORKSPACE/another.git');
  assert.equal(f.gitAt(org, await f.shell(org), 'remote', 'get-url', '--push', 'origin'), 'https://github.com/EXAMPLE-ORG/repo.git');
});

test('routed POSIX shells bypass startup functions and fail closed without wrappers', async t => {
  const f = fixture(t, cfg => { cfg.gitSigningKey = '~/.ssh/personal-fixture'; });
  f.git(f.normal, 'remote', 'add', 'origin', personal);
  const refused = f.make('refused', personal);
  f.gitAt(refused, f.normal, 'remote', 'add', 'work', bitbucket);
  const other = f.make('other', 'git@github.com:other/repo.git');
  const binaries = join(f.temp, 'extension-bin');
  mkdirSync(binaries);
  for (const name of ['agent-credentials-broker', 'checkout-route.mjs', 'git-remote-agent-credentials-broker-refused'])
    symlinkSync(join(scratch, name), join(binaries, name));
  const zdotdir = join(f.temp, 'dotfiles');
  mkdirSync(zdotdir);
  const marker = join(f.temp, 'function-calls');
  writeFileSync(join(zdotdir, '.zshenv'),
    'PATH=/usr/bin:/bin\n' +
    'gh() { echo gh >> "$FIXTURE_MARKER"; echo function-gh; }\nbkt() { echo bkt >> "$FIXTURE_MARKER"; echo function-bkt; }\n');
  const shell = '/bin/zsh';
  const original = '# Keep the opening comment.\ngh pr list\nbkt pr list';
  const event = (cwd, program = shell) => ({
    cwd, shell: program, command: original, env: { ...f.normal, ZDOTDIR: zdotdir, FIXTURE_MARKER: marker },
  });
  const route = async (cwd, program) => {
    const e = event(cwd, program);
    await routeShell(e, { root: f.root, binaries });
    return e;
  };
  const run = e => childProcess.execFileSync(e.shell, ['-c', e.command], { cwd: e.cwd, env: e.env, encoding: 'utf8', stdio: 'pipe' });
  const missing = await route(f.cwd);
  assert.throws(() => run(missing), { status: 64 });
  for (const name of ['gh', 'bkt'])
    writeFileSync(join(binaries, name), `#!/bin/sh\nprintf '%s\\n' "broker-${name} $*"\n`, { mode: 0o700 });
  for (const cwd of [f.cwd, refused]) {
    assert.equal(run(await route(cwd)), 'broker-gh pr list\nbroker-bkt pr list\n');
  }
  for (const name of ['dash', 'ksh']) {
    const e = await route(f.cwd, `/bin/${name}`);
    e.command = readFileSync(join(zdotdir, '.zshenv'), 'utf8') + e.command;
    assert.equal(run(e), 'broker-gh pr list\nbroker-bkt pr list\n');
  }
  assert.equal(existsSync(marker), false, 'a routed shell called a startup function');
  assert.equal((await route(f.cwd, '/opt/homebrew/bin/fish')).command, original);
  assert.equal(run(await route(other)), 'function-gh\nfunction-bkt\n');
  assert.equal(run(event(f.cwd)), 'function-gh\nfunction-bkt\n');
  assert.equal(readFileSync(marker, 'utf8'), 'gh\nbkt\ngh\nbkt\n');
  writeFileSync(join(zdotdir, '.zshenv'), 'set -e\ngh() { echo function-gh; }\n');
  assert.equal(run(await route(f.cwd)), 'broker-gh pr list\nbroker-bkt pr list\n',
    'zsh errexit must not abort when only one function exists');
  const changed = await route(f.cwd);
  const fake = join(f.temp, 'startup-bin');
  mkdirSync(fake);
  writeFileSync(join(fake, 'git'), '#!/bin/sh\nexit 99\n', { mode: 0o700 });
  writeFileSync(join(zdotdir, '.zshenv'), `export PATH='${fake}:/usr/bin:/bin'\n`);
  assert.throws(() => run(changed), err => err.status === 64 && /cannot select supported Git/.test(err.stderr));
});

test('all and only fully granted remotes route without changing the chosen push remote', async t => {
  const f = fixture(t);
  for (const [name, url] of [['origin', bitbucket], ['duplicate', bitbucket], ['github', github],
    ['upstream', 'git@github.com:elsewhere/repo.git'], ['split', github]]) f.git(f.normal, 'remote', 'add', name, url);
  f.git(f.normal, 'remote', 'set-url', '--push', 'github', 'git@github.com:EXAMPLE-ORG/push-repo.git');
  f.git(f.normal, 'remote', 'set-url', '--push', 'split', github);
  f.git(f.normal, 'remote', 'set-url', '--push', '--add', 'split', 'git@github.com:elsewhere/repo.git');
  f.git(f.normal, 'config', 'remote.pushDefault', 'github');
  const env = await f.shell();
  assert.equal(f.git(env, 'remote', 'get-url', 'origin'), canonical);
  assert.equal(f.git(env, 'remote', 'get-url', '--push', 'duplicate'), canonical);
  assert.equal(f.git(env, 'remote', 'get-url', 'github'), 'https://github.com/EXAMPLE-ORG/repo.git');
  assert.equal(f.git(env, 'remote', 'get-url', '--push', 'github'), 'https://github.com/EXAMPLE-ORG/push-repo.git');
  assert.equal(f.git(env, 'config', '--get-all', 'remote.pushDefault'), 'github');
  for (const name of ['upstream', 'split']) {
    for (const flags of [[], ['--push']]) {
      assert.equal(f.git(env, 'remote', 'get-url', '--all', ...flags, name), f.git(f.normal, 'remote', 'get-url', '--all', ...flags, name));
    }
  }
  assert.equal(f.git(env, 'config', 'user.signingKey'), join(f.home, '.ssh/fixture-work.pub'));
  assert.match(f.git(env, 'config', '--get-all', 'credential.https://github.com/EXAMPLE-ORG/repo.git.helper'), /agent-credentials-broker' credential$/);
});

test('a signing conflict refuses granted remotes but not the rest', async t => {
  for (const [label, url, edit] of [
    ['work versus personal', personal, () => {}],
    ['work versus no signer', github, cfg => {
      delete cfg.githubIdentities.work.signingCredential;
      delete cfg.githubIdentities.work.signingKey;
    }],
  ]) await t.test(label, async t => {
    const f = fixture(t, edit);
    f.git(f.normal, 'remote', 'add', 'origin', bitbucket);
    f.git(f.normal, 'remote', 'add', 'second', url);
    f.git(f.normal, 'remote', 'add', 'upstream', 'git@github.com:elsewhere/repo.git');
    assert.match(f.command('show'), /^refused: .*"origin".*"second"/s);
    const env = await f.shell();
    for (const name of ['origin', 'second']) {
      assert.equal(f.git(env, 'remote', 'get-url', name), `agent-credentials-broker-refused::${name}`);
      assert.equal(f.git(env, 'remote', 'get-url', '--push', name), `agent-credentials-broker-refused::${name}`);
    }
    assert.equal(f.git(env, 'remote', 'get-url', 'upstream'), 'git@github.com:elsewhere/repo.git');
    assert.equal(f.git(env, 'config', 'user.signingKey'), join(f.root, 'routes/default/refused.pub'));
  });
});

test('grant and checkout edits invalidate caches; invalid broker config preserves prior routes', async t => {
  const f = fixture(t);
  f.git(f.normal, 'remote', 'add', 'origin', 'git@github.com:owner/other.git');
  assert.deepEqual(await f.shell(), f.normal);
  f.cfg.githubIdentity.gitCredentialRepositories.push('owner/other');
  f.save();
  const env = await f.shell();
  assert.equal(f.git(env, 'remote', 'get-url', 'origin'), 'https://github.com/owner/other.git');
  assert.equal(f.git(env, 'config', 'user.signingKey'), join(f.home, '.ssh/agent_credentials_broker_signing.pub'));
  f.cfg.gitSigningKey = '~/.ssh/renewed-fixture';
  f.save();
  assert.equal(f.git(await f.shell(), 'config', 'user.signingKey'), join(f.home, '.ssh/renewed-fixture.pub'));
  // Change only Git config. A broker-file stamp change must not mask this.
  f.git(f.normal, 'remote', 'set-url', 'origin', 'git@github.com:owner/no-grant.git');
  assert.deepEqual(await f.shell(), f.normal);
  f.git(f.normal, 'remote', 'set-url', 'origin', 'git@github.com:owner/other.git');
  assert.equal(f.git(await f.shell(), 'remote', 'get-url', 'origin'), 'https://github.com/owner/other.git');
  const paths = await f.paths();
  const before = [paths.result, paths.route].map(path => readFileSync(path, 'utf8'));
  for (const invalid of ['{', JSON.stringify({ ...f.cfg, unknown: true })]) {
    writeFileSync(f.configPath, invalid);
    assert.equal(f.git(await f.shell(), 'remote', 'get-url', 'origin'), 'https://github.com/owner/other.git');
    assert.deepEqual([paths.result, paths.route].map(path => readFileSync(path, 'utf8')), before);
  }
  assert.deepEqual(await f.shell(f.make('new-while-invalid', personal)), f.normal);
  f.save();
  assert.equal(f.git(await f.shell(), 'remote', 'get-url', 'origin'), 'https://github.com/owner/other.git');
});

test('old route files cannot route a checkout with no grant after deployment', async t => {
  const f = fixture(t);
  const paths = await f.paths(), old = paths.route.replace('/routes/default/', '/routes/');
  mkdirSync(join(f.root, 'routes'));
  const source = '[user]\n  signingKey = ignored.pub\n';
  writeFileSync(old, source);
  f.git(f.normal, 'remote', 'add', 'origin', 'git@github.com:elsewhere/repo.git');
  assert.deepEqual(await f.shell(), f.normal);
  assert.equal(readFileSync(old, 'utf8'), source);
});

test('a different build location refreshes cached executable paths', async t => {
  const f = fixture(t);
  f.git(f.normal, 'remote', 'add', 'origin', bitbucket);
  assert.equal(f.git(await f.shell(), 'config', 'gpg.ssh.program'), join(scratch, 'broker-ssh-keygen'));
  const binaries = join(f.temp, 'replacement-bin');
  mkdirSync(binaries);
  for (const name of ['checkout-route.mjs', 'agent-credentials-broker', 'broker-ssh-keygen']) {
    symlinkSync(join(scratch, name), join(binaries, name));
  }
  assert.equal(f.git(await f.shell(f.cwd, { ...f.normal }, binaries), 'config', 'gpg.ssh.program'),
    join(binaries, 'broker-ssh-keygen'));
});

test('an invalid config does not restore a route from an earlier build', async t => {
  const f = fixture(t);
  f.git(f.normal, 'remote', 'add', 'origin', personal);
  assert.equal(f.git(await f.shell(), 'remote', 'get-url', 'origin'), 'https://github.com/owner/repo.git');
  const replacement = join(f.temp, 'replacement-bin');
  mkdirSync(replacement);
  for (const name of ['checkout-route.mjs', 'agent-credentials-broker']) {
    symlinkSync(join(scratch, name), join(replacement, name));
  }
  writeFileSync(f.configPath, '{');
  await assert.rejects(f.shell(f.cwd, { ...f.normal }, replacement),
    { message: 'agent-credentials-broker: could not build the checkout route.' });
  f.save();
  assert.equal(f.git(await f.shell(f.cwd, { ...f.normal }, replacement), 'remote', 'get-url', 'origin'),
    'https://github.com/owner/repo.git');
});

test('exclude wins over refusal and survives all tracked inputs; show is read-only', async t => {
  const f = fixture(t);
  f.git(f.normal, 'remote', 'add', 'origin', bitbucket);
  const linked = f.worktree();
  const outside = join(f.temp, 'not-a-repository');
  mkdirSync(outside);
  assert.match(f.command('show'), /routed\n"origin": https:\/\/bitbucket.org\/WORKSPACE\/repo.git — bitbucketGit/);
  f.git(f.normal, 'remote', 'add', 'with-user', 'https://fixture-user-not-for-output@bitbucket.org/WORKSPACE/repo');
  assert.doesNotMatch(f.command('show'), /fixture-user-not-for-output/);
  f.git(f.normal, 'remote', 'remove', 'with-user');
  assert.deepEqual(readdirSync(f.root), ['config.json']);
  assert.match(f.command('show', f.make('none', 'git@github.com:elsewhere/repo.git')), /^not routed: no remote is granted$/);
  await f.shell();
  f.command('exclude', linked);
  assert.deepEqual(await f.shell(), f.normal);
  f.cfg.bitbucketGit.repositories = ['WORKSPACE/repo'];
  f.save();
  f.git(f.normal, 'remote', 'add', 'personal', personal);
  for (const cwd of [f.cwd, linked]) {
    assert.deepEqual(await f.shell(cwd), f.normal);
    assert.equal(f.command('show', cwd), 'excluded');
    assert.equal(f.gitAt(cwd, await f.shell(cwd), 'remote', 'get-url', 'origin'), bitbucket);
  }
  f.command('include');
  assert.match(f.command('show', linked), /refused: .*"origin".*"personal"/);
  f.git(f.normal, 'remote', 'remove', 'personal');
  assert.equal(f.git(await f.shell(), 'remote', 'get-url', 'origin'), canonical);
  for (const mode of ['exclude', 'include']) {
    assert.throws(() => f.command(mode, outside), { status: 1 });
  }
});

test('a route with no signer preserves the checkout signer', async t => {
  const f = fixture(t, cfg => {
    delete cfg.githubIdentities.work.signingCredential;
    delete cfg.githubIdentities.work.signingKey;
  });
  f.git(f.normal, 'remote', 'add', 'origin', github);
  f.git(f.normal, 'config', 'gpg.ssh.program', 'fixture-signer');
  f.git(f.normal, 'config', 'user.signingKey', 'fixture.pub');
  const env = await f.shell();
  assert.equal(f.git(env, 'config', 'gpg.ssh.program'), 'fixture-signer');
  assert.equal(f.git(env, 'config', 'user.signingKey'), 'fixture.pub');
});

test('shell route check exercises GitHub and Bitbucket on disposable checkouts', t => {
  const f = fixture(t);
  f.git(f.normal, 'remote', 'add', 'origin', bitbucket);
  const g = f.make('github', github);
  for (const [cwd, other] of [[f.cwd, g], [g, f.cwd]]) {
    const out = childProcess.execFileSync(process.execPath, ['tools/check-shell-routes.mjs', '--bin', scratch, cwd, 'origin', other],
      { env: f.normal, encoding: 'utf8' });
    assert.match(out, /HTTPS route and exclusion confirmed; 1 other checkout/);
  }
});

test('refused fetch, push, and signed or unsigned commit run no owner credential path', async t => {
  const f = fixture(t);
  // A hard protocol allowlist guards the fixture even if refusal URLs break.
  f.git(f.normal, 'remote', 'add', 'origin', personal);
  f.git(f.normal, 'remote', 'add', 'work', bitbucket);
  const cwd = f.cwd, record = join(f.temp, 'called');
  const owner = join(f.temp, 'owner');
  writeFileSync(owner, `#!/bin/sh\nprintf 'called\\n' >> '${record}'\nexit 1\n`, { mode: 0o700 });
  f.git(f.normal, 'config', 'credential.helper', `!${owner}`);
  f.git(f.normal, 'config', 'gpg.ssh.program', owner);
  f.git(f.normal, 'config', 'user.signingKey', 'owner.pub');
  f.git(f.normal, 'config', 'user.name', 'Fixture');
  f.git(f.normal, 'config', 'user.email', 'fixture@example.com');
  f.git(f.normal, 'commit', '--allow-empty', '--no-gpg-sign', '-qm', 'starting commit');
  const head = f.git(f.normal, 'rev-parse', 'HEAD');
  // Short path for macOS Unix sockets. Either fixture credential path would
  // contact this socket, so silence confirms refusal happened before either.
  const daemon = mkdtempSync(join(tmpdir(), 'acbs-'));
  t.after(() => rmSync(daemon, { recursive: true, force: true }));
  const socket = join(daemon, 'broker.sock');
  let calls = 0;
  const listener = createServer(client => { calls++; client.end(); });
  await new Promise((resolve, reject) => {
    listener.once('error', reject);
    listener.listen(socket, resolve);
  });
  t.after(() => new Promise(resolve => listener.close(resolve)));
  const contact = join(daemon, 'contact.mjs');
  writeFileSync(contact, `import {createConnection} from 'node:net'; createConnection(${JSON.stringify(socket)}).resume();\n`);
  // Leave the marker as independent evidence if a blocking Git invocation
  // keeps the fixture listener from accepting until the assertion yields.
  writeFileSync(owner, `#!/bin/sh\nprintf 'called\\n' >> '${record}'\n'${process.execPath}' '${contact}'\nexit 1\n`, { mode: 0o700 });
  // Never run the installed signer: if refusal is broken this guard records the call.
  const binaries = join(f.temp, 'bin');
  mkdirSync(binaries);
  for (const name of ['checkout-route.mjs', 'agent-credentials-broker', 'git-remote-agent-credentials-broker-refused']) {
    symlinkSync(join(scratch, name), join(binaries, name));
  }
  symlinkSync(owner, join(binaries, 'broker-ssh-keygen'));
  const env = await f.shell(cwd, { ...f.normal, GIT_ALLOW_PROTOCOL: 'agent-credentials-broker-refused', GIT_SSH_COMMAND: owner }, binaries);
  for (const args of [['fetch', 'origin'], ['push', 'work', 'HEAD:refs/heads/main'],
    ['commit', '--allow-empty', '--no-gpg-sign', '-m', 'fixture'], ['commit', '--allow-empty', '-m', 'fixture']]) {
    const out = await new Promise(resolve => {
      childProcess.execFile(originalGit, args, { cwd, env, timeout: 5000 }, (err, stdout, stderr) => resolve({ err, stdout, stderr }));
    });
    assert.ok(out.err?.code > 0, `${args.join(' ')} unexpectedly succeeded`);
    assert.match(out.stderr, /checkout refused;.*"origin".*githubIdentity.*"work".*bitbucketGit.*exclude CHECKOUT/s);
  }
  assert.equal(f.git(env, 'rev-parse', '--verify', 'HEAD'), head);
  assert.ok(!existsSync(record), 'a credential path was reached');
  assert.equal(calls, 0, 'the daemon received a request');
  const helper = childProcess.spawnSync(join(binaries, 'git-remote-agent-credentials-broker-refused'),
    ['origin', 'agent-credentials-broker-refused::origin'], { env, encoding: 'utf8' });
  assert.equal(helper.status, 77);
  assert.match(helper.stderr, /checkout refused/);
});

test('concurrent cold shells publish complete routes; show reads an untracked Git include fresh', async t => {
  const f = fixture(t);
  const included = join(f.temp, 'included.gitconfig');
  const url = raw => writeFileSync(included, `[remote "origin"]\n  url = ${raw}\n`);
  url(bitbucket);
  f.git(f.normal, 'config', 'include.path', included);
  const [first, second] = await Promise.all([f.shell(), f.shell()]);
  for (const env of [first, second]) assert.equal(f.git(env, 'remote', 'get-url', 'origin'), canonical);
  assert.equal(readdirSync((await f.paths()).root).length, 2, 'published only the route and its result');
  url('git@github.com:ungranted/repo.git');
  assert.match(f.command('show'), /^not routed: no remote is granted$/);
  assert.equal(f.git(await f.shell(), 'remote', 'get-url', 'origin'), canonical);
  f.git(f.normal, 'config', 'user.name', 'changes the tracked common config');
  assert.deepEqual(await f.shell(), f.normal);
});

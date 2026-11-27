import assert from 'node:assert/strict';
import { execFile, execFileSync } from 'node:child_process';
import { once } from 'node:events';
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, readlinkSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { createServer as createHTTPS } from 'node:https';
import { connect } from 'node:net';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';
import { routeShell as sourceRoute } from '../plugin/index.js';

const project = fileURLToPath(new URL('..', import.meta.url));
const run = promisify(execFile);
const broker = 'agent-credentials-broker';
const bundleExe = `AgentCredentialsBroker.app/Contents/MacOS/${broker}`;
const targets = [
  { tool: 'gh', host: 'github.com', repo: 'owner/repo', user: 'x-access-token' },
  { tool: 'bkt', host: 'bitbucket.org', repo: 'workspace/repo', user: 'x-bitbucket-api-token-auth' },
];

export async function checkProviderGit(bin, routeShell = sourceRoute, { bundle = false, installed = false, gistPush = false } = {}) {
  const temp = mkdtempSync('/tmp/acbg-'); // Leave room for macOS's Unix socket path limit.
  const home = join(temp, 'home'), state = join(home, '.local/state', broker);
  const fixtureBin = join(temp, ...(installed ? ['current', 'bin'] : ['bin']));
  const serverSockets = new Set();
  const servers = [];
  const listen = async (server, ...args) => {
    servers.push(server);
    server.on('connection', socket => {
      serverSockets.add(socket);
      socket.on('error', () => {});
      socket.once('close', () => serverSockets.delete(socket));
    });
    await once(server.listen(...args), 'listening');
    return server;
  };
  try {
    mkdirSync(state, { recursive: true, mode: 0o700 });
    if (installed) {
      mkdirSync(join(temp, 'versions/fixture'), { recursive: true });
      symlinkSync('versions/fixture', join(temp, 'current'));
    }
    mkdirSync(fixtureBin, { recursive: true });
    symlinkSync(join(bin, 'checkout-route.mjs'), join(fixtureBin, 'checkout-route.mjs'));
    for (const { tool } of targets) {
      const link = readlinkSync(join(bin, tool));
      assert.equal(link, broker);
      symlinkSync(link, join(fixtureBin, tool));
    }
    const executable = join(fixtureBin, bundle ? bundleExe : broker);
    mkdirSync(dirname(executable), { recursive: true });
    if (bundle) symlinkSync(bundleExe, join(fixtureBin, broker));

    // Compile the production dispatcher, not TestMain. Only its state root
    // changes, at build time, so it can never dial the owner's live socket.
    const main = join(project, 'main.go'), overlayMain = join(temp, 'fixture-main.go');
    const source = readFileSync(main, 'utf8');
    const signature = 'func stateDir(home string) string {\n';
    assert.ok(source.includes(signature));
    writeFileSync(overlayMain, source.replace(signature, signature + `\thome = ${JSON.stringify(home)}\n`));
    const overlay = join(temp, 'overlay.json');
    writeFileSync(overlay, JSON.stringify({ Replace: { [main]: overlayMain } }));
    execFileSync('go', ['build', '-overlay', overlay, '-o', executable, '.'], {
      cwd: project, stdio: 'pipe', env: { ...process.env, GOPROXY: 'off', GOSUMDB: 'off' },
    });

    const ca = join(temp, 'cert.pem'), key = join(temp, 'key.pem'), openssl = join(temp, 'openssl.cnf');
    writeFileSync(openssl, '[req]\ndistinguished_name = dn\n[dn]\n[tls]\nsubjectAltName = DNS:github.com,DNS:bitbucket.org,DNS:gist.github.com\n');
    const system = join(temp, 'gitconfig');
    // Clear Apple Git's bundled helper too, including if the route regresses.
    writeFileSync(system, '[credential]\n\thelper =\n');
    const env = { HOME: home, PATH: '/usr/bin:/bin', GIT_CONFIG_SYSTEM: system, GIT_TERMINAL_PROMPT: '0', GIT_SSH_COMMAND: '/usr/bin/false' };
    execFileSync('/usr/bin/openssl', ['req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '1',
      '-config', openssl, '-extensions', 'tls', '-subj', '/CN=github.com', '-keyout', key, '-out', ca], { env, stdio: 'pipe' });
    const requests = [], credentials = [];
    const upstreamGist = gistPush === 'upstream';
    const gistToken = upstreamGist ? 'ghp_fixture-upstream' : 'fixture-gist-git';
    const tls = await listen(createHTTPS({ key: readFileSync(key), cert: readFileSync(ca) }, (req, res) => {
      const gist = req.headers.host === 'gist.github.com';
      if (gist) credentials.push([req.headers.host, req.url, req.headers.authorization]);
      if (!req.headers.authorization) return res.writeHead(401, { 'WWW-Authenticate': 'Basic realm="fixture"' }).end();
      if (gist) {
        return res.writeHead(200, { 'Content-Type': 'application/x-git-receive-pack-advertisement' })
          .end('001f# service=git-receive-pack\n00000000');
      }
      credentials.push([req.headers.host, req.url, req.headers.authorization]);
      res.writeHead(200, { 'Content-Type': 'application/x-git-upload-pack-advertisement' })
        .end('001e# service=git-upload-pack\n00000000');
    }), 0, '127.0.0.1');
    const proxy = await listen(createServer(), 0, '127.0.0.1');
    proxy.on('connect', (req, socket, head) => {
      if (!(gistPush && req.url === 'gist.github.com:443') &&
          !targets.some(({ host }) => req.url === `${host}:443`)) return socket.destroy();
      const upstream = connect(tls.address().port, '127.0.0.1', () => {
        socket.write('HTTP/1.1 200 Connection Established\r\n\r\n');
        upstream.write(head);
        socket.pipe(upstream).pipe(socket);
      });
      upstream.on('error', () => socket.destroy());
      socket.on('close', () => upstream.destroy());
    });
    await listen(createServer(async (req, res) => {
      let body = '';
      for await (const chunk of req) body += chunk;
      if (req.url === '/cli-credential') {
        const { tool, host, repository } = JSON.parse(body);
        requests.push([tool, host, repository]);
        return res.end(JSON.stringify({ Token: `fixture-${tool}-api`, Account: 'fixture@example.org', Path: join(temp, `stub-${tool}`) }));
      }
      if (req.url === '/git-credential?erase=1') return res.writeHead(204).end();
      if (gistPush && (req.url === '/git-credential?' || req.url === '/git-credential') && body.includes('host=gist.github.com\n')) {
        requests.push(['credential', 'gist.github.com']);
        return res.end(`username=owner\npassword=${gistToken}\n\n`);
      }
      const target = targets.find(({ host, repo }) => body.includes(`host=${host}\n`) && body.includes(`path=${repo}.git\n`));
      if (req.url !== '/git-credential?' && req.url !== '/git-credential' || !target) return res.writeHead(403).end();
      requests.push(['credential', target.host, target.repo]);
      res.end(`username=${target.user}\npassword=fixture-${target.tool}-git\n\n`);
    }), join(state, 'broker.sock'));

    copyFileSync(join(project, 'testdata/work/config.json'), join(state, 'config.json'));
    if (gistPush) {
      const configPath = join(state, 'config.json');
      const config = JSON.parse(readFileSync(configPath, 'utf8'));
      if (upstreamGist) {
        config.stores.keeper.isles.personal.fields['github.upstream'] = 'Fixture upstream GitHub token';
        config.githubUpstream = { credential: 'github.upstream', gistGitCredential: true };
      } else {
        config.githubIdentity.gistGitCredential = true;
      }
      writeFileSync(configPath, JSON.stringify(config));
      writeFileSync(join(home, '.netrc'), 'machine gist.github.com login fixture-desktop password fixture-netrc\n', { mode: 0o600 });
      const cwd = join(temp, 'source'), clone = join(temp, 'gist');
      for (const dir of [cwd, clone]) {
        mkdirSync(dir);
        execFileSync('/usr/bin/git', ['init', '-q', '-b', 'main', dir], { env, stdio: 'pipe' });
      }
      const git = (dir, ...args) => execFileSync('/usr/bin/git', ['-C', dir, ...args], { env, stdio: 'pipe' });
      git(cwd, 'remote', 'add', 'origin', 'https://github.com/owner/repo.git');
      git(clone, 'remote', 'add', 'origin', 'https://gist.github.com/0123456789abcdef.git');
      git(clone, 'config', 'branch.main.remote', 'origin');
      git(clone, 'config', 'branch.main.merge', 'refs/heads/main');
      git(clone, 'config', 'http.proxy', `http://127.0.0.1:${proxy.address().port}`);
      git(clone, 'config', 'http.sslCAInfo', ca);
      git(clone, '-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.org', 'commit', '-qm', 'fixture', '--allow-empty');
      const event = { cwd, env: { ...env, GH_TOKEN: 'fixture-inherited' } };
      await routeShell(event, { root: state, binaries: fixtureBin });
      assert.ok(event.env.GIT_CONFIG_COUNT, 'source checkout must be routed');
      await run('git', ['-C', clone, '-c', 'credential.helper=', '-c', 'credential.helper=!gh auth git-credential',
        'push', '--quiet', '--dry-run'], { cwd, env: event.env, timeout: 8000 });
      assert.deepEqual(requests, [['credential', 'gist.github.com']]);
      assert.deepEqual(credentials, [['gist.github.com', '/0123456789abcdef.git/info/refs?service=git-receive-pack',
         'Basic ' + Buffer.from(`owner:${gistToken}`).toString('base64')]]);
      return;
    }
    const failures = [];
    for (const { tool, host, repo, user } of targets) {
      const cwd = join(temp, tool), stub = join(temp, `stub-${tool}`);
      mkdirSync(cwd);
      const git = (...args) => execFileSync('/usr/bin/git', args, { cwd, env, stdio: 'pipe' });
      git('init', '-q');
      git('remote', 'add', 'origin', `https://${host}/${repo}.git`);
      git('config', 'http.proxy', `http://127.0.0.1:${proxy.address().port}`);
      git('config', 'http.sslCAInfo', ca);
      // The gh stub answers its own helper with GH_TOKEN, as the GitHub CLI does.
      writeFileSync(stub, `#!/bin/sh
if [ "$1/$2/$3" = auth/git-credential/get ]; then printf 'username=x-access-token\\npassword=%s\\n' "$GH_TOKEN"; exit 0; fi
if [ "$1/$2" = auth/git-credential ]; then exit 0; fi
if [ "$1" != pr ] || [ "$2" != checkout ]; then exit 98; fi
exec git ${tool === 'gh' ? `-c credential.helper= -c "credential.helper=!\\"$0\\" auth git-credential" ` : ''}-c protocol.version=0 fetch origin
`, { mode: 0o700 });
      const event = { cwd, env: { ...env } };
      await routeShell(event, { root: state, binaries: fixtureBin });
      assert.ok(event.env.GIT_CONFIG_COUNT, 'fixture checkout must be routed');
      try {
        await run(join(fixtureBin, tool), ['pr', 'checkout', '7'], { cwd, env: event.env, timeout: 8000 });
        // gh's Git child uses gh's helper with the API token; bkt's uses the broker helper.
        const gh = tool === 'gh';
        assert.deepEqual(requests, gh ? [[tool, host, repo]] : [[tool, host, repo], ['credential', host, repo]]);
        assert.deepEqual(credentials, [[host, `/${repo}.git/info/refs?service=git-upload-pack`,
          'Basic ' + Buffer.from(`${user}:fixture-${tool}-${gh ? 'api' : 'git'}`).toString('base64')]]);
      } catch (error) {
        failures.push(error);
      } finally {
        requests.length = credentials.length = 0;
      }
    }
    if (failures.length) throw new AggregateError(failures, 'Packaged provider Git fetch failed');
  } finally {
    for (const socket of serverSockets) socket.destroy();
    await Promise.all(servers.map(server => new Promise(done => server.close(done))));
    rmSync(temp, { recursive: true, force: true });
  }
}

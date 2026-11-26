# Non-goals

The broker keeps agents on the credentials that you chose for them. It does not defend against the cases below. In each, Git or the CLI behaves as it would without the broker.

- A process that runs as you and looks for another credential on purpose can find one.
- A password in a URL that a command names, or that a rewrite adds after the route is built, authenticates as written.
- HTTP headers, cookies, client certificates, proxies, custom certificate authorities, and disabled TLS verification in your Git configuration apply as configured.
- Settings passed on Git's command line, or by a parent Git process, apply after the route and can change it.
- Git LFS reads netrc before Git's helper, and a custom LFS endpoint or transfer program can bring its own credentials.
- Git aliases, custom remote helpers, CLI aliases, and CLI extensions can use their own credentials.
- Git tracing with redaction turned off can print authentication headers.
- A Git child of `gh` uses that `gh` command's token for every `github.com` URL it contacts.
- An edit to a file that a checkout's Git configuration includes does not rebuild the route until `config.json` or the checkout's own `config` changes.

Today, a plain `git clone` in an agent shell, and Git in a checkout reached with `cd`, use your normal Git credential helpers.

# Design

The executable's invocation name selects the entry point. Resolve the packaged wrapper link before using the executable as a credential helper. In the unsigned layout the target is the broker executable beside the wrappers. In the signed layout the link continues to the broker executable inside the app bundle.

Keep invocation-name dispatch unchanged. Special-casing `credential` in the provider wrappers would make their arguments select a different entry point.

Run the real dispatcher under each packaged name with fixture account state. Preserve the package's links and shim. Exercise a real Git fetch against a loopback HTTPS server and compare the credential with the one selected for the URL by the fixture broker.

Read Git's merged configuration at direct App Git launch and apply its URL list resets and prefix rewrites. `git remote get-url` omits remotes defined only in global or command configuration. Inspect every configured remote's effective fetch and push URLs, and literal URL arguments and their rewrites. Do not infer network behavior from the subcommand name. Even an offline command must stop in a checkout with a password-bearing granted remote. A fixed diagnostic tells the caller that the broker cannot isolate authentication without displaying the URL.

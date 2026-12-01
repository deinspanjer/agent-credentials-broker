// Package devbuild is the switch of a development build: a build with the Go
// build tag brokerdev, which tools/dev-config-app.mjs makes. A development
// build runs against the state directory in StateEnv, refuses every Keychain
// call, and stops when its standard input closes. A build without the tag,
// as tools/build.mjs makes, contains none of that code and ignores StateEnv.
package devbuild

// StateEnv names the isolated state directory of a development build.
const StateEnv = "AGENT_CREDENTIALS_BROKER_DEV_STATE"

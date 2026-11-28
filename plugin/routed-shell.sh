# Agent Credentials Broker: the shell hook sources this file before each command
# in a routed checkout, after the shell's startup files have run. Startup files
# can replace PATH or define gh and bkt functions, such as the 1Password shell
# plugin's. The hook sets AGENT_CREDENTIALS_BROKER_BIN to the broker's bin
# directory and AGENT_CREDENTIALS_BROKER_GIT to the Git that the route checked.
# This file defines no variables, so the command sees only the PATH repair.
unset -f gh bkt 2>/dev/null || :
case "${PATH-}" in
  "${AGENT_CREDENTIALS_BROKER_BIN-}"|"${AGENT_CREDENTIALS_BROKER_BIN-}":*) ;;
  *) export PATH="${AGENT_CREDENTIALS_BROKER_BIN-}:${PATH-}" ;;
esac
if [ -z "${AGENT_CREDENTIALS_BROKER_BIN-}" ] ||
   [ "$(command -v gh)" != "${AGENT_CREDENTIALS_BROKER_BIN}/gh" ] ||
   [ "$(command -v bkt)" != "${AGENT_CREDENTIALS_BROKER_BIN}/bkt" ]; then
  printf '%s\n' 'agent-credentials-broker: could not select the broker CLI wrappers.' >&2; exit 64
fi
if [ -z "${AGENT_CREDENTIALS_BROKER_GIT-}" ] || [ "$(command -v git)" != "${AGENT_CREDENTIALS_BROKER_GIT}" ]; then
  printf '%s\n' 'agent-credentials-broker: cannot select supported Git. Put Git 2.46 or newer on PATH and start a new shell.' >&2; exit 64
fi

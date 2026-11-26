#!/bin/sh
# gh's AuthenticatedCommand prepends a reset and its own helper at the same scope.
# Replace it with a reset for every URL, including clones outside the route.
if [ "$#" -ge 4 ] && [ "$1" = -c ] && [ "$3" = -c ]; then
	case "$2" in
		credential.helper=|credential.*.helper=)
			case "$4" in
				"$2"!'"'*'" auth git-credential') shift 4 ;;
			esac
			;;
	esac
fi
exec "$AGENT_CREDENTIALS_BROKER_GH_GIT" -c credential.helper= \
	-c "credential.helper=$AGENT_CREDENTIALS_BROKER_GIT_HELPER" \
	-c credential.useHttpPath=true "$@"

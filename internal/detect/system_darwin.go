package detect

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework Security -framework LocalAuthentication
#include <stdbool.h>
#include <stdlib.h>
#import <Foundation/Foundation.h>
#import <LocalAuthentication/LocalAuthentication.h>
#import <Security/Security.h>

// Newline-separated keychain-access-groups of the running program.
static char *detect_access_groups(void) {
    SecTaskRef task = SecTaskCreateFromSelf(NULL);
    if (!task) return NULL;
    id groups = CFBridgingRelease(SecTaskCopyValueForEntitlement(task, CFSTR("keychain-access-groups"), NULL));
    CFRelease(task);
    if (![groups isKindOfClass:[NSArray class]]) return NULL;
    NSMutableArray *names = [NSMutableArray array];
    for (id group in groups) {
        if ([group isKindOfClass:[NSString class]]) [names addObject:group];
    }
    return strdup([[names componentsJoinedByString:@"\n"] UTF8String]);
}

// canEvaluatePolicy answers without showing a prompt.
static bool detect_touch_id(void) {
    return [[LAContext new] canEvaluatePolicy:LAPolicyDeviceOwnerAuthenticationWithBiometrics error:nil];
}

// Reads the bundle's Info.plist; the app does not run.
static char *detect_bundle_id(const char *path) {
    NSBundle *bundle = [NSBundle bundleWithPath:[NSString stringWithUTF8String:path]];
    NSString *identifier = [bundle bundleIdentifier];
    return identifier ? strdup([identifier UTF8String]) : NULL;
}
*/
import "C"

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"unsafe"

	"github.com/deinspanjer/agent-credentials-broker/internal/config"
)

// System returns the probes of this Mac and of the running program. Tools
// come from config.json at configPath when it is valid. brokerGroup is the
// broker's access group that the build recorded in the app, "" when none.
func System(configPath, brokerGroup string) Probes {
	var tools map[string]string
	if read := config.Read(configPath); read.Config != nil {
		tools = read.Config.Tools
	}
	return Probes{
		Tools: tools,
		Path:  os.Getenv("PATH"),
		Stat:  os.Stat,
		BundleID: func(app string) string {
			path := C.CString(app)
			defer C.free(unsafe.Pointer(path))
			return takeString(C.detect_bundle_id(path))
		},
		Run: func(ctx context.Context, path string, args ...string) ([]byte, error) {
			cmd := exec.CommandContext(ctx, path, args...)
			cmd.Dir = "/"
			cmd.Env = []string{"PATH=/usr/bin:/bin"}
			return cmd.Output()
		},
		AccessGroups: func() []string {
			groups := takeString(C.detect_access_groups())
			if groups == "" {
				return nil
			}
			return strings.Split(groups, "\n")
		},
		TouchID:     func() bool { return bool(C.detect_touch_id()) },
		BrokerGroup: brokerGroup,
	}
}

func takeString(s *C.char) string {
	if s == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(s))
	return C.GoString(s)
}

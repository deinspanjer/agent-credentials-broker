package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation
#include <stdlib.h>
#import <Foundation/Foundation.h>

// A string value of the running bundle's Info.plist, or NULL.
static char *bundle_string(const char *key) {
    id value = [[NSBundle mainBundle] objectForInfoDictionaryKey:[NSString stringWithUTF8String:key]];
    return [value isKindOfClass:[NSString class]] ? strdup([value UTF8String]) : NULL;
}
*/
import "C"

import (
	"strings"
	"unsafe"
)

// build is what tools/build.mjs records in the app's signed Info.plist. An
// unsigned development build has none of it.
type build struct {
	Version        string // CFBundleShortVersionString, the package version
	BrokerBundleID string // BROKER_BUNDLE_ID: the app's bundle ID without ".config"
	Prefix         string // BrokerPrefix: the installation's PREFIX
	AccessGroup    string // BrokerAccessGroup: TEAM_ID.BROKER_BUNDLE_ID
}

func bundleString(key string) string {
	name := C.CString(key)
	defer C.free(unsafe.Pointer(name))
	value := C.bundle_string(name)
	if value == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(value))
	return C.GoString(value)
}

func readBuild() build {
	broker, ok := strings.CutSuffix(bundleString("CFBundleIdentifier"), ".config")
	if !ok {
		broker = ""
	}
	return build{
		Version:        bundleString("CFBundleShortVersionString"),
		BrokerBundleID: broker,
		Prefix:         bundleString("BrokerPrefix"),
		AccessGroup:    bundleString("BrokerAccessGroup"),
	}
}

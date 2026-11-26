package main

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework Security -framework LocalAuthentication
#include <stdlib.h>
#include <Security/SecBase.h>
#include "keychain_darwin.h"
*/
import "C"

import (
	"context"
	"encoding/json"
	"unsafe"
)

const (
	keychainOK             = keychainStatus(C.errSecSuccess)
	keychainAuthFailed     = keychainStatus(C.errSecAuthFailed)
	keychainNotFound       = keychainStatus(C.errSecItemNotFound)
	keychainCanceled       = keychainStatus(C.errSecUserCanceled)
	keychainNoEntitlement  = keychainStatus(C.errSecMissingEntitlement)
	keychainNotInteractive = keychainStatus(C.errSecInteractionNotAllowed)
	keychainUnavailable    = keychainStatus(C.errSecNotAvailable)
	keychainBadResult      = keychainStatus(C.errSecDecode)
)

type nativeKeychain struct{}

type nativeKeychainPassword struct{ handle unsafe.Pointer }

func nativeStatus(raw C.int32_t) keychainStatus {
	status := keychainStatus(raw)
	if status == keychainNotInteractive || status == keychainUnavailable {
		return classifyKeychainStatus(status, bool(C.broker_in_user_session()))
	}
	return status
}

func (nativeKeychain) password(password []byte) (keychainPassword, keychainStatus) {
	var handle unsafe.Pointer
	status := nativeStatus(C.broker_context(false, unsafe.Pointer(unsafe.SliceData(password)), C.size_t(len(password)), &handle))
	if status != keychainOK {
		return nil, status
	}
	return nativeKeychainPassword{handle}, status
}

func (nativeKeychain) touchID(ctx context.Context, item keychainItem) ([]byte, keychainStatus) {
	if ctx.Err() != nil {
		return nil, keychainCanceled
	}
	var handle unsafe.Pointer
	if status := nativeStatus(C.broker_context(true, nil, 0, &handle)); status != keychainOK {
		return nil, status
	}
	auth := nativeKeychainPassword{handle}
	defer auth.close()
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		C.broker_context_invalidate(handle)
		close(done)
	})
	defer func() {
		if !stop() {
			<-done
		}
	}()
	return auth.read(item)
}

func (auth nativeKeychainPassword) close() { C.broker_context_close(auth.handle) }

func (auth nativeKeychainPassword) read(item keychainItem) ([]byte, keychainStatus) {
	service, account := C.CString(item.service), C.CString(item.account)
	defer C.free(unsafe.Pointer(service))
	defer C.free(unsafe.Pointer(account))
	var out C.broker_buffer
	status := nativeStatus(C.broker_item_read(auth.handle, service, account, &out))
	defer C.broker_buffer_free(out)
	if status != keychainOK {
		return nil, status
	}
	return C.GoBytes(out.bytes, C.int(out.length)), status
}

func (auth nativeKeychainPassword) add(item keychainItem, value []byte) keychainStatus {
	service, account := C.CString(item.service), C.CString(item.account)
	defer C.free(unsafe.Pointer(service))
	defer C.free(unsafe.Pointer(account))
	return nativeStatus(C.broker_item_add(auth.handle, service, account, unsafe.Pointer(unsafe.SliceData(value)), C.size_t(len(value))))
}

func (nativeKeychain) addTouchID(item keychainItem, password []byte) keychainStatus {
	return nativeKeychainPassword{}.add(item, password)
}

func (auth nativeKeychainPassword) update(item keychainItem, value []byte) keychainStatus {
	service, account := C.CString(item.service), C.CString(item.account)
	defer C.free(unsafe.Pointer(service))
	defer C.free(unsafe.Pointer(account))
	return nativeStatus(C.broker_item_update(auth.handle, service, account, unsafe.Pointer(unsafe.SliceData(value)), C.size_t(len(value))))
}

func (nativeKeychain) delete(item keychainItem) keychainStatus {
	service, account := C.CString(item.service), C.CString(item.account)
	defer C.free(unsafe.Pointer(service))
	defer C.free(unsafe.Pointer(account))
	return nativeStatus(C.broker_item_delete(service, account))
}

func (auth nativeKeychainPassword) list(service string) ([]string, keychainStatus) {
	name := C.CString(service)
	defer C.free(unsafe.Pointer(name))
	var out C.broker_buffer
	status := nativeStatus(C.broker_item_list(auth.handle, name, &out))
	defer C.broker_buffer_free(out)
	if status == keychainNotFound {
		return nil, keychainOK
	}
	if status != keychainOK {
		return nil, status
	}
	var names []string
	if json.Unmarshal(C.GoBytes(out.bytes, C.int(out.length)), &names) != nil {
		return nil, keychainBadResult
	}
	return names, keychainOK
}

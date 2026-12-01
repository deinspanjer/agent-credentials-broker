package keychain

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

	"github.com/deinspanjer/agent-credentials-broker/internal/devbuild"
)

const (
	OK             = Status(C.errSecSuccess)
	AuthFailed     = Status(C.errSecAuthFailed)
	NotFound       = Status(C.errSecItemNotFound)
	Canceled       = Status(C.errSecUserCanceled)
	NoEntitlement  = Status(C.errSecMissingEntitlement)
	NotInteractive = Status(C.errSecInteractionNotAllowed)
	Unavailable    = Status(C.errSecNotAvailable)
	BadResult      = Status(C.errSecDecode)
)

// Native is the macOS data protection keychain, under the program's one
// keychain access group. A development build (internal/devbuild) refuses
// each call with NoEntitlement before it reaches the Security framework.
type Native struct{}

type nativePassword struct{ handle unsafe.Pointer }

func nativeStatus(raw C.int32_t) Status {
	status := Status(raw)
	if status == NotInteractive || status == Unavailable {
		return Classify(status, bool(C.broker_in_user_session()))
	}
	return status
}

func (Native) Password(password []byte) (Password, Status) {
	if devbuild.Enabled {
		return nil, NoEntitlement
	}
	var handle unsafe.Pointer
	status := nativeStatus(C.broker_context(false, unsafe.Pointer(unsafe.SliceData(password)), C.size_t(len(password)), &handle))
	if status != OK {
		return nil, status
	}
	return nativePassword{handle}, status
}

func (Native) TouchID(ctx context.Context, item Item) ([]byte, Status) {
	if devbuild.Enabled {
		return nil, NoEntitlement
	}
	if ctx.Err() != nil {
		return nil, Canceled
	}
	var handle unsafe.Pointer
	if status := nativeStatus(C.broker_context(true, nil, 0, &handle)); status != OK {
		return nil, status
	}
	auth := nativePassword{handle}
	defer auth.Close()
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
	return auth.Read(item)
}

func (auth nativePassword) Close() { C.broker_context_close(auth.handle) }

func (auth nativePassword) Read(item Item) ([]byte, Status) {
	service, account := C.CString(item.Service), C.CString(item.Account)
	defer C.free(unsafe.Pointer(service))
	defer C.free(unsafe.Pointer(account))
	var out C.broker_buffer
	status := nativeStatus(C.broker_item_read(auth.handle, service, account, &out))
	defer C.broker_buffer_free(out)
	if status != OK {
		return nil, status
	}
	return C.GoBytes(out.bytes, C.int(out.length)), status
}

func (auth nativePassword) Add(item Item, value []byte) Status {
	service, account := C.CString(item.Service), C.CString(item.Account)
	defer C.free(unsafe.Pointer(service))
	defer C.free(unsafe.Pointer(account))
	return nativeStatus(C.broker_item_add(auth.handle, service, account, unsafe.Pointer(unsafe.SliceData(value)), C.size_t(len(value))))
}

func (Native) AddTouchID(item Item, password []byte) Status {
	if devbuild.Enabled {
		return NoEntitlement
	}
	return nativePassword{}.Add(item, password)
}

func (auth nativePassword) Update(item Item, value []byte) Status {
	service, account := C.CString(item.Service), C.CString(item.Account)
	defer C.free(unsafe.Pointer(service))
	defer C.free(unsafe.Pointer(account))
	return nativeStatus(C.broker_item_update(auth.handle, service, account, unsafe.Pointer(unsafe.SliceData(value)), C.size_t(len(value))))
}

func (Native) Delete(item Item) Status {
	if devbuild.Enabled {
		return NoEntitlement
	}
	service, account := C.CString(item.Service), C.CString(item.Account)
	defer C.free(unsafe.Pointer(service))
	defer C.free(unsafe.Pointer(account))
	return nativeStatus(C.broker_item_delete(service, account))
}

func (auth nativePassword) List(service string) ([]string, Status) {
	name := C.CString(service)
	defer C.free(unsafe.Pointer(name))
	var out C.broker_buffer
	status := nativeStatus(C.broker_item_list(auth.handle, name, &out))
	defer C.broker_buffer_free(out)
	if status == NotFound {
		return nil, OK
	}
	if status != OK {
		return nil, status
	}
	var names []string
	if json.Unmarshal(C.GoBytes(out.bytes, C.int(out.length)), &names) != nil {
		return nil, BadResult
	}
	return names, OK
}

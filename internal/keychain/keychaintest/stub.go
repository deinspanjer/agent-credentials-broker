// Package keychaintest is an in-memory Keychain for tests. Each item keeps
// the password that wrote it, as the data protection keychain does.
package keychaintest

import (
	"bytes"
	"context"

	"github.com/deinspanjer/agent-credentials-broker/internal/keychain"
)

type Entry struct{ Password, Value string }

type Stub struct {
	Items       map[keychain.Item]Entry
	Calls       []string
	Inputs      [][]byte // retain aliases to observe cleanup, not password copies
	WriteStatus keychain.Status
	// TouchIDStatus fails adding a user-presence item alone.
	TouchIDStatus keychain.Status
}

type password struct {
	store *Stub
	bytes []byte
}

func (s *Stub) Password(p []byte) (keychain.Password, keychain.Status) {
	s.Calls = append(s.Calls, "password")
	s.Inputs = append(s.Inputs, p)
	return password{s, p}, keychain.OK
}

func (p password) Read(item keychain.Item) ([]byte, keychain.Status) {
	p.store.Calls = append(p.store.Calls, "read "+item.Service+"/"+item.Account)
	got, ok := p.store.Items[item]
	if !ok {
		return nil, keychain.NotFound
	}
	if !bytes.Equal(p.bytes, []byte(got.Password)) {
		return nil, keychain.NotInteractive
	}
	return []byte(got.Value), keychain.OK
}

func (p password) Add(item keychain.Item, value []byte) keychain.Status {
	return p.store.add(item, Entry{string(p.bytes), string(value)})
}

func (p password) Update(item keychain.Item, value []byte) keychain.Status {
	p.store.Calls = append(p.store.Calls, "update "+item.Service+"/"+item.Account)
	if p.store.WriteStatus != keychain.OK {
		return p.store.WriteStatus
	}
	old, exists := p.store.Items[item]
	if !exists {
		return keychain.NotFound
	}
	if old.Password != string(p.bytes) {
		return keychain.AuthFailed
	}
	old.Value = string(value)
	p.store.Items[item] = old
	return keychain.OK
}

func (p password) Close() { p.store.Calls = append(p.store.Calls, "close") }

func (s *Stub) TouchID(_ context.Context, item keychain.Item) ([]byte, keychain.Status) {
	s.Calls = append(s.Calls, "presence "+item.Service+"/"+item.Account)
	got, ok := s.Items[item]
	if !ok {
		return nil, keychain.NotFound
	}
	return []byte(got.Value), keychain.OK
}

func (s *Stub) AddTouchID(item keychain.Item, password []byte) keychain.Status {
	if s.TouchIDStatus != keychain.OK {
		s.Calls = append(s.Calls, "add "+item.Service+"/"+item.Account)
		return s.TouchIDStatus
	}
	return s.add(item, Entry{Value: string(password)})
}

func (s *Stub) add(item keychain.Item, value Entry) keychain.Status {
	s.Calls = append(s.Calls, "add "+item.Service+"/"+item.Account)
	if s.WriteStatus != keychain.OK {
		return s.WriteStatus
	}
	if s.Items == nil {
		s.Items = map[keychain.Item]Entry{}
	}
	if _, exists := s.Items[item]; exists {
		return keychain.Status(-99999) // SecItemAdd cannot overwrite an item.
	}
	s.Items[item] = value
	return keychain.OK
}

func (s *Stub) Delete(item keychain.Item) keychain.Status {
	s.Calls = append(s.Calls, "delete "+item.Service+"/"+item.Account)
	if _, ok := s.Items[item]; !ok {
		return keychain.NotFound
	}
	delete(s.Items, item)
	return keychain.OK
}

func (p password) List(service string) ([]string, keychain.Status) {
	p.store.Calls = append(p.store.Calls, "list "+service)
	var names []string
	for item, value := range p.store.Items {
		if item.Service == service {
			// The data protection keychain requires the application password
			// even when the match returns only attributes.
			if !bytes.Equal(p.bytes, []byte(value.Password)) {
				return nil, keychain.NotInteractive
			}
			names = append(names, item.Account)
		}
	}
	return names, keychain.OK
}

package main

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type unlockMethod struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Input   bool   `json:"input"`
	Prompt  string `json:"prompt"`
	Failure string `json:"-"`
}

type isleMethod struct {
	Isle string `json:"isle"`
	unlockMethod
}

type storeFailure string

func (f storeFailure) Error() string { return string(f) }

type isle interface {
	names() []string
	locator(name, isleID string) storeLocator
	methods() []unlockMethod
	load(ctx context.Context, method string, input []byte, tools toolPaths) (map[string]string, error)
}

type storeLocator struct {
	kind, scope, field string
}

type leaseBinding struct {
	isle string
	storeLocator
	methodScope, purpose string
}

func (c storeConfig) leaseBindings(home string) map[string]leaseBinding {
	purposes := c.credentialPurposes(home)
	result := make(map[string]leaseBinding, len(c.byName))
	for name, id := range c.byName {
		store := c.isles[id].isle
		location := store.locator(name, id)
		var scope string
		if op, ok := store.(onePasswordIsle); ok {
			scope = op.account
		}
		result[name] = leaseBinding{id, location, scope, purposes[name]}
	}
	return result
}

type storeConstructor func(name string, settings json.RawMessage) (isle, error)

var storeTypes = map[string]storeConstructor{"keeper": newKeeperIsle, "keychain": newKeychainIsle, "onepassword": newOnePasswordIsle}

type storeConfig struct {
	config
	isles  map[string]configuredIsle
	order  []string
	byName map[string]string // credential name → isle identity
}

type configuredIsle struct {
	isle
	lifetime time.Duration
}

type namedSettings struct {
	name string
	raw  json.RawMessage
}

// Preserve the order in config.json for Work Status's "Unlock all".
type orderedSettings []namedSettings

func (s *orderedSettings) UnmarshalJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	if t, _ := d.Token(); t != json.Delim('{') {
		return configDiagnostic("stores and isles must be objects")
	}
	*s = orderedSettings{}
	seen := make(map[string]bool)
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return err
		}
		name := token.(string)
		if seen[name] {
			return configDiagnostic("duplicate store type or isle name")
		}
		seen[name] = true
		var settings json.RawMessage
		if err := d.Decode(&settings); err != nil {
			return err
		}
		*s = append(*s, namedSettings{name, settings})
	}
	_, err := d.Token()
	return err
}

const defaultLease = 8 * time.Hour

// The service transports ciphertext. Only the daemon opens it.
type inputOpener struct{ key *rsa.PrivateKey }

func newInputOpener() (*inputOpener, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	return &inputOpener{key}, nil
}

func (o *inputOpener) publicKey() string {
	der, err := x509.MarshalPKIXPublicKey(&o.key.PublicKey)
	if err != nil {
		panic("invalid broker public key")
	}
	return base64.StdEncoding.EncodeToString(der)
}

func (o *inputOpener) open(sealed string) ([]byte, error) {
	const nonceSize, tagSize, maxInput = 12, 16, 4096
	keySize := o.key.Size()
	overhead := keySize + nonceSize + tagSize
	bad := errors.New("invalid sealed input")
	if len(sealed) > base64.StdEncoding.EncodedLen(overhead+maxInput) || strings.ContainsAny(sealed, "\r\n") {
		return nil, bad
	}
	msg, err := base64.StdEncoding.Strict().DecodeString(sealed)
	if err != nil || len(msg) <= overhead || len(msg) > overhead+maxInput {
		return nil, bad
	}
	key, err := rsa.DecryptOAEP(sha256.New(), rand.Reader, o.key, msg[:keySize], nil)
	defer clear(key)
	if err != nil || len(key) != 32 {
		return nil, bad
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, bad
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, bad
	}
	plain, err := gcm.Open(nil, msg[keySize:keySize+nonceSize], msg[keySize+nonceSize:], nil)
	if err != nil || !utf8.Valid(plain) {
		clear(plain)
		return nil, bad
	}
	return plain, nil
}

func (o *inputOpener) readIsle(ctx context.Context, s isle, r request, tools toolPaths) (map[string]string, error) {
	methods := s.methods()
	i := slices.IndexFunc(methods, func(m unlockMethod) bool { return m.ID == r.Method })
	if i == -1 {
		return nil, errors.New("unknown isle unlock method")
	}
	method := methods[i]
	why := storeFailure(method.Failure)
	if method.Input != (r.Sealed != "") || method.Input && o == nil {
		return nil, why
	}
	var plain []byte
	if method.Input {
		var err error
		plain, err = o.open(r.Sealed)
		if err != nil {
			return nil, why
		}
		defer clear(plain)
	}
	values, err := s.load(ctx, method.ID, plain, tools)
	if err != nil {
		clear(values)
		var cause storeFailure
		if errors.As(err, &cause) {
			return nil, cause
		}
		return nil, why
	}
	names := s.names()
	if len(values) == len(names) && !slices.ContainsFunc(names, func(name string) bool { return values[name] == "" }) {
		return values, nil
	}
	clear(values)
	return nil, why
}

func (c config) configureIsles(constructors map[string]storeConstructor) (storeConfig, error) {
	lifetime, err := leaseLength(c.LeaseHours, defaultLease)
	if err != nil {
		return storeConfig{}, err
	}
	out := storeConfig{config: c, isles: make(map[string]configuredIsle), byName: make(map[string]string)}
	for _, store := range c.Stores {
		constructor := constructors[store.name]
		if constructor == nil {
			return storeConfig{}, configDiagnostic("unsupported secret store type")
		}
		var settings struct {
			Isles orderedSettings `json:"isles"`
		}
		if err := decodeStoreSettings(store.raw, &settings); err != nil {
			return storeConfig{}, err
		}
		if len(settings.Isles) == 0 {
			return storeConfig{}, configDiagnostic("a secret store needs at least one isle")
		}
		for _, entry := range settings.Isles {
			if !validIsleName(entry.name) {
				return storeConfig{}, configDiagnostic("invalid isle name")
			}
			id := store.name + "/" + entry.name
			// Decode the common setting once, without interpreting store keys.
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(entry.raw, &fields); err != nil || fields == nil {
				return storeConfig{}, configDiagnostic("invalid isle settings")
			}
			length, err := leaseLength(fields["leaseHours"], lifetime)
			if err != nil {
				return storeConfig{}, err
			}
			delete(fields, "leaseHours")
			raw, err := json.Marshal(fields)
			if err != nil {
				return storeConfig{}, configDiagnostic("invalid isle settings")
			}
			s, err := constructor(entry.name, raw)
			if err != nil {
				return storeConfig{}, err
			}
			names := s.names()
			if len(names) == 0 {
				return storeConfig{}, configDiagnostic("an isle needs at least one mapping")
			}
			for _, name := range names {
				if out.byName[name] != "" {
					return storeConfig{}, configDiagnostic("a credential is mapped by more than one isle")
				}
				out.byName[name] = id
			}
			out.isles[id] = configuredIsle{s, length}
			out.order = append(out.order, id)
		}
	}
	if err := c.validateRoutes(out.byName); err != nil {
		return storeConfig{}, err
	}
	if err := c.validateCredentialBindings(func(name string) storeLocator {
		id := out.byName[name]
		return out.isles[id].locator(name, id)
	}, incompatibleStoreLocators); err != nil {
		return storeConfig{}, err
	}
	return out, nil
}

func validIsleName(name string) bool {
	return name != "" && !strings.ContainsFunc(name, func(r rune) bool { return r == '/' || r < 0x20 || r == 0x7f })
}

func leaseLength(raw json.RawMessage, fallback time.Duration) (time.Duration, error) {
	if raw == nil {
		return fallback, nil
	}
	var hours int64
	const maxHours = math.MaxInt64 / int64(time.Hour)
	if json.Unmarshal(raw, &hours) != nil || hours < 1 || hours > maxHours {
		return 0, configDiagnostic(fmt.Sprintf("leaseHours must be a whole number from 1 to %d", maxHours))
	}
	return time.Duration(hours) * time.Hour, nil
}

func (c storeConfig) methods() []isleMethod {
	methods := []isleMethod{}
	for _, id := range c.order {
		for _, method := range c.isles[id].methods() {
			methods = append(methods, isleMethod{id, method})
		}
	}
	return methods
}

func decodeStoreSettings(raw json.RawMessage, settings any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(settings); err != nil {
		return configDecodeError(err, "invalid secret store settings")
	}
	return nil
}

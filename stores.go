package main

import (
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
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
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
	methods() []unlockMethod
	load(ctx context.Context, method string, input []byte, tools toolPaths) (map[string]string, error)
}

type leaseBinding struct {
	isle string
	brokerconfig.Locator
	methodScope, purpose string
}

func (c storeConfig) leaseBindings(home string) map[string]leaseBinding {
	purposes := c.credentialPurposes(home)
	result := make(map[string]leaseBinding, len(c.byName))
	for name, id := range c.byName {
		store := c.isles[id].isle
		location := c.isles[id].config.Locator(name)
		var scope string
		if op, ok := store.(onePasswordIsle); ok {
			scope = op.account
		}
		result[name] = leaseBinding{id, location, scope, purposes[name]}
	}
	return result
}

// A constructor builds an isle from settings that passed the check. The
// constructors are keyed by the store type names of internal/config.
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
	config   *brokerconfig.Isle
	lifetime time.Duration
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

func configureIsles(c *brokerconfig.Config, constructors map[string]storeConstructor) (storeConfig, error) {
	lifetime := defaultLease
	if c.LeaseHours != 0 {
		lifetime = time.Duration(c.LeaseHours) * time.Hour
	}
	out := storeConfig{config: config(*c), isles: make(map[string]configuredIsle), byName: make(map[string]string)}
	for _, entry := range c.Isles {
		constructor := constructors[entry.Store]
		if constructor == nil {
			return storeConfig{}, brokerconfig.InvalidFailure()
		}
		s, err := constructor(entry.Name, entry.Settings)
		if err != nil {
			return storeConfig{}, brokerconfig.InvalidFailure()
		}
		length := lifetime
		if entry.LeaseHours != 0 {
			length = time.Duration(entry.LeaseHours) * time.Hour
		}
		id := entry.ID()
		for name := range entry.Fields {
			out.byName[name] = id
		}
		out.isles[id] = configuredIsle{s, entry, length}
		out.order = append(out.order, id)
	}
	return out, nil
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

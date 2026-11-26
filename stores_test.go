package main

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"os/exec"
	"strings"
	"testing"
)

func makeEnvelope(t *testing.T, to *rsa.PublicKey, input []byte, keySize int) []byte {
	t.Helper()
	key := make([]byte, keySize)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	wrapped, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, to, key, nil)
	if err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		t.Fatal(err)
	}
	return gcm.Seal(append(wrapped, nonce...), nonce, input, nil)
}

func sealFixture(t *testing.T, b *broker, input []byte) string {
	t.Helper()
	return base64.StdEncoding.EncodeToString(makeEnvelope(t, &b.input.key.PublicKey, input, 32))
}

const inputFailure = storeFailure("fixture input denied")

type recordingInputIsle struct {
	reads int
	got   []byte
	raw   []byte
}

func (*recordingInputIsle) names() []string { return []string{"fixture"} }
func (*recordingInputIsle) locator(name, id string) storeLocator {
	return storeLocator{"fixture", id, name}
}
func (*recordingInputIsle) methods() []unlockMethod {
	return []unlockMethod{{ID: "input", Input: true, Failure: string(inputFailure)}}
}
func (s *recordingInputIsle) load(_ context.Context, _ string, input []byte, _ toolPaths) (map[string]string, error) {
	s.reads++
	s.raw, s.got = input, bytes.Clone(input)
	return map[string]string{"fixture": "value"}, nil
}

func TestWrappedInputBoundsAndAuthentication(t *testing.T) {
	o, err := newInputOpener()
	if err != nil {
		t.Fatal(err)
	}
	other, err := newInputOpener()
	if err != nil {
		t.Fatal(err)
	}
	seal := func(plain []byte) []byte { return makeEnvelope(t, &o.key.PublicKey, plain, 32) }
	changed := seal([]byte("fixture"))
	changed[len(changed)-1] ^= 1
	old, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, &o.key.PublicKey, []byte("old"), nil)
	if err != nil {
		t.Fatal(err)
	}
	minimum, maximum := []byte("x"), bytes.Repeat([]byte("é"), 2048)
	for _, tc := range []struct {
		name string
		body []byte
		want []byte
	}{
		{"one byte", seal(minimum), minimum},
		{"4096 bytes", seal(maximum), maximum},
		{"4097 bytes", seal(append(bytes.Clone(maximum), 'x')), nil},
		{"zero bytes", seal(nil), nil},
		{"bad UTF-8", seal([]byte{0xff}), nil},
		{"changed tag", changed, nil},
		{"different RSA key", makeEnvelope(t, &other.key.PublicKey, minimum, 32), nil},
		{"AES-192 key", makeEnvelope(t, &o.key.PublicKey, minimum, 24), nil},
		{"earlier format", old, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := new(recordingInputIsle)
			values, err := o.readIsle(t.Context(), s, selectUnlock("fixture/input", "input", base64.StdEncoding.EncodeToString(tc.body)), toolPaths{})
			if tc.want == nil {
				if values != nil || err != inputFailure || s.reads != 0 {
					t.Fatal("malformed input was not rejected before store access")
				}
				return
			}
			if values["fixture"] != "value" || err != nil || s.reads != 1 || !bytes.Equal(s.got, tc.want) {
				t.Fatal("store did not receive the original input")
			}
			if !bytes.Equal(s.raw, make([]byte, len(tc.want))) {
				t.Fatal("plaintext backing bytes were not cleared")
			}
		})
	}
}

func TestPanelSealCarries1000UTF8Bytes(t *testing.T) {
	o, err := newInputOpener()
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Repeat("é", 500)
	js := `import {sealInput} from './status/seal.js';
		import {readFileSync} from 'node:fs';
		process.stdout.write(await sealInput(process.argv[1], readFileSync(0, 'utf8')));`
	cmd := exec.CommandContext(t.Context(), "node", "--input-type=module", "-e", js, o.publicKey())
	cmd.Stdin = strings.NewReader(want)
	output, err := cmd.Output()
	if err != nil {
		t.Fatal("panel encryption failed", err)
	}
	s := new(recordingInputIsle)
	if _, err := o.readIsle(t.Context(), s, selectUnlock("fixture/input", "input", string(output)), toolPaths{}); err != nil || string(s.got) != want {
		t.Fatal("store did not receive all 1000 bytes from the real panel seal")
	}
}

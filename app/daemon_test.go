package app

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// stubDaemon answers on a socket in a private directory like the daemon. It
// records each raw request body and answers with reply(action, request).
type stubDaemon struct {
	dir string
	key *rsa.PrivateKey

	mu       sync.Mutex
	requests [][]byte
	reply    func(r daemonRequest) any
}

func newStubDaemon(t *testing.T) *stubDaemon {
	t.Helper()
	dir, err := os.MkdirTemp("", "acba") // macOS caps socket paths at 104 bytes
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	s := &stubDaemon{dir: dir, key: key}
	s.reply = func(daemonRequest) any { return map[string]string{"state": "locked"} }
	s.listen(t)
	return s
}

func (s *stubDaemon) listen(t *testing.T) {
	t.Helper()
	l, err := net.Listen("unix", filepath.Join(s.dir, "broker.sock"))
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, h *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		raw, _ := io.ReadAll(h.Body)
		var r daemonRequest
		_ = json.Unmarshal(raw, &r)
		s.mu.Lock()
		s.requests = append(s.requests, raw)
		reply := s.reply
		s.mu.Unlock()
		if r.Action == "input-key" {
			der, _ := x509.MarshalPKIXPublicKey(&s.key.PublicKey)
			_ = json.NewEncoder(w).Encode(map[string]string{"publicKey": base64.StdEncoding.EncodeToString(der)})
			return
		}
		_ = json.NewEncoder(w).Encode(reply(r))
	})}
	done := make(chan struct{})
	go func() { _ = server.Serve(l); close(done) }()
	t.Cleanup(func() { _ = server.Close(); <-done })
}

func (s *stubDaemon) open(t *testing.T, sealed string) []byte {
	t.Helper()
	msg, err := base64.StdEncoding.Strict().DecodeString(sealed)
	if err != nil {
		t.Fatal(err)
	}
	size := s.key.Size()
	key, err := rsa.DecryptOAEP(sha256.New(), rand.Reader, s.key, msg[:size], nil)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, msg[size:size+12], msg[size+12:], nil)
	if err != nil {
		t.Fatal(err)
	}
	return plain
}

func TestUnlockSendsOnlyCiphertextThatTheDaemonKeyOpens(t *testing.T) {
	stub := newStubDaemon(t)
	stub.reply = func(r daemonRequest) any {
		return map[string]any{"state": "unlocked", "expires": "2026-12-01T00:00:00Z",
			"isles": []map[string]string{{"isle": r.Isle, "expires": "2026-12-01T00:00:00Z"}}}
	}
	const secret = "fixture isle password"
	input := []byte(secret)
	lease, err := Daemon{Dir: stub.dir}.Unlock("keychain/agents", "password", input)
	if err != nil {
		t.Fatal(err)
	}
	if lease.State != "unlocked" || len(lease.Isles) != 1 || lease.Isles[0].Isle != "keychain/agents" {
		t.Fatalf("lease %+v", lease)
	}
	if !bytes.Equal(input, make([]byte, len(secret))) {
		t.Fatal("the app still holds the input after sending it")
	}
	if len(stub.requests) != 2 || string(stub.requests[0]) != `{"action":"input-key"}` {
		t.Fatalf("requests %q", stub.requests)
	}
	unlock := stub.requests[1]
	if bytes.Contains(unlock, []byte(secret)) || bytes.Contains(unlock, []byte("isle password")) {
		t.Fatal("the unlock request holds the input in plain text")
	}
	var sent map[string]string
	if err := json.Unmarshal(unlock, &sent); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 4 || sent["action"] != "unlock" || sent["isle"] != "keychain/agents" || sent["method"] != "password" {
		t.Fatalf("unlock request %v", sent)
	}
	if got := stub.open(t, sent["sealed"]); string(got) != secret {
		t.Fatalf("the daemon key opened %q", got)
	}
}

func TestUnlockThroughALocalMethodSendsNoInput(t *testing.T) {
	stub := newStubDaemon(t)
	stub.reply = func(daemonRequest) any {
		return map[string]any{"state": "unlocked", "expires": "2026-12-01T00:00:00Z",
			"isles": []map[string]string{{"isle": "keeper/agents", "expires": "2026-12-01T00:00:00Z"}}}
	}
	if _, err := (Daemon{Dir: stub.dir}).Unlock("keeper/agents", "commander", nil); err != nil {
		t.Fatal(err)
	}
	if len(stub.requests) != 1 || string(stub.requests[0]) != `{"action":"unlock","isle":"keeper/agents","method":"commander"}` {
		t.Fatalf("requests %q", stub.requests)
	}
}

func TestDaemonReportsVersionSkew(t *testing.T) {
	const restart = Error("agent-credentials-broker: this command and the running broker are incompatible; restart the broker with the installed build.")
	stub := newStubDaemon(t)
	stub.reply = func(daemonRequest) any {
		return json.RawMessage(`{"error":"unknown broker command","code":64}`)
	}
	d := Daemon{Dir: stub.dir}
	if _, err := d.Status(); err != restart {
		t.Errorf("status: %v, want %v", err, restart)
	}
	if _, err := d.Running(); err != restart {
		t.Errorf("running: %v, want %v", err, restart)
	}
	if _, err := d.Lock(""); err != restart {
		t.Errorf("lock: %v, want %v", err, restart)
	}
	if _, err := d.Unlock("keeper/agents", "commander", nil); err != restart {
		t.Errorf("unlock: %v, want %v", err, restart)
	}
	if _, err := d.Identity("owner"); err != restart {
		t.Errorf("identity: %v, want %v", err, restart)
	}
	if len(stub.requests) != 5 {
		t.Fatalf("got %d requests, want five", len(stub.requests))
	}
}

func TestUnlockFailuresShowOnlyFixedText(t *testing.T) {
	for name, tc := range map[string]struct {
		reply any
		want  Error
	}{
		"store text":       {map[string]any{"code": 69, "error": "The Keychain store could not read this isle.", "unlockFailure": true}, "The Keychain store could not read this isle."},
		"unmarked text":    {map[string]any{"code": 69, "error": "provider said: fixture-secret"}, errUnlockFailed},
		"multi-line text":  {map[string]any{"code": 69, "error": "line one\nfixture-secret", "unlockFailure": true}, errUnlockFailed},
		"other code":       {map[string]any{"code": 64, "error": "invalid unlock request", "unlockFailure": true}, errUnlockFailed},
		"config text":      {map[string]any{"code": 69, "configError": "config.json has an unknown setting"}, "config.json has an unknown setting"},
		"unreadable reply": {"not an object", errBrokerReply},
	} {
		stub := newStubDaemon(t)
		stub.reply = func(daemonRequest) any { return tc.reply }
		input := []byte("fixture-secret")
		_, err := Daemon{Dir: stub.dir}.Unlock("keychain/agents", "password", input)
		if err != tc.want {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
		if !bytes.Equal(input, make([]byte, len(input))) {
			t.Errorf("%s: input not cleared", name)
		}
	}
}

func TestUnlockRefusesInputOutsideTheLimitsWithoutContactingTheDaemon(t *testing.T) {
	stub := newStubDaemon(t)
	for input, want := range map[string]Error{"": errInputEmpty, string(make([]byte, 4097)): errInputTooLong} {
		if _, err := (Daemon{Dir: stub.dir}).Unlock("keychain/agents", "password", []byte(input)); err != want {
			t.Errorf("%d bytes: %v, want %v", len(input), err, want)
		}
	}
	if len(stub.requests) != 0 {
		t.Fatalf("requests %q", stub.requests)
	}
}

func TestDaemonReachesNothingThroughAnUnsafeDirectory(t *testing.T) {
	stub := newStubDaemon(t)
	if err := os.Chmod(stub.dir, 0755); err != nil {
		t.Fatal(err)
	}
	d := Daemon{Dir: stub.dir}
	if _, err := d.Running(); err != errUnsafeDirectory {
		t.Fatalf("Running: %v", err)
	}
	if _, err := d.Unlock("keychain/agents", "password", []byte("fixture-secret")); err != errUnsafeDirectory {
		t.Fatalf("Unlock: %v", err)
	}
	if len(stub.requests) != 0 {
		t.Fatalf("requests %q", stub.requests)
	}
	if running, err := (Daemon{Dir: filepath.Join(stub.dir, "missing")}).Running(); running || err != nil {
		t.Fatalf("missing directory: %v %v", running, err)
	}
}

package daemon

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func open(t *testing.T, key *rsa.PrivateKey, sealed string) []byte {
	t.Helper()
	msg, err := base64.StdEncoding.Strict().DecodeString(sealed)
	if err != nil {
		t.Fatal(err)
	}
	aesKey, err := rsa.DecryptOAEP(sha256.New(), rand.Reader, key, msg[:key.Size()], nil)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := aes.NewCipher(aesKey)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, msg[key.Size():key.Size()+12], msg[key.Size()+12:], nil)
	if err != nil {
		t.Fatal(err)
	}
	return plain
}

func publicKey(t *testing.T, key *rsa.PrivateKey) string {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(der)
}

func TestSealOpensWithTheDaemonKeyInWorkStatusForm(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{"x", "fixture isle password", strings.Repeat("é", 2048)} {
		sealed, err := Seal(publicKey(t, key), []byte(input))
		if err != nil {
			t.Fatal(err)
		}
		if len(input) > 3 && strings.Contains(sealed, input) {
			t.Fatal("sealed input holds the plain text")
		}
		// The service accepts 380 to 5,840 base64 characters, as for Work Status.
		if len(sealed) < 380 || len(sealed) > 5840 {
			t.Fatalf("sealed length %d outside the service's range", len(sealed))
		}
		if got := open(t, key, sealed); string(got) != input {
			t.Fatalf("opened %q", got)
		}
	}
}

func TestSealRefusesBadInputAndKeys(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	small, _ := rsa.GenerateKey(rand.Reader, 1024)
	for name, tc := range map[string]struct {
		key   string
		input []byte
		want  error
	}{
		"empty":       {publicKey(t, key), nil, ErrInputEmpty},
		"too long":    {publicKey(t, key), make([]byte, MaxInput+1), ErrInputTooLong},
		"not UTF-8":   {publicKey(t, key), []byte{0xff}, ErrInputText},
		"not base64":  {"not a key", []byte("x"), ErrPublicKey},
		"short RSA":   {publicKey(t, small), []byte("x"), ErrPublicKey},
		"not RSA DER": {base64.StdEncoding.EncodeToString([]byte("fixture")), []byte("x"), ErrPublicKey},
	} {
		if _, err := Seal(tc.key, tc.input); err != tc.want {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
}

func TestCommandAppliesTheDirectoryRule(t *testing.T) {
	base, err := os.MkdirTemp("", "acbd")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	var reply struct{ State string }
	if _, err := Command(filepath.Join(base, "missing"), map[string]string{"action": "status"}, 4096, &reply, false); err != ErrUnavailable {
		t.Fatalf("missing directory: %v", err)
	}
	open := filepath.Join(base, "open")
	if err := os.Mkdir(open, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := Command(open, map[string]string{"action": "status"}, 4096, &reply, false); err != ErrDirectory {
		t.Fatalf("mode 0755: %v", err)
	}
	link := filepath.Join(base, "link")
	private := filepath.Join(base, "private")
	if err := os.Mkdir(private, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(private, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Command(link, map[string]string{"action": "status"}, 4096, &reply, false); err != ErrDirectory {
		t.Fatalf("symbolic link: %v", err)
	}
	if _, err := Command(private, map[string]string{"action": "status"}, 4096, &reply, false); err != ErrUnavailable {
		t.Fatalf("no socket: %v", err)
	}

	l, err := net.Listen("unix", filepath.Join(private, "broker.sock"))
	if err != nil {
		t.Fatal(err)
	}
	var body string
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		body = r.URL.Path + " " + string(data)
		_, _ = w.Write([]byte(`{"State":"locked"}`))
	})}
	go func() { _ = server.Serve(l) }()
	t.Cleanup(func() { _ = server.Close() })
	if _, err := Command(private, map[string]string{"action": "status"}, 4096, &reply, false); err != nil || reply.State != "locked" {
		t.Fatalf("reply %+v, %v", reply, err)
	}
	if body != `/command {"action":"status"}` {
		t.Fatalf("request %q", body)
	}
	if _, err := Command(private, map[string]string{"action": "status"}, 4, &reply, false); !errors.Is(err, ErrResponse) {
		t.Fatalf("over the limit: %v", err)
	}
}

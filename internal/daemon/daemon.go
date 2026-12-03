// Package daemon is the client side of the broker daemon's socket, which the
// CLI and the configuration app share: the state directory, the directory
// rule, the HTTP client, and unlock input sealed for the daemon.
package daemon

import (
	"bufio"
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
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/deinspanjer/agent-credentials-broker/internal/devbuild"
)

// CommandTimeout bounds one daemon command, such as an unlock that waits for
// a store's prompt.
const CommandTimeout = 2 * time.Minute

// MaxCommandBytes bounds a JSON request to /command.
const MaxCommandBytes = 32 << 10

const VersionMismatch = "agent-credentials-broker: this command and the running broker are incompatible; restart the broker with the installed build."

const (
	CredentialPolicyHeader = "X-Broker-Credential-Policy"
	// Bump when a successful reply could be mistaken for a credential selected
	// under different authorization, routing, or credential-role rules.
	CredentialPolicy = "1"
)

func ConfirmsCredentialPolicy(headers http.Header) bool {
	values := headers.Values(CredentialPolicyHeader)
	return len(values) == 1 && values[0] == CredentialPolicy
}

var (
	// ErrDirectory is the directory rule's refusal.
	ErrDirectory = errors.New("broker directory must be owned by this user with mode 0700")
	// ErrUnavailable means that no daemon answers on the socket.
	ErrUnavailable = errors.New("the broker is not running")
	// ErrResponse means that the daemon's reply could not be read.
	ErrResponse = errors.New("invalid broker response")
	// ErrUnsupported means the daemon did not implement the requested operation.
	ErrUnsupported = errors.New(VersionMismatch)
	// ErrRequestTooLarge means the request would exceed the daemon's body limit.
	ErrRequestTooLarge = errors.New("broker command exceeds 32 KiB")
)

// StateDir is the broker's state directory under the account's home, or the
// isolated directory of a development build (internal/devbuild).
func StateDir(home string) string {
	if devbuild.Enabled {
		return devbuild.State()
	}
	return filepath.Join(home, ".local", "state", "agent-credentials-broker")
}

// CheckDir applies the directory rule: dir must be a real directory, owned by
// this user, with mode 0700. A missing directory returns its fs error.
func CheckDir(dir string) error {
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		return ErrDirectory
	}
	return nil
}

// Client returns an HTTP client for the socket in dir after the directory
// rule passes. It follows no redirect and keeps no connection.
func Client(dir string) (*http.Client, error) {
	if err := CheckDir(dir); err != nil {
		return nil, err
	}
	transport := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var dial net.Dialer
		return dial.DialContext(ctx, "unix", filepath.Join(dir, "broker.sock"))
	}}
	return &http.Client{Transport: transport, Timeout: CommandTimeout + 5*time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, nil
}

// Post sends one operation and recognizes the daemon's unsupported-operation
// replies before a caller interprets them as a domain result.
func Post(client *http.Client, path, contentType string, body io.Reader, requireCredentialPolicy bool) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodPost, "http://broker"+path, body)
	if err != nil {
		return nil, ErrUnavailable
	}
	req.Header.Set("Content-Type", contentType)
	if requireCredentialPolicy {
		req.Header.Set(CredentialPolicyHeader, CredentialPolicy)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, ErrUnavailable
	}
	if resp.StatusCode == http.StatusNotImplemented || legacyUnsupported(resp) {
		resp.Body.Close()
		return nil, ErrUnsupported
	}
	return resp, nil
}

func legacyUnsupported(resp *http.Response) bool {
	// The old dispatcher encoded these fixed errors as HTTP 200 JSON.
	// Peek only at their wire length: App command replies can keep streaming.
	const invalid = "{\"error\":\"invalid broker request\",\"code\":64}\n"
	const unknown = "{\"error\":\"unknown broker command\",\"code\":64}\n"
	if resp.StatusCode != http.StatusOK || resp.Header.Get(CredentialPolicyHeader) != "" ||
		resp.Header.Get("Content-Type") != "application/json" ||
		resp.ContentLength >= 0 && resp.ContentLength != int64(len(invalid)) {
		return false
	}
	buffer := bufio.NewReader(resp.Body)
	resp.Body = struct {
		io.Reader
		io.Closer
	}{buffer, resp.Body}
	data, _ := buffer.Peek(len(invalid))
	if string(data) != invalid && string(data) != unknown {
		return false
	}
	_, err := buffer.Peek(len(invalid) + 1)
	return err == io.EOF
}

// Command posts request to the daemon's command endpoint and decodes at most
// limit bytes of its reply into reply. It returns ErrDirectory when the
// directory rule refuses, ErrUnavailable when no daemon answers,
// ErrUnsupported for an unsupported operation, and ErrResponse for a reply
// that it cannot read. The boolean reports confirmation of the credential policy.
func Command(dir string, request any, limit int64, reply any, requireCredentialPolicy bool) (bool, error) {
	client, err := Client(dir)
	if errors.Is(err, ErrDirectory) {
		return false, ErrDirectory
	}
	if err != nil {
		return false, ErrUnavailable
	}
	payload, err := json.Marshal(request)
	if err != nil {
		return false, ErrResponse
	}
	if len(payload) > MaxCommandBytes {
		return false, ErrRequestTooLarge
	}
	resp, err := Post(client, "/command", "application/json", bytes.NewReader(payload), requireCredentialPolicy)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, limit)).Decode(reply) != nil {
		return false, ErrResponse
	}
	return ConfirmsCredentialPolicy(resp.Header), nil
}

// MaxInput is the largest unlock input in bytes.
const MaxInput = 4096

var (
	ErrInputEmpty   = errors.New("an unlock input must not be empty")
	ErrInputTooLong = errors.New("an unlock input must be at most 4,096 bytes")
	ErrInputText    = errors.New("an unlock input must be UTF-8")
	ErrPublicKey    = errors.New("invalid broker public key")
)

// Seal encrypts input for the daemon whose public key is publicKey, the
// base64 DER SubjectPublicKeyInfo of the daemon's input-key reply. Like Work
// Status, it encrypts with a fresh AES-256-GCM key and a 12-byte nonce, wraps
// the key with RSA-OAEP and SHA-256, and returns base64 of the wrapped key,
// the nonce, and the ciphertext. It clears the AES key; the caller clears
// input.
func Seal(publicKey string, input []byte) (string, error) {
	switch {
	case len(input) == 0:
		return "", ErrInputEmpty
	case len(input) > MaxInput:
		return "", ErrInputTooLong
	case !utf8.Valid(input):
		return "", ErrInputText
	}
	der, err := base64.StdEncoding.Strict().DecodeString(publicKey)
	if err != nil {
		return "", ErrPublicKey
	}
	parsed, err := x509.ParsePKIXPublicKey(der)
	rsaKey, ok := parsed.(*rsa.PublicKey)
	if err != nil || !ok || rsaKey.Size() < 256 {
		return "", ErrPublicKey
	}
	key := make([]byte, 32)
	defer clear(key)
	nonce := make([]byte, 12)
	if _, err := rand.Read(key); err != nil {
		return "", err
	}
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	wrapped, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, rsaKey, key, nil)
	if err != nil {
		return "", ErrPublicKey
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	sealed := append(append(wrapped, nonce...), gcm.Seal(nil, nonce, input, nil)...)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

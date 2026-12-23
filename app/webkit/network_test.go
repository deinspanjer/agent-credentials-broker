package webkit

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type testingT interface {
	Helper()
	Fatal(args ...any)
	Fatalf(format string, args ...any)
	Logf(format string, args ...any)
	Cleanup(func())
}

func TestMain(m *testing.M) { runForTests(m.Run) }

// pages is the directory of hand-made pages, one directory per host.
var pages = filepath.Join("..", "..", "testdata", "guide-pages", "sites")

// testNetwork serves the hand-made pages over HTTPS at guide.test and
// idp.test, behind an HTTP CONNECT proxy that refuses every other host. A
// guide window on it reaches no other server.
type testNetwork struct {
	certificate []byte
	proxyPort   int
	mu          sync.Mutex
	refused     []string
	direct      []string // rejected direct traffic addressed to the listener itself
	requests    []string
	plain       []string // requests that reached the HTTP server
}

var servedHosts = []string{"guide.test", "idp.test"}

func TestFixtureProxyOnlyDiscountsDirectNonWebKitRequestsToItself(t *testing.T) {
	n := newTestNetwork(t)
	address := fmt.Sprintf("127.0.0.1:%d", n.proxyPort)
	for _, tc := range []struct {
		name, request string
		report        bool
	}{
		{"direct without agent", "POST / HTTP/1.1\r\nHost: " + address, false},
		{"direct with another agent", "GET / HTTP/1.1\r\nHost: " + address + "\r\nUser-Agent: Go-http-client/1.1", false},
		{"direct from WebKit", "POST / HTTP/1.1\r\nHost: " + address + "\r\nUser-Agent: Mozilla/5.0 AppleWebKit/605.1.15", true},
		{"direct to another host", "POST / HTTP/1.1\r\nHost: guide.test", true},
		{"absolute to the listener", "POST http://" + address + "/ HTTP/1.1\r\nHost: " + address, true},
		{"connect to an unserved host", "CONNECT other.test:443 HTTP/1.1\r\nHost: other.test:443", true},
		{"connect with origin target", "CONNECT / HTTP/1.1\r\nHost: " + address, true},
		{"asterisk to the listener", "OPTIONS * HTTP/1.1\r\nHost: " + address, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := len(n.refusedRequests())
			conn, err := net.DialTimeout("tcp", address, time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(conn, tc.request+"\r\n\r\n"); err != nil {
				t.Fatal(err)
			}
			reply, err := http.ReadResponse(bufio.NewReader(conn), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer reply.Body.Close()
			if reply.StatusCode != http.StatusForbidden {
				t.Errorf("status = %d, want 403", reply.StatusCode)
			}
			after := n.refusedRequests()
			if (len(after) > before) != tc.report {
				t.Errorf("new proxy refusals = %v, want reported = %t", after[before:], tc.report)
			}
		})
	}
}

func newTestNetwork(t testingT) *testNetwork {
	t.Helper()
	return newTestNetworkWithResponse(t, nil)
}

// respond can handle an individual fixture request in place of serving a file.
func newTestNetworkWithResponse(t testingT, respond func(http.ResponseWriter, *http.Request) bool) *testNetwork {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "guide.test"},
		DNSNames:     servedHosts,
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	n := &testNetwork{certificate: der}
	t.Cleanup(func() {
		n.mu.Lock()
		defer n.mu.Unlock()
		for _, request := range n.direct {
			t.Logf("fixture proxy rejected direct loopback traffic: %s", request)
		}
	})
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if respond == nil || !respond(w, r) {
			n.serve(w, r)
		}
	}))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	server.StartTLS()
	t.Cleanup(server.Close)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	n.proxyPort = listener.Addr().(*net.TCPAddr).Port
	// plain.test is an HTTP server that records each request it receives.
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.mu.Lock()
		n.plain = append(n.plain, r.Method+" "+r.Host+r.URL.Path)
		n.mu.Unlock()
	}))
	t.Cleanup(plain.Close)
	targets := map[string]string{"443": server.Listener.Addr().String(), "80": plain.Listener.Addr().String()}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go n.tunnel(conn, targets)
		}
	}()
	return n
}

func (n *testNetwork) tunnel(conn net.Conn, targets map[string]string) {
	defer conn.Close()
	request, err := http.ReadRequest(bufio.NewReader(conn))
	if err != nil {
		return
	}
	host, port, _ := net.SplitHostPort(request.Host)
	target := targets[port]
	served := port == "443" && contains(servedHosts, host) || port == "80" && host == "plain.test"
	if request.Method != http.MethodConnect || !served {
		targetForm := "authority"
		switch {
		case request.RequestURI == "*":
			targetForm = "asterisk"
		case strings.HasPrefix(request.RequestURI, "/"):
			targetForm = "origin"
		case request.URL.IsAbs():
			targetForm = "absolute"
		}
		// Identify common senders without recording request contents or headers.
		agent := "other"
		switch ua := request.UserAgent(); {
		case ua == "":
			agent = "none"
		case strings.Contains(ua, "AppleWebKit"):
			agent = "WebKit"
		case strings.HasPrefix(ua, "Go-http-client/"):
			agent = "Go"
		}
		detail := fmt.Sprintf("method=%s host=%q listener=%s peer=%s target-form=%s agent=%s test-pid=%d",
			request.Method, request.Host, conn.LocalAddr(), conn.RemoteAddr(), targetForm, agent, os.Getpid())
		n.mu.Lock()
		if targetForm == "origin" && request.Method != http.MethodConnect &&
			request.Host == conn.LocalAddr().String() && agent != "WebKit" {
			n.direct = append(n.direct, detail)
		} else {
			n.refused = append(n.refused, detail)
		}
		n.mu.Unlock()
		io.WriteString(conn, "HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\n\r\n")
		return
	}
	upstream, err := net.Dial("tcp", target)
	if err != nil {
		return
	}
	defer upstream.Close()
	io.WriteString(conn, "HTTP/1.1 200 Connection established\r\n\r\n")
	go io.Copy(upstream, conn)
	io.Copy(conn, upstream)
}

func contains(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}

func (n *testNetwork) serve(w http.ResponseWriter, r *http.Request) {
	n.mu.Lock()
	n.requests = append(n.requests, r.Host+r.URL.Path)
	n.mu.Unlock()
	host := strings.Split(r.Host, ":")[0]
	clean := filepath.Clean("/" + r.URL.Path)
	for _, name := range []string{clean, clean + ".html"} {
		file := filepath.Join(pages, host, filepath.FromSlash(name))
		if info, err := os.Stat(file); err == nil && !info.IsDir() {
			w.Header().Set("Cache-Control", "no-store")
			http.ServeFile(w, r, file)
			return
		}
	}
	http.NotFound(w, r)
}

func (n *testNetwork) plainRequests() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string(nil), n.plain...)
}

func (n *testNetwork) refusedRequests() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string(nil), n.refused...)
}

// recorder keeps what a guide window did: each call of the page script,
// each result, and each strip state.
type recorder struct {
	mu     sync.Mutex
	events []event
}

type event struct {
	kind string
	data string
}

func (r *recorder) observe(kind string, data []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, event{kind, string(data)})
}

func (r *recorder) all(kind string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, e := range r.events {
		if e.kind == kind {
			out = append(out, e.data)
		}
	}
	return out
}

// bodies returns the script part of each call: everything before the input.
func (r *recorder) bodies() []string {
	var out []string
	for _, call := range r.all("call") {
		out = append(out, call[:strings.LastIndex(call, "\n")])
	}
	return out
}

func (r *recorder) mark() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.events)
}

// fills returns the field of each fill call since mark.
func (r *recorder) fills(since int) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, e := range r.events[since:] {
		if e.kind != "call" {
			continue
		}
		input := e.data[strings.LastIndex(e.data, "\n")+1:]
		if strings.HasPrefix(input, `{"call":"fill"`) {
			start := strings.Index(input, `"field":"`) + len(`"field":"`)
			out = append(out, input[start:start+strings.Index(input[start:], `"`)])
		}
	}
	return out
}

func waitFor(t testingT, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

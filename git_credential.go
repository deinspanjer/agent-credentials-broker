package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
)

const githubGitUser = "x-access-token"
const bitbucketGitUser = "x-bitbucket-api-token-auth"
const gitCredentialNotGranted = "agent-credentials-broker: config.json grants no credential for this repository."
const gitCredentialLimit = (1 << 20) + 1024 // an opaque App token plus the Git helper fields

// Called by Git for a routed checkout. Store and erase
// receive Git's credential but never persist it.
func runGitHelper(dir, action string) int {
	return runGitHelperAt(dir, action, "", "")
}

func runGitHelperAt(dir, action, app, set string) int {
	switch action {
	case "store":
		_, _ = io.Copy(io.Discard, io.LimitReader(os.Stdin, 32768))
		return 0
	case "get", "erase":
	default:
		return 64
	}
	for _, f := range []*os.File{os.Stdin, os.Stdout} {
		info, err := f.Stat()
		if err != nil || info.Mode()&os.ModeNamedPipe == 0 {
			return 64
		}
	}
	deny := func() int { fmt.Fprint(os.Stdout, "quit=true\n\n"); return 0 }
	body, err := io.ReadAll(io.LimitReader(os.Stdin, gitCredentialLimit+1))
	defer clear(body)
	erase := action == "erase"
	if err != nil || len(body) > gitCredentialLimit {
		if erase {
			return 0
		}
		return deny()
	}
	if app != "" && set != appDefault {
		if erase {
			return 0
		}
		return deny()
	}
	client, err := socketClient(dir)
	if err != nil {
		if erase {
			return 0
		}
		fmt.Fprintln(os.Stderr, brokerNotRunning)
		return deny()
	}
	query := url.Values{}
	if app != "" {
		query.Set("app", app)
	}
	if erase {
		query.Set("erase", "1")
	}
	res, err := client.Post("http://broker/git-credential?"+query.Encode(), "text/plain", bytes.NewReader(body))
	if err != nil {
		if erase {
			return 0
		}
		fmt.Fprintln(os.Stderr, brokerNotRunning)
		return deny()
	}
	defer res.Body.Close()
	if erase {
		return 0
	}
	if res.StatusCode != http.StatusOK {
		switch res.StatusCode {
		case http.StatusLocked:
			fmt.Fprintln(os.Stderr, operationError(reply{Code: 75, Error: lockedMessage, Isle: res.Header.Get("X-Broker-Isle")}))
		case http.StatusForbidden:
			if res.Header.Get("X-Broker-Error") == appTooBroad {
				fmt.Fprintln(os.Stderr, appTooBroad)
			} else {
				fmt.Fprintln(os.Stderr, gitCredentialNotGranted)
			}
		case http.StatusBadGateway:
			if msg := res.Header.Get("X-Broker-Error"); appMintMessage(msg) {
				fmt.Fprintln(os.Stderr, msg)
			}
		}
		return deny()
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, gitCredentialLimit+1))
	defer clear(data)
	if err != nil || len(data) > gitCredentialLimit || !(bytes.HasPrefix(data, []byte("username="+githubGitUser+"\npassword=")) ||
		bytes.HasPrefix(data, []byte("username="+bitbucketGitUser+"\npassword="))) {
		return deny()
	}
	if _, err = os.Stdout.Write(data); err != nil {
		return 74
	}
	return 0
}

func gitTarget(input string) (host, repo, user string) {
	attributes := map[string]string{}
	for _, line := range strings.Split(input, "\n") {
		if line == "" {
			break
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return "", "", ""
		}
		switch key {
		case "host", "protocol", "path", "username":
			if _, dup := attributes[key]; dup {
				return "", "", ""
			}
			attributes[key] = value
		}
	}
	if attributes["protocol"] != "https" {
		return "", "", ""
	}
	host = strings.TrimSuffix(strings.ToLower(attributes["host"]), ":443")
	path := strings.TrimRight(attributes["path"], "/")
	return host, repositoryPath(host, strings.TrimSuffix(path, "/info/lfs")), attributes["username"]
}

// Decode only unreserved characters at a URL boundary. Git has already
// decoded the credential protocol's path, so it goes straight to repositoryPath.
func escapedRepositoryPath(host, path string) string {
	if strings.Contains(path, "%") {
		var decoded strings.Builder
		for i := 0; i < len(path); i++ {
			c := path[i]
			if c == '%' {
				if i+2 >= len(path) {
					return ""
				}
				part, err := url.PathUnescape(path[i : i+3])
				if err != nil {
					return ""
				}
				c = part[0]
				if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' ||
					strings.ContainsRune("-._~", rune(c))) {
					return "" // An encoded separator must not become a boundary.
				}
				i += 2
			}
			decoded.WriteByte(c)
		}
		path = decoded.String()
	}
	return repositoryPath(host, path)
}

// Keep case for callers that display the target. Provider grants compare folded.
func repositoryPath(host, path string) string {
	path = strings.TrimRight(path, "/")
	if len(path) >= 4 && strings.EqualFold(path[len(path)-4:], ".git") {
		path = path[:len(path)-4]
	}
	if host == "github.com" && validTarget(path) || host == "bitbucket.org" && bbRepo.MatchString(path) {
		return path
	}
	return ""
}

func (b *broker) serveGitCredential(w http.ResponseWriter, h *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/plain")
	limit := int64(32768)
	if h.URL.Query().Get("erase") == "1" {
		limit = gitCredentialLimit
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, h.Body, limit))
	defer clear(data)
	if err != nil {
		w.WriteHeader(400)
		return
	}
	host, repo, user := gitTarget(string(data))
	b.mu.Lock()
	b.expire()
	cfg := b.operationRoutes()
	if set := h.URL.Query().Get("set"); set != "" && set != appDefault {
		b.mu.Unlock()
		w.WriteHeader(http.StatusForbidden)
		return
	}
	app := h.URL.Query().Get("app")
	if app == "" && host == "github.com" {
		app = cfg.appForRepo(repo)
	}
	erase := h.URL.Query().Get("erase") == "1"
	if app != "" || erase {
		defer b.mu.Unlock()
		r := cfg.GitHubApps[app]
		allowed := r != nil && host == "github.com" && r.permits(repo) && (user == "" || user == githubGitUser)
		if erase {
			if s := b.apps[app]; allowed && s != nil && s.cached != nil && gitPassword(string(data)) == s.cached.value {
				s.cached = nil // retain the issued token for revocation at isle end
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if !allowed {
			w.WriteHeader(403)
			return
		}
		token, _, result := b.appIssue(h.Context(), cfg, app, appDefault)
		switch result.Code {
		case 0:
			fmt.Fprintf(w, "username=%s\npassword=%s\n\n", githubGitUser, token.value)
		case 75:
			w.Header().Set("X-Broker-Code", "75")
			w.Header().Set("X-Broker-Isle", result.Isle)
			w.Header().Set("X-Broker-Operation", result.Operation)
			w.WriteHeader(http.StatusLocked)
		default:
			w.Header().Set("X-Broker-Error", result.Error)
			w.Header().Set("X-Broker-Code", fmt.Sprint(result.Code))
			if result.Code == 69 {
				w.WriteHeader(http.StatusBadGateway)
			} else {
				w.WriteHeader(http.StatusForbidden)
			}
		}
		return
	}
	var credential, username string
	var bb *bitbucketGitRoute
	switch host {
	case "github.com":
		name, login := cfg.gitIdentity(repo, gitCredential)
		if user == "" || user == githubGitUser || strings.EqualFold(user, login) {
			credential, username = name, githubGitUser
		}
	case "bitbucket.org":
		if r := cfg.BitbucketGit; r != nil && r.permits(repo) && (user == "" || user == bitbucketGitUser) {
			bb, credential, username = r, r.Credential, bitbucketGitUser
		}
	}
	if credential == "" {
		b.mu.Unlock()
		w.WriteHeader(403)
		return
	}
	_, token := b.credential(credential)
	locked := cfg.locked(credential, "git-credential", lockedMessage)
	b.mu.Unlock()
	if token == "" {
		w.Header().Set("X-Broker-Code", "75")
		w.Header().Set("X-Broker-Isle", locked.Isle)
		w.Header().Set("X-Broker-Operation", locked.Operation)
		w.WriteHeader(http.StatusLocked)
		return
	}
	if bb != nil {
		token, err = bb.token(token)
	}
	if err != nil || len(token) > 32000 || strings.ContainsAny(token, "\x00\r\n") {
		w.WriteHeader(403)
		return
	}
	fmt.Fprintf(w, "username=%s\npassword=%s\n\n", username, token)
}

func gitPassword(input string) string {
	var password string
	for line := range strings.SplitSeq(input, "\n") {
		if line == "" {
			break
		}
		if value, ok := strings.CutPrefix(line, "password="); ok {
			if password != "" {
				return ""
			}
			password = value
		}
	}
	return password
}

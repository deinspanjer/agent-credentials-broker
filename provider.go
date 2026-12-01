package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
)

// The daemon's view of a configuration that passed the check. Its methods
// select routes; the rules live in internal/config.
type config brokerconfig.Config

// Purpose identifies the consumer and its identity, not the set of repositories
// it can reach. Editing a grant does not repurpose a token.
func (c config) credentialPurposes(home string) map[string]string {
	list := map[string][]string{}
	add := func(name string, parts ...string) { list[name] = append(list[name], strings.Join(parts, "\x00")) }
	(*brokerconfig.Config)(&c).TokenAccounts(func(name string, a brokerconfig.ProviderAccount) { add(name, a.Provider, a.Account) })
	if c.BitbucketRead != nil {
		add(c.BitbucketRead.Credential, "bitbucket-read", c.BitbucketRead.Format)
	}
	if c.BitbucketGit != nil {
		add(c.BitbucketGit.Credential, "bitbucket-git", c.BitbucketGit.Format)
	}
	for _, r := range c.GitHubIdentities {
		if r.UpstreamCredential != "" {
			add(r.UpstreamCredential, "upstream", strings.ToLower(r.Login))
			if r.GistGitCredential {
				add(r.UpstreamCredential, "upstream-gist-git")
			}
		}
	}
	for name, path := range c.signingKeys(home) {
		add(name, "signer", path)
	}
	for _, app := range c.GitHubApps {
		add(app.Credential, "app", strconv.Itoa(app.AppID), strconv.Itoa(app.Installation), app.ClientID)
	}
	out := make(map[string]string, len(list))
	for name, purposes := range list {
		slices.Sort(purposes)
		out[name] = strings.Join(slices.Compact(purposes), "\x01")
	}
	return out
}

// loadConfig reads config.json under the broker's rules and constructs its
// isles. A file that fails returns a configInvalid with every failure.
func loadConfig(path string, constructors map[string]storeConstructor) (storeConfig, error) {
	read := brokerconfig.Read(path)
	switch {
	case !read.Exists:
		return storeConfig{}, configInvalid{missing: true}
	case len(read.Failures) > 0:
		return storeConfig{}, configInvalid{failures: read.Failures}
	}
	return configureIsles(read.Config, constructors)
}

// configInvalid is a config.json that the daemon cannot use: every failure
// of the check, or none when no file exists.
type configInvalid struct {
	failures []brokerconfig.Failure
	missing  bool
}

func (e configInvalid) Error() string { return configMessage(e) }

// configFailures returns every failure of a configuration error, the open
// failure for a missing file, and whether the file is missing.
func configFailures(err error) ([]brokerconfig.Failure, bool) {
	var invalid configInvalid
	var f brokerconfig.Failure
	switch {
	case errors.As(err, &invalid) && invalid.missing:
		return []brokerconfig.Failure{brokerconfig.OpenFailure()}, true
	case errors.As(err, &invalid) && len(invalid.failures) > 0:
		return invalid.failures, false
	case errors.As(err, &f):
		return []brokerconfig.Failure{f}, false
	}
	return []brokerconfig.Failure{brokerconfig.InvalidFailure()}, false
}

// configMessage is the fixed text of a configuration failure: the first one.
func configMessage(err error) string {
	failures, _ := configFailures(err)
	return failures[0].Text
}

func (c config) signingKeys(home string) map[string]string {
	return (*brokerconfig.Config)(&c).SigningKeys(home)
}

// Identity is the first consumer. Its URL, method, and output are fixed.
var identity = githubIdentity(&http.Client{}, "https://api.github.com")

// The identity check's fixed failures. The configuration app tells them apart.
const (
	identityRejected   = "GitHub rejected the identity check: "
	identityMismatch   = "GitHub did not confirm the expected account"
	identityUnreadable = "GitHub sent an identity reply that the broker cannot read"
)

// githubIdentity checks that token belongs to expectedLogin with GET
// BASE/user. It returns the token's expiry in UTC from GitHub's
// github-authentication-token-expiration header, or "" when the reply has
// none or one that it cannot read.
func githubIdentity(client *http.Client, base string) func(context.Context, string, string) (string, error) {
	return func(ctx context.Context, token, expectedLogin string) (string, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/user", nil)
		if err != nil {
			return "", errors.New("cannot construct GitHub identity request")
		}
		req.Header.Set("Authorization", "Bearer "+token)
		c := *client
		c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		resp, err := c.Do(req)
		if err != nil {
			return "", errors.New("GitHub identity request did not complete")
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return "", errors.New(identityRejected + http.StatusText(resp.StatusCode))
		}
		var result struct{ Login string }
		if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result) != nil {
			return "", errors.New(identityUnreadable)
		}
		if !strings.EqualFold(result.Login, expectedLogin) {
			return "", errors.New(identityMismatch)
		}
		return tokenExpiry(resp.Header.Get("github-authentication-token-expiration")), nil
	}
}

// tokenExpiry reads GitHub's expiry header, such as
// "2026-12-31 00:00:00 UTC" or "2026-12-31 00:00:00 -0800", as RFC 3339 UTC.
func tokenExpiry(header string) string {
	for _, layout := range []string{"2006-01-02 15:04:05 MST", "2006-01-02 15:04:05 -0700"} {
		if t, err := time.Parse(layout, header); err == nil && (layout != "2006-01-02 15:04:05 MST" || t.Location() == time.UTC) {
			return t.UTC().Format(time.RFC3339)
		}
	}
	return ""
}

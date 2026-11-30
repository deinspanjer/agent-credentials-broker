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
// isles. A file that fails returns its first failure.
func loadConfig(path string, constructors map[string]storeConstructor) (storeConfig, error) {
	read := brokerconfig.Read(path)
	switch {
	case !read.Exists:
		return storeConfig{}, brokerconfig.OpenFailure()
	case len(read.Failures) > 0:
		return storeConfig{}, read.Failures[0]
	}
	return configureIsles(read.Config, constructors)
}

// configMessage is the fixed text of a configuration failure.
func configMessage(err error) string {
	var f brokerconfig.Failure
	if !errors.As(err, &f) {
		f = brokerconfig.InvalidFailure()
	}
	return f.Text
}

func (c config) signingKeys(home string) map[string]string {
	return (*brokerconfig.Config)(&c).SigningKeys(home)
}

// Identity is the first consumer. Its URL, method, and output are fixed.
func identity(ctx context.Context, token, expectedLogin string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/user", nil)
	if err != nil {
		return errors.New("cannot construct GitHub identity request")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("GitHub identity request did not complete")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New("GitHub rejected the identity check: " + http.StatusText(resp.StatusCode))
	}
	var result struct{ Login string }
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result) != nil || !strings.EqualFold(result.Login, expectedLogin) {
		return errors.New("GitHub did not confirm the expected account")
	}
	return nil
}

package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
)

type bitbucketRoute struct {
	Credential string `json:"credential"`
	Email      string `json:"email"`
	Repository string `json:"repository"`
	Format     string `json:"format,omitempty"`
}

type bitbucketGitRoute struct {
	Credential   string             `json:"credential"`
	Repositories []string           `json:"repositories"`
	Format       bitbucketGitFormat `json:"format,omitempty"`
	Email        bitbucketGitEmail  `json:"email,omitempty"`
	signingRoute
}

type bitbucketGitFormat string

const invalidBitbucketGit = configDiagnostic("bitbucketGit needs a mapped credential, workspace grants and an email for openchamber-basic")

func (format *bitbucketGitFormat) UnmarshalJSON(data []byte) error {
	var value string
	if json.Unmarshal(data, &value) != nil || value != "openchamber-basic" {
		return invalidBitbucketGit
	}
	*format = bitbucketGitFormat(value)
	return nil
}

type bitbucketGitEmail string

func (email *bitbucketGitEmail) UnmarshalJSON(data []byte) error {
	var value string
	if json.Unmarshal(data, &value) != nil || !validBitbucketEmail(value) {
		return invalidBitbucketGit
	}
	*email = bitbucketGitEmail(value)
	return nil
}

var bbRepo = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*/[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

func (r bitbucketGitRoute) valid(fields map[string]string) bool {
	if fields[r.Credential] == "" || len(r.Repositories) == 0 {
		return false
	}
	if r.Format != "" && r.Email == "" {
		return false
	}
	for _, grant := range r.Repositories {
		// Match a wildcard only in the final component of a valid slug.
		if workspace, wildcard := strings.CutSuffix(grant, "/*"); wildcard {
			grant = workspace + "/repo"
		}
		if !bbRepo.MatchString(grant) {
			return false
		}
	}
	return true
}

func (r bitbucketGitRoute) permits(repo string) bool {
	workspace, _, _ := strings.Cut(repo, "/")
	return bbRepo.MatchString(repo) && matchesRepo(repo, workspace, r.Repositories, true)
}

func (r bitbucketGitRoute) token(value string) (string, error) {
	return bitbucketToken(string(r.Format), string(r.Email), value)
}

func validBitbucketEmail(email string) bool {
	a, err := mail.ParseAddress(email)
	return err == nil && a.Address == email
}

func (r bitbucketRoute) valid(fields map[string]string) bool {
	return validBitbucketEmail(r.Email) && fields[r.Credential] != "" && bbRepo.MatchString(r.Repository) && (r.Format == "" || r.Format == "openchamber-basic")
}

func bitbucketRequest(ctx context.Context, r bitbucketRoute, token string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.bitbucket.org/2.0/repositories/"+r.Repository+"?fields=full_name,is_private", nil)
	if err != nil {
		return nil, errors.New("invalid Bitbucket repository request")
	}
	secret, err := bitbucketToken(r.Format, r.Email, token)
	if err != nil {
		return nil, err
	}
	if r.Format == "openchamber-basic" {
		req.Header.Set("Authorization", "Basic "+token)
	} else {
		req.SetBasicAuth(r.Email, secret)
	}
	return req, nil
}

func bitbucketToken(format, expectedEmail, token string) (string, error) {
	switch format {
	case "":
		return token, nil
	case "openchamber-basic":
		if strings.ContainsAny(token, "\r\n") {
			return "", errors.New("invalid stored Bitbucket Basic credential")
		}
		raw, err := base64.StdEncoding.Strict().DecodeString(token)
		defer clear(raw)
		if err != nil {
			return "", errors.New("invalid stored Bitbucket Basic credential")
		}
		email, secret, ok := strings.Cut(string(raw), ":")
		if !ok || secret == "" || strings.ContainsAny(secret, "\r\n\x00") {
			return "", errors.New("invalid stored Bitbucket Basic credential")
		}
		if !strings.EqualFold(email, expectedEmail) {
			return "", errors.New("stored Bitbucket account differs from configured email")
		}
		return secret, nil
	default:
		return "", errors.New("unknown Bitbucket credential format")
	}
}

func readBitbucket(ctx context.Context, r bitbucketRoute, token string) error {
	req, err := bitbucketRequest(ctx, r, token)
	if err != nil {
		return err
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("Bitbucket request did not complete")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New("Bitbucket repository read failed: " + http.StatusText(resp.StatusCode))
	}
	var record struct {
		Name    string `json:"full_name"`
		Private bool   `json:"is_private"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 16384)).Decode(&record) != nil || !record.Private || !strings.EqualFold(record.Name, r.Repository) {
		return errors.New("Bitbucket did not confirm the configured private repository")
	}
	return nil
}

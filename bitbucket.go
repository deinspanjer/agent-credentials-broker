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
	Credential   string   `json:"credential"`
	Repositories []string `json:"repositories"`
	Format       string   `json:"format,omitempty"`
	Email        string   `json:"email,omitempty"`
	signingRoute
}

var bbRepo = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*/[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

func (r bitbucketGitRoute) permits(repo string) bool {
	workspace, _, _ := strings.Cut(repo, "/")
	return bbRepo.MatchString(repo) && matchesRepo(repo, workspace, r.Repositories, true)
}

func (r bitbucketGitRoute) token(value string) (string, error) {
	return bitbucketToken(r.Format, r.Email, value)
}

func validBitbucketEmail(email string) bool {
	a, err := mail.ParseAddress(email)
	return err == nil && a.Address == email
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

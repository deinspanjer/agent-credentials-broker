package main

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
)

const appKeyFailure = "GitHub App key must be one unencrypted RSA private key of at least 2048 bits in PKCS#1 or PKCS#8 PEM."
const appJWTRejected = "GitHub rejected the App's JWT; check appId, clientId, the key, and the Mac's clock."
const appInstallMissing = "GitHub did not find the App installation."
const appScopeRefused = "GitHub refused the requested repositories or permissions."
const appMintFailed = "GitHub did not issue an installation token."
const appTooBroad = "GitHub issued a token broader than the request; the broker requested revocation."

const appDefault = "default"

func appMintMessage(s string) bool {
	switch s {
	case appJWTRejected, appInstallMissing, appScopeRefused, appMintFailed:
		return true
	}
	return false
}

func parseAppKey(value string) *rsa.PrivateKey {
	data := []byte(strings.TrimSpace(value))
	defer clear(data)
	// pem.Decode can skip data before a block. Require the first line to
	// open the only block, including when an earlier block is malformed.
	header, _, _ := bytes.Cut(data, []byte("\n"))
	switch string(bytes.TrimSuffix(header, []byte("\r"))) {
	case "-----BEGIN RSA PRIVATE KEY-----", "-----BEGIN PRIVATE KEY-----":
	default:
		return nil
	}
	if bytes.Count(data, []byte("-----BEGIN ")) != 1 {
		return nil
	}
	p, rest := pem.Decode(data)
	if p == nil {
		return nil
	}
	defer clear(p.Bytes)
	if len(p.Headers) != 0 || len(rest) != 0 {
		return nil
	}
	var key *rsa.PrivateKey
	var err error
	switch p.Type {
	case "RSA PRIVATE KEY":
		key, err = x509.ParsePKCS1PrivateKey(p.Bytes)
	case "PRIVATE KEY":
		var k any
		k, err = x509.ParsePKCS8PrivateKey(p.Bytes)
		key, _ = k.(*rsa.PrivateKey)
	}
	if err != nil || key == nil || key.N.BitLen() < 2048 || key.Validate() != nil {
		return nil
	}
	return key
}

func appJWT(a *brokerconfig.AppRoute, key *rsa.PrivateKey, now time.Time) (string, error) {
	issuer := a.ClientID
	if issuer == "" {
		issuer = strconv.Itoa(a.AppID)
	}
	claims, _ := json.Marshal(struct {
		Issuer string `json:"iss"`
		Issued int64  `json:"iat"`
		Expiry int64  `json:"exp"`
	}{issuer, now.Add(-time.Minute).Unix(), now.Add(9 * time.Minute).Unix()})
	encode := base64.RawURLEncoding.EncodeToString
	message := encode([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + encode(claims)
	digest := sha256.Sum256([]byte(message))
	sig, err := rsa.SignPKCS1v15(nil, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return message + "." + encode(sig), nil
}

type appAPI struct {
	base   string
	client *http.Client
}

var appTransport = func() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DisableKeepAlives = true // never replay a request on a stale connection
	return t
}()

func (api appAPI) request(ctx context.Context, method, path, secret string, body []byte) (*http.Response, error) {
	base := api.base
	if base == "" {
		base = "https://api.github.com"
	}
	client := http.Client{Transport: appTransport}
	if api.client != nil {
		client = *api.client
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(ctx, method, base+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.GetBody = nil
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2026-03-10")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return client.Do(req)
}

type appToken struct {
	value   string
	expires time.Time
	set     string
}

func validAppToken(token string) bool {
	return token != "" && strings.IndexFunc(token, unicode.IsControl) < 0
}

func (api appAPI) mint(a *brokerconfig.AppRoute, set string, key *rsa.PrivateKey, now func() time.Time) (appToken, reply) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	started := now()
	jwt, err := appJWT(a, key, started)
	if err != nil {
		return appToken{}, failure(69, appMintFailed)
	}
	names := make([]string, 0, len(a.Repositories))
	for _, repository := range a.Repositories {
		_, repo, _ := strings.Cut(repository, "/")
		names = append(names, repo)
	}
	body, _ := json.Marshal(struct {
		Repositories []string          `json:"repositories"`
		Permissions  map[string]string `json:"permissions"`
	}{names, a.Permissions[set]})
	resp, err := api.request(ctx, "POST", "/app/installations/"+strconv.Itoa(a.Installation)+"/access_tokens", jwt, body)
	if err != nil {
		return appToken{}, failure(69, appMintFailed)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 201:
	case 401:
		return appToken{}, failure(69, appJWTRejected)
	case 404:
		return appToken{}, failure(69, appInstallMissing)
	case 403, 422:
		return appToken{}, failure(69, appScopeRefused)
	default:
		return appToken{}, failure(69, appMintFailed)
	}
	var envelope struct {
		Token string `json:"token"`
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	defer clear(raw)
	if err != nil || len(raw) > 1<<20 || json.Unmarshal(raw, &envelope) != nil {
		return appToken{}, failure(69, appMintFailed)
	}
	// Never serialize a reflected JWT to Git or to an installation revocation.
	if !validAppToken(envelope.Token) || envelope.Token == jwt {
		return appToken{}, failure(77, appTooBroad)
	}
	var answer struct {
		Expires      time.Time         `json:"expires_at"`
		Permissions  map[string]string `json:"permissions"`
		Selection    string            `json:"repository_selection"`
		Repositories []struct {
			FullName string `json:"full_name"`
		} `json:"repositories"`
	}
	parseErr := json.Unmarshal(raw, &answer)
	t := appToken{envelope.Token, answer.Expires, set}
	valid := parseErr == nil && answer.Selection == "selected" && len(answer.Repositories) != 0 && answer.Permissions != nil &&
		t.expires.After(now()) && !t.expires.After(started.Add(61*time.Minute))
	for k, v := range answer.Permissions {
		level := permissionLevel(v)
		valid = valid && level != 0 && level <= permissionLevel(a.Permissions[set][k])
	}
	for _, repo := range answer.Repositories {
		valid = valid && a.Permits(repo.FullName)
	}
	if !valid {
		return t, failure(77, appTooBroad)
	}
	return t, reply{}
}

func (api appAPI) revoke(t appToken) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	resp, err := api.request(ctx, "DELETE", "/installation/token", t.value, nil)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == 204 || resp.StatusCode == 401
}

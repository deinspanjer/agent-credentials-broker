package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"maps"
	"runtime"
	"slices"
	"strings"
	"unicode"

	op "github.com/1password/onepassword-sdk-go"
)

const (
	opReadFailed      storeFailure = "1Password could not read this isle."
	opDesktopDenied   storeFailure = "The 1Password desktop app did not approve. Check its prompt and that Integrate with 1Password SDKs is on."
	opTokenRejected   storeFailure = "1Password did not accept the service account token."
	opReferenceFailed storeFailure = "A 1Password reference in this isle matched no field, more than one, or an empty value."
	opRateLimited     storeFailure = "1Password is limiting requests. Try again later."
	opTokenForm       storeFailure = "Paste a 1Password service account token."
)

type onePasswordClient interface {
	desktop(ctx context.Context, account string, refs []string) (map[string]string, error)
	token(ctx context.Context, token []byte, refs []string) (map[string]string, error)
}

type onePasswordIsle struct {
	account        string
	serviceAccount bool
	fields         map[string]string
	client         onePasswordClient
}

func newOnePasswordIsle(_ string, raw json.RawMessage) (isle, error) {
	var settings struct {
		Account        json.RawMessage   `json:"account"`
		ServiceAccount json.RawMessage   `json:"serviceAccount"`
		Fields         map[string]string `json:"fields"`
	}
	if err := decodeStoreSettings(raw, &settings); err != nil {
		return nil, err
	}
	s := onePasswordIsle{fields: settings.Fields, client: onePasswordSDK{}}
	if settings.Account != nil && (json.Unmarshal(settings.Account, &s.account) != nil || strings.TrimSpace(s.account) == "") {
		return nil, configDiagnostic("1Password account must be a non-empty string")
	}
	if settings.ServiceAccount != nil &&
		(!bytes.Equal(settings.ServiceAccount, []byte("true")) && !bytes.Equal(settings.ServiceAccount, []byte("false"))) {
		return nil, configDiagnostic("1Password serviceAccount must be a boolean")
	}
	s.serviceAccount = bytes.Equal(settings.ServiceAccount, []byte("true"))
	if s.account == "" && !s.serviceAccount {
		return nil, configDiagnostic("1Password needs an account or serviceAccount enabled")
	}
	if len(s.fields) == 0 {
		return nil, configDiagnostic("1Password needs at least one reference mapping")
	}
	for name, ref := range s.fields {
		if strings.TrimSpace(name) == "" || !validOnePasswordReference(ref) {
			return nil, configDiagnostic("invalid 1Password field mapping")
		}
	}
	return s, nil
}

func validOnePasswordReference(ref string) bool {
	path, ok := strings.CutPrefix(ref, "op://")
	if !ok || strings.ContainsAny(path, "?#") || strings.ContainsFunc(path, unicode.IsControl) {
		return false
	}
	parts := strings.Split(path, "/")
	return (len(parts) == 3 || len(parts) == 4) && !slices.Contains(parts, "")
}

func (s onePasswordIsle) names() []string { return slices.Sorted(maps.Keys(s.fields)) }

func (s onePasswordIsle) locator(name, _ string) storeLocator {
	return storeLocator{"onepassword", "", s.fields[name]}
}

func (s onePasswordIsle) methods() []unlockMethod {
	var methods []unlockMethod
	if s.account != "" {
		methods = append(methods, unlockMethod{ID: "desktop", Label: "1Password", Failure: string(opReadFailed)})
	}
	if s.serviceAccount {
		methods = append(methods, unlockMethod{ID: "token", Label: "service account token", Input: true,
			Prompt: "1Password service account token", Failure: string(opReadFailed)})
	}
	return methods
}

func validOnePasswordToken(token []byte) bool {
	return len(token) > len("ops_") && bytes.HasPrefix(token, []byte("ops_")) && bytes.IndexFunc(token, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\ufeff'
	}) < 0
}

func (s onePasswordIsle) load(ctx context.Context, method string, input []byte, _ toolPaths) (map[string]string, error) {
	names := s.names()
	refs := make([]string, 0, len(names))
	for _, name := range names {
		refs = append(refs, s.fields[name])
	}
	var resolved map[string]string
	var err error
	if method == "desktop" {
		resolved, err = s.client.desktop(ctx, s.account, refs)
	} else {
		input = bytes.TrimFunc(input, func(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' })
		if !validOnePasswordToken(input) {
			return nil, opTokenForm
		}
		resolved, err = s.client.token(ctx, input, refs)
	}
	defer clear(resolved)
	if err != nil {
		return nil, err
	}
	for _, ref := range refs {
		if resolved[ref] == "" {
			return nil, opReferenceFailed
		}
		if len(input) != 0 && bytes.Equal(input, []byte(resolved[ref])) {
			return nil, opReadFailed // The submitted authentication token is never a lease value.
		}
	}
	values := make(map[string]string, len(names))
	for i, name := range names {
		values[name] = resolved[refs[i]]
	}
	return values, nil
}

//go:embed package.json
var packageManifest []byte

var packageVersion = func() string {
	var metadata struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(packageManifest, &metadata) != nil || metadata.Version == "" {
		panic("broker package version is missing")
	}
	return metadata.Version
}()

type onePasswordSDK struct{}

func (onePasswordSDK) desktop(ctx context.Context, account string, refs []string) (map[string]string, error) {
	return onePasswordResolve(ctx, true, op.WithDesktopAppIntegration(account), refs)
}

func onePasswordResolve(ctx context.Context, desktop bool, option op.ClientOption, refs []string) (map[string]string, error) {
	client, err := op.NewClient(ctx, op.WithIntegrationInfo("Agent Credentials Broker", packageVersion), option)
	if err != nil {
		return nil, onePasswordSDKFailure(err, desktop, true)
	}
	response, err := client.Secrets().ResolveAll(ctx, refs)
	runtime.KeepAlive(client)
	if err != nil {
		return nil, onePasswordSDKFailure(err, desktop, false)
	}
	return onePasswordResolvedValues(refs, response)
}

func onePasswordSDKFailure(err error, desktop, initializing bool) storeFailure {
	var rate *op.RateLimitExceededError
	var session *op.DesktopSessionExpiredError
	switch {
	case errors.As(err, &rate):
		return opRateLimited
	case errors.As(err, &session):
		if desktop {
			return opDesktopDenied
		}
		return opReadFailed
	case !desktop && initializing:
		return opTokenRejected
	case desktop:
		return opDesktopDenied // No per-reference result was available.
	default:
		return opReadFailed
	}
}

func onePasswordReferenceFailure(kind op.ResolveReferenceErrorTypes) storeFailure {
	switch kind {
	case op.ResolveReferenceErrorTypeVariantParsing, op.ResolveReferenceErrorTypeVariantFieldNotFound,
		op.ResolveReferenceErrorTypeVariantVaultNotFound, op.ResolveReferenceErrorTypeVariantTooManyVaults,
		op.ResolveReferenceErrorTypeVariantItemNotFound, op.ResolveReferenceErrorTypeVariantTooManyItems,
		op.ResolveReferenceErrorTypeVariantTooManyMatchingFields, op.ResolveReferenceErrorTypeVariantNoMatchingSections:
		return opReferenceFailed
	default:
		return opReadFailed
	}
}

func onePasswordResolvedValues(refs []string, response op.ResolveAllResponse) (map[string]string, error) {
	values := make(map[string]string, len(refs))
	for _, ref := range refs {
		result := response.IndividualResponses[ref]
		if result.Error != nil {
			clear(values)
			return nil, onePasswordReferenceFailure(result.Error.Type)
		}
		if result.Content == nil || result.Content.Secret == "" {
			clear(values)
			return nil, opReferenceFailed
		}
		values[ref] = result.Content.Secret
	}
	return values, nil
}

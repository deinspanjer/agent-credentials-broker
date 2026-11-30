package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	op "github.com/1password/onepassword-sdk-go"

	"github.com/deinspanjer/agent-credentials-broker/internal/items"
)

const onePasswordFixture = "testdata/onepassword/config.json"
const onePasswordPersonal = "onepassword/personal"
const fixtureDesktopAccount = "Fixture Account"
const fixtureToken = "ops_fixture-auth-not-a-secret"
const otherProviderText = "untrusted provider payload fixture"

var fixtureRefs = []string{
	"op://abcdefghijklmnopqrstuvwxya/abcdefghijklmnopqrstuvwxyb/abcdefghijklmnopqrstuvwxyc/abcdefghijklmnopqrstuvwxyd",
	"op://Fixture Private/Fixture Item/Signing/passphrase ",
	"op://Fixture Vault/Fixture Item/classic",
}

type onePasswordRead struct {
	method, auth string
	refs         []string
}

type stubOnePassword struct {
	reads     []onePasswordRead
	wantToken string
	values    map[string]string
	err       error
	tokenView []byte
}

func (s *stubOnePassword) desktop(_ context.Context, account string, refs []string) (map[string]string, error) {
	s.reads = append(s.reads, onePasswordRead{"desktop", account, slices.Clone(refs)})
	return maps.Clone(s.values), s.err
}

func (s *stubOnePassword) token(_ context.Context, token []byte, refs []string) (map[string]string, error) {
	s.reads = append(s.reads, onePasswordRead{"token", string(token), slices.Clone(refs)})
	s.tokenView = token
	if s.wantToken != "" && string(token) != s.wantToken {
		return nil, errors.New("fixture did not receive the expected token bytes")
	}
	return maps.Clone(s.values), s.err
}

func testOnePasswordConfig(t *testing.T, settings string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	data := `{"stores":{"onepassword":{"isles":{"personal":` + settings + `}}}}`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOnePasswordSettingsAndMethodOrder(t *testing.T) {
	for _, tc := range []struct {
		name, settings string
		methods        []string
	}{
		{"desktop", `"account":"Fixture Account",`, []string{"desktop"}},
		{"token", `"serviceAccount":true,`, []string{"token"}},
		{"both", `"account":"Fixture Account","serviceAccount":true,`, []string{"desktop", "token"}},
		{"desktop with token off", `"account":"Fixture Account","serviceAccount":false,`, []string{"desktop"}},
		{"none", "", nil},
		{"disabled only", `"serviceAccount":false,`, nil},
		{"empty desktop account", `"account":" ","serviceAccount":true,`, nil},
		{"null desktop account", `"account":null,"serviceAccount":true,`, nil},
		{"nonboolean token", `"account":"Fixture Account","serviceAccount":"fixture-token",`, nil},
		{"null token", `"account":"Fixture Account","serviceAccount":null,`, nil},
		{"unknown setting", `"account":"Fixture Account","unknown":true,`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := testOnePasswordConfig(t, `{`+tc.settings+`"fields":{"daily":"op://Vault/Item/Section/Field"}}`)
			load := func() (storeConfig, error) { return loadConfig(path, storeTypes) }
			_, err := load()
			b := broker{now: time.Now, loadStores: load}
			status := b.handle(t.Context(), request{Action: "status"})
			if status.Methods == nil || (err == nil) != (tc.methods != nil) {
				t.Fatal("configuration validation and method availability diverged")
			}
			var got []string
			for _, m := range *status.Methods {
				got = append(got, m.ID)
				if m.Isle != onePasswordPersonal ||
					m.ID == "desktop" && (m.Input || m.Label != "1Password" || m.Prompt != "") ||
					m.ID == "token" && (!m.Input || m.Label != "service account token" || m.Prompt != "1Password service account token") {
					t.Fatal("wrong method presentation", m)
				}
			}
			if !slices.Equal(got, tc.methods) {
				t.Fatalf("methods %v, want %v", got, tc.methods)
			}
		})
	}
}

func TestInvalidOnePasswordReferenceOffersNoMethods(t *testing.T) {
	for _, ref := range []string{
		"https://Vault/Item/Field", "op://Vault/Field", "op://Vault/Item/Section/Field/extra",
		"op://Vault//Field", "op://Vault/Item/", "op://Vault/Item/Field?attribute=otp",
		"op://Vault/Item/Field#extra", "op://Vault/Item/Fi\neld", "op://Vault/Item/Field\u0085",
	} {
		t.Run(fmt.Sprintf("%q", ref), func(t *testing.T) {
			path := testOnePasswordConfig(t, fmt.Sprintf(`{"account":"Fixture Account","fields":{"daily":%q}}`, ref))
			load := func() (storeConfig, error) { return loadConfig(path, storeTypes) }
			_, err := load()
			b := broker{now: time.Now, loadStores: load}
			status := b.handle(t.Context(), request{Action: "status"})
			if err == nil || status.Methods == nil || len(*status.Methods) != 0 {
				t.Fatal("invalid reference offered a method")
			}
		})
	}
}

func newOnePasswordFixtureBroker(t *testing.T, stub *stubOnePassword, now func() time.Time) *broker {
	t.Helper()
	constructors := maps.Clone(storeTypes)
	constructors["onepassword"] = func(name string, raw json.RawMessage) (isle, error) {
		got, err := newOnePasswordIsle(name, raw)
		if err != nil {
			return nil, err
		}
		s := got.(onePasswordIsle)
		s.client = stub
		return s, nil
	}
	constructors["keeper"] = func(name string, raw json.RawMessage) (isle, error) {
		got, err := newKeeperIsle(name, raw)
		if err != nil {
			return nil, err
		}
		k := got.(keeperIsle)
		k.read = func(context.Context, keeperInput) (map[string]string, error) {
			return map[string]string{"work.bitbucket": "fixture-work"}, nil
		}
		return k, nil
	}
	input, err := newInputOpener()
	if err != nil {
		t.Fatal(err)
	}
	b := &broker{now: now, input: input, loadStores: func() (storeConfig, error) {
		cfg, err := loadConfig(onePasswordFixture, constructors)
		if err == nil {
			cfg.Tools = map[string]string{"keeper": "/usr/bin/true"}
		}
		return cfg, err
	}}
	t.Cleanup(func() { b.handle(context.Background(), request{Action: "lock"}) })
	return b
}

func fixtureOnePasswordValues() map[string]string {
	return map[string]string{fixtureRefs[0]: "fixture-daily", fixtureRefs[1]: "fixture-signing", fixtureRefs[2]: "fixture-upstream"}
}

func TestOnePasswordAndKeeperUnlockIndependentlyWithVerbatimReferences(t *testing.T) {
	now := time.Now()
	s := &stubOnePassword{values: fixtureOnePasswordValues()}
	s.values["op://Fixture Private/Fixture Item/unmapped attachment"] = "fixture-must-not-enter-lease"
	b := newOnePasswordFixtureBroker(t, s, func() time.Time { return now })
	status := b.handle(t.Context(), request{Action: "status"})
	var offered []string
	for _, m := range *status.Methods {
		offered = append(offered, m.Isle+":"+m.ID)
	}
	if !slices.Equal(offered, []string{"keeper/work:commander", "keeper/work:share", "onepassword/personal:desktop", "onepassword/personal:token"}) {
		t.Fatal("configured isles did not offer their own methods", offered)
	}
	unlockFixture(t, b, selectUnlock("keeper/work", "commander", ""))
	now = now.Add(time.Minute)
	unlockFixture(t, b, selectUnlock(onePasswordPersonal, "desktop", ""))
	if !reflect.DeepEqual(s.reads, []onePasswordRead{{"desktop", fixtureDesktopAccount, fixtureRefs}}) {
		t.Fatal("the desktop call did not receive one verbatim batch")
	}
	want := map[string]string{"personal.daily": "fixture-daily", "personal.signing": "fixture-signing", "personal.upstream": "fixture-upstream"}
	personal := b.active[onePasswordPersonal]
	work := b.active["keeper/work"]
	if !maps.Equal(personal.values, want) || !personal.expires.Equal(now.Add(3*time.Hour)) || !work.expires.Equal(now.Add(defaultLease-time.Minute)) {
		t.Fatal("wrong values or independent deadlines after both unlocks")
	}
	if r := b.routes.GitHubIdentities["fixture-user"]; r.Credential != "personal.daily" || r.UpstreamCredential != "personal.upstream" || r.SigningCredential != "personal.signing" {
		t.Fatal("fixture personal routes were not restored from config")
	}
	now = now.Add(time.Minute)
	for _, fail := range []error{
		onePasswordReferenceFailure(op.ResolveReferenceErrorTypeVariantFieldNotFound),
		onePasswordReferenceFailure(op.ResolveReferenceErrorTypeVariantTooManyItems),
	} {
		s.err = fail
		s.values[fixtureRefs[0]] = "fixture-must-not-replace-existing-daily"
		s.reads = nil
		got := b.handle(t.Context(), selectUnlock(onePasswordPersonal, "desktop", ""))
		if got.Error != string(opReferenceFailed) || !got.UnlockFailure || !reflect.DeepEqual(s.reads, []onePasswordRead{{"desktop", fixtureDesktopAccount, fixtureRefs}}) {
			t.Fatal("failed reference did not stop after the original batch", got)
		}
		if b.active[onePasswordPersonal] != personal || b.active["keeper/work"] != work || !maps.Equal(personal.values, want) ||
			!maps.Equal(work.values, map[string]string{"work.bitbucket": "fixture-work"}) {
			t.Fatal("a failed renewal changed an active isle")
		}
	}
}

// pickItem is the item of the daemon's fixture reference, as the SDK
// lists it to the configuration app.
type pickItem struct{ items.OnePasswordAPI }

func (pickItem) Item(_ context.Context, vault, id string) (op.Item, error) {
	section := "abcdefghijklmnopqrstuvwxyc"
	return op.Item{ID: id, VaultID: vault, Title: "Fixture Item",
		Sections: []op.ItemSection{{ID: section, Title: "Fixture Section"}},
		Fields: []op.ItemField{{ID: "abcdefghijklmnopqrstuvwxyd", Title: "token", SectionID: &section,
			FieldType: op.ItemFieldTypeConcealed, Value: "fixture-daily"}}}, nil
}

func TestAnItemsPickIsAReferenceTheUnlockResolves(t *testing.T) {
	fields, err := items.NewOnePassword(pickItem{}, true).Fields(t.Context(), "abcdefghijklmnopqrstuvwxya", "abcdefghijklmnopqrstuvwxyb")
	if err != nil || len(fields) != 1 {
		t.Fatal(fields, err)
	}
	picked := fields[0].Reference()
	raw, err := os.ReadFile(onePasswordFixture)
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Stores struct {
			Onepassword struct {
				Isles map[string]struct{ Fields map[string]string }
			}
		}
	}
	if err := json.Unmarshal(raw, &cfg); err != nil || cfg.Stores.Onepassword.Isles["personal"].Fields["personal.daily"] != picked {
		t.Fatalf("the pick %q is not the fixture's reference", picked)
	}
	s := &stubOnePassword{values: fixtureOnePasswordValues()}
	b := newOnePasswordFixtureBroker(t, s, time.Now)
	unlockFixture(t, b, selectUnlock(onePasswordPersonal, "desktop", ""))
	if !slices.Contains(s.reads[0].refs, picked) || b.active[onePasswordPersonal].values["personal.daily"] != "fixture-daily" {
		t.Fatal("the unlock did not resolve the picked reference")
	}
}

func TestOnePasswordFailuresNeverUseTheOtherMethod(t *testing.T) {
	for _, tc := range []struct {
		name, method, input string
		err                 error
		empty, sameToken    bool
		want                string
		calls               int
	}{
		{"declined", "desktop", "", opDesktopDenied, false, false, "The 1Password desktop app did not approve. Check its prompt and that Integrate with 1Password SDKs is on.", 1},
		{"revoked", "token", fixtureToken, opTokenRejected, false, false, "1Password did not accept the service account token.", 1},
		{"private vault", "token", fixtureToken, opReferenceFailed, false, false, "A 1Password reference in this isle matched no field, more than one, or an empty value.", 1},
		{"empty field", "desktop", "", nil, true, false, "A 1Password reference in this isle matched no field, more than one, or an empty value.", 1},
		{"rate", "token", fixtureToken, opRateLimited, false, false, "1Password is limiting requests. Try again later.", 1},
		{"unknown", "token", fixtureToken, errors.New(otherProviderText + fixtureToken), false, false, "1Password could not read this isle.", 1},
		{"token as item value", "token", fixtureToken, nil, false, true, "1Password could not read this isle.", 1},
		{"share instead of token", "token", "https://keepersecurity.com/vault/share/#fixture", nil, false, false, "Paste a 1Password service account token.", 0},
		{"inner whitespace", "token", fixtureToken + "\tbad", nil, false, false, "Paste a 1Password service account token.", 0},
		{"inner BOM", "token", fixtureToken + "\ufeffbad", nil, false, false, "Paste a 1Password service account token.", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &stubOnePassword{values: fixtureOnePasswordValues()}
			b := newOnePasswordFixtureBroker(t, s, time.Now)
			unlockFixture(t, b, selectUnlock("keeper/work", "commander", ""))
			unlockFixture(t, b, selectUnlock(onePasswordPersonal, "desktop", ""))
			before := b.handle(t.Context(), request{Action: "status"})
			personal, work := b.active[onePasswordPersonal], b.active["keeper/work"]
			s.err, s.reads = tc.err, nil
			if tc.empty {
				s.values[fixtureRefs[1]] = ""
			}
			if tc.sameToken {
				s.values[fixtureRefs[1]] = tc.input
			}
			var sealed string
			if tc.input != "" {
				sealed = sealFixture(t, b, []byte(tc.input))
			}
			got := b.handle(t.Context(), selectUnlock(onePasswordPersonal, tc.method, sealed))
			if got.Code != 69 || !got.UnlockFailure || got.Error != tc.want || len(s.reads) != tc.calls ||
				tc.calls != 0 && s.reads[0].method != tc.method {
				t.Fatal("failed unlock reported the wrong cause or tried another client", got)
			}
			after := b.handle(t.Context(), request{Action: "status"})
			if !slices.Equal(after.Isles, before.Isles) || b.active[onePasswordPersonal] != personal || b.active["keeper/work"] != work {
				t.Fatal("failed unlock changed an active isle")
			}
		})
	}
}

func TestSealedOnePasswordLeaseReceivesTrimmedToken(t *testing.T) {
	token := "ops_" + strings.Repeat("x", 996)
	s := &stubOnePassword{wantToken: token, values: fixtureOnePasswordValues()}
	b := newOnePasswordFixtureBroker(t, s, time.Now)
	state := b.handle(t.Context(), request{Action: "status"})
	for _, method := range *state.Methods {
		if method.Isle == onePasswordPersonal && method.ID == "token" {
			state.Methods = &[]isleMethod{method}
			break
		}
	}
	payload, err := json.Marshal(map[string]any{
		"state": state, "publicKey": b.handle(t.Context(), request{Action: "input-key"}).PublicKey,
		"input": "\ufeff \t" + token + "\u00a0 ",
	})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "node", "testdata/submit-work-status.mjs")
	cmd.Stdin = bytes.NewReader(payload)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Work Status fixture failed: %v\n%s", err, out)
	}
	var unlock request
	if json.Unmarshal(out, &unlock) != nil || unlock.Sealed == "" || bytes.Contains(out, []byte(token)) {
		t.Fatal("the bridge did not receive a ciphertext-only unlock")
	}
	unlock.Action = "unlock"
	got := b.handle(t.Context(), unlock)
	if got.Code != 0 || len(s.reads) != 1 || s.reads[0].method != "token" || s.reads[0].auth != token {
		t.Fatal("store did not receive exactly the trimmed 1000-byte token")
	}
	if !bytes.Equal(s.tokenView, make([]byte, len(token))) {
		t.Fatal("decrypted token bytes were not cleared")
	}
	status := b.handle(t.Context(), request{Action: "status"})
	if len(status.Isles) != 1 || status.Isles[0].Isle != onePasswordPersonal {
		t.Fatal("the 1Password isle did not unlock", status)
	}
	s.err = errors.New(token)
	failed := b.handle(t.Context(), unlock)
	replies, _ := json.Marshal([]reply{got, status, failed})
	if bytes.Contains(replies, []byte(token)) || strings.Contains(fmt.Sprintf("%+v", *b.active[onePasswordPersonal]), token) {
		t.Fatal("authentication token was retained in a lease or a reply")
	}
}

type opaqueSDKError struct{ cause error }

func (e opaqueSDKError) Error() string { panic("must not read the provider's error message") }
func (e opaqueSDKError) Unwrap() error { return e.cause }

func TestOnePasswordSDKClassifierNeverReadsProviderMessages(t *testing.T) {
	for _, tc := range []struct {
		err                   error
		desktop, initializing bool
		want                  storeFailure
	}{
		{&op.DesktopSessionExpiredError{}, true, false, opDesktopDenied},
		{&op.RateLimitExceededError{}, false, false, opRateLimited},
		{&op.RateLimitExceededError{}, true, true, opRateLimited},
		{errors.New(otherProviderText), true, true, opDesktopDenied},
		{errors.New(otherProviderText), true, false, opDesktopDenied},
		{errors.New(otherProviderText), false, true, opTokenRejected},
		{errors.New(otherProviderText), false, false, opReadFailed},
	} {
		if got := onePasswordSDKFailure(opaqueSDKError{tc.err}, tc.desktop, tc.initializing); got != tc.want || strings.Contains(string(got), otherProviderText) {
			t.Fatalf("SDK failure mapped to %q, want %q", got, tc.want)
		}
	}
	for _, tc := range []struct {
		ref  op.ResolveReferenceError
		want storeFailure
	}{
		{op.NewResolveReferenceErrorTypeVariantParsing(otherProviderText), opReferenceFailed},
		{op.NewResolveReferenceErrorTypeVariantFieldNotFound(), opReferenceFailed},
		{op.NewResolveReferenceErrorTypeVariantVaultNotFound(), opReferenceFailed},
		{op.NewResolveReferenceErrorTypeVariantTooManyVaults(), opReferenceFailed},
		{op.NewResolveReferenceErrorTypeVariantItemNotFound(), opReferenceFailed},
		{op.NewResolveReferenceErrorTypeVariantTooManyItems(), opReferenceFailed},
		{op.NewResolveReferenceErrorTypeVariantTooManyMatchingFields(), opReferenceFailed},
		{op.NewResolveReferenceErrorTypeVariantNoMatchingSections(), opReferenceFailed},
		{op.NewResolveReferenceErrorTypeVariantIncompatibleTOTPQueryParameterField(), opReadFailed},
		{op.NewResolveReferenceErrorTypeVariantUnableToGenerateTOTPCode(otherProviderText), opReadFailed},
		{op.NewResolveReferenceErrorTypeVariantSSHKeyMetadataNotFound(), opReadFailed},
		{op.NewResolveReferenceErrorTypeVariantUnsupportedFileFormat(), opReadFailed},
		{op.NewResolveReferenceErrorTypeVariantIncompatibleSSHKeyQueryParameterField(), opReadFailed},
		{op.NewResolveReferenceErrorTypeVariantUnableToParsePrivateKey(), opReadFailed},
		{op.NewResolveReferenceErrorTypeVariantUnableToFormatPrivateKeyToOpenSSH(), opReadFailed},
		{op.NewResolveReferenceErrorTypeVariantOther(), opReadFailed},
		{op.ResolveReferenceError{Type: "unexpected"}, opReadFailed},
	} {
		results := op.ResolveAllResponse{IndividualResponses: map[string]op.Response[op.ResolvedReference, op.ResolveReferenceError]{
			fixtureRefs[0]: {Content: &op.ResolvedReference{Secret: "partial result"}},
			fixtureRefs[1]: {Error: &tc.ref},
		}}
		got, err := onePasswordResolvedValues(fixtureRefs[:2], results)
		if got != nil || err != tc.want || strings.Contains(err.Error(), otherProviderText) {
			t.Fatalf("SDK reference error %s did not become the expected fixed failure", tc.ref.Type)
		}
	}
}

func TestOnePasswordTokenWorkerUsesOnlyPrivatePipe(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	got, err := readOnePasswordTokenViaWorker(t.Context(), exe, []byte(fixtureToken), fixtureRefs)
	if err != nil || !maps.Equal(got, fixtureOnePasswordValues()) {
		t.Fatal("worker did not return only the requested values over its private pipe", err)
	}
	got, err = readOnePasswordTokenViaWorker(t.Context(), exe, []byte("ops_fixture-failure"), fixtureRefs)
	if got != nil || err != opReadFailed {
		t.Fatal("worker forwarded provider text or values on failure", err)
	}
}

func fixtureOnePasswordWorker() int {
	if len(os.Args) != 2 || slices.ContainsFunc(os.Environ(), func(pair string) bool { return strings.Contains(pair, "ops_") }) {
		return 1
	}
	return serveOnePasswordTokenPipe(os.Stdin, os.Stdout, func(_ context.Context, token []byte, refs []string) (map[string]string, error) {
		if string(token) != fixtureToken || !slices.Equal(refs, fixtureRefs) {
			return nil, errors.New(otherProviderText)
		}
		return fixtureOnePasswordValues(), nil
	})
}

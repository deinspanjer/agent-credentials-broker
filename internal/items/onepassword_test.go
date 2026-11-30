package items

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	op "github.com/1password/onepassword-sdk-go"
)

const (
	exampleSecret = "EXAMPLE-SECRET"
	exampleToken  = "ops_EXAMPLE-SERVICE-ACCOUNT-TOKEN"
)

// stubOnePassword is a vault store that returns copies, as the SDK decodes
// a fresh item for each call. A read-only vault refuses writes; refuse makes
// every call fail as a declined prompt does.
type stubOnePassword struct {
	vaults   []op.VaultOverview
	items    map[string][]op.Item // by vault ID
	readOnly map[string]bool
	refuse   error
	calls    []string
}

func (s *stubOnePassword) Vaults(context.Context) ([]op.VaultOverview, error) {
	s.calls = append(s.calls, "vaults")
	if s.refuse != nil {
		return nil, s.refuse
	}
	return slices.Clone(s.vaults), nil
}

func (s *stubOnePassword) Items(_ context.Context, vault string) ([]op.ItemOverview, error) {
	s.calls = append(s.calls, "items "+vault)
	if s.refuse != nil {
		return nil, s.refuse
	}
	var out []op.ItemOverview
	for _, i := range s.items[vault] {
		out = append(out, op.ItemOverview{ID: i.ID, Title: i.Title, Category: i.Category, VaultID: vault, State: op.ItemStateActive})
	}
	return out, nil
}

func (s *stubOnePassword) Item(_ context.Context, vault, id string) (op.Item, error) {
	s.calls = append(s.calls, "item "+vault+"/"+id)
	if s.refuse != nil {
		return op.Item{}, s.refuse
	}
	for _, i := range s.items[vault] {
		if i.ID == id {
			return copyItem(i), nil
		}
	}
	return op.Item{}, errors.New("EXAMPLE-PROVIDER-TEXT not found")
}

func (s *stubOnePassword) Create(_ context.Context, p op.ItemCreateParams) (op.Item, error) {
	s.calls = append(s.calls, "create "+p.VaultID)
	if s.refuse != nil {
		return op.Item{}, s.refuse
	}
	if s.readOnly[p.VaultID] {
		return op.Item{}, errors.New("EXAMPLE-PROVIDER-TEXT forbidden")
	}
	item := op.Item{ID: "newitemexampleid0000000000", Title: p.Title, Category: p.Category, VaultID: p.VaultID,
		Fields: slices.Clone(p.Fields), Sections: slices.Clone(p.Sections)}
	s.items[p.VaultID] = append(s.items[p.VaultID], item)
	return copyItem(item), nil
}

func (s *stubOnePassword) Put(_ context.Context, item op.Item) (op.Item, error) {
	s.calls = append(s.calls, "put "+item.VaultID+"/"+item.ID)
	if s.refuse != nil {
		return op.Item{}, s.refuse
	}
	if s.readOnly[item.VaultID] {
		return op.Item{}, errors.New("EXAMPLE-PROVIDER-TEXT forbidden")
	}
	for n, i := range s.items[item.VaultID] {
		if i.ID == item.ID {
			s.items[item.VaultID][n] = copyItem(item)
			return copyItem(item), nil
		}
	}
	return op.Item{}, errors.New("EXAMPLE-PROVIDER-TEXT not found")
}

func copyItem(i op.Item) op.Item {
	i.Fields, i.Sections, i.Tags = slices.Clone(i.Fields), slices.Clone(i.Sections), slices.Clone(i.Tags)
	return i
}

func ptr(s string) *string { return &s }

// exampleStore holds EXAMPLE-VAULT with EXAMPLE-ITEM, whose concealed field
// credential holds EXAMPLE-SECRET, and a note item with no secret field.
func exampleStore() *stubOnePassword {
	item := op.Item{ID: "exampleitemid0000000000000", Title: "EXAMPLE-ITEM", Category: op.ItemCategoryLogin, VaultID: "examplevaultid000000000000",
		Sections: []op.ItemSection{{ID: "examplesectionid0000000000", Title: "EXAMPLE-SECTION"}},
		Fields: []op.ItemField{
			{ID: "username", Title: "username", FieldType: op.ItemFieldTypeText, Value: "EXAMPLE-USER"},
			{ID: "credential", Title: "credential", FieldType: op.ItemFieldTypeConcealed, Value: exampleSecret},
			{ID: "examplefieldid000000000000", Title: "EXAMPLE LABEL", FieldType: op.ItemFieldTypeConcealed, Value: "EXAMPLE-OTHER-SECRET",
				SectionID: ptr("examplesectionid0000000000")},
			{ID: "oneTimePassword", Title: "one-time password", FieldType: op.ItemFieldTypeTOTP, Value: "otpauth://EXAMPLE"},
		},
		Notes: "EXAMPLE-NOTES", Tags: []string{"EXAMPLE-TAG"}, Version: 3}
	note := op.Item{ID: "examplenoteid0000000000000", Title: "EXAMPLE-NOTE", Category: op.ItemCategorySecureNote,
		VaultID: "examplevaultid000000000000", Notes: "EXAMPLE-SECRET-NOTE"}
	return &stubOnePassword{
		vaults: []op.VaultOverview{{ID: "examplevaultid000000000000", Title: "EXAMPLE-VAULT"}},
		items:  map[string][]op.Item{"examplevaultid000000000000": {item, note}},
	}
}

func TestOnePasswordListingHoldsNamesAndIDsNeverValues(t *testing.T) {
	c := NewOnePassword(exampleStore(), true)
	vaults, err := c.Vaults(t.Context())
	if err != nil || !slices.Equal(vaults, []OnePasswordVault{{"examplevaultid000000000000", "EXAMPLE-VAULT"}}) {
		t.Fatalf("vaults %v, %v", vaults, err)
	}
	items, err := c.Items(t.Context(), vaults[0].ID)
	if err != nil || len(items) != 2 || items[0].Title != "EXAMPLE-ITEM" {
		t.Fatalf("items %v, %v", items, err)
	}
	fields, err := c.Fields(t.Context(), vaults[0].ID, items[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	var refs []string
	for _, f := range fields {
		refs = append(refs, f.Reference())
	}
	if !slices.Equal(refs, []string{
		"op://examplevaultid000000000000/exampleitemid0000000000000/username",
		"op://examplevaultid000000000000/exampleitemid0000000000000/credential",
		"op://examplevaultid000000000000/exampleitemid0000000000000/examplesectionid0000000000/examplefieldid000000000000",
	}) {
		t.Fatalf("references %q", refs)
	}
	if !fields[1].Concealed || fields[1].Title != "credential" || fields[0].Concealed || fields[2].Section != "EXAMPLE-SECTION" {
		t.Fatalf("fields %+v", fields)
	}
	empty, err := c.Fields(t.Context(), vaults[0].ID, items[1].ID)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatal("an item without a secret field was not listed as empty")
	}
	listing, _ := json.Marshal([]any{vaults, items, fields, empty})
	for _, value := range []string{exampleSecret, "EXAMPLE-USER", "EXAMPLE-OTHER-SECRET", "otpauth", "EXAMPLE-NOTES", "EXAMPLE-SECRET-NOTE"} {
		if bytes.Contains(listing, []byte(value)) {
			t.Fatalf("the listing holds a value: %s", listing)
		}
	}
}

func TestOnePasswordSaveFieldChangesOnlyThatField(t *testing.T) {
	s := exampleStore()
	before := copyItem(s.items["examplevaultid000000000000"][0])
	c := NewOnePassword(s, true)
	fields, _ := c.Fields(t.Context(), "examplevaultid000000000000", "exampleitemid0000000000000")
	held := []byte("EXAMPLE-NEW-TOKEN")
	saved, err := c.SaveField(t.Context(), fields[2], held)
	if err != nil || saved != fields[2] || string(held) != "EXAMPLE-NEW-TOKEN" {
		t.Fatalf("save: %v, %v", saved, err)
	}
	after := s.items["examplevaultid000000000000"][0]
	want := copyItem(before)
	want.Fields[2].Value = "EXAMPLE-NEW-TOKEN"
	if !reflect.DeepEqual(after, want) {
		t.Fatalf("the save changed more than the picked field:\n%+v\n%+v", after, want)
	}
}

// sdkMethods replaces the SDK constructor with one that returns api and
// records each method that was created.
func sdkMethods(t *testing.T, api OnePasswordAPI) *[]string {
	t.Helper()
	var methods []string
	old := newSDK
	newSDK = func(_ context.Context, _ string, account string, token []byte) (OnePasswordAPI, error) {
		if account != "" {
			methods = append(methods, "desktop "+account)
		} else {
			methods = append(methods, "token")
		}
		return api, nil
	}
	t.Cleanup(func() { newSDK = old })
	return &methods
}

// unconfirming returns what put would have saved, changed by alter.
type unconfirming struct {
	*stubOnePassword
	alter func(*op.Item)
}

func (u unconfirming) Put(ctx context.Context, item op.Item) (op.Item, error) {
	saved, err := u.stubOnePassword.Put(ctx, item)
	u.alter(&saved)
	return saved, err
}

func (u unconfirming) Create(ctx context.Context, p op.ItemCreateParams) (op.Item, error) {
	saved, err := u.stubOnePassword.Create(ctx, p)
	u.alter(&saved)
	return saved, err
}

func TestOnePasswordSaveNeedsTheSavedFieldInTheReply(t *testing.T) {
	for name, alter := range map[string]func(*op.Item){
		"another value": func(i *op.Item) {
			for n := range i.Fields {
				i.Fields[n].Value = "EXAMPLE-OTHER"
			}
		},
		"no field":       func(i *op.Item) { i.Fields = nil },
		"another item":   func(i *op.Item) { i.ID = "otheritemexampleid00000000" },
		"another vault":  func(i *op.Item) { i.VaultID = "othervaultexampleid0000000" },
		"a second match": func(i *op.Item) { i.Fields = append(i.Fields, i.Fields...) },
	} {
		t.Run(name, func(t *testing.T) {
			s := exampleStore()
			c := NewOnePassword(unconfirming{s, alter}, true)
			fields, _ := c.Fields(t.Context(), "examplevaultid000000000000", "exampleitemid0000000000000")
			if _, err := c.SaveField(t.Context(), fields[1], []byte("EXAMPLE-NEW-TOKEN")); err != OnePasswordSaveUnconfirmed {
				t.Fatalf("field save gave %v", err)
			}
			if name == "another item" {
				return // A new item's ID is whatever 1Password returns.
			}
			if _, err := c.SaveNewItem(t.Context(), "examplevaultid000000000000", "EXAMPLE-NEW", []byte("EXAMPLE-NEW-TOKEN")); err != OnePasswordSaveUnconfirmed {
				t.Fatalf("new item gave %v", err)
			}
		})
	}
}

func TestOnePasswordRefusalKeepsTheItemAndTriesNoOtherMethod(t *testing.T) {
	s := exampleStore()
	methods := sdkMethods(t, s)
	c, err := OnePasswordDesktop(t.Context(), "0.0.1", "EXAMPLE-ACCOUNT")
	if err != nil {
		t.Fatal(err)
	}
	fields, _ := c.Fields(t.Context(), "examplevaultid000000000000", "exampleitemid0000000000000")
	before := copyItem(s.items["examplevaultid000000000000"][0])
	s.refuse = &op.DesktopSessionExpiredError{}
	held := []byte("EXAMPLE-NEW-TOKEN")
	if _, err := c.SaveField(t.Context(), fields[1], held); err != OnePasswordDeclined {
		t.Fatalf("refused save gave %v", err) // The item read before the write was declined.
	}
	s.refuse = nil
	s.readOnly = map[string]bool{"examplevaultid000000000000": true}
	if _, err := c.SaveField(t.Context(), fields[1], held); err != OnePasswordSaveFailed {
		t.Fatalf("refused write gave %v", err)
	}
	if _, err := c.SaveNewItem(t.Context(), "examplevaultid000000000000", "EXAMPLE-NEW", held); err != OnePasswordSaveFailed {
		t.Fatalf("refused new item gave %v", err)
	}
	s.refuse = &op.DesktopSessionExpiredError{}
	if vaults, err := c.Vaults(t.Context()); vaults != nil || err != OnePasswordDeclined {
		t.Fatalf("refused listing gave %v, %v", vaults, err)
	}
	if !reflect.DeepEqual(s.items["examplevaultid000000000000"][0], before) || len(s.items["examplevaultid000000000000"]) != 2 {
		t.Fatal("a refused save changed the vault")
	}
	if string(held) != "EXAMPLE-NEW-TOKEN" {
		t.Fatal("a refused save dropped the held secret")
	}
	if !slices.Equal(*methods, []string{"desktop EXAMPLE-ACCOUNT"}) {
		t.Fatalf("methods after a refusal: %q", *methods)
	}
}

func TestOnePasswordNewItemIsOneConcealedCredential(t *testing.T) {
	s := exampleStore()
	c := NewOnePassword(s, true)
	field, err := c.SaveNewItem(t.Context(), "examplevaultid000000000000", "EXAMPLE-NEW", []byte("EXAMPLE-NEW-TOKEN"))
	if err != nil || field.Reference() != "op://examplevaultid000000000000/newitemexampleid0000000000/credential" {
		t.Fatalf("new item: %+v, %v", field, err)
	}
	items := s.items["examplevaultid000000000000"]
	got := items[len(items)-1]
	if got.Title != "EXAMPLE-NEW" || got.Category != op.ItemCategoryAPICredentials ||
		!reflect.DeepEqual(got.Fields, []op.ItemField{{ID: "credential", Title: "credential", FieldType: op.ItemFieldTypeConcealed, Value: "EXAMPLE-NEW-TOKEN"}}) {
		t.Fatalf("new item %+v", got)
	}
}

func TestOnePasswordServiceAccountSeesItsVaultsAndKeepsTheToken(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TMPDIR", home)
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	// 1Password grants the service account EXAMPLE-VAULT only, to read.
	s := exampleStore()
	s.readOnly = map[string]bool{"examplevaultid000000000000": true}
	methods := sdkMethods(t, s)
	token := []byte(exampleToken)
	c, err := OnePasswordServiceAccount(t.Context(), "0.0.1", token)
	if err != nil {
		t.Fatal(err)
	}
	vaults, err := c.Vaults(t.Context())
	if err != nil || !slices.Equal(vaults, []OnePasswordVault{{"examplevaultid000000000000", "EXAMPLE-VAULT"}}) {
		t.Fatalf("vaults %v, %v", vaults, err)
	}
	held := []byte("EXAMPLE-NEW-TOKEN")
	before := len(s.items["examplevaultid000000000000"])
	if _, err := c.SaveNewItem(t.Context(), "examplevaultid000000000000", "EXAMPLE-NEW", held); err != OnePasswordReadOnly {
		t.Fatalf("read-only save gave %v", err)
	}
	if len(s.items["examplevaultid000000000000"]) != before || string(held) != "EXAMPLE-NEW-TOKEN" {
		t.Fatal("a refused save changed the vault or dropped the held secret")
	}
	if string(token) != exampleToken || !slices.Equal(*methods, []string{"token"}) {
		t.Fatal("the token was not handed back unchanged, or another method was tried")
	}
	if strings.Contains(logged.String(), exampleToken) || strings.Contains(strings.Join(os.Args, " "), exampleToken) {
		t.Fatal("the token reached a log or an argument")
	}
	_ = filepath.WalkDir(home, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if data, _ := os.ReadFile(path); bytes.Contains(data, token) {
				t.Fatalf("the token reached a file: %s", path)
			}
		}
		return nil
	})
	for _, bad := range []string{"", "ops_", "EXAMPLE", "ops_EXAMPLE TOKEN", "ops_EXAMPLE\n"} {
		if _, err := OnePasswordServiceAccount(t.Context(), "0.0.1", []byte(bad)); err != OnePasswordTokenRejected {
			t.Fatalf("token %q accepted", bad)
		}
	}
	if !slices.Equal(*methods, []string{"token"}) {
		t.Fatal("a malformed token reached the SDK")
	}
}

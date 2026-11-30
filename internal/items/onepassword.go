package items

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode"

	op "github.com/1password/onepassword-sdk-go"
)

const (
	OnePasswordDeclined        Failure = "1Password declined. Check its prompt and that Integrate with 1Password SDKs is on."
	OnePasswordTokenRejected   Failure = "1Password did not accept the service account token."
	OnePasswordRateLimited     Failure = "1Password is limiting requests. Try again later."
	OnePasswordListFailed      Failure = "1Password could not list this vault."
	OnePasswordNotFound        Failure = "1Password has no such vault, item, or field."
	OnePasswordSaveFailed      Failure = "1Password did not confirm the save. Check its prompt, then check the vault before you try again."
	OnePasswordReadOnly        Failure = "1Password did not confirm the save. Check that the service account can write to this vault, then check the vault before you try again."
	OnePasswordSaveUnconfirmed Failure = "1Password did not confirm the save. Check the vault before you try again."
)

// The field that a new item holds the secret in: the concealed credential
// field of an API Credential item.
const newItemField = "credential"

// OnePasswordAPI is the part of the 1Password SDK that listing and saving
// use. Tests give a stub.
type OnePasswordAPI interface {
	Vaults(ctx context.Context) ([]op.VaultOverview, error)
	Items(ctx context.Context, vaultID string) ([]op.ItemOverview, error)
	Item(ctx context.Context, vaultID, itemID string) (op.Item, error)
	Create(ctx context.Context, params op.ItemCreateParams) (op.Item, error)
	Put(ctx context.Context, item op.Item) (op.Item, error)
}

// OnePassword lists and saves through one method: the desktop app, or a
// service account token. A failure never switches to the other method.
type OnePassword struct {
	api     OnePasswordAPI
	desktop bool
}

func NewOnePassword(api OnePasswordAPI, desktop bool) *OnePassword {
	return &OnePassword{api, desktop}
}

// newSDK creates the SDK client for one method: the desktop app for
// account, or token when account is empty. Tests replace it to record the
// method.
var newSDK = func(ctx context.Context, version, account string, token []byte) (OnePasswordAPI, error) {
	method := op.WithDesktopAppIntegration(account)
	if account == "" {
		method = op.WithServiceAccountToken(string(token))
	}
	client, err := op.NewClient(ctx, op.WithIntegrationInfo("Agent Credentials Broker", version), method)
	if err != nil {
		return nil, err
	}
	return sdkAPI{client}, nil
}

// OnePasswordDesktop connects through the 1Password desktop app for
// account, which asks the user to approve as 1Password decides.
func OnePasswordDesktop(ctx context.Context, version, account string) (*OnePassword, error) {
	if strings.TrimSpace(account) == "" {
		return nil, OnePasswordDeclined
	}
	api, err := newSDK(ctx, version, account, nil)
	if err != nil {
		return nil, onePasswordFailure(err, true, OnePasswordDeclined)
	}
	return NewOnePassword(api, true), nil
}

// OnePasswordServiceAccount connects with a service account token that the
// user entered in the app. It does not clear token: the caller holds it for
// the first unlock and clears it then. The SDK client keeps its own copy for
// as long as the returned value lives.
func OnePasswordServiceAccount(ctx context.Context, version string, token []byte) (*OnePassword, error) {
	if !validToken(token) {
		return nil, OnePasswordTokenRejected
	}
	api, err := newSDK(ctx, version, "", token)
	if err != nil {
		return nil, onePasswordFailure(err, false, OnePasswordTokenRejected)
	}
	return NewOnePassword(api, false), nil
}

func validToken(token []byte) bool {
	s := string(token)
	return len(s) > len("ops_") && strings.HasPrefix(s, "ops_") && !strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\ufeff'
	})
}

// onePasswordFailure maps an SDK error to fixed text without reading the
// provider's message. The desktop app declines whatever it does not approve.
func onePasswordFailure(err error, desktop bool, otherwise Failure) Failure {
	var rate *op.RateLimitExceededError
	var session *op.DesktopSessionExpiredError
	switch {
	case errors.As(err, &rate):
		return OnePasswordRateLimited
	case desktop || errors.As(err, &session):
		return OnePasswordDeclined
	}
	return otherwise
}

type OnePasswordVault struct{ ID, Title string }

func (v OnePasswordVault) Name() string { return v.Title }

type OnePasswordItem struct{ VaultID, ID, Title, Category string }

func (i OnePasswordItem) Name() string { return i.Title }

// A OnePasswordField is one field that can hold a secret, by ID and name.
// It holds no value.
type OnePasswordField struct {
	VaultID, ItemID, SectionID, ID string
	Title, Section                 string
	Concealed                      bool
}

// Reference is the op:// reference that an isle stores for the field. IDs
// survive a rename of the vault, the item, the section, or the field.
func (f OnePasswordField) Reference() string {
	parts := []string{f.VaultID, f.ItemID, f.SectionID, f.ID}
	if f.SectionID == "" {
		parts = []string{f.VaultID, f.ItemID, f.ID}
	}
	return "op://" + strings.Join(parts, "/")
}

func (c *OnePassword) Vaults(ctx context.Context) ([]OnePasswordVault, error) {
	vaults, err := c.api.Vaults(ctx)
	if err != nil {
		return nil, onePasswordFailure(err, c.desktop, OnePasswordListFailed)
	}
	out := make([]OnePasswordVault, 0, len(vaults))
	for _, v := range vaults {
		out = append(out, OnePasswordVault{v.ID, v.Title})
	}
	return out, nil
}

func (c *OnePassword) Items(ctx context.Context, vaultID string) ([]OnePasswordItem, error) {
	items, err := c.api.Items(ctx, vaultID)
	if err != nil {
		return nil, onePasswordFailure(err, c.desktop, OnePasswordListFailed)
	}
	out := make([]OnePasswordItem, 0, len(items))
	for _, i := range items {
		if i.State == op.ItemStateActive {
			out = append(out, OnePasswordItem{vaultID, i.ID, i.Title, string(i.Category)})
		}
	}
	return out, nil
}

// Fields lists the item's fields that can hold a secret, without values. An
// empty list means that the item has no such field.
func (c *OnePassword) Fields(ctx context.Context, vaultID, itemID string) ([]OnePasswordField, error) {
	item, err := c.api.Item(ctx, vaultID, itemID)
	if err != nil {
		return nil, onePasswordFailure(err, c.desktop, OnePasswordListFailed)
	}
	sections := make(map[string]string, len(item.Sections))
	for _, s := range item.Sections {
		sections[s.ID] = s.Title
	}
	out := []OnePasswordField{}
	for _, f := range item.Fields {
		if picked, ok := secretField(item, f, sections); ok {
			out = append(out, picked)
		}
	}
	clearItem(&item)
	return out, nil
}

// secretField describes f when a reference by ID reads it as one string.
func secretField(item op.Item, f op.ItemField, sections map[string]string) (OnePasswordField, bool) {
	if f.FieldType != op.ItemFieldTypeConcealed && f.FieldType != op.ItemFieldTypeText {
		return OnePasswordField{}, false
	}
	picked := OnePasswordField{VaultID: item.VaultID, ItemID: item.ID, ID: f.ID, Title: f.Title,
		Concealed: f.FieldType == op.ItemFieldTypeConcealed}
	if f.SectionID != nil && *f.SectionID != "" {
		picked.SectionID, picked.Section = *f.SectionID, sections[*f.SectionID]
	}
	return picked, validReference(picked.Reference())
}

// validReference applies the daemon's rule for an isle's references.
func validReference(ref string) bool {
	path, ok := strings.CutPrefix(ref, "op://")
	if !ok || strings.ContainsAny(path, "?#") || strings.ContainsFunc(path, unicode.IsControl) {
		return false
	}
	parts := strings.Split(path, "/")
	return (len(parts) == 3 || len(parts) == 4) && !slices.Contains(parts, "")
}

// SaveNewItem saves secret as a new API Credential item titled title in the
// vault, in one concealed field, and returns that field. The caller keeps
// secret and clears it.
func (c *OnePassword) SaveNewItem(ctx context.Context, vaultID, title string, secret []byte) (OnePasswordField, error) {
	if strings.TrimSpace(title) == "" || len(secret) == 0 {
		return OnePasswordField{}, OnePasswordSaveFailed
	}
	created, err := c.api.Create(ctx, op.ItemCreateParams{
		Category: op.ItemCategoryAPICredentials, VaultID: vaultID, Title: title,
		Fields: []op.ItemField{{ID: newItemField, Title: newItemField, FieldType: op.ItemFieldTypeConcealed, Value: string(secret)}},
	})
	defer clearItem(&created)
	if err != nil {
		return OnePasswordField{}, c.saveFailure(err)
	}
	want := OnePasswordField{VaultID: vaultID, ItemID: created.ID, ID: newItemField}
	if picked, ok := savedField(created, want, secret); ok && created.VaultID == vaultID && picked.Concealed {
		return picked, nil
	}
	return OnePasswordField{}, OnePasswordSaveUnconfirmed
}

// SaveField replaces the value of the picked field with secret and leaves
// every other field as it was. A refused save leaves the item unchanged.
// The caller keeps secret and clears it.
func (c *OnePassword) SaveField(ctx context.Context, field OnePasswordField, secret []byte) (OnePasswordField, error) {
	if len(secret) == 0 {
		return OnePasswordField{}, OnePasswordSaveFailed
	}
	item, err := c.api.Item(ctx, field.VaultID, field.ItemID)
	defer clearItem(&item)
	if err != nil {
		return OnePasswordField{}, onePasswordFailure(err, c.desktop, OnePasswordNotFound)
	}
	index := -1
	for i, f := range item.Fields {
		if picked, ok := secretField(item, f, nil); ok && picked.Reference() == field.Reference() {
			if index >= 0 {
				return OnePasswordField{}, OnePasswordNotFound
			}
			index = i
		}
	}
	if index < 0 {
		return OnePasswordField{}, OnePasswordNotFound
	}
	item.Fields[index].Value = string(secret)
	saved, err := c.api.Put(ctx, item)
	defer clearItem(&saved)
	if err != nil {
		return OnePasswordField{}, c.saveFailure(err)
	}
	if _, ok := savedField(saved, field, secret); !ok || saved.ID != field.ItemID || saved.VaultID != field.VaultID {
		return OnePasswordField{}, OnePasswordSaveUnconfirmed
	}
	return field, nil
}

// savedField confirms that the item that 1Password returned after a save
// holds secret in exactly one field at want's reference.
func savedField(item op.Item, want OnePasswordField, secret []byte) (OnePasswordField, bool) {
	var found []OnePasswordField
	for _, f := range item.Fields {
		if picked, ok := secretField(item, f, nil); ok && picked.Reference() == want.Reference() {
			if f.Value != string(secret) {
				return OnePasswordField{}, false
			}
			found = append(found, picked)
		}
	}
	if len(found) != 1 {
		return OnePasswordField{}, false
	}
	return found[0], true
}

// saveFailure maps a failed write. Only a rate limit proves that 1Password
// refused the request; any other failure may follow a write that it kept.
func (c *OnePassword) saveFailure(err error) Failure {
	var rate *op.RateLimitExceededError
	switch {
	case errors.As(err, &rate):
		return OnePasswordRateLimited
	case c.desktop:
		return OnePasswordSaveFailed
	}
	return OnePasswordReadOnly
}

// clearItem drops the field values that the SDK returned. Go strings cannot
// be overwritten; this ends this package's references to them.
func clearItem(item *op.Item) {
	for i := range item.Fields {
		item.Fields[i].Value = ""
	}
	item.Notes = ""
}

type sdkAPI struct{ client *op.Client }

func (s sdkAPI) Vaults(ctx context.Context) ([]op.VaultOverview, error) {
	return s.client.Vaults().List(ctx)
}

func (s sdkAPI) Items(ctx context.Context, vaultID string) ([]op.ItemOverview, error) {
	return s.client.Items().List(ctx, vaultID)
}

func (s sdkAPI) Item(ctx context.Context, vaultID, itemID string) (op.Item, error) {
	return s.client.Items().Get(ctx, vaultID, itemID)
}

func (s sdkAPI) Create(ctx context.Context, params op.ItemCreateParams) (op.Item, error) {
	return s.client.Items().Create(ctx, params)
}

func (s sdkAPI) Put(ctx context.Context, item op.Item) (op.Item, error) {
	return s.client.Items().Put(ctx, item)
}

package items

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The helper ships inside the program that links this package. It reaches
// the interpreter on a pipe, as /dev/fd/3, so no copy of it lies on disk for
// another process to change.
//
//go:embed keeper-items.py
var keeperHelper []byte

const (
	KeeperNoPython        Failure = "Listing Keeper needs Keeper Commander installed with Python, such as from Homebrew. Type the field label instead."
	KeeperLoginRequired   Failure = "Keeper Commander is not logged in on this Mac. Log in with Keeper Commander, then try again."
	KeeperNotFound        Failure = "Keeper has no such record or field."
	KeeperDenied          Failure = "Keeper refused the request."
	KeeperUnsupported     Failure = "This Keeper Commander version cannot list records. Type the field label instead."
	KeeperFailed          Failure = "Keeper could not complete the request."
	KeeperSaveUnconfirmed Failure = "Keeper did not confirm the save. Check the record in Keeper before you try again."
)

// The helper's limits, from design.md.
const (
	maxKeeperRequest = 4096
	maxKeeperSecret  = 4096
	maxKeeperReply   = 64 << 20
)

var (
	pythonName = regexp.MustCompile(`^python(3(\.[0-9]+)?)?$`)
	recordUID  = regexp.MustCompile(`^[A-Za-z0-9_-]{16,32}$`)
)

// KeeperMapping names one field of a record as a Keeper isle maps it:
// {"custom": LABEL} or {"standard": TYPE}.
type KeeperMapping struct {
	Custom   string `json:"custom,omitempty"`
	Standard string `json:"standard,omitempty"`
}

func (m KeeperMapping) valid() bool { return (m.Custom == "") != (m.Standard == "") }

type KeeperRecord struct {
	UID   string `json:"uid"`
	Title string `json:"title"`
	Type  string `json:"type"`
}

func (r KeeperRecord) Name() string { return r.Title }

// A KeeperField is one field that a mapping can select. A listing holds no
// value.
type KeeperField struct {
	Kind      string `json:"kind"` // "standard" or "custom"
	Type      string `json:"type"`
	Label     string `json:"label"`
	Concealed bool   `json:"concealed"`
}

// Mapping is the isle mapping that selects the field.
func (f KeeperField) Mapping() KeeperMapping {
	if f.Kind == "standard" {
		return KeeperMapping{Standard: f.Type}
	}
	return KeeperMapping{Custom: f.Label}
}

// KeeperLocator is what a Keeper isle stores for a credential.
type KeeperLocator struct {
	Record string
	Field  KeeperMapping
}

// Keeper lists and saves records with keeper-items.py under the Python of
// the installed Keeper Commander, with Commander's own login.
type Keeper struct {
	python string
	home   string
	run    func(ctx context.Context, line, secret []byte) ([]byte, error)
}

// NewKeeper finds Commander's interpreter from the keeper path that
// detection reported: the #! line of the resolved script must name python,
// python3, or python3.N by an absolute path in the script's own directory,
// as a virtualenv such as Homebrew's writes it.
func NewKeeper(keeper, home string) (*Keeper, error) {
	if !filepath.IsAbs(keeper) || !filepath.IsAbs(home) {
		return nil, KeeperNoPython
	}
	script, err := filepath.EvalSymlinks(keeper)
	if err != nil {
		return nil, KeeperNoPython
	}
	f, err := os.Open(script)
	if err != nil {
		return nil, KeeperNoPython
	}
	defer f.Close()
	line, err := bufio.NewReaderSize(io.LimitReader(f, 4096), 4096).ReadString('\n')
	if err != nil {
		return nil, KeeperNoPython
	}
	python, ok := strings.CutPrefix(strings.TrimRight(line, "\r\n"), "#!")
	if !ok || !filepath.IsAbs(python) || filepath.Clean(python) != python ||
		filepath.Dir(python) != filepath.Dir(script) || !pythonName.MatchString(filepath.Base(python)) {
		return nil, KeeperNoPython
	}
	// Run the interpreter by its own path, not its target, so Python finds
	// the virtualenv beside it.
	if info, err := os.Stat(python); err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return nil, KeeperNoPython
	}
	k := &Keeper{python: python, home: home}
	k.run = k.launch
	return k, nil
}

func (k *Keeper) Records(ctx context.Context) ([]KeeperRecord, error) {
	reply, err := k.call(ctx, map[string]any{"op": "list-records"}, nil)
	if err != nil {
		return nil, err
	}
	if reply.Records == nil || reply.Fields != nil || reply.Record != nil || reply.Field != nil {
		return nil, KeeperFailed
	}
	return *reply.Records, nil
}

// Fields lists the fields of the record that a mapping can select. An empty
// list means that the record has no field that holds a secret.
func (k *Keeper) Fields(ctx context.Context, record string) ([]KeeperField, error) {
	if !recordUID.MatchString(record) {
		return nil, KeeperNotFound
	}
	reply, err := k.call(ctx, map[string]any{"op": "list-fields", "record": record}, nil)
	if err != nil {
		return nil, err
	}
	if reply.Fields == nil || reply.Records != nil || reply.Record != nil || reply.Field != nil {
		return nil, KeeperFailed
	}
	for _, f := range *reply.Fields {
		if f.Kind != "standard" && f.Kind != "custom" || !f.Mapping().valid() {
			return nil, KeeperFailed
		}
	}
	return *reply.Fields, nil
}

// SaveField replaces the value of one field of a record with secret. The
// caller keeps secret and clears it.
func (k *Keeper) SaveField(ctx context.Context, record string, field KeeperMapping, secret []byte) (KeeperLocator, error) {
	if !recordUID.MatchString(record) || !field.valid() {
		return KeeperLocator{}, KeeperNotFound
	}
	want := KeeperLocator{record, field}
	return k.save(ctx, map[string]any{"op": "save-field", "record": record, "field": field}, secret, &want)
}

// AddRecord saves secret as the Password of a new login record titled title.
// The caller keeps secret and clears it.
func (k *Keeper) AddRecord(ctx context.Context, title string, secret []byte) (KeeperLocator, error) {
	if strings.TrimSpace(title) == "" {
		return KeeperLocator{}, KeeperFailed
	}
	return k.save(ctx, map[string]any{"op": "add-record", "title": title}, secret, nil)
}

func (k *Keeper) save(ctx context.Context, request map[string]any, secret []byte, want *KeeperLocator) (KeeperLocator, error) {
	if len(bytes.TrimSpace(secret)) == 0 || len(secret) > maxKeeperSecret {
		return KeeperLocator{}, KeeperFailed
	}
	reply, err := k.call(ctx, request, secret)
	if err == KeeperFailed {
		// The helper may have sent the write before it failed or stopped.
		return KeeperLocator{}, KeeperSaveUnconfirmed
	}
	if err != nil {
		return KeeperLocator{}, err
	}
	if reply.Record == nil || reply.Field == nil || reply.Records != nil || reply.Fields != nil {
		return KeeperLocator{}, KeeperSaveUnconfirmed
	}
	got := KeeperLocator{*reply.Record, *reply.Field}
	if want == nil {
		want = &KeeperLocator{got.Record, KeeperMapping{Standard: "password"}}
	}
	if got != *want || !recordUID.MatchString(got.Record) {
		return KeeperLocator{}, KeeperSaveUnconfirmed
	}
	return got, nil
}

// The keys that design.md allows in a reply. Anything else fails.
type keeperReply struct {
	Status  string          `json:"status"`
	Records *[]KeeperRecord `json:"records"`
	Fields  *[]KeeperField  `json:"fields"`
	Record  *string         `json:"record"`
	Field   *KeeperMapping  `json:"field"`
}

var keeperFailures = map[string]Failure{
	"login-required":      KeeperLoginRequired,
	"not-found":           KeeperNotFound,
	"denied":              KeeperDenied,
	"unsupported-version": KeeperUnsupported,
	"failed":              KeeperFailed,
}

func (k *Keeper) call(ctx context.Context, request map[string]any, secret []byte) (*keeperReply, error) {
	line, err := json.Marshal(request)
	if err != nil || len(line) > maxKeeperRequest {
		return nil, KeeperFailed
	}
	out, err := k.run(ctx, line, secret)
	if err != nil {
		return nil, KeeperFailed
	}
	return parseKeeperReply(out)
}

// launch runs the helper once: the request as one line of JSON on standard
// input, then the secret to the end of the input. The secret is never an
// argument. Standard error goes to the null device.
func (k *Keeper) launch(ctx context.Context, line, secret []byte) ([]byte, error) {
	input, err := pipeWith(append(line, '\n'), secret)
	if err != nil {
		return nil, err
	}
	defer input.Close()
	helperRead, helperWrite, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer helperRead.Close()

	cmd := exec.CommandContext(ctx, k.python, "-I", "/dev/fd/3")
	cmd.Dir = k.home
	cmd.Env = []string{"HOME=" + k.home, "PATH=/usr/bin:/bin"}
	cmd.Stdin = input
	cmd.ExtraFiles = []*os.File{helperRead}
	var out limitedBuffer
	cmd.Stdout = &out
	if err := cmd.Start(); err != nil {
		helperWrite.Close()
		return nil, err
	}
	go func() {
		_, _ = helperWrite.Write(keeperHelper)
		helperWrite.Close()
	}()
	if err := cmd.Wait(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func parseKeeperReply(data []byte) (*keeperReply, error) {
	if !exactKeys(data) {
		return nil, KeeperFailed
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	var reply keeperReply
	if d.Decode(&reply) != nil || d.Decode(new(any)) != io.EOF {
		return nil, KeeperFailed
	}
	if reply.Status != "ok" {
		failure, known := keeperFailures[reply.Status]
		if !known || reply.Records != nil || reply.Fields != nil || reply.Record != nil || reply.Field != nil {
			return nil, KeeperFailed
		}
		return nil, failure
	}
	if reply.Field != nil && !reply.Field.valid() {
		return nil, KeeperFailed
	}
	return &reply, nil
}

// exactKeys reports whether every key in the reply is one that design.md
// names, written as it names it. encoding/json matches keys without regard
// to case.
func exactKeys(data []byte) bool {
	var reply map[string]json.RawMessage
	if json.Unmarshal(data, &reply) != nil {
		return false
	}
	entries := map[string][]string{"records": {"uid", "title", "type"}, "fields": {"kind", "type", "label", "concealed"}}
	for key, raw := range reply {
		switch key {
		case "status", "record":
		case "records", "fields":
			var list []map[string]json.RawMessage
			if json.Unmarshal(raw, &list) != nil {
				return false
			}
			for _, entry := range list {
				for name := range entry {
					if !slices.Contains(entries[key], name) {
						return false
					}
				}
			}
		case "field":
			var mapping map[string]json.RawMessage
			if json.Unmarshal(raw, &mapping) != nil {
				return false
			}
			for name := range mapping {
				if name != "custom" && name != "standard" {
					return false
				}
			}
		default:
			return false
		}
	}
	return true
}

// pipeWith returns the read end of a pipe that holds head and then secret,
// written straight from the caller's memory, so no buffer here keeps a copy.
// Both fit in the pipe's buffer.
func pipeWith(head, secret []byte) (*os.File, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	for _, part := range [][]byte{head, secret} {
		if _, err := w.Write(part); err != nil {
			w.Close()
			r.Close()
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		r.Close()
		return nil, err
	}
	return r, nil
}

type limitedBuffer struct{ bytes.Buffer }

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > maxKeeperReply {
		return 0, errors.New("reply too large")
	}
	return b.Buffer.Write(p)
}

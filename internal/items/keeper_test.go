package items

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// When the test binary runs under a Python name, it is the stub interpreter:
// it records its arguments, environment, directory, standard input, and the
// file on descriptor 3 beside itself, and prints the reply stored there.
func TestMain(m *testing.M) {
	if pythonName.MatchString(filepath.Base(os.Args[0])) {
		os.Exit(stubInterpreter())
	}
	os.Exit(m.Run())
}

type interpreterCall struct {
	Args   []string `json:"args"`
	Env    []string `json:"env"`
	Dir    string   `json:"dir"`
	Stdin  []byte   `json:"stdin"`
	Helper []byte   `json:"helper"`
}

func stubInterpreter() int {
	dir := filepath.Dir(os.Args[0])
	stdin, err := readAll(os.Stdin)
	if err != nil {
		return 70
	}
	helper, err := readAll(os.NewFile(3, "helper"))
	if err != nil {
		return 70
	}
	wd, _ := os.Getwd()
	record, _ := json.Marshal(interpreterCall{os.Args, os.Environ(), wd, stdin, helper})
	if os.WriteFile(filepath.Join(dir, "call.json"), record, 0o600) != nil {
		return 70
	}
	os.Stderr.WriteString("EXAMPLE-STDERR-NOISE\n")
	reply, err := os.ReadFile(filepath.Join(dir, "reply.json"))
	if err != nil {
		return 70
	}
	os.Stdout.Write(reply)
	return 0
}

func readAll(f *os.File) ([]byte, error) {
	var out []byte
	buf := make([]byte, 4096)
	for {
		n, err := f.Read(buf)
		out = append(out, buf[:n]...)
		if err != nil {
			if err.Error() == "EOF" {
				return out, nil
			}
			return out, err
		}
	}
}

// commanderLayout builds Homebrew's layout: PREFIX/bin/keeper links to
// Cellar/.../libexec/bin/keeper, whose #! line is written by line(dir), where
// dir is the script's real directory. The stub interpreter is linked into
// that directory as name.
func commanderLayout(t *testing.T, name string, line func(dir string) string) (keeper, dir string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir = filepath.Join(root, "Cellar/keeper-commander/1.0/libexec/bin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if name != "" {
		if err := os.Symlink(self, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	script := filepath.Join(dir, "keeper")
	if err := os.WriteFile(script, []byte(line(dir)+"\nimport keepercommander\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	keeper = filepath.Join(root, "bin/keeper")
	if err := os.MkdirAll(filepath.Dir(keeper), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../Cellar/keeper-commander/1.0/libexec/bin/keeper", keeper); err != nil {
		t.Fatal(err)
	}
	return keeper, dir
}

func TestKeeperInterpreterComesFromTheScriptsDirectory(t *testing.T) {
	shebang := func(name string) func(string) string {
		return func(dir string) string { return "#!" + filepath.Join(dir, name) }
	}
	for _, tc := range []struct {
		name, link string
		line       func(dir string) string
		ok         bool
	}{
		{"Homebrew python", "python", shebang("python"), true},
		{"python3", "python3", shebang("python3"), true},
		{"python3.N", "python3.13", shebang("python3.13"), true},
		{"another directory", "python3", func(dir string) string { return "#!" + filepath.Join(filepath.Dir(dir), "python3") }, false},
		{"the same name elsewhere", "python3", func(string) string { return "#!/usr/bin/python3" }, false},
		{"env lookup", "python3", func(string) string { return "#!/usr/bin/env python3" }, false},
		{"an argument", "python3", func(dir string) string { return "#!" + filepath.Join(dir, "python3") + " -E" }, false},
		{"relative", "python3", func(string) string { return "#!python3" }, false},
		{"dot segments", "python3", func(dir string) string { return "#!" + dir + "/../bin/python3" }, false},
		{"another program", "ruby", shebang("ruby"), false},
		{"python2", "python2", shebang("python2"), false},
		{"missing interpreter", "", shebang("python3"), false},
		{"no #! line", "python3", func(string) string { return "\x7fELF" }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			keeper, dir := commanderLayout(t, tc.link, tc.line)
			k, err := NewKeeper(keeper, t.TempDir())
			if !tc.ok {
				if k != nil || err != KeeperNoPython {
					t.Fatalf("interpreter accepted: %v", err)
				}
				return
			}
			if err != nil || k.python != filepath.Join(dir, tc.link) {
				t.Fatalf("interpreter %v, %v", k, err)
			}
		})
	}
	if k, err := NewKeeper("keeper", t.TempDir()); k != nil || err != KeeperNoPython {
		t.Fatal("a relative keeper path was accepted")
	}
}

func stubKeeper(t *testing.T, reply string) (*Keeper, string) {
	t.Helper()
	keeper, dir := commanderLayout(t, "python", func(dir string) string { return "#!" + filepath.Join(dir, "python") })
	if err := os.WriteFile(filepath.Join(dir, "reply.json"), []byte(reply), 0o600); err != nil {
		t.Fatal(err)
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	k, err := NewKeeper(keeper, home)
	if err != nil {
		t.Fatal(err)
	}
	return k, dir
}

func lastCall(t *testing.T, dir string) interpreterCall {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "call.json"))
	if err != nil {
		t.Fatal(err)
	}
	var call interpreterCall
	if err := json.Unmarshal(data, &call); err != nil {
		t.Fatal(err)
	}
	return call
}

func TestKeeperSaveSendsTheSecretOnStandardInputOnly(t *testing.T) {
	const secret = "EXAMPLE-SECRET-TOKEN"
	const uid = "RVhBTVBMRS1SRUNPUkQtMQ"
	k, dir := stubKeeper(t, `{"status": "ok", "record": "`+uid+`", "field": {"custom": "EXAMPLE LABEL"}}`+"\n")
	held := []byte(secret)
	got, err := k.SaveField(t.Context(), uid, KeeperMapping{Custom: "EXAMPLE LABEL"}, held)
	if err != nil || got != (KeeperLocator{uid, KeeperMapping{Custom: "EXAMPLE LABEL"}}) {
		t.Fatalf("save: %+v, %v", got, err)
	}
	if string(held) != secret {
		t.Fatal("the save changed the caller's held secret")
	}
	call := lastCall(t, dir)
	if !slices.Equal(call.Args, []string{filepath.Join(dir, "python"), "-I", "/dev/fd/3"}) {
		t.Fatalf("arguments %q", call.Args)
	}
	for _, arg := range call.Args {
		if strings.Contains(arg, secret) {
			t.Fatal("an argument holds the secret")
		}
	}
	if env := slices.Sorted(slices.Values(call.Env)); !slices.Equal(env, []string{"HOME=" + k.home, "PATH=/usr/bin:/bin"}) {
		t.Fatalf("environment %q", env)
	}
	if call.Dir != k.home {
		t.Fatalf("working directory %q", call.Dir)
	}
	want := `{"field":{"custom":"EXAMPLE LABEL"},"op":"save-field","record":"` + uid + `"}` + "\n" + secret
	if string(call.Stdin) != want {
		t.Fatalf("standard input %q", call.Stdin)
	}
	if !reflect.DeepEqual(call.Helper, keeperHelper) || len(keeperHelper) == 0 {
		t.Fatal("descriptor 3 did not carry the embedded helper")
	}
}

func TestKeeperListingAndNewRecord(t *testing.T) {
	k, dir := stubKeeper(t, `{"status": "ok", "records": [{"uid": "RVhBTVBMRS1SRUNPUkQtMQ", "title": "EXAMPLE-RECORD", "type": "login"}]}`)
	records, err := k.Records(t.Context())
	if err != nil || !slices.Equal(records, []KeeperRecord{{"RVhBTVBMRS1SRUNPUkQtMQ", "EXAMPLE-RECORD", "login"}}) {
		t.Fatalf("records %v, %v", records, err)
	}
	if call := lastCall(t, dir); string(call.Stdin) != `{"op":"list-records"}`+"\n" {
		t.Fatalf("standard input %q", call.Stdin)
	}

	k, _ = stubKeeper(t, `{"status": "ok", "fields": [{"kind": "standard", "type": "password", "label": "", "concealed": true},
		{"kind": "custom", "type": "secret", "label": "EXAMPLE LABEL", "concealed": true}]}`)
	fields, err := k.Fields(t.Context(), "RVhBTVBMRS1SRUNPUkQtMQ")
	if err != nil || len(fields) != 2 || fields[0].Mapping() != (KeeperMapping{Standard: "password"}) ||
		fields[1].Mapping() != (KeeperMapping{Custom: "EXAMPLE LABEL"}) {
		t.Fatalf("fields %v, %v", fields, err)
	}

	k, _ = stubKeeper(t, `{"status": "ok", "fields": []}`)
	if fields, err := k.Fields(t.Context(), "RVhBTVBMRS1SRUNPUkQtMQ"); err != nil || fields == nil || len(fields) != 0 {
		t.Fatal("a record without a secret field was not listed as empty")
	}

	k, dir = stubKeeper(t, `{"status": "ok", "record": "TkVXLVJFQ09SRC1VSUQtMQ", "field": {"standard": "password"}}`)
	got, err := k.AddRecord(t.Context(), "EXAMPLE-RECORD", []byte("EXAMPLE-SECRET-TOKEN"))
	if err != nil || got != (KeeperLocator{"TkVXLVJFQ09SRC1VSUQtMQ", KeeperMapping{Standard: "password"}}) {
		t.Fatalf("add: %+v, %v", got, err)
	}
	if call := lastCall(t, dir); string(call.Stdin) != `{"op":"add-record","title":"EXAMPLE-RECORD"}`+"\nEXAMPLE-SECRET-TOKEN" {
		t.Fatalf("standard input %q", call.Stdin)
	}
}

// replying returns a Keeper whose helper prints reply, without a process.
func replying(reply string) *Keeper {
	return &Keeper{run: func(context.Context, []byte, []byte) ([]byte, error) { return []byte(reply), nil }}
}

func TestKeeperAcceptsOnlyTheRepliesOfDesign(t *testing.T) {
	const uid = "RVhBTVBMRS1SRUNPUkQtMQ"
	for _, tc := range []struct{ name, reply string }{
		{"a value key", `{"status": "ok", "records": [], "value": "EXAMPLE-SECRET"}`},
		{"a value inside a record", `{"status": "ok", "records": [{"uid": "` + uid + `", "title": "T", "type": "login", "value": "EXAMPLE-SECRET"}]}`},
		{"a value inside a field", `{"status": "ok", "fields": [{"kind": "custom", "type": "text", "label": "L", "concealed": false, "value": ["EXAMPLE-SECRET"]}]}`},
		{"another operation's key", `{"status": "ok", "fields": []}`},
		{"an unknown status", `{"status": "partial", "records": []}`},
		{"a failure with data", `{"status": "failed", "records": []}`},
		{"two replies", `{"status": "ok", "records": []} {"status": "ok", "records": []}`},
		{"no status", `{"records": []}`},
		{"not JSON", `EXAMPLE-SECRET`},
		{"empty", ``},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := replying(tc.reply).Records(t.Context()); got != nil || err != KeeperFailed {
				t.Fatalf("reply accepted: %v, %v", got, err)
			}
		})
	}
	for status, want := range keeperFailures {
		if _, err := replying(`{"status": "` + status + `"}`).Records(t.Context()); err != want {
			t.Fatalf("%s gave %v", status, err)
		}
	}
	if _, err := replying(`{"status": "ok", "fields": [{"kind": "other", "type": "text", "label": "L", "concealed": false}]}`).
		Fields(t.Context(), uid); err != KeeperFailed {
		t.Fatal("an unknown field kind was accepted")
	}
}

func TestKeeperSaveNeedsTheSavedLocator(t *testing.T) {
	const uid = "RVhBTVBMRS1SRUNPUkQtMQ"
	for _, reply := range []string{
		`{"status": "ok", "record": "` + uid + `", "field": {"custom": "OTHER LABEL"}}`,
		`{"status": "ok", "record": "T1RIRVItUkVDT1JELVVJRA", "field": {"custom": "EXAMPLE LABEL"}}`,
		`{"status": "ok", "record": "` + uid + `", "field": {"custom": "EXAMPLE LABEL", "standard": "password"}}`,
		`{"status": "ok", "record": "` + uid + `"}`,
		`{"status": "ok"}`,
	} {
		if _, err := replying(reply).SaveField(t.Context(), uid, KeeperMapping{Custom: "EXAMPLE LABEL"}, []byte("EXAMPLE-SECRET")); err == nil {
			t.Fatalf("unconfirmed save accepted: %s", reply)
		}
	}
	for _, reply := range []string{
		`{"status": "ok", "record": "` + uid + `", "field": {"custom": "Password"}}`,
		`{"status": "ok", "record": "EXAMPLE", "field": {"standard": "password"}}`,
	} {
		if _, err := replying(reply).AddRecord(t.Context(), "EXAMPLE-RECORD", []byte("EXAMPLE-SECRET")); err == nil {
			t.Fatalf("unconfirmed new record accepted: %s", reply)
		}
	}
}

func TestKeeperRepliesMatchKeysExactly(t *testing.T) {
	const uid = "RVhBTVBMRS1SRUNPUkQtMQ"
	for _, reply := range []string{
		`{"STATUS": "ok", "records": []}`,
		`{"status": "ok", "Records": []}`,
		`{"status": "ok", "records": [{"UID": "` + uid + `", "title": "T", "type": "login"}]}`,
	} {
		if _, err := replying(reply).Records(t.Context()); err != KeeperFailed {
			t.Fatalf("reply accepted: %s", reply)
		}
	}
	if _, err := replying(`{"status": "ok", "record": "`+uid+`", "field": {"Custom": "L"}}`).
		SaveField(t.Context(), uid, KeeperMapping{Custom: "L"}, []byte("EXAMPLE-SECRET")); err == nil {
		t.Fatal("a case variant of a mapping key was accepted")
	}
}

func TestKeeperSaveWithAnUnknownOutcomeSaysToCheck(t *testing.T) {
	const uid = "RVhBTVBMRS1SRUNPUkQtMQ"
	stopped := &Keeper{run: func(context.Context, []byte, []byte) ([]byte, error) { return nil, errors.New("signal: killed") }}
	for name, k := range map[string]*Keeper{"failed": replying(`{"status": "failed"}`), "stopped": stopped, "garbled": replying(`{"status"`)} {
		if _, err := k.SaveField(t.Context(), uid, KeeperMapping{Custom: "L"}, []byte("EXAMPLE-SECRET")); err != KeeperSaveUnconfirmed {
			t.Fatalf("%s field save gave %v", name, err)
		}
		if _, err := k.AddRecord(t.Context(), "EXAMPLE-RECORD", []byte("EXAMPLE-SECRET")); err != KeeperSaveUnconfirmed {
			t.Fatalf("%s new record gave %v", name, err)
		}
	}
	for status, want := range map[string]Failure{"denied": KeeperDenied, "login-required": KeeperLoginRequired, "not-found": KeeperNotFound} {
		if _, err := replying(`{"status": "`+status+`"}`).SaveField(t.Context(), uid, KeeperMapping{Custom: "L"}, []byte("S")); err != want {
			t.Fatalf("%s gave %v", status, err)
		}
	}
}

func TestKeeperSaveRefusesBeforeRunning(t *testing.T) {
	runs := 0
	k := &Keeper{run: func(context.Context, []byte, []byte) ([]byte, error) { runs++; return nil, errors.New("ran") }}
	for _, secret := range [][]byte{nil, []byte(" \n"), make([]byte, maxKeeperSecret+1)} {
		if _, err := k.AddRecord(t.Context(), "EXAMPLE-RECORD", secret); err != KeeperFailed {
			t.Fatal("an empty or oversized secret was sent")
		}
	}
	if _, err := k.SaveField(t.Context(), "EXAMPLE", KeeperMapping{Custom: "L"}, []byte("S")); err != KeeperNotFound {
		t.Fatal("an invalid record UID was sent")
	}
	if _, err := k.SaveField(t.Context(), "RVhBTVBMRS1SRUNPUkQtMQ", KeeperMapping{Custom: "L", Standard: "password"}, []byte("S")); err != KeeperNotFound {
		t.Fatal("an invalid mapping was sent")
	}
	if runs != 0 {
		t.Fatal("the helper ran")
	}
}

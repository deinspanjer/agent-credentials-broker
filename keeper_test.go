package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
)

func TestExampleStoreConfig(t *testing.T) {
	cfg, err := loadConfig("config.example.json", storeTypes)
	if err != nil || len(cfg.methods()) != 2 {
		t.Fatal("example config did not load the Keeper store", err)
	}
}

func TestKeeperShareRegions(t *testing.T) {
	want := []string{"keepersecurity.com", "keepersecurity.eu", "keepersecurity.com.au",
		"keepersecurity.ca", "keepersecurity.jp", "govcloud.keepersecurity.us"}
	for _, host := range append(slices.Clone(want), "keepersecurity.com.example.org", "examplekeepersecurity.com") {
		t.Run(host, func(t *testing.T) {
			link := "https://" + host + "/vault/share/#" + strings.Repeat("a", 43)
			var reads int
			s := keeperIsle{read: func(_ context.Context, in keeperInput) (map[string]string, error) {
				reads++
				if in.Link != link || in.UID != "" || in.CommanderPath != "" {
					return nil, errors.New("share loader received the wrong input")
				}
				return map[string]string{"sample": "fixture"}, nil
			}}
			fields, err := s.load(t.Context(), "share", []byte(link), toolPaths{})
			if slices.Contains(want, host) {
				if reads != 1 || err != nil || fields["sample"] != "fixture" {
					t.Fatal("valid region was not read once", reads, err)
				}
			} else if reads != 0 || err == nil {
				t.Fatal("unrecognized host reached the reader", reads)
			}
		})
	}
	helper, err := os.ReadFile("service/keeper-recipient.cjs")
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`const shareHosts = (\[[^\n]+\]);`).FindSubmatch(helper)
	var helperHosts []string
	if match == nil || json.Unmarshal(match[1], &helperHosts) != nil || !slices.Equal(helperHosts, shareHosts) {
		t.Fatal("helper and Go region lists differ")
	}
	doc, err := os.ReadFile("docs/reference.md")
	if err != nil {
		t.Fatal(err)
	}
	var docHosts []string
	for _, match := range regexp.MustCompile("`([a-z.]*keepersecurity[.a-z]+)`").FindAllSubmatch(doc, -1) {
		docHosts = append(docHosts, string(match[1]))
	}
	if !slices.Equal(docHosts, shareHosts) {
		t.Fatal("documented and Go region lists differ")
	}
}

func TestStatusReadsConfiguredMethodsWithoutChangingLease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	const data = `{"stores":{"keeper":{"isles":{
		"work":{"record":"BBBBBBBBBBBBBBBBBBBBBB","leaseHours":2,"fields":{"daily":{"custom":"Work token"}}},
		"personal":{"fields":{"personal":{"custom":"Personal token"}}}
	}}}}`
	write := func(data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write([]byte(data))
	start := time.Now()
	b := broker{now: func() time.Time { return start }, loadStores: keeperFixture(path, func(context.Context, keeperInput) (map[string]string, error) {
		return map[string]string{"daily": "fixture-bitbucket"}, nil
	})}
	defer b.handle(t.Context(), request{Action: "lock"})
	status := func() reply { return b.handle(t.Context(), request{Action: "status"}) }
	got := status()
	if got.State != "locked" || got.Methods == nil || len(*got.Methods) != 4 {
		t.Fatal("valid Keeper configuration lacks both isles' methods", got)
	}
	for i, id := range []string{"keeper/work", "keeper/personal"} {
		local, input := (*got.Methods)[i*2], (*got.Methods)[i*2+1]
		if local.Isle != id || local.ID != "commander" || local.Label != "Keeper" || local.Input ||
			input.Isle != id || input.ID != "share" || input.Label != "one-time-share" || !input.Input || input.Prompt == "" {
			t.Fatal("wrong unlock methods", local, input)
		}
	}
	deadline := start.Add(2 * time.Hour).UTC().Format(time.RFC3339)
	b.handle(t.Context(), selectUnlock("keeper/work", "commander", ""))
	active := status()
	if active.State != "unlocked" || active.Expires != deadline || !slices.Equal(active.Isles, []isleStatus{{"keeper/work", deadline}}) {
		t.Fatal("incorrect status after unlocking one isle", active)
	}
	for _, invalid := range []string{`{"stores":{"example":{}}}`, `{"stores":{"keeper":{"fields":{}}}}`,
		`{"stores":{"keeper":{"fields":{"one":"Label"},"extra":true}}}`, `{"keeperFields":{"one":"Label"}}`, `{}`} {
		write([]byte(invalid))
		got := status()
		if got.Methods == nil || len(*got.Methods) != 0 || got.Expires != active.Expires || !slices.Equal(got.Isles, active.Isles) {
			t.Fatal("config edit changed lease or offered invalid methods", got)
		}
	}
}

// Exercise the panel's actual WebCrypto code against the Go recipient.
// No requests to Keeper, keychain access, or credentials are needed.
func TestSealedKeeperLease(t *testing.T) {
	const id = "keeper/default"
	const input = "https://keepersecurity.com/vault/share/#aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	k, err := newInputOpener()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	reads, checks := 0, 0
	b := broker{now: func() time.Time { return now }, input: k}
	defer b.handle(t.Context(), request{Action: "lock"})
	b.loadStores = keeperFixture("testdata/github/config.json", func(_ context.Context, got keeperInput) (map[string]string, error) {
		reads++
		if got.Link != input {
			return nil, errors.New("fixture rejected input")
		}
		values := map[string]string{}
		for name := range got.Fields {
			values[name] = "fixture-" + name
		}
		values["personal.daily"] = "fixture-secret"
		return values, nil
	})
	b.check = func(_ context.Context, token, login string) (string, error) {
		checks++
		if token != "fixture-secret" || login != "fixture-user" {
			return "", errors.New("wrong credential after sealed unlock")
		}
		return "", nil
	}
	run := func(r request) reply { return b.handle(t.Context(), r) }
	key := run(request{Action: "input-key"}).PublicKey
	js := `import {sealInput} from './status/seal.js';process.stdout.write(await sealInput(process.argv[1],process.argv[2]))`
	ciphertext, err := exec.Command("node", "--input-type=module", "-e", js, key, "\ufeff \t"+input+"\u00a0 ").Output()
	if err != nil {
		t.Fatal("panel encryption failed", err)
	}
	r := run(selectUnlock(id, "share", string(ciphertext)))
	expires := now.Add(defaultLease).UTC().Format(time.RFC3339)
	if r.State != "unlocked" || !slices.Equal(r.Isles, []isleStatus{{id, expires}}) || r.Expires != expires ||
		run(request{Action: "identity"}).Code != 0 || reads != 1 || checks != 1 {
		t.Fatalf("sealed panel input did not unlock the isle: %+v", r)
	}
	now = now.Add(time.Minute)
	if run(selectUnlock(id, "share", "invalid")).Code == 0 {
		t.Fatal("invalid envelope accepted")
	}
	if got := run(request{Action: "status"}); got.State != r.State || !slices.Equal(got.Isles, r.Isles) || got.Expires != r.Expires ||
		run(request{Action: "identity"}).Code != 0 || reads != 1 || checks != 2 {
		t.Fatal("malformed envelope changed the isle or its deadline")
	}
	data, _ := json.Marshal(r)
	var exposed map[string]json.RawMessage
	_ = json.Unmarshal(data, &exposed)
	if len(exposed) != 3 || exposed["state"] == nil || exposed["isles"] == nil || exposed["expires"] == nil {
		t.Fatal("unlock reply did not expose exactly state, expires and isles")
	}
	var isles []map[string]json.RawMessage
	if json.Unmarshal(exposed["isles"], &isles) != nil || len(isles) != 1 || len(isles[0]) != 2 ||
		isles[0]["isle"] == nil || isles[0]["expires"] == nil {
		t.Fatal("isle entry did not expose exactly its identity and expiry")
	}
	now = now.Add(8 * time.Hour)
	if run(request{Action: "status"}).State != "locked" || run(request{Action: "identity"}).Code != 75 {
		t.Fatal("expired test lease remained usable")
	}
}

func TestKeeperRecipientPath(t *testing.T) {
	for _, executable := range []string{
		"/scratch/bin/agent-credentials-broker",
		"/scratch/bin/AgentCredentialsBroker.app/Contents/MacOS/agent-credentials-broker",
	} {
		if got := keeperRecipientPath(executable); got != "/scratch/bin/keeper-recipient" {
			t.Fatalf("Keeper helper lookup for %q gave %q", executable, got)
		}
	}
}

func TestKeeperOnlyProfiles(t *testing.T) {
	for _, tc := range []struct {
		profile string
		method  string
		want    map[string]string
	}{
		{"bitbucket", "commander", map[string]string{"daily": "fixture-bitbucket"}},
		{"github", "share", map[string]string{
			"work.daily": "fixture-work-fine", "work.notifications": "fixture-work-classic",
			"personal.daily": "fixture-personal-fine", "personal.upstream": "fixture-personal-classic",
		}},
	} {
		t.Run(tc.profile, func(t *testing.T) {
			dir := filepath.Join("testdata", tc.profile)
			// Inject only record retrieval. The real helper selects fields from the
			// same broker input as a Commander read or a redeemed share.
			const js = `const {readFields}=require('./service/keeper-recipient.cjs'),fs=require('node:fs');
			const input=JSON.parse(fs.readFileSync(0)),record=JSON.parse(fs.readFileSync(process.argv[1]));
			const read=()=>record, deny=()=>{throw Error()};
			readFields(input,input.uid==='BBBBBBBBBBBBBBBBBBBBBB'&&input.commanderPath==='/usr/bin/true'?read:deny,
				input.link==='https://keepersecurity.com/vault/share/#'+'a'.repeat(43)?read:deny)
				.then(v=>process.stdout.write(JSON.stringify(v))).catch(()=>process.exitCode=1);`
			load := keeperFixture(filepath.Join(dir, "config.json"), func(ctx context.Context, input keeperInput) (map[string]string, error) {
				cmd := exec.CommandContext(ctx, "node", "-e", js, filepath.Join(dir, "record.json"))
				data, err := json.Marshal(input)
				if err != nil {
					return nil, err
				}
				cmd.Stdin = bytes.NewReader(data)
				out, err := cmd.Output()
				if err != nil {
					return nil, errors.New("fixture read failed")
				}
				var fields map[string]string
				err = json.Unmarshal(out, &fields)
				return fields, err
			})
			k, err := newInputOpener()
			if err != nil {
				t.Fatal(err)
			}
			b := broker{now: time.Now, input: k, loadStores: load} // no GitHub or 1Password clients
			var sealed string
			if tc.method == "share" {
				sealed = sealFixture(t, &b, []byte("https://keepersecurity.com/vault/share/#aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"))
			}
			got := b.handle(t.Context(), selectUnlock("keeper/default", tc.method, sealed))
			if got.State != "unlocked" || !slices.Equal(got.Isles, []isleStatus{{"keeper/default", got.Expires}}) || !maps.Equal(b.active["keeper/default"].values, tc.want) {
				t.Fatal("wrong lease or credential mapping")
			}
			if tc.profile == "bitbucket" {
				b.bitbucketRead = func(_ context.Context, r brokerconfig.BitbucketRead, token string) error {
					if token != "fixture-bitbucket" || r.Repository != "team/private-repo" || r.Email != "reader@example.org" {
						return errors.New("wrong credential or target")
					}
					return nil
				}
				if got := b.handle(t.Context(), request{Action: "bitbucket-read"}); got.Repository != "team/private-repo" || got.Code != 0 {
					t.Fatal("Bitbucket-only repository read failed")
				}
			} else if got := b.handle(t.Context(), request{Action: "bitbucket-read"}); got.Code != 77 {
				t.Fatal("GitHub lease enabled Bitbucket")
			}
			b.handle(t.Context(), request{Action: "lock"})
		})
	}
}

func TestKeeperSecretPreservesAppPEM(t *testing.T) {
	value := fixturePEM(fixtureRSA(t, 2048))
	read := func(ctx context.Context, input keeperInput) (map[string]string, error) {
		const js = `const {selectFields}=require('./service/keeper-recipient.cjs'),fs=require('node:fs');
			const {fields,value}=JSON.parse(fs.readFileSync(0,'utf8'));
			process.stdout.write(JSON.stringify(selectFields({custom:[{type:'secret',label:'KEY_FIELD_LABEL',value:[value]}]},fields)));`
		req, _ := json.Marshal(map[string]any{"fields": input.Fields, "value": value})
		cmd := exec.CommandContext(ctx, "node", "-e", js)
		cmd.Stdin = bytes.NewReader(req)
		out, err := cmd.Output()
		if err != nil {
			return nil, errors.New("fixture read failed")
		}
		var m map[string]string
		if json.Unmarshal(out, &m) != nil || m[appFixtureKey] != value {
			return nil, errors.New("Keeper changed the PEM")
		}
		return m, nil
	}
	b := &broker{now: time.Now, loadStores: keeperFixture(appFixturePath, read)}
	defer b.handle(t.Context(), request{Action: "lock"})
	unlockFixture(t, b, workUnlock)
}

func TestKeeperCommanderWithoutRecordDoesNotRead(t *testing.T) {
	k := keeperIsle{read: func(context.Context, keeperInput) (map[string]string, error) {
		t.Fatal("Commander was called without a record")
		return nil, nil
	}}
	if _, err := k.load(t.Context(), "commander", nil, toolPaths{keeper: "/usr/bin/true"}); err == nil {
		t.Fatal("Commander succeeded without a record")
	}
}

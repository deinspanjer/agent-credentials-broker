package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestResolveToolUsesOnlyConfiguredOrStandardPaths(t *testing.T) {
	for _, tc := range []struct{ name, missing string }{{"gh", ghNotFound}, {"bkt", bktNotFound}} {
		t.Run(tc.name, func(t *testing.T) { testResolveTool(t, tc.name, tc.missing) })
	}
}

func testResolveTool(t *testing.T, name, missing string) {
	root := t.TempDir()
	executable := func(path string) string {
		t.Helper()
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	arm := executable("arm/" + name)
	intel := executable("intel/" + name)
	custom := executable("custom/" + name)
	t.Setenv("PATH", filepath.Dir(executable("shell/"+name)))
	dirs := []string{filepath.Dir(arm), filepath.Dir(intel)}
	for _, tc := range []struct {
		name, configured, want, wantError string
		dirs                              []string
	}{
		{"configured wins", custom, custom, "", dirs},
		{"first standard match", "", arm, "", dirs},
		{"second standard match", "", intel, "", []string{filepath.Join(root, "absent"), dirs[1]}},
		{"relative override rejected", name, "", "tools." + name + " must be an absolute path", dirs},
		{"configured missing does not fall back", filepath.Join(root, "absent", name), "", missing, dirs},
		{"missing never searches PATH", "", "", missing, []string{filepath.Join(root, "absent")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var configured map[string]string
			if tc.configured != "" {
				configured = map[string]string{name: tc.configured}
			}
			got, err := resolveTool(name, configured, tc.dirs)
			var message string
			if err != nil {
				message = err.Error()
			}
			if got != tc.want || message != tc.wantError {
				t.Fatalf("resolved (%q, %q), want (%q, %q)", got, message, tc.want, tc.wantError)
			}
		})
	}
}

func TestBktToolPathFollowsSuccessfulLeaseRenewal(t *testing.T) {
	paths := [2]string{filepath.Join(t.TempDir(), "first-bkt"), filepath.Join(t.TempDir(), "next-bkt")}
	for _, path := range paths {
		if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	configAt := func(path string) string {
		return writeWorkConfig(t, func(cfg map[string]any) { cfg["tools"] = map[string]string{"bkt": path} })
	}
	path := configAt(paths[0])
	read := func(_ context.Context, _ keeperInput) (map[string]string, error) {
		return map[string]string{
			"work.github": "work-token", "work.bitbucket": "d29ya0BleGFtcGxlLm9yZzpmaXh0dXJlOnBhc3M=", "work.signing": "work-pass",
		}, nil
	}
	b := &broker{now: time.Now, loadStores: func() (storeConfig, error) { return keeperFixture(path, read)() }}
	defer b.handle(t.Context(), request{Action: "lock"})
	query := func() cliCredentialReply { return requestCLICredential(t, b, "bitbucket.org", "workspace/repo", "bkt") }
	unlockFixture(t, b, workUnlock)
	before := b.handle(t.Context(), request{Action: "status"}).Expires
	if got := query(); got.Path != paths[0] {
		t.Fatal("configured program did not reach the lease")
	}
	path = configAt("bkt")
	if got := b.handle(t.Context(), workUnlock); got.Code == 0 {
		t.Fatal("bare program name did not fail renewal")
	}
	if b.handle(t.Context(), request{Action: "status"}).Expires != before || query().Path != paths[0] {
		t.Fatal("failed renewal replaced the active tool path or deadline")
	}
	path = configAt(paths[1])
	if query().Path != paths[0] {
		t.Fatal("config edit took effect before renewal")
	}
	unlockFixture(t, b, workUnlock)
	if query().Path != paths[1] {
		t.Fatal("renewal did not use the new tool path")
	}
	path = configAt(filepath.Join(t.TempDir(), "missing"))
	unlockFixture(t, b, workUnlock)
	if got := query(); got.Code != 69 || got.Error != bktNotFound || got.Token != "" {
		t.Fatal("missing bkt did not fail closed")
	}
	if got := requestCLICredential(t, b, "github.com", "example-org/repo", "gh"); got.Token != "work-token" {
		t.Fatal("missing bkt affected another operation")
	}
}

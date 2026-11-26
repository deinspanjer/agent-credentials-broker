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
	"unicode"
)

var shareLink = regexp.MustCompile(`^https://([^/]+)/vault/share/#[A-Za-z0-9_-]{43}$`)
var shareHosts = []string{
	"keepersecurity.com", "keepersecurity.eu", "keepersecurity.com.au",
	"keepersecurity.ca", "keepersecurity.jp", "govcloud.keepersecurity.us",
}

type keeperSettings struct {
	Record string            `json:"record"`
	Fields map[string]string `json:"fields"`
}

type keeperIsle struct {
	keeperSettings
	read func(context.Context, keeperInput) (map[string]string, error)
}

func newKeeperIsle(_ string, raw json.RawMessage) (isle, error) {
	var settings keeperSettings
	if err := decodeStoreSettings(raw, &settings); err != nil {
		return nil, err
	}
	if len(settings.Fields) == 0 {
		return nil, configDiagnostic("Keeper needs at least one field mapping")
	}
	for name, label := range settings.Fields {
		if strings.TrimSpace(name) == "" || label == "" {
			return nil, configDiagnostic("invalid Keeper field mapping")
		}
	}
	return keeperIsle{settings, keeperHelper}, nil
}

func (k keeperIsle) names() []string { return slices.Collect(maps.Keys(k.Fields)) }

func (k keeperIsle) locator(name, isleID string) storeLocator {
	if k.Record == "" {
		return storeLocator{"keeper-share", isleID, k.Fields[name]}
	}
	return storeLocator{"keeper", k.Record, k.Fields[name]}
}

func (k keeperIsle) methods() []unlockMethod {
	return []unlockMethod{
		{ID: "commander", Label: "Keeper", Failure: "Keeper Commander could not read the configured fields. Check the Mac login and record."},
		{ID: "share", Label: "one-time-share", Input: true, Prompt: "Keeper One-Time Share link", Failure: "Keeper did not unlock. Verify the configured fields and use a fresh share link."},
	}
}

func (k keeperIsle) load(ctx context.Context, method string, input []byte, tools toolPaths) (map[string]string, error) {
	in := keeperInput{Fields: k.Fields}
	switch method {
	case "commander":
		if k.Record == "" {
			return nil, storeFailure("Keeper Commander needs a record UID.")
		}
		if tools.keeper == "" {
			return nil, storeFailure(keeperNotFound)
		}
		in.UID = k.Record
		in.CommanderPath = tools.keeper
	case "share":
		// Preserve the whitespace and BOM tolerance of the former panel trim.
		input = bytes.TrimFunc(input, func(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' })
		match := shareLink.FindSubmatch(input)
		if match == nil || !slices.Contains(shareHosts, string(match[1])) {
			return nil, storeFailure("Paste a Keeper One-Time Share link.")
		}
		in.Link = string(input)
	default:
		return nil, errors.New("unknown Keeper method")
	}
	return k.read(ctx, in)
}

type keeperInput struct {
	Link          string            `json:"link,omitempty"`
	UID           string            `json:"uid,omitempty"`
	CommanderPath string            `json:"commanderPath,omitempty"`
	Fields        map[string]string `json:"fields"`
}

func keeperHelper(ctx context.Context, input keeperInput) (map[string]string, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, keeperRecipientPath(exe))
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	if input.Link == "" {
		cmd.Env = append(cmd.Env, "HOME="+os.Getenv("HOME"))
	}
	data, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	defer clear(data)
	cmd.Stdin = bytes.NewReader(data)
	// Stdout is a private pipe to the broker. Never inherit SDK diagnostics.
	out, err := cmd.Output()
	if err != nil {
		return nil, errors.New("Keeper did not return the expected record")
	}
	defer clear(out)
	var fields map[string]string
	if json.Unmarshal(out, &fields) != nil || len(fields) == 0 {
		return nil, errors.New("invalid Keeper fields")
	}
	return fields, nil
}

func keeperRecipientPath(exe string) string {
	dir := filepath.Dir(exe)
	// The signed executable can report its path inside the app instead of bin/.
	const bundleDir = "AgentCredentialsBroker.app/Contents/MacOS"
	if strings.HasSuffix(dir, "/"+bundleDir) {
		dir = strings.TrimSuffix(dir, "/"+bundleDir)
	}
	return filepath.Join(dir, "keeper-recipient")
}

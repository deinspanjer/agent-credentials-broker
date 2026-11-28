package main

import (
	"errors"
	"os"
	"path/filepath"
)

const ghNotFound = "GitHub CLI not found; set tools.gh."
const bktNotFound = "Bitbucket CLI not found; set tools.bkt."
const keeperNotFound = "Keeper Commander not found; set tools.keeper."

var standardToolDirs = []string{"/opt/homebrew/bin", "/usr/local/bin"}

type toolPaths struct{ gh, bkt, keeper string }

func resolveTool(name string, tools map[string]string, dirs []string) (string, error) {
	var missing string
	switch name {
	case "gh":
		missing = ghNotFound
	case "bkt":
		missing = bktNotFound
	case "keeper":
		missing = keeperNotFound
	default:
		return "", errors.New("unknown broker tools key")
	}
	exists := func(path string) bool {
		info, err := os.Stat(path)
		return err == nil && info.Mode().IsRegular()
	}
	if path, configured := tools[name]; configured {
		if !filepath.IsAbs(path) {
			return "", configDiagnostic(name + "-path")
		}
		if exists(path) {
			return path, nil
		}
		return "", errors.New(missing)
	}
	for _, dir := range dirs {
		if path := filepath.Join(dir, name); exists(path) {
			return path, nil
		}
	}
	return "", errors.New(missing)
}

func (c config) resolveTools() toolPaths {
	gh, _ := resolveTool("gh", c.Tools, standardToolDirs)
	bkt, _ := resolveTool("bkt", c.Tools, standardToolDirs)
	keeper, _ := resolveTool("keeper", c.Tools, standardToolDirs)
	return toolPaths{gh: gh, bkt: bkt, keeper: keeper}
}

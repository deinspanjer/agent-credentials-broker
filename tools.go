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

func validateTools(tools map[string]string) error {
	for name, path := range tools {
		switch name {
		case "gh", "bkt", "keeper":
			if !filepath.IsAbs(path) {
				return toolPathError(name)
			}
		default:
			return configDiagnostic("unknown broker tools key")
		}
	}
	return nil
}

func toolPathError(name string) error {
	switch name {
	case "gh":
		return configDiagnostic("tools.gh must be an absolute path")
	case "bkt":
		return configDiagnostic("tools.bkt must be an absolute path")
	case "keeper":
		return configDiagnostic("tools.keeper must be an absolute path")
	default:
		return configDiagnostic("unknown broker tools key")
	}
}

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
			return "", toolPathError(name)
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

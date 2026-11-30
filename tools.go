package main

import (
	"errors"
	"os"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
)

const ghNotFound = "GitHub CLI not found; set tools.gh."
const bktNotFound = "Bitbucket CLI not found; set tools.bkt."
const keeperNotFound = "Keeper Commander not found; set tools.keeper."

type toolPaths struct{ gh, bkt, keeper string }

func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func resolveTool(name string, tools map[string]string, dirs []string) (string, error) {
	missing := map[string]string{"gh": ghNotFound, "bkt": bktNotFound, "keeper": keeperNotFound}[name]
	if missing == "" {
		return "", errors.New("unknown broker tools key")
	}
	if path := brokerconfig.ResolveTool(name, tools, dirs, regularFile); path != "" {
		return path, nil
	}
	return "", errors.New(missing)
}

func (c config) resolveTools() toolPaths {
	gh, _ := resolveTool("gh", c.Tools, brokerconfig.ToolDirs)
	bkt, _ := resolveTool("bkt", c.Tools, brokerconfig.ToolDirs)
	keeper, _ := resolveTool("keeper", c.Tools, brokerconfig.ToolDirs)
	return toolPaths{gh: gh, bkt: bkt, keeper: keeper}
}

package main

import (
	"maps"
	"slices"
	"strings"

	brokerconfig "github.com/deinspanjer/agent-credentials-broker/internal/config"
)

func permissionLevel(level string) int {
	switch level {
	case "read":
		return 1
	case "write":
		return 2
	case "admin":
		return 3
	}
	return 0
}

func (c config) appForRepo(repo string) string {
	for name, a := range c.GitHubApps {
		if a.Permits(repo) {
			return name
		}
	}
	return ""
}

func (c config) appOverrides(a *brokerconfig.AppRoute) []string {
	owner, _, _ := strings.Cut(a.Repositories[0], "/")
	var out []string
	for _, name := range slices.Sorted(maps.Keys(c.GitHubIdentities)) {
		for _, grant := range c.GitHubIdentities[name].GitCredentialRepositories {
			if strings.EqualFold(grant, owner+"/*") {
				out = append(out, "githubIdentities."+name)
				break
			}
		}
	}
	return out
}

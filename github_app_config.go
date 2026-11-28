package main

import (
	"maps"
	"slices"
	"strings"
)

type commitIdentity struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type appRoute struct {
	Credential   string                       `json:"credential"`
	AppID        int64                        `json:"appId"`
	ClientID     string                       `json:"clientId,omitempty"`
	Installation int64                        `json:"installationId"`
	Repositories []string                     `json:"repositories"`
	Permissions  map[string]map[string]string `json:"permissionSets"`
	Commit       commitIdentity               `json:"commitIdentity"`
}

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

func (c config) validateApps(fields map[string]string) error {
	for _, name := range slices.Sorted(maps.Keys(c.GitHubApps)) {
		r := c.GitHubApps[name]
		if fields[r.Credential] == "" {
			return configDiagnostic("github-app")
		}
		owner, _, _ := strings.Cut(r.Repositories[0], "/")
		for _, repo := range r.Repositories {
			repoOwner, _, _ := strings.Cut(repo, "/")
			if !strings.EqualFold(repoOwner, owner) {
				return configDiagnostic("github-app-owner")
			}
		}
	}
	return nil
}

func (a *appRoute) permits(repo string) bool {
	return slices.ContainsFunc(a.Repositories, func(r string) bool { return strings.EqualFold(r, repo) })
}

func (c config) appForRepo(repo string) string {
	for name, a := range c.GitHubApps {
		if a.permits(repo) {
			return name
		}
	}
	return ""
}

func (c config) appOverrides(a *appRoute) []string {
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

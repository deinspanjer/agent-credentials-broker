package main

import (
	"bytes"
	"encoding/json"
	"io"
	"maps"
	"slices"
	"strings"
	"unicode"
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

type appRoutes map[string]*appRoute

func (r *appRoutes) UnmarshalJSON(raw []byte) error {
	// An absent key is optional. An explicit null is not a routes object.
	var routes map[string]*appRoute
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&routes); err != nil {
		return configDecodeError(err, "invalid GitHub App route")
	}
	if routes == nil || d.Decode(new(any)) != io.EOF {
		return configDiagnostic("invalid GitHub App route")
	}
	*r = routes
	return nil
}

const repoPermissions = "actions administration artifact_metadata attestations checks code_quality codespaces contents dependabot_secrets deployments discussions environments interaction_limits issue_fields issues merge_queues metadata packages pages pull_requests repository_custom_properties repository_hooks repository_projects secret_scanning_alerts secrets security_events single_file statuses vulnerability_alerts workflows"

var validRepoPermissions = strings.Fields(repoPermissions)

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
		validText := func(s string) bool {
			return strings.TrimSpace(s) != "" && strings.IndexFunc(s, unicode.IsControl) < 0
		}
		if !validIsleName(name) || r == nil || fields[r.Credential] == "" || r.AppID <= 0 || r.Installation <= 0 ||
			!validText(r.Commit.Name) || !validText(r.Commit.Email) || len(r.Repositories) == 0 || len(r.Repositories) > 500 ||
			r.ClientID != "" && !validText(r.ClientID) || r.Permissions["default"] == nil {
			return configDiagnostic("invalid GitHub App route")
		}
		owner, _, _ := strings.Cut(r.Repositories[0], "/")
		for _, repo := range r.Repositories {
			if !ownedGitHubRepo(repo, owner) {
				return configDiagnostic("GitHub App repositories must be exact repositories of one owner")
			}
		}
		for set, permissions := range r.Permissions {
			if !validIsleName(set) || permissions["metadata"] != "read" {
				return configDiagnostic("each GitHub App set needs a valid name and metadata: read")
			}
			for key, level := range permissions {
				n := permissionLevel(level)
				if !slices.Contains(validRepoPermissions, key) || n == 0 ||
					n == 3 && key != "repository_projects" || key == "workflows" && level != "write" {
					return configDiagnostic("invalid GitHub App repository permission or level")
				}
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

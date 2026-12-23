//go:build studio

package studio

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

type recipeFile struct {
	recipe   *guide.Recipe
	failures []guide.Failure
	site     string
}

func parseRecipeFile(data []byte) (recipeFile, bool) {
	r, failures, ok := guide.ParseDraft(data)
	file := recipeFile{recipe: r, failures: failures}
	if !ok || slices.ContainsFunc(failures, func(f guide.Failure) bool { return f.Path == "origin" }) {
		return file, ok
	}
	origin, _ := url.Parse(r.Origin) // An origin with no failure is a parsed HTTPS origin.
	if !validSitePort(origin) {
		file.failures = append(failures, guide.Failure{Path: "origin", Text: "an explicit port is a whole number from 1 to 65535"})
		return file, true
	}
	site, err := addressSite(r.Origin)
	if err != nil {
		file.failures = append(failures, guide.Failure{Path: "origin", Text: errSite.Error()})
		return file, true
	}
	file.site = site
	return file, true
}

func (file recipeFile) entry(name, site string) entry {
	r := file.recipe
	return entry{Name: name, Site: site, Title: r.Title, Service: r.Service, Version: r.Version,
		StepCount: len(r.Steps), FailureCount: len(file.failures)}
}

func (file recipeFile) work(kind, name string) (Work, *outline) {
	r := file.recipe
	site := file.site
	runnable := *r
	if runnable.Title == "" {
		runnable.Title = name
	}
	runnable.Name = name

	result := &outline{Name: name, Title: r.Title, Service: r.Service, Version: r.Version,
		Steps: make([]string, 0, len(r.Steps)), recipeSteps: r.Steps, recipeStates: r.States}
	for _, state := range r.States {
		result.Interruptions = append(result.Interruptions, state.Label)
	}
	for _, step := range r.Steps {
		result.Steps = append(result.Steps, step.Label)
	}

	badSteps, badStates, badRules := map[int]bool{}, map[int]bool{}, map[int]bool{}
	routesReady, openReady := true, true
	failures := make([]workFailure, 0, len(file.failures))
	for _, failure := range file.failures {
		parts := problemPath(failure.Path)
		owner := "The recipe"
		stepNumber := 0
		switch parts[0] {
		case "origin", "routes", "languages":
			routesReady = false
		case "open":
			openReady = false
		case "steps":
			if i, ok := ownerIndex(parts, len(r.Steps)); ok {
				badSteps[i] = true
				stepNumber = i + 1
				owner, parts = partOwner("Step", i, r.Steps[i].Label), parts[2:]
			}
		case "states":
			if i, ok := ownerIndex(parts, len(r.States)); ok {
				badStates[i] = true
				owner, parts = partOwner("Interruption", i, r.States[i].Label), parts[2:]
			}
		case "scrub":
			if r.Scrub != nil && len(parts) >= 2 && parts[1] == "collect" {
				if i, ok := ownerIndex(parts[1:], len(r.Scrub.Collect)); ok {
					badRules[i] = true
					owner, parts = fmt.Sprintf("Scrub rule %d", i+1), parts[3:]
				}
			}
		}
		report := workFailure{Owner: owner, Place: failurePlace(parts), Text: failure.Text, Step: stepNumber}
		if site == "" && failure.Path == "origin" {
			failures = slices.Insert(failures, 0, report)
		} else {
			failures = append(failures, report)
		}
	}
	if !routesReady {
		runnable.Steps = nil
	} else if len(badSteps) != 0 {
		runnable.Steps = keepComplete(r.Steps, badSteps)
	}
	if len(badStates) != 0 {
		runnable.States = keepComplete(r.States, badStates)
	}
	if len(badRules) != 0 {
		runnable.Scrub = &guide.Scrub{Collect: keepComplete(r.Scrub.Collect, badRules)}
	}
	switch {
	case site == "":
		runnable.Origin, runnable.Open = "", ""
	default:
		runnable.Origin = "https://" + site
		if kind == "draft" || !openReady {
			runnable.Open = runnable.Origin + "/"
		}
	}
	var values guide.Values
	if kind == "guide" || len(r.Steps) != 0 {
		values = testValues()
	}
	return Work{Kind: kind, Site: site, Name: name, Recipe: &runnable, Values: values, failures: failures}, result
}

func keepComplete[T any](parts []T, bad map[int]bool) []T {
	var kept []T
	for i, part := range parts {
		if !bad[i] {
			kept = append(kept, part)
		}
	}
	return kept
}

func ownerIndex(parts []string, count int) (int, bool) {
	if len(parts) > 1 {
		i, err := strconv.Atoi(parts[1])
		return i, err == nil && i >= 0 && i < count
	}
	return 0, false
}

func partOwner(kind string, index int, label string) string {
	if label == "" {
		return fmt.Sprintf("%s %d (no label)", kind, index+1)
	}
	return fmt.Sprintf("%s %d “%s”", kind, index+1, label)
}

// The guide quotes a key containing spaces, dots, or other punctuation.
func problemPath(path string) []string {
	if path == "." {
		return []string{""}
	}
	var parts []string
	for {
		if strings.HasPrefix(path, `"`) {
			if quoted, err := strconv.QuotedPrefix(path); err == nil {
				parts = append(parts, quoted)
				path = strings.TrimPrefix(path[len(quoted):], ".")
				if path == "" {
					return parts
				}
				continue
			}
		}
		part, rest, more := strings.Cut(path, ".")
		parts = append(parts, part)
		if !more {
			return parts
		}
		path = rest
	}
}

var placeWords = map[string]string{
	"recognize": "page element selector", "byHand": "by-hand sentence", "done": "Done condition",
	"read": "reading", "next": "next action", "token": "token field",
	"added": "added item", "open": "opening address", "tokenForm": "token form",
}

func failurePlace(parts []string) string {
	place := make([]string, 0, len(parts))
	for i, part := range parts {
		// A reading name and an option key can themselves be numbers.
		switch {
		case i > 0 && (parts[i-1] == "read" || parts[i-1] == "options"):
			place = append(place, part)
		case placeWords[part] != "":
			place = append(place, placeWords[part])
		default:
			if index, err := strconv.Atoi(part); err == nil {
				part = strconv.Itoa(index + 1)
			}
			place = append(place, part)
		}
	}
	return strings.Join(place, " ")
}

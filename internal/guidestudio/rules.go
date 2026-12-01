package guidestudio

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"slices"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

// The studio's own scrub rules for the sites whose pages it knows, such as
// GitHub's: the signed-in login and user ID, organizations, and the IDs,
// names, and descriptions of tokens. A new recipe on such a site starts
// with them, and Add the studio's rules adds them to a recipe that lacks
// them, so that a developer never types a personal value to have it
// scrubbed. The rules name elements and patterns, never a value.
//
//go:embed rules.json
var rulesJSON []byte

// errNoSiteRules is the refusal on a site without rules of the studio's.
const errNoSiteRules Error = "The studio has no scrub rules of its own for this site."

// SiteRules returns a copy of the studio's rules for origin, or none.
func SiteRules(origin string) []*guide.Collect {
	var all map[string][]*guide.Collect
	decoder := json.NewDecoder(bytes.NewReader(rulesJSON))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&all); err != nil {
		panic(err) // A test checks the file.
	}
	return all[origin]
}

// missingSiteRules returns the studio's rules for r's origin that r lacks.
func missingSiteRules(r *guide.Recipe) []*guide.Collect {
	var have []string
	if r.Scrub != nil {
		for _, rule := range r.Scrub.Collect {
			have = append(have, encode(rule))
		}
	}
	return slices.DeleteFunc(SiteRules(r.Origin), func(rule *guide.Collect) bool { return slices.Contains(have, encode(rule)) })
}

// addSiteRules adds the studio's rules for r's origin that r lacks.
func addSiteRules(r *guide.Recipe) error {
	if len(SiteRules(r.Origin)) == 0 {
		return errNoSiteRules
	}
	rules := []*guide.Collect{}
	if r.Scrub != nil {
		rules = slices.Clone(r.Scrub.Collect)
	}
	return setCollect(r, append(rules, missingSiteRules(r)...))
}

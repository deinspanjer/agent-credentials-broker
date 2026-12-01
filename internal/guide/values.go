package guide

import (
	"slices"
	"strconv"
	"time"
)

// The kinds of app value.
const (
	kindText   = "text"
	kindNumber = "number"
	kindDate   = "date"
	kindChoice = "choice"
	kindList   = "list"
)

// Access levels of a permission.
const (
	AccessNone  = "none"
	AccessRead  = "read"
	AccessWrite = "write"
)

// Repository access choices.
const (
	RepositoriesAll      = "all"
	RepositoriesSelected = "selected"
)

// Values are the app's values for one guide. A recipe can name only the
// values of the fixed list in AppValues, so the host, not the recipe or
// the page, decides what can be typed.
type Values struct {
	TokenName  string
	ExpiryDays int
	// Today is the local date that dates count from.
	Today time.Time
	// Contents, Issues, and PullRequests are permission levels: AccessNone,
	// AccessRead, or AccessWrite.
	Contents     string
	Issues       string
	PullRequests string
	// AllRepositories selects every repository; otherwise Repositories, as
	// OWNER/REPO, are the ones the route grants.
	AllRepositories bool
	Repositories    []string
}

// AppValue describes one value of the fixed list.
type AppValue struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	// Choices are the values a choice can have.
	Choices []string `json:"choices,omitempty"`
}

type appValue struct {
	kind    string
	choices []string
	get     func(Values) any // string, int, time.Time, or []string
}

var levels = []string{AccessNone, AccessRead, AccessWrite}

var appValues = map[string]appValue{
	"tokenName":          {kind: kindText, get: func(v Values) any { return v.TokenName }},
	"expiryDays":         {kind: kindNumber, get: func(v Values) any { return v.ExpiryDays }},
	"expiryDate":         {kind: kindDate, get: func(v Values) any { return day(v.Today).AddDate(0, 0, v.ExpiryDays) }},
	"contentsAccess":     {kind: kindChoice, choices: levels, get: func(v Values) any { return v.Contents }},
	"issuesAccess":       {kind: kindChoice, choices: levels, get: func(v Values) any { return v.Issues }},
	"pullRequestsAccess": {kind: kindChoice, choices: levels, get: func(v Values) any { return v.PullRequests }},
	"repositoryAccess": {kind: kindChoice, choices: []string{RepositoriesAll, RepositoriesSelected}, get: func(v Values) any {
		if v.AllRepositories {
			return RepositoriesAll
		}
		return RepositoriesSelected
	}},
	"repositories": {kind: kindList, get: func(v Values) any { return slices.Clone(v.Repositories) }},
}

// AppValues returns the fixed list of values that a recipe can name, by
// name.
func AppValues() []AppValue {
	out := make([]AppValue, 0, len(appValues))
	for name, value := range appValues {
		out = append(out, AppValue{Name: name, Kind: value.kind, Choices: slices.Clone(value.choices)})
	}
	slices.SortFunc(out, func(a, b AppValue) int {
		if a.Name < b.Name {
			return -1
		}
		return 1
	})
	return out
}

func day(t time.Time) time.Time {
	if t.IsZero() {
		t = time.Now()
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// text returns an app value as text: a number in decimal and a date as
// YYYY-MM-DD. A list has no text.
func (v Values) text(name string) (string, bool) {
	spec, ok := appValues[name]
	if !ok {
		return "", false
	}
	switch value := spec.get(v).(type) {
	case string:
		return value, true
	case int:
		return strconv.Itoa(value), true
	case time.Time:
		return value.Format(time.DateOnly), true
	}
	return "", false
}

func (v Values) list(name string) ([]string, bool) {
	spec, ok := appValues[name]
	if !ok || spec.kind != kindList {
		return nil, false
	}
	return spec.get(v).([]string), true
}

func (v Values) number(name string) (int, bool) {
	spec, ok := appValues[name]
	if !ok || spec.kind != kindNumber {
		return 0, false
	}
	return spec.get(v).(int), true
}

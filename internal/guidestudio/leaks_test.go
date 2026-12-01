package guidestudio

import (
	"slices"
	"testing"
)

func kinds(findings []Finding) []string {
	var out []string
	for _, f := range findings {
		out = append(out, f.Kind)
	}
	return out
}

func TestLeaksFindEmailsInEachEncodingButNotAssetNames(t *testing.T) {
	for text, want := range map[string]int{
		"someone@example.org":        1,
		"someone%40example.org":      1,
		"someone&#64;example.org":    1,
		"someone&#x40;example.org":   1,
		`someone\u0040example.org`:   1,
		"octocat@2x.png":             0,
		"avatar@3x.webp and x@y.svg": 0,
		"mark@2x.pngs.example":       1,
		"a@b":                        0,
	} {
		if got := len(Leaks("fixture", text, nil)); got != want {
			t.Errorf("%q: %d findings, want %d", text, got, want)
		}
	}
}

func TestLeaksFindAPersonalValueWholeInEachForm(t *testing.T) {
	personal := []Personal{{Kind: "name", Value: `Ada "Dev" Lovelace`}, {Kind: "number", Value: "7654321"}}
	for text, want := range map[string]int{
		`<span>Ada "Dev" Lovelace</span>`:                                     1,
		`<span>ADA "DEV" LOVELACE</span>`:                                     1,
		`title="Ada &quot;Dev&quot; Lovelace"`:                                1,
		`?q=Ada%20%22Dev%22%20Lovelace`:                                       1,
		`?q=Ada+%22Dev%22+Lovelace`:                                           1,
		`{"name":"Ada \"Dev\" Lovelace"}`:                                     1,
		`data-x="{&quot;n&quot;:&quot;Ada \&quot;Dev\&quot; Lovelace&quot;}"`: 1,
		`/u/7654321?v=4`:                                                      1,
		`/u/17654321`:                                                         0,
		`Ada "Dev" Lovelaces`:                                                 0,
	} {
		if got := len(Leaks("fixture", text, personal)); got != want {
			t.Errorf("%s: %d findings %v, want %d", text, got, kinds(Leaks("fixture", text, personal)), want)
		}
	}
}

func TestLeaksNameEachTokenFormAndItsLine(t *testing.T) {
	text := "a\n" + testToken + "\nghp_" + "abc\n" + "gho_" + "abcdefghijklmnopqrstuv\nATATT" + "abcdefghijklmnopqrstuvwx\nTOKEN_PLACEHOLDER github_pat_\""
	got := Leaks("fixture", text, nil)
	var lines []int
	for _, f := range got {
		lines = append(lines, f.Line)
	}
	if !slices.Equal(kinds(got), []string{"github_pat_ value", "ghp_ value", "GitHub token value", "Atlassian token value"}) ||
		!slices.Equal(lines, []int{2, 3, 4, 5}) {
		t.Fatalf("findings: %+v", got)
	}
}

package webkit

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

// The hand-made pages of cases/menus and cases/token are built like
// GitHub's token pages as the owner's snapshots show them: custom menus, a
// date field behind a menu choice, a page that draws its menu late,
// Metadata that the page adds, a modal dialog that repeats a button, and a
// page that edits in place.

func expiryDate(days int) string {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, days).Format(time.DateOnly)
}

func TestCustomMenusAreReadOnThePrefilledPage(t *testing.T) {
	s := open(t, testRecipe(t, "menus.json"))
	strip := s.waitStep(3, "Generate token")
	if got := s.statuses(); got != "done done current open open open" {
		t.Fatalf("steps: %s", got)
	}
	// The strip compares the page with the app before a submitting click,
	// and lists Metadata as added by the page, not as a difference.
	want := guide.Item{Label: "Metadata: Read-only, added by the page", Same: true, Added: true}
	if !slices.Contains(strip.Items, want) {
		t.Fatalf("items: %+v", strip.Items)
	}
	for _, item := range strip.Items {
		if !item.Same {
			t.Fatalf("a difference: %+v", strip.Items)
		}
	}
	if got := s.eval(`return window.clicks.join(",")`); got != "" {
		t.Fatalf("clicked %s", got)
	}
}

func TestAFillChoosesInCustomMenusAndTypesADateBehindOne(t *testing.T) {
	s := open(t, testRecipe(t, "menus.json"))
	s.waitStep(3, "Generate token")
	// The page loses two presets: a 30-day expiry and Issues read-only.
	s.visit("/cases/menus?expires_in=30&contents=write&issues=read&pull_requests=write")
	strip := s.waitStep(1, guide.ButtonFill)
	if strip.Items[0].Same || strip.Items[0].Value != expiryDate(90) {
		t.Fatalf("expiry item: %+v", strip.Items)
	}
	s.press()
	s.waitStep(2, guide.ButtonFill)
	if got := s.eval(`return document.querySelector('#expiry-button .label').textContent + "|" + document.getElementById('custom-date').value`); got != "Custom|"+expiryDate(90) {
		t.Fatalf("expiry on the page: %s", got)
	}
	s.press()
	s.waitStep(3, "Generate token")
	// Issues has its row, so adding it chooses nothing; only its level is set.
	if got := s.rec.fills(0); !slices.Equal(got, []string{"expiry", "add-issues", "issues"}) {
		t.Fatalf("fills %v", got)
	}
	if got := s.eval(`return document.querySelector('[data-permission=Issues] .level').textContent`); got != "Read and write" {
		t.Fatalf("Issues is %q", got)
	}
	// The fill clicked only the menus' buttons and their choices.
	thirty := time.Now().AddDate(0, 0, 30)
	want := "30 days (" + time.Date(thirty.Year(), thirty.Month(), thirty.Day(), 0, 0, 0, 0, time.UTC).Format("Jan 02, 2006") + "),Custom,Add permissions,Add permissions,Access:Read-only,Read and write Read and write access."
	if got := s.eval(`return window.clicks.join(",")`); got != want {
		t.Fatalf("clicked %s", got)
	}
	if got := s.eval(`return window.submits.length`); got != "0" {
		t.Fatalf("%s submits", got)
	}
}

func TestAMenuChoiceThatIsMissingStopsTheFill(t *testing.T) {
	recipe := testRecipe(t, "menus.json")
	for _, fill := range recipe.Steps[1].Fill {
		if fill.Field == "issues" {
			fill.Options["write"] = "Admin"
		}
	}
	recipe.Steps[1].Read["issues"].Options["write"] = "Admin"
	s := open(t, recipe)
	s.visit("/cases/menus?expires_in=90&contents=write&issues=read&pull_requests=write")
	s.waitStep(2, guide.ButtonFill)
	s.press()
	if strip := s.waitStep(2, guide.ButtonRetry); strip.Status !=
		"The guide couldn't find “Admin” in Issues. Set the open fields on the page, or press Retry." {
		t.Fatalf("strip: %+v", strip)
	}
	if got := s.eval(`return document.querySelector('[data-permission=Issues] .level').textContent + "|" + !!document.getElementById('level-menu')`); got != "Read-only|false" {
		t.Fatalf("Issues on the page: %s", got)
	}
}

func TestAnOutOfRangeDateNeverCountsAsSet(t *testing.T) {
	s := open(t, testRecipe(t, "menus.json"))
	s.waitStep(3, "Generate token")
	s.visit("/cases/menus?expires_in=30&contents=write&issues=write&pull_requests=write")
	s.waitStep(1, guide.ButtonFill)
	s.eval(`document.querySelector('#custom-date').max = ` + quote(expiryDate(45)) + `; return 1`)
	s.press()
	if strip := s.waitStep(1, guide.ButtonRetry); strip.Status !=
		"The guide couldn't set Expiry. Set it on the page, or press Retry." || strip.Items[0].Same {
		t.Fatalf("strip: %+v", strip)
	}
	if got := s.eval(`const date=document.querySelector('#custom-date'); return date.value + "|" + date.validity.rangeOverflow`); got != expiryDate(90)+"|true" {
		t.Fatalf("the fixture did not retain the rejected value: %s", got)
	}
}

func TestAModalDialogScopesTheMatchers(t *testing.T) {
	s := open(t, testRecipe(t, "menus.json"))
	s.waitStep(3, "Generate token")
	s.press()
	// The page's own Generate token opens a dialog that repeats it: the
	// dialog's button is the one that the guide can reach.
	s.waitStep(4, "Generate token")
	if got := s.eval(`return document.getElementById('confirm').open`); got != "1" {
		t.Fatal("the dialog is not open")
	}
	s.press()
	s.waitStep(6, guide.ButtonToken)
	relays := strings.Count(strings.Join(s.rec.all("call"), "\n"), `{"call":"relay"`)
	if relays != 2 {
		t.Fatalf("%d relayed clicks", relays)
	}
}

func TestUpdateIsOfferedOnlyAfterAFill(t *testing.T) {
	s := open(t, testRecipe(t, "menus.json"))
	s.waitStep(3, "Generate token")
	s.visit("/cases/token")
	s.waitStep(2, guide.ButtonFill)
	s.press()
	strip := s.waitStep(5, "Update")
	if !slices.ContainsFunc(strip.Items, func(item guide.Item) bool { return item.Label == "Issues" && item.Same }) {
		t.Fatalf("items: %+v", strip.Items)
	}
	s.press()
	// The page loads again as saved and looks as before: Update waits for
	// the next fill, and the strip says what to do by hand.
	strip = s.waitStrip("the saved page", func(strip guide.Strip) bool {
		return strip.Number == 5 && strip.Button == "" && strip.ByHand != ""
	})
	if !strings.Contains(s.eval(`return location.search`), "updated=1") {
		t.Fatal("the page did not save")
	}
	if got := s.eval(`return document.querySelector('[data-permission=Issues] .level').textContent`); got != "Read and write" {
		t.Fatalf("Issues is %q", got)
	}
	_ = strip
}

// On the form without presets the permissions have no rows: the fill adds
// each through Add permissions, whose panel chooses several, and sets its
// level; a permission that has its row is not chosen again, which would
// remove it.
func TestAFillAddsMissingPermissionsThroughAPanelThatChoosesSeveral(t *testing.T) {
	s := open(t, testRecipe(t, "menus.json"))
	s.waitStep(3, "Generate token")
	s.visit("/cases/menus?expires_in=90&issues=read")
	s.waitStep(2, guide.ButtonFill)
	s.press()
	s.waitStep(3, "Generate token")
	if got := s.eval(`return [...document.querySelectorAll('#permission-list [data-permission]')].map(li => li.dataset.permission + ':' + li.querySelector('.level').textContent).join(',')`); got != "Issues:Read and write,Metadata:Read-only,Contents:Read and write" {
		t.Fatalf("rows %s", got)
	}
	if got := s.eval(`return document.getElementById('permission-panel').hidden`); got != "1" {
		t.Fatalf("the panel stayed open: %s / %s", got, s.eval(`return window.clicks.join(",")`))
	}
	// Issues had its row: the panel opened for it and closed, and its
	// option was not clicked.
	if got := s.eval(`return window.clicks.join(",")`); got != "Add permissions,Contents,Add permissions,Access:Read-only,Read and write Read and write access.,Add permissions,Add permissions,Access:Read-only,Read and write Read and write access." {
		t.Fatalf("clicked %s", got)
	}
}

// A popup button that a form would submit, a button without type="button",
// is never pressed by a fill.
func TestAFillNeverPressesAPopupButtonThatSubmits(t *testing.T) {
	s := open(t, testRecipe(t, "menus.json"))
	s.visit("/cases/menus?expires_in=90&contents=write&issues=read&pull_requests=write")
	s.waitStep(2, guide.ButtonFill)
	s.eval(`document.querySelector('[data-permission=Issues] button[aria-haspopup]').removeAttribute('type'); return 1`)
	s.press()
	s.waitStep(2, guide.ButtonRetry)
	if got := s.eval(`return window.submits.length + "|" + document.querySelector('[data-permission=Issues] .level').textContent`); got != "0|Read-only" {
		t.Fatalf("submits and level: %s", got)
	}
	if strings.Contains(s.eval(`return window.clicks.join(",")`), "Access:Read-only") {
		t.Fatal("the fill pressed the button")
	}
}

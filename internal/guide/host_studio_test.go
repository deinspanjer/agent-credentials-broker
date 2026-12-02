//go:build studio

package guide

import (
	"reflect"
	"testing"
)

func TestARecipeWithoutStepsSaysSo(t *testing.T) {
	for _, tc := range []struct{ name, title, status string }{
		{"draft", "draft", "This guide has no steps yet."},
		{"", "guide.test", "No guide yet."},
	} {
		t.Run(tc.title, func(t *testing.T) {
			h := NewHost(&Recipe{Name: tc.name, Title: tc.title, Origin: "https://guide.test"}, testValues())
			h.NoRelay()
			for _, page := range []struct{ address, status string }{
				{"https://guide.test/settings", tc.status},
				{"https://idp.test/sign-in", "The guide runs nothing on this page. It continues when the page returns to guide.test."},
			} {
				h.Navigated(page.address)
				if h.Loaded().Call != nil || h.Tick().Call != nil || h.Press().Call != nil {
					t.Fatalf("a recipe without routes ran a script on %s", page.address)
				}
				want := Strip{Title: tc.title, Status: page.status}
				if got := h.Strip(); !reflect.DeepEqual(got, want) {
					t.Errorf("strip %+v, want %+v", got, want)
				}
			}
		})
	}
}

func TestAnExploredAddressDoesNotExpandTemplates(t *testing.T) {
	const address = "https://guide.test/settings?filter={tokenName}"
	h := NewHost(&Recipe{Origin: "https://guide.test", Open: address}, testValues())
	h.NoRelay()
	if got := h.OpenAddress(); got != address {
		t.Fatalf("exploring opened %q, want the typed address %q", got, address)
	}
}

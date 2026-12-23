package webkit

import (
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

// Render the app's own guide window, at its default size, using fixture pages.
func TestGuideBarVisualStates(t *testing.T) {
	out := os.Getenv("GUIDE_BAR_SCREENSHOTS")
	if out == "" {
		t.Skip("set GUIDE_BAR_SCREENSHOTS to render the guide bar")
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		t.Fatal(err)
	}
	recipe := testRecipe(t, "form.json")
	form := recipe.Steps[0]
	form.Label = "Fine-grained token form"
	form.Fill[0].Label, form.Fill[1].Label = "Token name", "Expiration"
	form.Read["all"] = &guide.Reading{Kind: guide.ReadSet, Control: &guide.Matcher{Label: "All repositories"}}
	form.Done = append(form.Done, &guide.Condition{Reading: "all", Op: guide.OpSet})
	form.Fill = append(form.Fill, &guide.Fill{
		Field: "all", Label: "All repositories", Reading: "all", Set: guide.SetCheck,
		Control: &guide.Matcher{CSS: `input[name=repositories][value=all]`},
	})
	recipe.Open = "https://guide.test/tokens/new"
	recipe.Steps = []*guide.Step{form, recipe.Steps[3]}
	const injectedReplies = `
		const actual = guidePage;
		guidePage = async input => {
			const mode = new URL(location.href).searchParams.get('case');
			if (input.call === 'read' && document.documentElement.dataset.fixtureUnread) {
				throw new Error('fixture read failure');
			}
			if (input.call === 'fill' && input.field === 'name' && mode === 'stopped-early') {
				await new Promise(resolve => setTimeout(resolve, 250));
				return { stopped: 'disabled' };
			}
			if (input.call === 'fill' && input.field === 'expiry') {
				if (mode === 'page-changed') return { stopped: 'step' };
				if (mode === 'unaccepted-reply') return { unexpected: true };
				if (mode === 'cannot-check') document.documentElement.dataset.fixtureUnread = 'true';
			}
			return actual(input);
		};`
	s := open(t, recipe, guide.PageScript(), injectedReplies)
	shot := func(name, want string) {
		t.Helper()
		waitFor(t, want, func() bool {
			return <-evalStrip(s.win, `return document.getElementById("status").textContent`) == want
		})
		data, err := snapshotGuide(s.win)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, "app-"+name+".png"), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	const retry = " Set it on the page, or press Retry."
	const openFields = " Set the open fields on the page, or press Retry."
	for _, tc := range []struct {
		name, setup, status string
	}{
		{"missing-control", `document.querySelector('[value=all]').name='moved'`,
			"The guide set 2 of 3 fields. It couldn't find All repositories." + retry},
		{"ambiguous-control", `const x=document.querySelector('[value=all]'); x.after(x.cloneNode())`,
			"The guide set 2 of 3 fields. It found more than one All repositories." + retry},
		{"wrong-control", `document.querySelector('[value=all]').type='button'`,
			"The guide set 2 of 3 fields. It couldn't set All repositories." + retry},
		{"disabled-control", `document.querySelector('[value=all]').disabled=true`,
			"The guide set 2 of 3 fields. The page doesn't allow a change to All repositories now." + retry},
		{"missing-choice", `document.querySelector('#expiry [value="90"]').remove()`,
			"The guide set 1 of 3 fields. It couldn't find “90 days” in Expiration." + openFields},
		{"ambiguous-choice", `document.querySelector('#expiry').append(new Option('90 days', 'duplicate'))`,
			"The guide set 1 of 3 fields. It found more than one “90 days” in Expiration." + openFields},
		{"page-changed", "", "The guide set 1 of 3 fields. The page changed while the guide was filling it." + openFields},
		{"unaccepted-reply", "", "The guide set 1 of 3 fields. It couldn't set Expiration." + openFields},
		{"cannot-check", "", "The guide couldn't check the fields on this page."},
		{"value-not-kept", `const x=document.querySelector('#expiry'); x.addEventListener('change',()=>{x.value='30'})`,
			"The guide set 1 of 3 fields. It set Expiration, but the page doesn't show the value." + openFields},
		{"stopped-early", "", "You stopped the guide before it set a field." + openFields},
	} {
		s.visit("/tokens/new?case=" + tc.name)
		s.eval(tc.setup + "; return 1")
		s.waitStep(1, guide.ButtonFill)
		s.press()
		if tc.name == "stopped-early" {
			s.press()
		}
		shot(tc.name, tc.status)
		if tc.name == "missing-control" {
			s.eval(`document.querySelector('#generate-heading').remove(); document.querySelector('[value=all]').click(); return 1`)
			shot("cause-cleared-next-step", "Step 1 is done. Next is step 2, “Generate token”. Continue on the page.")
		}
		if tc.name == "missing-choice" {
			s.eval(`document.querySelector('#expiry').append(new Option('90 days', '90', false, true)); return 1`)
			shot("cause-cleared-fields-left", "The guide set 1 of 3 fields. Set the open field on the page, or press Retry.")
		}
	}
	s.visit("/tokens/new?case=after-one")
	s.waitStep(1, guide.ButtonFill)
	mark := s.rec.mark()
	s.press()
	waitFor(t, "the second fill", func() bool { return len(s.rec.fills(mark)) == 2 })
	s.press()
	shot("stopped-after-two", "You stopped the guide after 2 of 3 fields. Set the open field on the page, or press Retry.")

	s.visit("/tokens/new?case=relay-failure")
	s.waitStep(1, guide.ButtonFill)
	s.press()
	s.waitStep(2, "Generate token")
	s.eval(`document.querySelector('#generate').disabled=true; return 1`)
	s.press()
	shot("next-action-failed", "The guide couldn't press Generate token.")
	s.eval(`document.querySelector('#generate').remove(); return 1`)
	shot("every-step-done", "Every step of this guide is done.")

	s.visit("/tokens/new?case=no-step")
	s.eval(`document.querySelector('#name-heading').remove(); document.querySelector('#generate-heading').remove(); return 1`)
	shot("on-route-no-step", "The guide can't find its next step on this page.")
	s.visit("/settings")
	shot("off-route", "Open the token page.")

	// A fresh guide opens the last step without reading the first one.
	s = open(t, recipe)
	s.waitStep(1, guide.ButtonFill)
	s.eval(`document.querySelector('#name-heading').remove(); document.querySelector('#generate').remove(); return 1`)
	shot("last-step-done", "The guide's last step is done.")

	// The page still offers 90 days, but the guide has no choice for the app's value.
	withoutMapping := *recipe
	newForm, expiry := *form, *form.Fill[1]
	expiry.Options = maps.Clone(expiry.Options)
	delete(expiry.Options, strconv.Itoa(testValues().ExpiryDays))
	newForm.Fill = []*guide.Fill{form.Fill[0], &expiry, form.Fill[2]}
	withoutMapping.Steps = []*guide.Step{&newForm, recipe.Steps[1]}
	s = open(t, &withoutMapping)
	s.waitStep(1, guide.ButtonFill)
	s.press()
	shot("no-choice-for-value", "The guide set 1 of 3 fields. It doesn't know which choice in Expiration matches “90”."+openFields)
}

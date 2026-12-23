//go:build studio

package guide

import (
	"strings"
	"testing"
)

func TestStudioReportsTheActiveFillStop(t *testing.T) {
	for _, tc := range []struct {
		reason FillStopReason
		repair bool
		option string
	}{
		{reason: FillStopNone, repair: true},
		{reason: FillStopMany, repair: true},
		{reason: FillStopKind, repair: true},
		{reason: FillStopOption, repair: true, option: "90 days"},
		{reason: FillStopManyOptions, option: "90 days"},
		{reason: FillStopDisabled},
		{reason: FillStopInvalid},
		{reason: FillStopStep},
		{reason: FillStopNavigated},
	} {
		t.Run(string(tc.reason), func(t *testing.T) {
			h := testHost(t, "form.json")
			h.NoRelay()
			open := strings.Replace(formRead, `"expiry":"90"`, `"expiry":"7"`, 1)
			reply(t, h, formAddress, open)
			fill := answer(t, h, h.Press().Call, open)
			answer(t, h, answer(t, h, fill, `{"stopped":"`+string(tc.reason)+`"}`), open)
			if s := h.Strip(); s.Button != ButtonRetry || s.Quiet != tc.repair ||
				strings.HasSuffix(s.Status, "Repair it in the panel.") != tc.repair {
				t.Fatalf("strip: %+v", s)
			}
			want := FillStop{Step: "name-expiry", Field: "expiry", Reason: tc.reason, Option: tc.option}
			if got := h.Seen().FillStop; got == nil || *got != want || got.Repairable() != tc.repair {
				t.Fatalf("panel sees %+v; want %+v", got, want)
			}
			answer(t, h, h.Tick().Call, formRead)
			if h.Seen().FillStop != nil || h.Strip().Quiet {
				t.Fatal("the stop outlived the failure")
			}
			answer(t, h, h.Reload(h.recipe, testValues()).Call, open)
			if s := h.Strip(); s.Button != ButtonFill || s.Quiet || h.Seen().FillStop != nil {
				t.Fatalf("after reload: %+v", s)
			}
		})
	}
}

func TestDateStopNamesTheChoiceThatWouldRevealTheField(t *testing.T) {
	h := testHost(t, "menus.json")
	h.NoRelay()
	const read = `{"page":"ok","lang":"en","states":[],"steps":{"expiry":{"expires":"2026-12-02"}}}`
	reply(t, h, "https://guide.test/cases/menus", read)
	fill := answer(t, h, h.Press().Call, read)
	answer(t, h, answer(t, h, fill, `{"stopped":"option"}`), read)
	want := "The guide couldn't find “Custom” in Expiry. Repair it in the panel."
	if s := h.Strip(); s.Status != want || !s.Quiet {
		t.Fatalf("strip: %+v; want %q", s, want)
	}
	if got := h.Seen().FillStop; got == nil || got.Option != "Custom" {
		t.Fatalf("panel sees %+v", got)
	}
}

func TestAStudioPlayRechecksCompletionFromTheCurrentPage(t *testing.T) {
	h := testHost(t, "form.json")
	h.NoRelay()
	firstDone := strings.Replace(generateRead, `"button":1`, `"button":0`, 1)
	reply(t, h, formAddress, firstDone)
	const lastDone = `{"page":"ok","lang":"en","states":[],"steps":{"use-token":{"shown":0}}}`
	reply(t, h, "https://guide.test/tokens/created", lastDone)
	if s := h.Strip(); s.Status != "Every step of this guide is done." {
		t.Fatalf("strip after seeing each step: %+v", s)
	}
	h.TrackPlay(true)
	if s := h.Strip(); s.Status != "The guide's last step is done." {
		t.Fatalf("strip in a new play: %+v", s)
	}
}

package guide

import (
	"strings"
	"testing"
)

const formAddress = "https://guide.test/tokens/new"

func answer(t *testing.T, h *Host, call *Call, data string) *Call {
	t.Helper()
	if call == nil {
		t.Fatal("guide made no call")
	}
	return h.Result(call.Seq, []byte(data), true).Call
}

func TestFillStopExplainsWhy(t *testing.T) {
	for _, tc := range []struct {
		reply, reason string
	}{
		{`{"stopped":"none"}`, "The guide couldn't find Expiry."},
		{`{"stopped":"many"}`, "The guide found more than one Expiry."},
		{`{"stopped":"many-options"}`, "The guide found more than one “90 days” in Expiry."},
		{`{"stopped":"option"}`, "The guide couldn't find “90 days” in Expiry."},
		{`{"stopped":"disabled"}`, "The page doesn't allow a change to Expiry now."},
		{`{"stopped":"kind"}`, "The guide couldn't set Expiry."},
		{`{"stopped":"invalid"}`, "The guide couldn't set Expiry."},
		{`{"stopped":"unknown reply"}`, "The guide couldn't set Expiry."},
		{`{"stopped":"none","extra":"provider text"}`, "The guide couldn't set Expiry."},
		{`{"ok":true,"stopped":"none"}`, "The guide couldn't set Expiry."},
		{`{"stopped":"step"}`, "The page changed while the guide was filling it."},
		{`{"stopped":"navigated"}`, "The page changed while the guide was filling it."},
		{`{"ok":true}`, "The guide set Expiry, but the page doesn't show the value."},
	} {
		t.Run(tc.reply, func(t *testing.T) {
			h := testHost(t, "form.json")
			open := strings.Replace(formRead, `"expiry":"90"`, `"expiry":"7"`, 1)
			reply(t, h, formAddress, open)
			fill := answer(t, h, h.Press().Call, open)
			read := answer(t, h, fill, tc.reply)
			if follow := answer(t, h, read, open); follow != nil {
				t.Fatal("fill continued after the failure")
			}
			instruction := " Set it on the page, or press Retry."
			if strings.HasPrefix(tc.reason, "The page changed") {
				instruction = " Set the open field on the page, or press Retry."
			}
			want := tc.reason + instruction
			if s := h.Strip(); s.Status != want || s.ByHand != "" || s.Button != ButtonRetry {
				t.Fatalf("strip: %+v; want %q", s, want)
			}
		})
	}
}

func TestFillWithNoChoiceForTheAppValue(t *testing.T) {
	h := testHost(t, "form.json")
	h.values.ExpiryDays = 45
	reply(t, h, formAddress, formRead)
	if call := answer(t, h, h.Press().Call, formRead); call != nil {
		t.Fatal("sent a fill with no choice")
	}
	if s := h.Strip(); s.Status != "The guide doesn't know which choice in Expiry matches “45”. Set it on the page, or press Retry." ||
		s.ByHand != "" || s.Button != ButtonRetry {
		t.Fatalf("strip: %+v", s)
	}
}

func TestFillStopCountsConfirmedFieldsAndLosesTheReasonWhenFixed(t *testing.T) {
	h := testHost(t, "form.json")
	open := strings.NewReplacer(`"contents":"write"`, `"contents":"read"`, `"issues":"write"`, `"issues":"read"`,
		`"pull-requests":"write"`, `"pull-requests":"read"`).Replace(generateRead)
	one := strings.Replace(open, `"contents":"read"`, `"contents":"write"`, 1)
	two := strings.Replace(one, `"issues":"read"`, `"issues":"write"`, 1)
	reply(t, h, formAddress, open)
	fill := answer(t, h, h.Press().Call, open)
	fill = answer(t, h, answer(t, h, fill, `{"ok":true}`), one)
	answer(t, h, answer(t, h, fill, `{"stopped":"none"}`), one)
	if s := h.Strip(); s.Status != "The guide set 1 of 3 fields. It couldn't find Issues. Set the open fields on the page, or press Retry." ||
		s.ByHand != "" || s.Button != ButtonRetry {
		t.Fatalf("strip: %+v", s)
	}
	answer(t, h, h.Tick().Call, two)
	if s := h.Strip(); s.Status != "The guide set 1 of 3 fields. Set the open field on the page, or press Retry." || s.Button != ButtonRetry {
		t.Fatalf("after setting the failed field: %+v", s)
	}
	answer(t, h, h.Tick().Call, generateRead)
	if s := h.Strip(); s.Button != "Generate token" {
		t.Fatalf("after setting every field: %+v", s)
	}
}

func TestUserStopWaitsForTheInFlightFieldsRead(t *testing.T) {
	for _, kept := range []bool{true, false} {
		h := testHost(t, "form.json")
		open := strings.Replace(generateRead, `"contents":"write","issues":"write"`, `"contents":"read","issues":"read"`, 1)
		reply(t, h, formAddress, open)
		fill := answer(t, h, h.Press().Call, open)
		if h.Press().Call != nil {
			t.Fatal("Stop sent an action")
		}
		after, want := open, "You stopped the guide before it set a field. Set the open fields on the page, or press Retry."
		if kept {
			after = strings.Replace(open, `"contents":"read"`, `"contents":"write"`, 1)
			want = "You stopped the guide after 1 of 2 fields. Set the open field on the page, or press Retry."
		}
		if follow := answer(t, h, answer(t, h, fill, `{"ok":true}`), after); follow != nil {
			t.Fatal("Stop did not stop the fill")
		}
		if s := h.Strip(); s.Status != want || s.Button != ButtonRetry {
			t.Fatalf("strip: %+v; want %q", s, want)
		}
	}
}

func TestNavigationStopsTheFillBeforeItsReply(t *testing.T) {
	h := testHost(t, "form.json")
	reply(t, h, formAddress, formRead)
	fill := answer(t, h, h.Press().Call, formRead)
	h.Loading()
	h.Navigated(formAddress, 2)
	if call := answer(t, h, fill, `{"ok":true}`); call != nil {
		t.Fatal("the old document's result made a call")
	}
	answer(t, h, h.Tick().Call, formRead)
	if s := h.Strip(); s.Status != "The page changed while the guide was filling it. Set the open field on the page, or press Retry." ||
		s.Button != ButtonRetry {
		t.Fatalf("strip: %+v", s)
	}
}

func TestAFailedReadDoesNotCountAnUnverifiedWrite(t *testing.T) {
	h := testHost(t, "form.json")
	reply(t, h, formAddress, formRead)
	fill := answer(t, h, h.Press().Call, formRead)
	read := answer(t, h, fill, `{"ok":true}`)
	h.Result(read.Seq, nil, false)
	if s := h.Strip(); s.Status != "The guide couldn't check the fields on this page." || s.Button != "" {
		t.Fatalf("while the page can't be read: %+v", s)
	}
	answer(t, h, h.Tick().Call, formRead)
	if s := h.Strip(); s.Status != "Set the open field on the page, or press Retry." ||
		s.Button != ButtonRetry {
		t.Fatalf("after reading again: %+v", s)
	}
}

func TestGuideReportsOnlyCompletionItHasSeen(t *testing.T) {
	h := testHost(t, "form.json")
	const noSteps = `{"page":"ok","lang":"en","states":[],"steps":{}}`
	const lastDone = `{"page":"ok","lang":"en","states":[],"steps":{"use-token":{"shown":0}}}`
	const earlierDone = `{"page":"ok","lang":"en","states":[],"steps":{"generate":{"button":0}}}`
	const firstDone = `{"page":"ok","lang":"en","states":[],"steps":{
		"name-expiry":{"named":true,"name":{"equal":true},"expiry":"90","expires":"2027-03-01"},
		"repository-access":{"access":"all"},"permissions":{"contents":"write","issues":"write","pull-requests":"write"}}}`
	for _, tc := range []struct {
		path, data, status string
	}{
		{"/settings", "", "If this page asks you to sign in or confirm that it's you, do that first. " + signInAndOpen},
		{"/tokens/new", noSteps, "The guide sees none of its steps on this page. " + signInFirst},
		{"/tokens/created", lastDone, "The guide's last step is done."},
		{"/tokens/new", firstDone, "Step 3 is done. Next is step 4, “Generate token”. Continue on the page."},
		{"/tokens/new", earlierDone, "Every step of this guide is done."},
		{"/tokens/created", lastDone, "Every step of this guide is done."},
		{"/tokens/new", noSteps, "Every step of this guide is done."},
		{"/tokens/new", formRead, ""},
		{"/tokens/created", lastDone, "The guide's last step is done."},
	} {
		if tc.data == "" {
			h.Navigated("https://guide.test"+tc.path, 1)
		} else {
			reply(t, h, "https://guide.test"+tc.path, tc.data)
		}
		if s := h.Strip(); tc.status != "" && (s.Status != tc.status || s.Button != "") {
			t.Errorf("strip: %+v; want %q and no action", s, tc.status)
		}
	}
}

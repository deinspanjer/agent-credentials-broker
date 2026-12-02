package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	checksHead      = "1111111111111111111111111111111111111111"
	checksPushed    = "2222222222222222222222222222222222222222"
	checksNoStatus  = `{"total_count":0,"statuses":[]}`
	checksNoRuns    = `{"total_count":0,"workflow_runs":[]}`
	checksPassedRun = `{"total_count":1,"workflow_runs":[{"id":5,"name":"CI","event":"pull_request","status":"completed","conclusion":"success"}]}`
	checksActiveRun = `{"total_count":1,"workflow_runs":[{"id":5,"name":"CI","event":"pull_request","status":"in_progress","conclusion":null}]}`
	checksOneCheck  = `{"total_count":1,"check_runs":[{"name":"build","status":"completed","conclusion":"success"}]}`
)

// checksRound is what the stub serves for one round of four requests.
type checksRound struct {
	sha, checkRuns, statuses, runs string
}

type checksServer struct {
	*httptest.Server
	mu   sync.Mutex
	uris []string
}

// newChecksServer serves round(n) for the nth round. fail can answer the ith
// request (zero-based) itself and returns true when it did.
func newChecksServer(t *testing.T, round func(int) checksRound, fail func(http.ResponseWriter, int) bool) *checksServer {
	t.Helper()
	s := &checksServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := r.Header["Authorization"]; ok {
			t.Error("authorization header reached the server")
		}
		s.mu.Lock()
		i := len(s.uris)
		s.uris = append(s.uris, r.RequestURI)
		s.mu.Unlock()
		if fail != nil && fail(w, i) {
			return
		}
		data := round(i/4 + 1)
		switch i % 4 {
		case 0:
			fmt.Fprintf(w, `{"number":7,"state":"open","html_url":"https://github.com/other-owner/repo/pull/7","head":{"label":"fork:patch","sha":"%s"}}`, data.sha)
		case 1:
			io.WriteString(w, data.checkRuns)
		case 2:
			io.WriteString(w, data.statuses)
		case 3:
			io.WriteString(w, data.runs)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *checksServer) requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.uris...)
}

func stubWatchWait(t *testing.T) *[]time.Duration {
	t.Helper()
	var waits []time.Duration
	old := publicWatchWait
	publicWatchWait = func(d time.Duration) { waits = append(waits, d) }
	t.Cleanup(func() { publicWatchWait = old })
	return &waits
}

func TestGitHubPublicChecksSnapshot(t *testing.T) {
	// Approval-gated fork runs have no jobs and create no check runs, and the
	// combined status is "pending" when no status exists.
	server := newChecksServer(t, func(int) checksRound {
		runs := []string{`{"id":10,"name":"Label","event":"pull_request_target","status":"completed","conclusion":"success",
			"html_url":"https://github.com/other-owner/repo/actions/runs/10","jobs_url":"https://api.github.com/repos/other-owner/repo/actions/runs/10/jobs","head_sha":"extra"}`}
		for id := 11; id <= 15; id++ {
			runs = append(runs, fmt.Sprintf(`{"id":%d,"name":"Test","event":"pull_request","status":"completed","conclusion":"action_required","html_url":"run %d","jobs_url":"jobs %d"}`, id, id, id))
		}
		return checksRound{
			sha: checksHead,
			checkRuns: `{"total_count":2,"check_runs":[
				{"id":1,"name":"label","status":"completed","conclusion":"success","html_url":"https://github.com/other-owner/repo/actions/runs/10/job/1","app":{"slug":"github-actions"}},
				{"id":4242,"name":"cla","status":"completed","conclusion":"success","html_url":"cla link"}]}`,
			statuses: `{"state":"pending","total_count":0,"statuses":[]}`,
			runs:     `{"total_count":6,"workflow_runs":[` + strings.Join(runs, ",") + `]}`,
		}
	}, nil)
	code, stdout, stderr := runPublicFixture(t, server.URL, "pr", "checks", "7", "--repo", publicFixtureRepo)
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	approval := make([]string, 0, 5)
	for id := 11; id <= 15; id++ {
		approval = append(approval, fmt.Sprintf(`{"id":%d,"name":"Test","event":"pull_request","status":"completed","conclusion":"action_required","url":"run %d","jobsUrl":"jobs %d"}`, id, id, id))
	}
	assertPublicJSON(t, stdout, `{
		"number":7,"state":"open","url":"https://github.com/other-owner/repo/pull/7","headSha":"`+checksHead+`",
		"conclusion":"action_required",
		"checkRuns":{"totalCount":2,"items":[
			{"id":1,"name":"label","status":"completed","conclusion":"success","url":"https://github.com/other-owner/repo/actions/runs/10/job/1"},
			{"id":4242,"name":"cla","status":"completed","conclusion":"success","url":"cla link"}]},
		"statuses":{"totalCount":0,"items":[]},
		"actionsRuns":{"totalCount":6,"items":[
			{"id":10,"name":"Label","event":"pull_request_target","status":"completed","conclusion":"success",
				"url":"https://github.com/other-owner/repo/actions/runs/10","jobsUrl":"https://api.github.com/repos/other-owner/repo/actions/runs/10/jobs"},
			`+strings.Join(approval, ",")+`]}
	}`)
	want := []string{
		"/repos/OTHER-OWNER/REPO/pulls/7",
		"/repos/OTHER-OWNER/REPO/commits/" + checksHead + "/check-runs?per_page=100",
		"/repos/OTHER-OWNER/REPO/commits/" + checksHead + "/status?per_page=100",
		"/repos/OTHER-OWNER/REPO/actions/runs?head_sha=" + checksHead + "&per_page=100",
	}
	if got := server.requests(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("requests %q, want %q", got, want)
	}
}

func TestGitHubPublicChecksIgnoresSupersededRuns(t *testing.T) {
	// A concurrency group cancels the first run when a second trigger on the
	// same commit starts the workflow again; only the later run decides.
	server := newChecksServer(t, func(int) checksRound {
		return checksRound{checksHead, checksOneCheck, checksNoStatus, `{"total_count":4,"workflow_runs":[
			{"id":30,"workflow_id":7,"event":"pull_request","status":"completed","conclusion":"success"},
			{"id":20,"workflow_id":7,"event":"pull_request","status":"completed","conclusion":"cancelled"},
			{"id":25,"workflow_id":7,"event":"push","status":"completed","conclusion":"success"},
			{"id":21,"workflow_id":8,"event":"pull_request","status":"completed","conclusion":"success"},
			{"id":19,"workflow_id":7,"event":"push","status":"completed","conclusion":"cancelled"}]}`}
	}, nil)
	code, stdout, stderr := runPublicFixture(t, server.URL, "pr", "checks", "7", "--repo", publicFixtureRepo)
	var got struct {
		Conclusion  string
		ActionsRuns struct{ Items []struct{ Superseded bool } }
	}
	if code != 0 || stderr != "" || json.Unmarshal([]byte(stdout), &got) != nil {
		t.Fatalf("exit %d, stderr %q, output %q", code, stderr, stdout)
	}
	superseded := []bool{}
	for _, run := range got.ActionsRuns.Items {
		superseded = append(superseded, run.Superseded)
	}
	if got.Conclusion != "success" || fmt.Sprint(superseded) != "[false true false false true]" {
		t.Fatalf("conclusion %q, superseded %v", got.Conclusion, superseded)
	}
}

func TestGitHubPublicChecksKeepsAResultBeforeASkippedRun(t *testing.T) {
	// A later trigger whose jobs all skip tested nothing, so it must not hide
	// the earlier run, whether that run failed or concurrency cancelled it.
	for _, earlier := range []string{"failure", "cancelled"} {
		server := newChecksServer(t, func(int) checksRound {
			return checksRound{checksHead, checksOneCheck, checksNoStatus, `{"total_count":2,"workflow_runs":[
				{"id":30,"workflow_id":7,"event":"pull_request","status":"completed","conclusion":"skipped"},
				{"id":20,"workflow_id":7,"event":"pull_request","status":"completed","conclusion":"` + earlier + `"}]}`}
		}, nil)
		code, stdout, stderr := runPublicFixture(t, server.URL, "pr", "checks", "7", "--repo", publicFixtureRepo)
		if code != 0 || stderr != "" || !strings.Contains(stdout, `"conclusion":"failure","checkRuns"`) || strings.Contains(stdout, "superseded") {
			t.Fatalf("%s: exit %d, stderr %q, output %q", earlier, code, stderr, stdout)
		}
	}
}

func TestGitHubPublicChecksRefusesAnUnusableHead(t *testing.T) {
	for _, sha := range []string{"", "../../../user", strings.Repeat("A", 40), checksHead + "0"} {
		server := newChecksServer(t, func(int) checksRound { return checksRound{sha: sha} }, nil)
		code, stdout, stderr := runPublicFixture(t, server.URL, "pr", "checks", "7", "--repo", publicFixtureRepo)
		if code != 69 || stdout != "" || stderr != errPublicResponse.Error()+"\n" || len(server.requests()) != 1 {
			t.Fatalf("%q: exit %d, stdout %q, stderr %q, requests %d", sha, code, stdout, stderr, len(server.requests()))
		}
	}
}

func TestPublicChecksConclusion(t *testing.T) {
	text := func(s string) *string { return &s }
	run := func(status string, conclusion *string) publicActionsRun {
		return publicActionsRun{ID: 1, Status: status, Conclusion: conclusion}
	}
	check := func(status string, conclusion *string) publicCheckRun {
		return publicCheckRun{Name: "check", Status: status, Conclusion: conclusion}
	}
	checks := func(items ...publicCheckRun) publicListing[publicCheckRun] {
		return publicListing[publicCheckRun]{len(items), items}
	}
	statuses := func(states ...string) publicListing[publicCommitStatus] {
		out := publicListing[publicCommitStatus]{len(states), nil}
		for _, state := range states {
			out.Items = append(out.Items, publicCommitStatus{Context: "ci", State: state})
		}
		return out
	}
	runs := func(items ...publicActionsRun) publicListing[publicActionsRun] {
		return publicListing[publicActionsRun]{len(items), items}
	}
	passed := run("completed", text("success"))
	for _, tc := range []struct {
		name, want string
		settled    bool
		c          publicChecks
	}{
		{"nothing reported", "none", false, publicChecks{}},
		{"check runs only", "checks_only", true, publicChecks{CheckRuns: checks(check("completed", text("success")), check("completed", text("skipped")))}},
		{"awaiting approval", "action_required", true, publicChecks{CheckRuns: checks(check("completed", text("success"))), ActionsRuns: runs(passed, run("completed", text("action_required")))}},
		{"run in progress", "pending", false, publicChecks{CheckRuns: checks(check("completed", text("success"))), ActionsRuns: runs(passed, run("in_progress", nil))}},
		{"status pending", "pending", false, publicChecks{Statuses: statuses("success", "pending")}},
		{"waiting on an environment", "pending", false, publicChecks{ActionsRuns: runs(run("waiting", nil))}},
		{"approval beside a run in progress", "action_required", false, publicChecks{ActionsRuns: runs(run("completed", text("action_required")), run("queued", nil))}},
		{"cancelled beside queued", "failure", false, publicChecks{CheckRuns: checks(check("completed", text("cancelled"))), ActionsRuns: runs(run("queued", nil))}},
		{"status error", "failure", true, publicChecks{Statuses: statuses("success", "error")}},
		{"unknown conclusion", "failure", true, publicChecks{ActionsRuns: runs(run("completed", text("future_value")))}},
		{"completed without a conclusion", "failure", true, publicChecks{ActionsRuns: runs(run("completed", nil))}},
		{"more runs than one page", "incomplete", false, publicChecks{ActionsRuns: publicListing[publicActionsRun]{120, []publicActionsRun{passed}}}},
		{"failure on a truncated page", "failure", false, publicChecks{ActionsRuns: publicListing[publicActionsRun]{120, []publicActionsRun{run("completed", text("failure"))}}}},
		{"count without items", "incomplete", false, publicChecks{Statuses: publicListing[publicCommitStatus]{1, nil}}},
		{"statuses only", "success", true, publicChecks{Statuses: statuses("success")}},
		{"everything passed", "success", true, publicChecks{CheckRuns: checks(check("completed", text("neutral"))), Statuses: statuses("success"), ActionsRuns: runs(passed)}},
	} {
		if got, settled := tc.c.conclude(); got != tc.want || settled != tc.settled {
			t.Errorf("%s: got %q settled %t, want %q settled %t", tc.name, got, settled, tc.want, tc.settled)
		}
	}
}

func watchLines(t *testing.T, stdout string) []map[string]any {
	t.Helper()
	var lines []map[string]any
	for _, line := range strings.Split(strings.TrimSuffix(stdout, "\n"), "\n") {
		var value map[string]any
		if json.Unmarshal([]byte(line), &value) != nil {
			t.Fatalf("line is not a JSON object: %q", line)
		}
		lines = append(lines, value)
	}
	return lines
}

func TestGitHubPublicChecksWatchEndsWhenSettled(t *testing.T) {
	waits := stubWatchWait(t)
	server := newChecksServer(t, func(round int) checksRound {
		if round == 1 {
			return checksRound{checksHead, checksOneCheck, checksNoStatus, checksActiveRun}
		}
		return checksRound{checksHead, checksOneCheck, checksNoStatus, checksPassedRun}
	}, nil)
	code, stdout, stderr := runPublicFixture(t, server.URL, "pr", "checks", "7", "--repo", publicFixtureRepo, "--watch")
	if code != 0 || stderr != "" || len(server.requests()) != 8 {
		t.Fatalf("exit %d, stderr %q, requests %d", code, stderr, len(server.requests()))
	}
	lines := watchLines(t, stdout)
	if len(lines) != 2 || lines[0]["round"] != 1.0 || lines[0]["conclusion"] != "pending" || lines[0]["watchEnded"] != nil ||
		lines[1]["round"] != 2.0 || lines[1]["conclusion"] != "success" || lines[1]["watchEnded"] != "settled" {
		t.Fatalf("lines %v", lines)
	}
	if len(*waits) != 1 || (*waits)[0] != 180*time.Second {
		t.Fatalf("waits %v", *waits)
	}
}

func TestGitHubPublicChecksWatchStopsAtTheRoundLimit(t *testing.T) {
	waits := stubWatchWait(t)
	server := newChecksServer(t, func(int) checksRound {
		return checksRound{checksHead, checksOneCheck, checksNoStatus, checksActiveRun}
	}, nil)
	code, stdout, stderr := runPublicFixture(t, server.URL, "pr", "checks", "7", "--repo", publicFixtureRepo, "--watch")
	if code != 0 || stderr != "" || len(server.requests()) != 40 || len(*waits) != 9 {
		t.Fatalf("exit %d, stderr %q, requests %d, waits %d", code, stderr, len(server.requests()), len(*waits))
	}
	lines := watchLines(t, stdout)
	if len(lines) != 2 || lines[0]["round"] != 1.0 || lines[1]["round"] != 10.0 || lines[1]["watchEnded"] != "round_limit" {
		t.Fatalf("lines %v", lines)
	}
}

func TestGitHubPublicChecksWatchFollowsAPush(t *testing.T) {
	stubWatchWait(t)
	server := newChecksServer(t, func(round int) checksRound {
		if round == 1 {
			return checksRound{checksHead, checksOneCheck, checksNoStatus, checksActiveRun}
		}
		return checksRound{checksPushed, checksOneCheck, checksNoStatus, checksPassedRun}
	}, nil)
	code, stdout, stderr := runPublicFixture(t, server.URL, "pr", "checks", "7", "--repo", publicFixtureRepo, "--watch")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	requests := server.requests()
	if len(requests) != 8 || requests[4] != "/repos/OTHER-OWNER/REPO/pulls/7" {
		t.Fatalf("requests %q", requests)
	}
	for _, uri := range requests[5:] {
		if !strings.Contains(uri, checksPushed) {
			t.Errorf("round 2 request %s does not name the pushed head", uri)
		}
	}
	if lines := watchLines(t, stdout); len(lines) != 2 || lines[0]["headSha"] != checksHead || lines[1]["headSha"] != checksPushed {
		t.Fatalf("lines %v", lines)
	}
}

func TestGitHubPublicChecksWatchStopsBeforeAnUnaffordableRound(t *testing.T) {
	for _, tc := range []struct{ remaining, reset, message string }{
		{"3", "1798000000", "gh-agent public: GitHub's anonymous rate limit leaves too few requests for another round until 2026-12-23T04:26:40Z. The watch stops; it sends no credential.\n"},
		{"0", "", "gh-agent public: GitHub's anonymous rate limit leaves too few requests for another round. The watch stops; it sends no credential.\n"},
	} {
		waits := stubWatchWait(t)
		server := newChecksServer(t, func(int) checksRound {
			return checksRound{checksHead, checksOneCheck, checksNoStatus, checksActiveRun}
		}, func(w http.ResponseWriter, i int) bool {
			if i == 3 {
				w.Header().Set("X-RateLimit-Remaining", tc.remaining)
				w.Header().Set("X-RateLimit-Reset", tc.reset)
			} else {
				w.Header().Set("X-RateLimit-Remaining", "50")
			}
			return false
		})
		code, stdout, stderr := runPublicFixture(t, server.URL, "pr", "checks", "7", "--repo", publicFixtureRepo, "--watch")
		if code != 0 || stderr != tc.message || len(server.requests()) != 4 || len(*waits) != 0 {
			t.Fatalf("exit %d, stderr %q, requests %d, waits %d", code, stderr, len(server.requests()), len(*waits))
		}
		if lines := watchLines(t, stdout); len(lines) != 1 || lines[0]["watchEnded"] != "rate_limit" || lines[0]["conclusion"] != "pending" {
			t.Fatalf("lines %v", lines)
		}
	}
}

func TestGitHubPublicChecksWatchEndsAtARefusal(t *testing.T) {
	for _, tc := range []struct {
		status    int
		remaining string
		message   string
	}{
		{401, "", "gh-agent public: GitHub refused the request with HTTP 401.\n"},
		{403, "", "gh-agent public: GitHub refused the request with HTTP 403.\n"},
		{403, "0", errPublicRateLimitUnknown.Error() + "\n"},
	} {
		stubWatchWait(t)
		server := newChecksServer(t, func(int) checksRound {
			return checksRound{checksHead, checksOneCheck, checksNoStatus, checksActiveRun}
		}, func(w http.ResponseWriter, i int) bool {
			if i != 4 {
				return false
			}
			if tc.remaining != "" {
				w.Header().Set("X-RateLimit-Remaining", tc.remaining)
			}
			w.WriteHeader(tc.status)
			io.WriteString(w, "Example provider text")
			return true
		})
		code, stdout, stderr := runPublicFixture(t, server.URL, "pr", "checks", "7", "--repo", publicFixtureRepo, "--watch")
		if code != 69 || stderr != tc.message || len(server.requests()) != 5 {
			t.Fatalf("%d: exit %d, stderr %q, requests %d", tc.status, code, stderr, len(server.requests()))
		}
		if lines := watchLines(t, stdout); len(lines) != 1 || lines[0]["round"] != 1.0 || lines[0]["watchEnded"] != nil {
			t.Fatalf("lines %v", lines)
		}
	}
}

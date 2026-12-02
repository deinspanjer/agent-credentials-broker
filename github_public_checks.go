package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"time"
)

const (
	publicChecksPageSize   = 100
	publicChecksRound      = 4
	publicWatchInterval    = 180 * time.Second
	publicWatchRounds      = 10
	publicWatchRateLimit   = "gh-agent public: GitHub's anonymous rate limit leaves too few requests for another round until %s. The watch stops; it sends no credential."
	publicWatchSettled     = "settled"
	publicWatchRoundLimit  = "round_limit"
	publicWatchRateLimited = "rate_limit"
)

var (
	errPublicWatchRateLimitUnknown = errors.New("gh-agent public: GitHub's anonymous rate limit leaves too few requests for another round. The watch stops; it sends no credential.")
	publicHeadSHA                  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	// publicWatchWait is replaced in tests so that a watch runs without real waits.
	publicWatchWait = time.Sleep
)

type publicCheckRun struct {
	ID         uint64  `json:"id"`
	Name       string  `json:"name"`
	Status     string  `json:"status"`
	Conclusion *string `json:"conclusion"`
	URL        string  `json:"url"`
}

type publicCommitStatus struct {
	Context string  `json:"context"`
	State   string  `json:"state"`
	URL     *string `json:"url"`
}

type publicActionsRun struct {
	ID         uint64  `json:"id"`
	Name       string  `json:"name"`
	Event      string  `json:"event"`
	Status     string  `json:"status"`
	Conclusion *string `json:"conclusion"`
	URL        string  `json:"url"`
	JobsURL    string  `json:"jobsUrl"`
	// Superseded marks a cancelled run that a later run of the same workflow
	// and event on this commit replaced, as concurrency does.
	Superseded bool `json:"superseded,omitempty"`
	workflow   uint64
}

type publicListing[T any] struct {
	TotalCount int `json:"totalCount"`
	Items      []T `json:"items"`
}

func (l publicListing[T]) incomplete() bool { return l.TotalCount > len(l.Items) }
func (l publicListing[T]) empty() bool      { return l.TotalCount == 0 && len(l.Items) == 0 }

type publicChecks struct {
	Number      uint64                            `json:"number"`
	State       string                            `json:"state"`
	URL         string                            `json:"url"`
	HeadSHA     string                            `json:"headSha"`
	Conclusion  string                            `json:"conclusion"`
	CheckRuns   publicListing[publicCheckRun]     `json:"checkRuns"`
	Statuses    publicListing[publicCommitStatus] `json:"statuses"`
	ActionsRuns publicListing[publicActionsRun]   `json:"actionsRuns"`
	Round       int                               `json:"round,omitempty"`
	WatchEnded  string                            `json:"watchEnded,omitempty"`
}

type publicCIState int

const (
	publicCIPassed publicCIState = iota
	publicCIPending
	publicCIApproval
	publicCIFailed
)

// publicRunState classifies a check run or an Actions run. A completed run
// passes only with a known passing conclusion, so a new or missing value
// never reads as a pass.
func publicRunState(status string, conclusion *string) publicCIState {
	if status != "completed" {
		return publicCIPending
	}
	switch {
	case conclusion == nil:
		return publicCIFailed
	case *conclusion == "success", *conclusion == "neutral", *conclusion == "skipped":
		return publicCIPassed
	case *conclusion == "action_required":
		return publicCIApproval
	default:
		return publicCIFailed
	}
}

func publicStatusState(state string) publicCIState {
	switch state {
	case "success":
		return publicCIPassed
	case "pending":
		return publicCIPending
	default:
		return publicCIFailed
	}
}

// conclude returns the conclusion and whether a watch may end on it: at least
// one item, nothing pending, and no listing longer than its page.
func (c publicChecks) conclude() (string, bool) {
	seen := map[publicCIState]bool{}
	for _, run := range c.CheckRuns.Items {
		seen[publicRunState(run.Status, run.Conclusion)] = true
	}
	for _, status := range c.Statuses.Items {
		seen[publicStatusState(status.State)] = true
	}
	for _, run := range c.ActionsRuns.Items {
		if !run.Superseded {
			seen[publicRunState(run.Status, run.Conclusion)] = true
		}
	}
	incomplete := c.CheckRuns.incomplete() || c.Statuses.incomplete() || c.ActionsRuns.incomplete()
	none := c.CheckRuns.empty() && c.Statuses.empty() && c.ActionsRuns.empty()
	settled := !seen[publicCIPending] && !incomplete && !none
	switch {
	case seen[publicCIFailed]:
		return "failure", settled
	case seen[publicCIApproval]:
		return "action_required", settled
	case seen[publicCIPending]:
		return "pending", settled
	case incomplete:
		return "incomplete", settled
	case none:
		return "none", settled
	case c.Statuses.TotalCount == 0 && c.ActionsRuns.TotalCount == 0:
		return "checks_only", settled
	default:
		return "success", settled
	}
}

func (r githubPublicRead) getJSON(c *githubPublicClient, path string, value any) error {
	data, err := c.get(path, publicJSONMedia, publicJSONLimit)
	if err != nil {
		return err
	}
	if json.Unmarshal(data, value) != nil {
		return errPublicResponse
	}
	return nil
}

// checks reads one snapshot: the pull request, then its head commit's check
// runs, combined status, and Actions runs, one page each.
func (r githubPublicRead) checks(c *githubPublicClient) (publicChecks, bool, error) {
	var out publicChecks
	var pr struct {
		Number uint64 `json:"number"`
		State  string `json:"state"`
		URL    string `json:"html_url"`
		Head   struct {
			SHA string `json:"sha"`
		} `json:"head"`
	}
	repo := "/repos/" + r.repo
	if err := r.getJSON(c, repo+"/pulls/"+strconv.FormatUint(r.number, 10), &pr); err != nil {
		return out, false, err
	}
	// The SHA goes into the next three paths, so it must be a plain commit ID.
	if pr.Number == 0 || pr.State == "" || !publicHeadSHA.MatchString(pr.Head.SHA) {
		return out, false, errPublicResponse
	}
	out.Number, out.State, out.URL, out.HeadSHA = pr.Number, pr.State, pr.URL, pr.Head.SHA
	page := "per_page=" + strconv.Itoa(publicChecksPageSize)

	var checkRuns struct {
		TotalCount *int `json:"total_count"`
		Items      []struct {
			ID         uint64  `json:"id"`
			Name       string  `json:"name"`
			Status     string  `json:"status"`
			Conclusion *string `json:"conclusion"`
			URL        string  `json:"html_url"`
		} `json:"check_runs"`
	}
	if err := r.getJSON(c, repo+"/commits/"+pr.Head.SHA+"/check-runs?"+page, &checkRuns); err != nil {
		return out, false, err
	}
	if checkRuns.TotalCount == nil || checkRuns.Items == nil {
		return out, false, errPublicResponse
	}
	out.CheckRuns = publicListing[publicCheckRun]{*checkRuns.TotalCount, make([]publicCheckRun, 0, len(checkRuns.Items))}
	for _, run := range checkRuns.Items[:min(len(checkRuns.Items), publicChecksPageSize)] {
		out.CheckRuns.Items = append(out.CheckRuns.Items, publicCheckRun(run))
	}

	var statuses struct {
		TotalCount *int `json:"total_count"`
		Items      []struct {
			Context string  `json:"context"`
			State   string  `json:"state"`
			URL     *string `json:"target_url"`
		} `json:"statuses"`
	}
	if err := r.getJSON(c, repo+"/commits/"+pr.Head.SHA+"/status?"+page, &statuses); err != nil {
		return out, false, err
	}
	if statuses.TotalCount == nil || statuses.Items == nil {
		return out, false, errPublicResponse
	}
	out.Statuses = publicListing[publicCommitStatus]{*statuses.TotalCount, make([]publicCommitStatus, 0, len(statuses.Items))}
	for _, status := range statuses.Items[:min(len(statuses.Items), publicChecksPageSize)] {
		out.Statuses.Items = append(out.Statuses.Items, publicCommitStatus(status))
	}

	var runs struct {
		TotalCount *int `json:"total_count"`
		Items      []struct {
			ID         uint64  `json:"id"`
			Name       string  `json:"name"`
			Event      string  `json:"event"`
			Status     string  `json:"status"`
			Conclusion *string `json:"conclusion"`
			URL        string  `json:"html_url"`
			JobsURL    string  `json:"jobs_url"`
			Workflow   uint64  `json:"workflow_id"`
		} `json:"workflow_runs"`
	}
	if err := r.getJSON(c, repo+"/actions/runs?head_sha="+pr.Head.SHA+"&"+page, &runs); err != nil {
		return out, false, err
	}
	if runs.TotalCount == nil || runs.Items == nil {
		return out, false, errPublicResponse
	}
	out.ActionsRuns = publicListing[publicActionsRun]{*runs.TotalCount, make([]publicActionsRun, 0, len(runs.Items))}
	for _, run := range runs.Items[:min(len(runs.Items), publicChecksPageSize)] {
		out.ActionsRuns.Items = append(out.ActionsRuns.Items, publicActionsRun{
			run.ID, run.Name, run.Event, run.Status, run.Conclusion, run.URL, run.JobsURL, false, run.Workflow,
		})
	}
	markSupersededRuns(out.ActionsRuns.Items)

	var settled bool
	out.Conclusion, settled = out.conclude()
	return out, settled, nil
}

// markSupersededRuns marks each cancelled run that has a later, unskipped run
// of the same workflow and event. GitHub lists every run on the commit, and a
// re-run updates its run in place, so a higher ID is a later trigger. Only a
// cancelled run is replaced, and a skipped run replaces nothing, so a later
// run that tested nothing cannot hide an earlier result.
func markSupersededRuns(runs []publicActionsRun) {
	type key struct {
		workflow uint64
		event    string
	}
	latest := map[key]uint64{}
	for _, run := range runs {
		if run.Conclusion == nil || *run.Conclusion != "skipped" {
			k := key{run.workflow, run.Event}
			latest[k] = max(latest[k], run.ID)
		}
	}
	for i, run := range runs {
		// Without a workflow ID, the run cannot be matched to a later one.
		cancelled := run.Status == "completed" && run.Conclusion != nil && *run.Conclusion == "cancelled"
		runs[i].Superseded = cancelled && run.workflow != 0 && run.ID < latest[key{run.workflow, run.Event}]
	}
}

func writePublicJSON(out io.Writer, value any) bool {
	data, err := json.Marshal(value)
	if err != nil {
		return false
	}
	data = append(data, '\n')
	n, err := out.Write(data)
	return err == nil && n == len(data)
}

// runPublicChecks prints one snapshot, or with --watch repeats it on a fixed
// schedule. A failed request ends the command; no request is retried.
func runPublicChecks(read githubPublicRead, c *githubPublicClient, out, errOut io.Writer) int {
	var lastPrinted []byte
	for round := 1; ; round++ {
		snapshot, settled, err := read.checks(c)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 69
		}
		if !read.watch {
			if !writePublicJSON(out, snapshot) {
				return 74
			}
			return 0
		}
		compared, err := json.Marshal(snapshot)
		if err != nil {
			return 74
		}
		snapshot.Round = round
		switch {
		case settled:
			snapshot.WatchEnded = publicWatchSettled
		case round == publicWatchRounds:
			snapshot.WatchEnded = publicWatchRoundLimit
		case c.roundUnaffordable():
			snapshot.WatchEnded = publicWatchRateLimited
		}
		if snapshot.WatchEnded != "" || !bytes.Equal(compared, lastPrinted) {
			if !writePublicJSON(out, snapshot) {
				return 74
			}
			lastPrinted = compared
		}
		if snapshot.WatchEnded == publicWatchRateLimited {
			if reset, ok := publicResetTime(c.rateReset); ok {
				fmt.Fprintf(errOut, publicWatchRateLimit+"\n", reset)
			} else {
				fmt.Fprintln(errOut, errPublicWatchRateLimitUnknown)
			}
		}
		if snapshot.WatchEnded != "" {
			return 0
		}
		publicWatchWait(publicWatchInterval)
	}
}

// roundUnaffordable reports whether GitHub's last response left fewer
// anonymous requests than a round needs. A missing header does not stop a
// watch; a spent limit still ends it at the next request.
func (c *githubPublicClient) roundUnaffordable() bool {
	remaining, err := strconv.Atoi(c.rateRemaining)
	return err == nil && remaining < publicChecksRound
}

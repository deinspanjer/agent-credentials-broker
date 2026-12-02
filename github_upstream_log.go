package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const (
	jobLogTail      = 1 << 20  // the most of a log that the command prints
	jobLogReadLimit = 64 << 20 // the most it downloads to find the tail
	jobLogTruncated = "gh-agent upstream: the log is longer than 1 MiB; output starts 1 MiB before its end."
)

var errJobLog = errors.New("GitHub did not return the job log")

// jobLog reads the end of an Actions job log in a public repository with the
// route's daily token. GitHub answers with a redirect to a signed download
// address, which gets no credential.
func (u upstreamClient) jobLog(ctx context.Context, token, repo string, job uint64) (string, bool, error) {
	if err := u.checkPublic(ctx, repo); err != nil {
		return "", false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("https://api.github.com/repos/%s/actions/jobs/%d/logs", repo, job), nil)
	if err != nil {
		return "", false, errJobLog
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := u.http.Do(req)
	if err != nil {
		return "", false, errJobLog
	}
	res.Body.Close()
	location, err := url.Parse(res.Header.Get("Location"))
	if res.StatusCode != http.StatusFound || err != nil || location.Scheme != "https" || location.Host == "" || location.User != nil {
		return "", false, errJobLog
	}
	download, err := http.NewRequestWithContext(ctx, http.MethodGet, location.String(), nil)
	if err != nil {
		return "", false, errJobLog
	}
	res, err = u.http.Do(download)
	if err != nil {
		return "", false, errJobLog
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", false, errJobLog
	}
	tail, total, err := readTail(io.LimitReader(res.Body, jobLogReadLimit+1), jobLogTail)
	if err != nil || total > jobLogReadLimit {
		return "", false, errJobLog
	}
	truncated := total > jobLogTail
	if truncated {
		// Start at a whole line, so the output never opens inside a character.
		if i := bytes.IndexByte(tail, '\n'); i >= 0 {
			tail = tail[i+1:]
		}
	}
	return strings.ToValidUTF8(string(tail), "�"), truncated, nil
}

// readTail returns the last n bytes of r and how many bytes r held.
func readTail(r io.Reader, n int) ([]byte, int64, error) {
	buf := make([]byte, 0, 2*n)
	chunk := make([]byte, 32<<10)
	var total int64
	for {
		k, err := r.Read(chunk)
		total += int64(k)
		buf = append(buf, chunk[:k]...)
		if len(buf) > 2*n {
			buf = append(buf[:0], buf[len(buf)-n:]...)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, total, err
		}
	}
	if len(buf) > n {
		buf = buf[len(buf)-n:]
	}
	return buf, total, nil
}

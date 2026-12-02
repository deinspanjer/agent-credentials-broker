package studio

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/deinspanjer/agent-credentials-broker/app"
	"golang.org/x/sys/unix"
)

type replacement struct {
	Kind        string `json:"kind"`
	Placeholder string `json:"placeholder"`
	Count       int    `json:"count"`
}

type capture struct {
	Number   int           `json:"number"`
	File     string        `json:"file"`
	Address  string        `json:"address"`
	Title    string        `json:"title"`
	Captured string        `json:"captured"`
	Report   []replacement `json:"report"`
}

type pageAnswer struct {
	Page                        string
	HTML, Address, Title, Value string
	Report                      []replacement
	Collected                   []Personal
	Sources                     []source
	Cancelled                   bool
}

type source struct {
	From  string   `json:"from"`
	Value string   `json:"value"`
	Parts []string `json:"parts"`
}

type flow struct {
	Captures []capture `json:"captures"`
}

const errCaptureStore = app.Error("The studio could not read or write the site's captures.")

func readFlow(dir *os.Root) (flow, error) {
	result := flow{Captures: []capture{}}
	if dir == nil {
		return result, nil
	}
	data, err := readRegular(dir, "captures.json")
	if errors.Is(err, os.ErrNotExist) {
		return result, nil
	}
	var saved flow
	if err != nil || json.Unmarshal(data, &saved) != nil || saved.Captures == nil {
		return flow{}, errCaptureStore
	}
	return saved, nil
}

func siteFlow(store, site string) (flow, error) {
	root, err := os.OpenRoot(store)
	if errors.Is(err, os.ErrNotExist) {
		return readFlow(nil)
	}
	if err != nil {
		return flow{}, errCaptureStore
	}
	defer root.Close()
	dir, err := openCaptureSite(root, site)
	if err != nil {
		return flow{}, err
	}
	if dir != nil {
		defer dir.Close()
	}
	return readFlow(dir)
}

func openCaptureSite(store *os.Root, site string) (*os.Root, error) {
	dir, err := openDirectory(store, "sites")
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errCaptureStore
	}
	defer dir.Close()
	child, err := openDirectory(dir, site)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errCaptureStore
	}
	return child, nil
}

func flowCounts(store *os.Root) (map[string]int, error) {
	counts := map[string]int{}
	if store == nil {
		return counts, nil
	}
	dir, err := openDirectory(store, "sites")
	if errors.Is(err, os.ErrNotExist) {
		return counts, nil
	}
	if err != nil {
		return nil, errCaptureStore
	}
	defer dir.Close()
	rows, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return nil, errCaptureStore
	}
	for _, row := range rows {
		if !row.IsDir() || !sitePattern.MatchString(row.Name()) {
			continue
		}
		site, err := openDirectory(dir, row.Name())
		if err != nil {
			return nil, errCaptureStore
		}
		f, err := readFlow(site)
		site.Close()
		if err != nil {
			return nil, err
		}
		if len(f.Captures) > 0 {
			counts[row.Name()] = len(f.Captures)
		}
	}
	return counts, nil
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func captureName(address string) string {
	u, _ := url.Parse(address)
	var parts []string
	for _, segment := range strings.Split(u.Path, "/") {
		if allDigits(segment) {
			segment = "id"
		}
		part := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(segment), "-"), "-")
		if part != "" {
			parts = append(parts, part)
		}
	}
	name := strings.Join(parts, "-")
	if name == "" {
		return "home"
	}
	return strings.TrimRight(name[:min(60, len(name))], "-")
}

func captureDir(parent *os.Root, name string) (*os.Root, error) {
	if err := parent.Mkdir(name, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, errCaptureStore
	}
	dir, err := openDirectory(parent, name)
	if err != nil {
		return nil, errCaptureStore
	}
	info, err := dir.Stat(".")
	if err := privateStore(info, err); err != nil {
		dir.Close()
		return nil, err
	}
	return dir, nil
}

func nextCapture(dir *os.Root, f flow) (int, error) {
	if dir == nil {
		return 1, nil
	}
	last := 0
	for _, entry := range f.Captures {
		last = max(last, entry.Number)
	}
	files, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return 0, errCaptureStore
	}
	for _, file := range files {
		n, _, match := strings.Cut(file.Name(), "-")
		if !match || !allDigits(n) || !strings.HasSuffix(file.Name(), ".html") {
			continue
		}
		v, err := strconv.Atoi(n)
		if err != nil {
			return 0, errCaptureStore
		}
		last = max(last, v)
	}
	if last == math.MaxInt {
		return 0, errCaptureStore
	}
	return last + 1, nil
}

// Read each field as the author will read it after JSON decoding, as well
// as the bytes destined for disk. An escaped ampersand in a title, for
// example, is still the author's ampersand. Lines refer to the entry.
func (c capture) findings(values []Personal) []Finding {
	data, _ := json.MarshalIndent(c, "", "  ")
	var result []Finding
	for i, line := range strings.Split(string(data), "\n") {
		// URL and form syntax belongs to the field value, not its JSON
		// wrapper (which represents '&' as a six-byte escape).
		hits := inspectText("entry", line, values, false)
		if strings.HasPrefix(strings.TrimSpace(line), `"address":`) && addressHasCredential(c.Address) {
			hits = append(hits, Finding{Where: "entry", Kind: "credential parameter"})
		}
		if strings.HasPrefix(strings.TrimSpace(line), `"file":`) {
			hits = append(hits, filenameFindings(c.File, values)...)
		}
		_, raw, field := strings.Cut(line, ": ")
		var decoded string
		if field && json.Unmarshal([]byte(strings.TrimSuffix(raw, ",")), &decoded) == nil {
			existing := map[string]int{}
			for _, f := range hits {
				existing[f.Kind]++
			}
			for _, f := range Leaks("entry", decoded, values) {
				if existing[f.Kind] > 0 {
					existing[f.Kind]--
					continue
				}
				hits = append(hits, f)
			}
		}
		for _, f := range hits {
			f.Line = i + 1
			result = append(result, f)
		}
	}
	return result
}

// Slugging turns path separators and punctuation into hyphens. Check the
// resulting segments independently of the address that supplied them.
func filenameFindings(file string, values []Personal) []Finding {
	name := strings.TrimSuffix(strings.ToLower(file), ".html")
	for _, p := range values {
		if p.Placeholder != "" {
			name = strings.ReplaceAll(name, p.Placeholder, "/")
		}
	}
	var hits []Finding
	for _, p := range values {
		slug := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(p.Value), "-"), "-")
		if slug != "" && strings.Contains("-"+name+"-", "-"+slug+"-") {
			hits = append(hits, Finding{Where: "entry", Kind: "personal value (" + p.Kind + ")"})
		}
	}
	return hits
}

func (s library) writeCapture(site string, p pageAnswer, values []Personal) (capture, []Finding, error) {
	if origin, err := addressSite(p.Address); err != nil || origin != site || p.HTML == "" {
		return capture{}, nil, errPageChanged
	}
	c := capture{Address: p.Address, Title: p.Title, Report: p.Report, Captured: time.Now().Format(time.DateOnly)}
	name := captureName(p.Address)
	setNumber := func(n int) { c.Number = n; c.File = fmt.Sprintf("%03d-%s.html", n, name) }
	// lockStore creates an absent root. If this would be its first capture,
	// check even the generated filename before requesting that lock.
	if _, err := os.Stat(filepath.Join(s.store, "sites", site)); errors.Is(err, os.ErrNotExist) {
		setNumber(1)
	}
	findings := Leaks("capture", p.HTML, values)
	findings = append(findings, c.findings(values)...)
	if len(findings) > 0 {
		return capture{}, findings, nil
	}
	lock, err := lockStore(s.store, s.clone)
	if err != nil {
		return capture{}, nil, err
	}
	defer lock.close()
	if err := lock.check(s.store); err != nil {
		return capture{}, nil, err
	}
	dir, err := openCaptureSite(lock.root, site)
	if err != nil {
		return capture{}, nil, err
	}
	if dir != nil {
		defer dir.Close()
	}
	f, err := readFlow(dir)
	if err != nil {
		return capture{}, nil, err
	}
	n, err := nextCapture(dir, f)
	if err != nil {
		return capture{}, nil, err
	}
	setNumber(n)
	if hits := c.findings(values); len(hits) > 0 {
		return capture{}, hits, nil
	}
	sites, err := captureDir(lock.root, "sites")
	if err != nil {
		return capture{}, nil, err
	}
	defer sites.Close()
	if dir == nil {
		dir, err = captureDir(sites, site)
		if err != nil {
			return capture{}, nil, err
		}
		defer dir.Close()
	} else if err := privateStore(dir.Stat(".")); err != nil {
		return capture{}, nil, err
	}
	f.Captures = append(f.Captures, c)
	manifest, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return capture{}, nil, errCaptureStore
	}
	dest, err := dir.Open(".")
	if err != nil {
		return capture{}, nil, errCaptureStore
	}
	defer dest.Close()
	publish := func(name string, data []byte, flags uint32) error {
		stage := ".capture-" + rand.Text()
		file, err := lock.root.OpenFile(stage, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return errCaptureStore
		}
		defer lock.root.Remove(stage)
		_, writeErr := file.Write(data)
		closeErr := file.Close()
		if writeErr != nil || closeErr != nil {
			return errCaptureStore
		}
		if err := lock.check(s.store); err != nil {
			return err
		}
		if unix.RenameatxNp(int(lock.dir.Fd()), stage, int(dest.Fd()), name, flags) != nil {
			return errCaptureStore
		}
		return nil
	}
	if err := publish(c.File, []byte(p.HTML), unix.RENAME_EXCL); err != nil {
		return capture{}, nil, err
	}
	if err := publish("captures.json", append(manifest, '\n'), 0); err != nil {
		return capture{}, nil, err
	}
	return c, nil, nil
}

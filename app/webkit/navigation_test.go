package webkit

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

func navigationFixture(t *testing.T, responses map[string]http.HandlerFunc) *session {
	t.Helper()
	network := newTestNetworkWithResponse(t, func(w http.ResponseWriter, r *http.Request) bool {
		respond := responses[r.URL.Path]
		if respond == nil {
			return false
		}
		respond(w, r)
		return true
	})
	return openOnNetwork(t, network, testRecipe(t, "form.json"))
}

func tokenFormHTML(t *testing.T) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(pages, "guide.test", "tokens", "new.html"))
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// A response stays open until the test releases it, even if an assertion fails.
func responseGate() (<-chan struct{}, func()) {
	release := make(chan struct{})
	return release, sync.OnceFunc(func() { close(release) })
}

func clickNewWindowLink(s *session, path string) {
	s.t.Helper()
	if got := s.eval(`const link = document.createElement("a");
		link.href = ` + quote(path) + `; link.target = "_blank";
		document.body.append(link); link.click(); return "clicked";`); got != "clicked" {
		s.t.Fatalf("fixture link: %s", got)
	}
}

func TestALinkToANewWindowKeepsTheOldDocument(t *testing.T) {
	release, unblock := responseGate()
	defer unblock()
	var requested atomic.Bool
	s := navigationFixture(t, map[string]http.HandlerFunc{
		"/tokens/created": func(w http.ResponseWriter, _ *http.Request) {
			requested.Store(true)
			<-release
			fmt.Fprint(w, "<p>A new document</p>")
		},
	})
	s.waitStep(2, guide.ButtonFill)
	documents := len(s.rec.all("document"))
	calls := len(s.rec.all("call"))
	clickNewWindowLink(s, "/tokens/created")
	waitFor(t, "the held navigation request", requested.Load)
	s.waitStrip("a provisional navigation", func(strip guide.Strip) bool {
		return strip.Status == "Reading the page…"
	})
	if got := s.rec.all("document")[documents:]; len(got) != 0 {
		t.Fatalf("reported documents while waiting on the new one: %v", got)
	}
	if got := s.rec.all("call")[calls:]; len(got) != 0 {
		t.Fatalf("made %d page calls while waiting on the new document", len(got))
	}
	unblock()
	want := []string{"https://guide.test/tokens/created"}
	waitFor(t, "the new document", func() bool { return slices.Contains(s.rec.all("document")[documents:], want[0]) })
	if got := s.rec.all("document")[documents:]; !slices.Equal(got, want) {
		t.Fatalf("document reports = %v, want %v", got, want)
	}
}

func TestALoadThatAnotherReplacesReportsNoDocument(t *testing.T) {
	first, releaseFirst := responseGate()
	defer releaseFirst()
	second, releaseSecond := responseGate()
	defer releaseSecond()
	var firstRequested, secondRequested atomic.Bool
	s := navigationFixture(t, map[string]http.HandlerFunc{
		"/first": func(w http.ResponseWriter, _ *http.Request) {
			firstRequested.Store(true)
			<-first
			fmt.Fprint(w, "<p>First document</p>")
		},
		"/second": func(w http.ResponseWriter, _ *http.Request) {
			secondRequested.Store(true)
			<-second
			fmt.Fprint(w, "<p>Second document</p>")
		},
	})
	s.waitStep(2, guide.ButtonFill)
	documents := len(s.rec.all("document"))
	clickNewWindowLink(s, "/first")
	waitFor(t, "the first request", firstRequested.Load)
	clickNewWindowLink(s, "/second")
	waitFor(t, "the second request", secondRequested.Load)
	releaseFirst()
	releaseSecond()
	want := []string{"https://guide.test/second"}
	waitFor(t, "the second document", func() bool { return slices.Contains(s.rec.all("document")[documents:], want[0]) })
	if got := s.rec.all("document")[documents:]; !slices.Equal(got, want) {
		t.Fatalf("document reports = %v, want %v", got, want)
	}
}

func TestALoadWithinThePageStaysReadable(t *testing.T) {
	slow, releaseSlow := responseGate()
	defer releaseSlow()
	form, releaseForm := responseGate()
	defer releaseForm()
	var formRequests atomic.Int32
	var slowRequested atomic.Bool
	body := tokenFormHTML(t)
	s := navigationFixture(t, map[string]http.HandlerFunc{
		"/tokens/new": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			if formRequests.Add(1) == 2 {
				<-form
			}
			fmt.Fprint(w, body)
		},
		"/slow": func(w http.ResponseWriter, _ *http.Request) {
			slowRequested.Store(true)
			<-slow
			fmt.Fprint(w, "<p>Unused document</p>")
		},
	})
	s.waitStep(2, guide.ButtonFill)
	original := s.win.Address()
	clickNewWindowLink(s, original+"#first")
	waitFor(t, "a read after adding a fragment", func() bool {
		return slices.Contains(s.rec.all("call-at"), original+"#first")
	})
	clickNewWindowLink(s, "/slow")
	waitFor(t, "the slow request", slowRequested.Load)
	clickNewWindowLink(s, original+"#second")
	waitFor(t, "a read when the fragment replaces the pending navigation", func() bool {
		return slices.Contains(s.rec.all("call-at"), original+"#second")
	})
	releaseSlow()
	documents := len(s.rec.all("document"))
	clickNewWindowLink(s, original)
	waitFor(t, "a request when removing the fragment", func() bool { return formRequests.Load() == 2 })
	if got := s.rec.all("document")[documents:]; len(got) != 0 {
		t.Fatalf("reported documents before the new form arrived: %v", got)
	}
	releaseForm()
	waitFor(t, "the new form", func() bool { return slices.Contains(s.rec.all("document")[documents:], original) })
	s.waitStep(2, guide.ButtonFill)
}

func TestGuideReadsACommittedFormWithAnUnfinishedImage(t *testing.T) {
	release, unblock := responseGate()
	defer unblock()
	form := strings.Replace(tokenFormHTML(t), "</body>", `<img src="/held.png"></body>`, 1)
	s := navigationFixture(t, map[string]http.HandlerFunc{
		"/tokens/new": func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, form) },
		"/held.png":   func(w http.ResponseWriter, r *http.Request) { <-release; http.NotFound(w, r) },
	})
	waitFor(t, "the form waiting on its image", func() bool {
		return s.eval(`return document.readyState + "|" + Boolean(document.getElementById("generate"))`) == "interactive|true"
	})
	s.waitStep(2, guide.ButtonFill)
}

func TestGuideReadsACommittedFormAfterItsResponseFails(t *testing.T) {
	release, abort := responseGate()
	defer abort()
	form := tokenFormHTML(t)
	s := navigationFixture(t, map[string]http.HandlerFunc{
		"/tokens/new": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", strconv.Itoa(len(form)+5000))
			fmt.Fprint(w, form)
			w.(http.Flusher).Flush()
			<-release
			panic(http.ErrAbortHandler)
		},
	})
	waitFor(t, "the committed form before the connection closes", func() bool {
		return s.eval(`return document.readyState + "|" + Boolean(document.getElementById("generate"))`) == "loading|true"
	})
	abort()
	// The aborted form did not run its DOMContentLoaded prefill. Set its
	// first step by hand to prove the guide can still read the document.
	if got := s.eval(`const params = new URLSearchParams(location.search);
		document.getElementById("name").value = params.get("name");
		const expiry = document.getElementById("expiry");
		expiry.value = params.get("expires_in");
		expiry.dispatchEvent(new Event("change"));
		return "changed"`); got != "changed" {
		t.Fatalf("could not change the retained form: %s", got)
	}
	s.waitStep(2, guide.ButtonFill)
}

func TestGuideReturnsToTheCommittedFormWhenTheNextResponseDoesNotCommit(t *testing.T) {
	for _, kind := range []string{"download", "no-content", "same-document"} {
		t.Run(kind, func(t *testing.T) {
			releaseImage, unblockImage := responseGate()
			defer unblockImage()
			releaseNext, unblockNext := responseGate()
			defer unblockNext()
			form := strings.Replace(tokenFormHTML(t), "</body>", `<img src="/held.png"></body>`, 1)
			var requested atomic.Bool
			s := navigationFixture(t, map[string]http.HandlerFunc{
				"/tokens/new": func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, form) },
				"/held.png":   func(w http.ResponseWriter, r *http.Request) { <-releaseImage; http.NotFound(w, r) },
				"/next": func(w http.ResponseWriter, r *http.Request) {
					requested.Store(true)
					<-releaseNext
					if kind == "download" {
						w.Header().Set("Content-Type", "application/octet-stream")
						fmt.Fprint(w, "fixture download")
					} else {
						w.WriteHeader(http.StatusNoContent)
					}
				},
			})
			waitFor(t, "the form waiting on its image", func() bool {
				return s.eval(`return document.readyState + "|" + Boolean(document.getElementById("generate"))`) == "interactive|true"
			})
			s.eval(`location.assign("/next"); return 1`)
			waitFor(t, "the next navigation request", requested.Load)
			s.waitStrip("a provisional navigation", func(strip guide.Strip) bool {
				return strip.Status == "Reading the page…"
			})
			if kind == "same-document" {
				s.eval(`history.pushState({}, "", "/tokens/new?changed"); return 1`)
			}
			if got := s.eval(`document.getElementById("name").value = "changed"; return location.pathname`); got != "/tokens/new" {
				t.Fatalf("the first form was replaced before the next response: %s", got)
			}
			unblockNext()
			s.waitStep(1, guide.ButtonFill)
			if kind == "same-document" && s.win.Address() != "https://guide.test/tokens/new?changed" {
				t.Fatalf("the guide lost the history change: %s", s.win.Address())
			}
		})
	}
}

func TestGuideReportsNoPageWhenTheInitialNavigationFails(t *testing.T) {
	s := navigationFixture(t, map[string]http.HandlerFunc{
		"/tokens/new": func(w http.ResponseWriter, r *http.Request) { panic(http.ErrAbortHandler) },
	})
	s.waitStrip("the initial failure message", func(strip guide.Strip) bool {
		return strings.HasPrefix(strip.Status, "The token page didn't open.") && strip.Button == guide.ButtonOpenPage
	})
}

func TestGuideKeepsReadingAfterSameDocumentURLRoundTrips(t *testing.T) {
	for _, tc := range []struct{ name, change string }{
		{"hash", `location.hash = "temporary";`},
		{"pushState", `history.pushState({}, "", "/settings");`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := navigationFixture(t, nil)
			s.waitStep(2, guide.ButtonFill)
			original := s.win.Address()
			for i := range 8 {
				// Toggle the first step so a reading from before this
				// round trip cannot satisfy the assertion.
				want := 1 + i%2
				name := "changed"
				if want == 2 {
					name = testValues().TokenName
				}
				s.eval(`const original = location.href; ` + tc.change + `
					history.replaceState({}, "", original);
					document.getElementById("name").value = ` + quote(name) + `;
					return location.href;`)
				s.waitStrip("the new reading at the restored URL", func(strip guide.Strip) bool {
					return s.win.Address() == original && strip.Number == want && strip.Button == guide.ButtonFill
				})
			}
		})
	}
}

func TestGuideReadsAndFillsURLsWebKitPercentEncodes(t *testing.T) {
	for _, tc := range []struct{ name, suffix string }{
		{"brackets", `&q[x]=1#[section]`},
		{"braces", "&q={a}|b^`#{section}#part"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := navigationFixture(t, nil)
			s.waitStep(2, guide.ButtonFill)
			s.eval(`history.replaceState({}, "", location.href + ` + quote(tc.suffix) + `);
				document.getElementById("name").value = "changed";
				return location.href;`)
			s.waitStep(1, guide.ButtonFill)
			s.press()
			s.waitStep(2, guide.ButtonFill)
			if got := s.eval(`return document.getElementById("name").value`); got != testValues().TokenName {
				t.Fatalf("the guide did not fill the name: %q", got)
			}
		})
	}
}

func TestGuideReloadsAfterItsWebContentProcessTerminates(t *testing.T) {
	var requests atomic.Int32
	s := navigationFixture(t, map[string]http.HandlerFunc{
		"/tokens/new": func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			w.Header().Set("Cache-Control", "no-store")
			http.ServeFile(w, r, filepath.Join(pages, "guide.test", "tokens", "new.html"))
		},
	})
	s.waitStep(2, guide.ButtonFill)
	waitFor(t, "the form to finish loading before termination", func() bool {
		return s.eval(`return document.readyState`) == "complete"
	})
	if result := <-terminateGuidePage(s.win); result == "WebKit test selector unavailable" {
		t.Skipf("cannot terminate the fixture view's content process: %s", result)
	} else if result != "terminated" {
		t.Fatalf("content process termination: %s", result)
	}
	waitFor(t, "WebKit to request the page again", func() bool { return requests.Load() == 2 })
	s.waitStep(2, guide.ButtonFill)
}

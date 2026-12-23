//go:build studio

package webkit

import (
	"encoding/base64"
	"net/http"
)

type Recorder = recorder

type TestStudio struct {
	id      uintptr
	network *testNetwork
}

func OpenStudioForTest(s Studio, t testingT) *TestStudio {
	return openStudioOnNetwork(s, t, newTestNetwork(t))
}

func OpenStudioWithResponse(s Studio, t testingT, respond func(http.ResponseWriter, *http.Request) bool) *TestStudio {
	return openStudioOnNetwork(s, t, newTestNetworkWithResponse(t, respond))
}

func openStudioOnNetwork(s Studio, t testingT, n *testNetwork) *TestStudio {
	w := &TestStudio{openTestStudio(s, n.proxyPort), n}
	t.Cleanup(func() { <-testStudioAction(w.id, "dispose") })
	return w
}

func (w *TestStudio) Open(g StudioGuide, r *recorder) *GuideWindow {
	n := w.network
	g.hidden, g.anchor, g.proxy, g.observe = true, n.certificate, n.proxyPort, r.observe
	return openTestStudioGuide(w.id, g)
}

func EvalStrip(w *GuideWindow, js string) string { return <-evalStrip(w, js) }

func (w *TestStudio) Left(js string) string  { return <-evalStudioLeft(w.id, js) }
func (w *TestStudio) Right() string          { return <-testStudioAction(w.id, "right") }
func (w *TestStudio) Appearance(mode string) { <-testStudioAction(w.id, mode) }
func (w *TestStudio) Focus() string          { return <-testStudioAction(w.id, "focus") }
func (w *TestStudio) CommandW() string       { return <-testStudioAction(w.id, "command-w") }
func (w *TestStudio) Snapshot() ([]byte, error) {
	return base64.StdEncoding.DecodeString(<-testStudioAction(w.id, "snapshot"))
}

func (w *TestStudio) NativeSnapshot() ([]byte, error) {
	return base64.StdEncoding.DecodeString(<-testStudioAction(w.id, "snapshot-native"))
}

func PressStripForTest(w *GuideWindow) { w.apply(w.host.Press()) }

func ReadGuideForTest(w *GuideWindow) {
	if read := w.host.Tick(); read.Call != nil {
		w.apply(read)
	}
}

func (r *recorder) Calls() []string { return r.all("call") }

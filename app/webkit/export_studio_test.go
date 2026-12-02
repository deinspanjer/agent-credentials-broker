//go:build studio

package webkit

type Recorder = recorder

func OpenPanelForTest(g Guide, p Panel, t testingT, r *recorder) *GuideWindow {
	n := newTestNetwork(t)
	g.hidden, g.anchor, g.proxy, g.observe = true, n.certificate, n.proxyPort, r.observe
	return OpenGuideWithPanel(g, p)
}

func EvalStrip(w *GuideWindow, js string) string { return <-evalStrip(w, js) }

func EvalPanel(w *GuideWindow, js string) string { return <-evalPanel(w, js) }

func PressStripForTest(w *GuideWindow) { w.apply(w.host.Press()) }

func (r *recorder) Calls() []string { return r.all("call") }

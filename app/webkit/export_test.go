package webkit

// OpenForTest opens a guide on the test network, hidden, with a recorder.
// It lets the external test package open a window that the configuration
// app describes.
func OpenForTest(g Guide, n *testNetwork, r *recorder) *GuideWindow {
	g.hidden, g.anchor, g.proxy, g.observe = true, n.certificate, n.proxyPort, r.observe
	return OpenGuide(g)
}

func NewTestNetwork(t testingT) *testNetwork { return newTestNetwork(t, nil) }

func NewRecorder() *recorder { return &recorder{} }

func (r *recorder) CallBodies() []string { return r.bodies() }

func PageConfiguration(w *GuideWindow) string { return <-pageConfiguration(w) }

func EvalPage(w *GuideWindow, js string) string { return <-evalPage(w, js) }

func WaitFor(t testingT, what string, ok func() bool) { waitFor(t, what, ok) }

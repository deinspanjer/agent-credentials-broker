//go:build !studio

package guide

type studioMode struct{}

func (*Host) noteRead(readDiscard) {}

func (*Host) studioOpenAddress() (string, bool)  { return "", false }
func (*Host) studioExpected() (int, bool)        { return -1, false }
func (*Host) clearStudioStepRepair()             {}
func (*Host) studioOffersStepRepair(string) bool { return false }

func (*Host) studioEmptyStrip() (Strip, bool) { return Strip{}, false }

func (*Host) studioRelayStrip(s Strip, _ int) Strip { return s }

func (*Host) studioRepairsFill(*FillStop) bool { return false }

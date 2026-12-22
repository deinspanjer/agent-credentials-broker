//go:build !studio

package guide

type studioMode struct{}

func (*Host) noteRead(readDiscard) {}
func (*Host) noteNavigation()      {}

func (*Host) studioOpenAddress() (string, bool) { return "", false }

func (*Host) studioEmptyStrip() (Strip, bool) { return Strip{}, false }

func (*Host) studioRelayStrip(s Strip, _ int) Strip { return s }

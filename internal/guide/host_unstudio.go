//go:build !studio

package guide

func (*Host) studioOpenAddress() (string, bool) { return "", false }

func (*Host) studioEmptyStrip() (Strip, bool) { return Strip{}, false }

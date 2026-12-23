//go:build !studio

package studio

import "github.com/deinspanjer/agent-credentials-broker/internal/guide"

type pageView struct{}
type pageWatchState struct{}

func (*workWindow) setPageValues(guide.Values)     {}
func (*workWindow) pageAt(string, uint64) pageView { return pageView{} }

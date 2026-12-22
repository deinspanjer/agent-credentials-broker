//go:build !studio

package studio

import "github.com/deinspanjer/agent-credentials-broker/internal/guide"

type pageView struct{}
type pageWatchState struct{}

func (*pageView) namePage(string, string, *pageTools) {}
func (*workWindow) setPageValues(guide.Values)        {}
func (*workWindow) pageAt(string) pageView            { return pageView{} }

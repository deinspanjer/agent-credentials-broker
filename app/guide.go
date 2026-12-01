package app

import (
	"github.com/deinspanjer/agent-credentials-broker/app/webkit"
	"github.com/deinspanjer/agent-credentials-broker/internal/guide"
)

// GuideWindow describes the configuration app's guide window for a recipe:
// it injects the page script and nothing else.
func GuideWindow(recipe *guide.Recipe, values guide.Values, onClose func(guide.Outcome)) webkit.Guide {
	return webkit.Guide{
		Recipe:  recipe,
		Values:  values,
		Scripts: []string{guide.PageScript()},
		OnClose: onClose,
	}
}

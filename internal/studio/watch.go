//go:build studio

package studio

import (
	"bytes"
	"errors"
	"os"
	"time"
)

func guideReadProblem(err error) string {
	if errors.Is(err, os.ErrNotExist) {
		return "gone"
	}
	if err != nil {
		return "unreadable"
	}
	return ""
}

func (s library) watchGuide(stop <-chan struct{}, current *workWindow, name, site string, previous []byte, initialError error, previousBase *recipeBase) {
	previousProblem := guideReadProblem(initialError)
	for {
		select {
		case <-stop:
			return
		default:
		}
		select {
		case <-stop:
			return
		case <-s.windows.after(500 * time.Millisecond):
		}
		s.windows.mu.Lock()
		active := s.windows.current() == current && !current.closeRequested
		s.windows.mu.Unlock()
		if !active {
			return
		}
		data, err := s.readOpenGuide(name)
		problem := guideReadProblem(err)
		// The watch must remain cancellable while a page action finishes.
		if !s.tools.mu.TryLock() {
			continue
		}
		base := current.base
		if base == previousBase && problem == previousProblem && bytes.Equal(data, previous) {
			s.tools.mu.Unlock()
			continue
		}
		var notice *baseView
		var change *fileChange
		var work Work
		var outline *outline
		if base != nil {
			notice = compareBase(base, data, err)
		} else {
			change, work, outline = guideChange(name, site, problem, data)
		}
		s.windows.mu.Lock()
		if s.windows.current() != current || current.closeRequested {
			s.windows.mu.Unlock()
			s.tools.mu.Unlock()
			return
		}
		previous, previousProblem, previousBase = data, problem, base
		if base != nil {
			current.view.Base = notice
			s.windows.mu.Unlock()
			s.tools.mu.Unlock()
			current.window.PanelChanged()
			continue
		}
		current.view.FileChange = change
		if change.Applied {
			current.recipe = work.Recipe
			current.setPageValues(work.Values)
			current.view.outline = outline
			current.view.Failures = work.failures
			current.view.Runs = len(work.Recipe.Steps) != 0
		}
		s.windows.mu.Unlock()
		if change.Applied {
			current.window.Reload(work.Recipe, work.Values)
		}
		s.tools.mu.Unlock()
		current.window.PanelChanged()
	}
}

func guideChange(name, site, problem string, data []byte) (*fileChange, Work, *outline) {
	change := &fileChange{}
	switch problem {
	case "gone":
		change.Gone = true
	case "unreadable":
		change.Failures = []workFailure{{Owner: "The recipe", Text: "The studio could not read the file as a regular file."}}
	default:
		file, ok := parseRecipeFile(data)
		if !ok {
			for _, failure := range file.failures {
				change.Failures = append(change.Failures, workFailure{
					Owner: "The recipe", Place: failurePlace(problemPath(failure.Path)), Text: failure.Text,
				})
			}
		} else if file.recipe.Name != name || file.site != site {
			change.Failures = []workFailure{{Owner: "The recipe", Text: "The file names another guide or site."}}
		} else {
			work, outline := file.work("guide", name)
			change.Applied = true
			return change, work, outline
		}
	}
	return change, Work{}, nil
}

func (s library) readOpenGuide(name string) ([]byte, error) {
	dir, err := openCatalog(s.clone, "guides")
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	return readRegular(dir, name+".json")
}

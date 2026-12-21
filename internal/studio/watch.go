//go:build studio

package studio

import (
	"bytes"
	"errors"
	"os"
	"time"
)

func (s library) watchGuide(stop <-chan struct{}, current *workWindow, name, site string, previous []byte) {
	var previousProblem string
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
		var problem string
		switch {
		case errors.Is(err, os.ErrNotExist):
			problem = "gone"
		case err != nil:
			problem = "unreadable"
		}
		if problem == previousProblem && bytes.Equal(data, previous) {
			continue
		}
		var work Work
		var outline *outline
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
				work, outline = file.work("guide", name)
				change.Applied = true
			}
		}

		// Read this change again on the next poll if a capture has the tools.
		// The watch must remain cancellable while the capture finishes.
		if !s.tools.mu.TryLock() {
			continue
		}
		s.windows.mu.Lock()
		if s.windows.current() != current || current.closeRequested {
			s.windows.mu.Unlock()
			s.tools.mu.Unlock()
			return
		}
		previous, previousProblem = data, problem
		current.view.FileChange = change
		if change.Applied {
			current.recipe = work.Recipe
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

func (s library) readOpenGuide(name string) ([]byte, error) {
	dir, err := openCatalog(s.clone, "guides")
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	return readRegular(dir, name+".json")
}

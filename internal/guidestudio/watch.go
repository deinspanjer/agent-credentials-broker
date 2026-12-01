package guidestudio

import (
	"bytes"
	"os"
	"sync"
	"time"
)

// Watcher reads one file at an interval and reports each content it has
// not seen. Reading the whole file, rather than its time, catches an
// editor's save and a branch switch alike; recipes are small.
type Watcher struct {
	mu   sync.Mutex
	last []byte
	stop chan struct{}
	done chan struct{}
}

// Watch starts watching path. last is the content already applied.
// changed runs on the watcher's goroutine.
func Watch(path string, last []byte, every time.Duration, changed func(data []byte)) *Watcher {
	w := &Watcher{last: bytes.Clone(last), stop: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(w.done)
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		for {
			select {
			case <-w.stop:
				return
			case <-ticker.C:
			}
			data, err := os.ReadFile(path)
			if err != nil {
				continue // A save in progress, or a branch without the file.
			}
			w.mu.Lock()
			seen := bytes.Equal(data, w.last)
			w.last = data
			w.mu.Unlock()
			if !seen {
				changed(data)
			}
		}
	}()
	return w
}

// Seen records content that the studio itself writes, so that it is not
// reported as a change.
func (w *Watcher) Seen(data []byte) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.last = bytes.Clone(data)
}

// Stop ends the watch and waits for its goroutine.
func (w *Watcher) Stop() {
	close(w.stop)
	<-w.done
}

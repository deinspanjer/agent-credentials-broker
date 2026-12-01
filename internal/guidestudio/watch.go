package guidestudio

import (
	"bytes"
	"os"
	"sync"
	"time"
)

// Watcher reads one file at an interval and reports each content it has
// not seen. Reading the whole file, rather than its time, catches an
// editor's save and a branch switch alike; recipes are small. The studio's
// own writes go through Write, so that a poll never reads the file half
// way through one and a write never replaces a change that the watcher
// has not reported.
type Watcher struct {
	path string
	// io serializes a poll, with its report, and a write.
	io   sync.Mutex
	last []byte
	stop chan struct{}
	done chan struct{}
}

// Watch starts watching path. last is the content already applied, nil
// for a file that does not exist yet. changed runs on the watcher's
// goroutine.
func Watch(path string, last []byte, every time.Duration, changed func(data []byte)) *Watcher {
	w := &Watcher{path: path, last: bytes.Clone(last), stop: make(chan struct{}), done: make(chan struct{})}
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
			w.io.Lock()
			if data, ok := w.unseen(); ok {
				changed(data)
			}
			w.io.Unlock()
		}
	}()
	return w
}

// unseen reads the file and returns its content when it differs from the
// content last seen, which it then records. A missing file, or one that
// is being saved, has no change. The caller holds w.io.
func (w *Watcher) unseen() ([]byte, bool) {
	data, err := os.ReadFile(w.path)
	if err != nil || w.last != nil && bytes.Equal(data, w.last) {
		return nil, false
	}
	w.last = data
	return data, true
}

// Write runs write, which replaces the file, unless the file changed
// since the watcher last saw it: then it returns the new content, which
// the caller must apply, and writes nothing. After write, the file as it
// is counts as seen.
func (w *Watcher) Write(write func() error) ([]byte, error) {
	w.io.Lock()
	defer w.io.Unlock()
	if data, ok := w.unseen(); ok {
		return data, nil
	}
	err := write()
	if data, readErr := os.ReadFile(w.path); readErr == nil {
		w.last = data
	}
	return nil, err
}

// Stop ends the watch and waits for its goroutine.
func (w *Watcher) Stop() {
	close(w.stop)
	<-w.done
}

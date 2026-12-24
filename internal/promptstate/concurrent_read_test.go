package promptstate

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// Several gg processes read this file while one writes it. Windows refuses
// the two at once, and a read that fails counts as an empty file: the next
// write would then drop everything the file held.
func TestWritesSurviveReaders(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "prompts.toml")
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for r := NewFileStore(path); ; time.Sleep(time.Millisecond) {
				select {
				case <-stop:
					return
				default:
					r.SuppressedPrompts()
				}
			}
		})
	}
	s := NewFileStore(path)
	const n = 200
	failed := 0
	for i := range n {
		if err := s.SuppressPrompt(fmt.Sprintf("p%d", i)); err != nil {
			failed++
		}
	}
	close(stop)
	wg.Wait()
	if got := len(s.SuppressedPrompts()); failed > 0 || got != n {
		t.Errorf("%d of %d writes failed, %d entries kept", failed, n, got)
	}
}

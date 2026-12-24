package agenthist

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/homeend/gigagit/internal/clock"
)

// The window polls the list while an agent's hook writes it. Windows refuses
// to replace a file another handle has open: the write must wait it out, or
// the conversation is lost without a word.
func TestWritesSurviveReaders(t *testing.T) {
	t.Parallel()
	s := NewFileStore(t.TempDir())
	if err := s.PutLaunch(Launch{ID: "l", Agent: "claude", Started: clock.Now()}); err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				if _, _, err := s.Load(); err != nil {
					t.Error("read:", err)
					return
				}
				time.Sleep(time.Millisecond)
			}
		})
	}
	failed := 0
	for i := range 200 {
		if err := s.Apply("l", Event{Conv: fmt.Sprintf("00000000-0000-4000-8000-%012d", i%3), Prompt: "p", At: clock.Now()}); err != nil {
			if failed++; failed == 1 {
				t.Error("write:", err)
			}
		}
	}
	close(stop)
	wg.Wait()
	if failed > 0 {
		t.Errorf("%d of 200 writes lost", failed)
	}
}

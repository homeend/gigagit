package diagram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"time"
)

// The child drawer: `gg __mermaid` (cmd/gg routes it here). It reads one
// request on stdin, draws, writes one answer on stdout, and ends itself the
// moment it uses too much memory or time — the only way to stop a library
// call that cannot be cancelled.

const (
	mermaidChildHeap  = 512 << 20 // the child's heap, past which it exits
	mermaidChildStack = 64 << 20  // a runaway recursion crashes early
	exitTooMuchMemory = 3
	exitTooSlow       = 4
)

type mermaidAsk struct {
	Width int    `json:"width"`
	Src   string `json:"src"`
}

type mermaidAnswer struct {
	Lines  []string `json:"lines,omitempty"`
	Reason Reason   `json:"reason"`
	Detail string   `json:"detail,omitempty"`
}

// MermaidChild is the child drawer's whole life; its result is the exit
// code.
func MermaidChild(in io.Reader, out io.Writer) int {
	debug.SetMaxStack(mermaidChildStack)
	go func() {
		var ms runtime.MemStats
		for {
			time.Sleep(20 * time.Millisecond)
			runtime.ReadMemStats(&ms)
			if ms.HeapAlloc > mermaidChildHeap {
				os.Exit(exitTooMuchMemory)
			}
		}
	}()
	time.AfterFunc(mermaidLimit, func() { os.Exit(exitTooSlow) })
	var ask mermaidAsk
	if err := json.NewDecoder(io.LimitReader(in, 4*MaxMermaid+1024)).Decode(&ask); err != nil || len(ask.Src) > MaxMermaid {
		return 2
	}
	d := renderMermaid(ask.Src, Options{Width: ask.Width})
	if err := json.NewEncoder(out).Encode(mermaidAnswer{Lines: d.Lines, Reason: d.Reason, Detail: d.Detail}); err != nil {
		return 2
	}
	return 0
}

func drawMermaidChild(ctx context.Context, src string, o Options) Drawn {
	c, cancel := context.WithTimeout(ctx, mermaidLimit+2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(c, mermaidChild[0], mermaidChild[1:]...)
	ask, _ := json.Marshal(mermaidAsk{Width: o.Width, Src: src})
	cmd.Stdin = bytes.NewReader(ask)
	var out capped
	out.max = 4 << 20
	cmd.Stdout = &out
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return Drawn{Reason: TimedOut, transient: true}
	case c.Err() != nil:
		return Drawn{Reason: TimedOut}
	case errors.As(err, &exit) && exit.ExitCode() == exitTooMuchMemory:
		return Drawn{Reason: TooLarge}
	case errors.As(err, &exit) && exit.ExitCode() == exitTooSlow:
		return Drawn{Reason: TimedOut}
	case err != nil:
		return Drawn{Reason: Failed, Detail: "the drawer crashed on this diagram"}
	case out.over:
		return Drawn{Reason: TooLarge}
	}
	var ans mermaidAnswer
	if err := json.Unmarshal(out.buf.Bytes(), &ans); err != nil {
		return Drawn{Reason: Failed, Detail: "the drawer crashed on this diagram"}
	}
	d := Drawn{Lines: ans.Lines, Reason: ans.Reason, Detail: firstLine(ans.Detail)}
	if d.Reason == Drew {
		// The child is gg, but its answer is still checked like any tool's.
		return textDrawing(joinLines(d.Lines))
	}
	if d.Reason < Drew || d.Reason > SequenceOnly {
		return Drawn{Reason: Failed}
	}
	d.Lines = nil
	return d
}

func joinLines(lines []string) string {
	var b bytes.Buffer
	for i, l := range lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(l)
	}
	return b.String()
}

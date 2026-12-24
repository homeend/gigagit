package agentsession

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/vt"
	"github.com/charmbracelet/x/xpty"

	"github.com/homeend/gigagit/internal/progresume"
	"github.com/homeend/gigagit/internal/progstatus"
)

// Session is one running (or exited) program in a PTY.
type Session struct {
	mu   sync.Mutex
	info Info
	pty  xpty.Pty
	emu  *vt.SafeEmulator
	cmd  *exec.Cmd

	// ioMu serialises every emulator mutation (Write, keys, paste, resize)
	// with closeIO, so nothing feeds the emulator after its pipe is closed,
	// and with snapshot reads: SafeEmulator locks each call, but CellAt
	// returns a live cell pointer and Width/Render are separate calls.
	ioMu   sync.Mutex
	closed bool

	bc           Broadcaster
	done         chan struct{}
	outDone      chan struct{} // closed when pumpOut has drained the PTY
	closeOnce    sync.Once
	cursorHidden atomic.Bool   // DECTCEM state, fed by the emulator callback
	mouseModes   atomic.Uint32 // a bit per mouse-tracking DEC mode the child set (mouseModeBit)

	taps    map[chan []byte]struct{} // raw-output subscribers (tap.go), under mu
	trace   *os.File                 // raw-output recording (StartSpec.TracePath); written by pumpOut only
	traceEv *os.File                 // <trace>.events: "offset cols rows" at start and every resize (under ioMu)
	traced  atomic.Int64             // bytes written to trace so far
	lastOut stamp                    // pumpOut's latest read
	lastIn  stamp                    // the latest input (SendKey/SendText/Paste)
	osc     oscFilter                // pumpOut-only: keeps UTF-8 in OSC payloads away from x/ansi's C1 parsing
	sigMu   sync.Mutex
	sig     Signals            // the title/progress osc recorded; under sigMu
	status  progstatus.Records // what the program reported, sig.Status is its copy; under sigMu
	clip    Clip               // the last OSC 52 write; under sigMu
	token   string             // signs the child's resume reports (progresume.TokenEnv)
	job     uintptr            // Windows job object handle; 0 elsewhere
}

func start(id ID, spec StartSpec) (*Session, error) {
	if len(spec.Argv) == 0 {
		return nil, errors.New("agentsession: empty argv")
	}
	bin, err := exec.LookPath(spec.Argv[0])
	if err != nil {
		return nil, err
	}
	cols, rows := max(spec.Cols, 20), max(spec.Rows, 5)
	p, err := xpty.NewPty(cols, rows)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(bin, spec.Argv[1:]...)
	cmd.Dir = spec.Dir
	if spec.Cwd != "" {
		cmd.Dir = spec.Cwd
	}
	token := rand.Text()
	cmd.Env = append(statusEnv(append(childEnv(os.Environ()), spec.Env...)), "GG_SESSION_ID="+ProcTag()+"/"+string(id), "TERM=xterm-256color",
		progresume.TokenEnv+"="+token)
	var trace, traceEv *os.File
	if spec.TracePath != "" {
		if trace, err = os.Create(spec.TracePath); err != nil {
			_ = p.Close()
			return nil, err
		}
		if traceEv, err = os.Create(spec.TracePath + ".events"); err != nil {
			_ = trace.Close()
			_ = p.Close()
			return nil, err
		}
		fmt.Fprintf(traceEv, "0 %d %d\n", cols, rows)
	}
	prepareCmd(cmd, spec.CmdLine)
	if err := p.Start(cmd); err != nil {
		_ = p.Close()
		if trace != nil {
			_ = trace.Close()
			_ = traceEv.Close()
		}
		return nil, err
	}
	if up, ok := p.(*xpty.UnixPty); ok {
		_ = up.Slave().Close() // the child holds its own copy; ours would keep the master from ever reporting end-of-stream
	}
	emu := vt.NewSafeEmulator(cols, rows)
	emu.SetScrollbackSize(ScrollbackLines)
	now := time.Now()
	s := &Session{
		info: Info{ID: id, Label: spec.Label, Name: spec.Name, AgentID: spec.AgentID, Repo: spec.Repo, Dir: spec.Dir,
			Started: now, LastUsed: now, Terminal: spec.Terminal, State: Running},
		pty: p, emu: emu, cmd: cmd, trace: trace, traceEv: traceEv,
		done:    make(chan struct{}),
		outDone: make(chan struct{}),
		sig:     Signals{Progress: -1},
		token:   token,
	}
	// Callbacks run inside emu.Write under the emulator's lock: store only.
	emu.SetCallbacks(vt.Callbacks{
		CursorVisibility: func(v bool) { s.cursorHidden.Store(!v) },
		EnableMode:       func(m ansi.Mode) { s.setMouseMode(m, true) },
		DisableMode:      func(m ansi.Mode) { s.setMouseMode(m, false) },
	})
	// "Do you read status reports?" (OSC 7501 ; ?). Answered by the emulator,
	// which also answers the device query a program sends right after it: the
	// order it waits for is the order of its questions.
	emu.RegisterOscHandler(7501, func(data []byte) bool {
		if string(data) == "7501;"+progstatus.Query {
			_, _ = io.WriteString(emu.InputPipe(), progstatus.Reply)
		}
		return true
	})
	attachJob(s)
	go s.pumpOut()
	go s.pumpIn()
	go s.wait()
	return s, nil
}

// mouseModeBit maps the mouse-tracking DEC modes to a bit each; any set bit
// means the child reads mouse reports.
func mouseModeBit(m ansi.Mode) uint32 {
	switch m {
	case ansi.ModeMouseX10:
		return 1
	case ansi.ModeMouseNormal:
		return 2
	case ansi.ModeMouseHighlight:
		return 4
	case ansi.ModeMouseButtonEvent:
		return 8
	case ansi.ModeMouseAnyEvent:
		return 16
	}
	return 0
}

func (s *Session) setMouseMode(m ansi.Mode, on bool) {
	bit := mouseModeBit(m)
	if bit == 0 {
		return
	}
	for {
		old := s.mouseModes.Load()
		next := old &^ bit
		if on {
			next = old | bit
		}
		if s.mouseModes.CompareAndSwap(old, next) {
			return
		}
	}
}

// childEnv drops the variables that describe gg's own host terminal rather
// than the console the child runs in: an agent seeing TMUX assumes it is a
// tmux pane (Claude prints tmux scroll hints), and under any multiplexer
// (TMUX, STY, ZELLIJ*) Claude freezes its title at "✳", the working signal
// the state watcher reads. TERM is set explicitly. A gg started inside a gg
// console must not hand ITS agent-channel identity (GG_SESSION_ID,
// GG_MCP_URL, GG_SESSION_TOKEN, GG_PARENT_SESSION) on, nor a GG_SESSION_TO
// an IDE terminal exported: an agent gg starts steers the gg that hosts it.
// The host's resume token is the host's: the child gets gg's own.
func childEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		switch {
		case k == "TMUX", k == "TMUX_PANE", k == "STY", k == "TERM",
			k == "GG_SESSION_ID", k == "GG_MCP_URL", k == "GG_SESSION_TOKEN", k == "GG_PARENT_SESSION", k == "GG_SESSION_TO", k == "GG_LAUNCH_ID",
			k == progresume.TokenEnv,
			strings.HasPrefix(k, "ZELLIJ"):
			continue
		}
		out = append(out, kv)
	}
	return out
}

// statusEnv switches status reports (OSC 7501) on in the agents that have a
// switch for it, unless the user set it. The others wait for gg's answer to
// their question, which the Windows console host can keep from them.
func statusEnv(env []string) []string {
	for _, kv := range []string{"PI_PROGRAM_STATUS=1", "AGY_CLI_OSC7501=on"} {
		k, _, _ := strings.Cut(kv, "=")
		if !slices.ContainsFunc(env, func(have string) bool { return strings.HasPrefix(have, k+"=") }) {
			env = append(env, kv)
		}
	}
	return env
}

// pumpOut copies the child's output into the emulator. Linux reports EIO on
// the master once every slave fd is closed: that is end-of-stream, not a
// failure — any read error ends the pump.
func (s *Session) pumpOut() {
	defer close(s.outDone)
	if s.trace != nil {
		defer s.trace.Close()
		defer s.traceEv.Close()
	}
	buf := make([]byte, 32*1024)
	for {
		n, err := s.pty.Read(buf)
		if n > 0 {
			if s.trace != nil {
				_, _ = s.trace.Write(buf[:n])
				s.traced.Add(int64(n))
			}
			s.lastOut.mark()
			s.withEmu(func() { _, _ = s.emu.Write(s.osc.filter(buf[:n])) })
			if s.osc.changed {
				s.osc.changed = false
				s.sigMu.Lock()
				s.sig.Title = s.osc.title
				if s.osc.hasProgress {
					s.sig.Progress = s.osc.progress
				}
				s.sigMu.Unlock()
			}
			if len(s.osc.reports) > 0 {
				s.applyStatus(s.osc.reports)
				s.osc.reports = s.osc.reports[:0]
			}
			if len(s.osc.resumes) > 0 {
				s.applyResume(s.osc.resumes)
				s.osc.resumes = s.osc.resumes[:0]
			}
			if s.osc.clipChanged {
				s.osc.clipChanged = false
				s.sigMu.Lock()
				s.clip = Clip{Text: s.osc.clip, Seq: s.osc.clipSeq, Over: s.osc.clipOver}
				s.sigMu.Unlock()
			}
			s.feedTaps(buf[:n])
			s.signal()
		}
		if err != nil {
			return
		}
	}
}

// pumpIn drains what the emulator emits (query replies, encoded keys,
// bracketed pastes) into a queue that a separate writer feeds to the child.
// The emulator's output is a synchronous io.Pipe written UNDER the
// emulator's lock (inside Write for replies, inside SendKey for keys), so
// this reader must never stall: a child that stops reading its stdin would
// otherwise block pumpOut (Write holds the lock) and the caller of SendKey.
// After a PTY write error the writer keeps draining and discarding until
// the emulator is closed. Ends at emulator Close (Read → EOF).
func (s *Session) pumpIn() {
	q := make(chan []byte, 1024)
	go func() {
		dead := false
		for p := range q {
			if !dead {
				if _, err := s.pty.Write(p); err != nil {
					dead = true
				}
			}
		}
	}()
	defer close(q)
	buf := make([]byte, 4096)
	for {
		n, err := s.emu.Read(buf)
		if n > 0 {
			q <- append([]byte(nil), buf[:n]...)
		}
		if err != nil {
			return
		}
	}
}

// markKilled notes that gg ends the session, before it does.
func (s *Session) markKilled() { s.mu.Lock(); s.info.Killed = true; s.mu.Unlock() }

func (s *Session) wait() {
	err := xpty.WaitProcess(context.Background(), s.cmd)
	code := 0
	var ee *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &ee):
		code = ee.ExitCode() // -1 when killed by a signal
	default:
		code = -1
	}
	// Let the child's last output reach the screen before closing. ConPTY
	// never ends the stream on its own (xpty holds the pipe's write end until
	// Close), and a grandchild holding a PTY open would keep it readable, so
	// the drain ends once output goes quiet, and is bounded.
	drainOutput(s.outDone, s.lastOut.get, drainQuiet, 2*time.Second)
	s.mu.Lock()
	s.info.State, s.info.ExitCode = Exited, code
	s.mu.Unlock()
	s.closeIO()
	s.signal()
	close(s.done)
}

// drainQuiet is how long the output must stay silent after the exit before
// the drain gives up waiting for end-of-stream.
const drainQuiet = 150 * time.Millisecond

// drainOutput returns at end-of-stream, once no output has arrived for quiet
// (counted from the call at the earliest), or after bound.
func drainOutput(eof <-chan struct{}, last func() time.Time, quiet, bound time.Duration) {
	began := time.Now()
	deadline := time.NewTimer(bound)
	defer deadline.Stop()
	tick := time.NewTicker(quiet / 5)
	defer tick.Stop()
	for {
		select {
		case <-eof:
			return
		case <-deadline.C:
			return
		case now := <-tick.C:
			since := began
			if t := last(); t.After(since) {
				since = t
			}
			if now.Sub(since) >= quiet {
				return
			}
		}
	}
}

func (s *Session) closeIO() {
	s.closeOnce.Do(func() {
		s.ioMu.Lock()
		s.closed = true
		// End pumpIn by closing the emulator's output pipe rather than calling
		// Emulator.Close: Close writes a flag that the (unlockable, blocked)
		// Read in pumpIn reads unsynchronised. Closing the writer makes that
		// Read return EOF with no shared-field write.
		if pw, ok := s.emu.InputPipe().(*io.PipeWriter); ok {
			_ = pw.CloseWithError(io.EOF)
		}
		s.ioMu.Unlock()
		_ = s.pty.Close()
	})
}

// withEmu runs f against the emulator unless the session has been closed.
func (s *Session) withEmu(f func()) {
	s.ioMu.Lock()
	defer s.ioMu.Unlock()
	if !s.closed {
		f()
	}
}

// signal marks the screen dirty without ever blocking the pump.
func (s *Session) signal() { s.bc.Signal() }

// Subscribe wakes the returned channel when the screen (or state) changed
// since the last receive; bursts coalesce per subscriber. cancel drops the
// subscription — a viewer holds one for as long as it shows the session.
func (s *Session) Subscribe() (<-chan struct{}, func()) { return s.bc.Subscribe() }

// SubscriberCount reports the live screen subscriptions (a test hook for the
// viewers' cancel discipline).
func (s *Session) SubscriberCount() int { return s.bc.count() }

// PID is the program's process id.
func (s *Session) PID() int { return s.cmd.Process.Pid }

// Info returns a snapshot of the session's metadata.
func (s *Session) Info() Info { s.mu.Lock(); defer s.mu.Unlock(); return s.info }

// LastOutput is when the child last printed anything; the zero time before
// its first chunk. The stall clock of the session-state watcher.
func (s *Session) LastOutput() time.Time { return s.lastOut.get() }

// Signals is the agent's last title and progress report.
func (s *Session) Signals() Signals {
	s.sigMu.Lock()
	defer s.sigMu.Unlock()
	return s.sig
}

// applyResume keeps the last resume command that is signed with this
// session's token, and whether it was taken back since. A report older than
// what is known changes nothing.
func (s *Session) applyResume(reports []string) {
	s.sigMu.Lock()
	defer s.sigMu.Unlock()
	for _, r := range reports {
		c, ok := progresume.Parse(r, s.token)
		switch {
		case !ok || c.Time < max(s.sig.Resume.Time, s.sig.ResumeGone.Time):
		case len(c.Argv) > 0:
			s.sig.Resume, s.sig.ResumeGone = c, progresume.Command{}
		default:
			s.sig.ResumeGone = c
		}
	}
}

// applyStatus folds status reports in, in order; nil = every record goes.
func (s *Session) applyStatus(reports []*progstatus.Report) {
	s.sigMu.Lock()
	defer s.sigMu.Unlock()
	for _, r := range reports {
		if r == nil {
			s.status.Reset()
		} else {
			s.status.Apply(*r)
		}
	}
	s.sig.Status = s.status.Set()
}

// DropStatus forgets what the program reported: it is gone and never took
// its report back.
func (s *Session) DropStatus() { s.applyStatus([]*progstatus.Report{nil}); s.signal() }

// Clipboard is the child's last OSC 52 clipboard write.
func (s *Session) Clipboard() Clip {
	s.sigMu.Lock()
	defer s.sigMu.Unlock()
	return s.clip
}

// LastInput is when anyone last typed into the child (SendKey, SendText,
// Paste — a parent's agent_send and a human's console alike); the zero
// time before the first input. Touch is not input.
func (s *Session) LastInput() time.Time { return s.lastIn.get() }

// stamp is an atomic point in time that keeps the monotonic clock reading
// (time.Unix(0, n) would drop it): readers compare it with times taken by
// time.Now, and a wall-clock step must not reorder them. It holds the
// nanoseconds since the package's base, plus one — zero means never.
type stamp struct{ n atomic.Int64 }

// stampBase: one monotonic origin for every stamp of the process.
var stampBase = time.Now()

func (t *stamp) mark() { t.n.Store(int64(time.Since(stampBase)) + 1) }

func (t *stamp) get() time.Time {
	n := t.n.Load()
	if n == 0 {
		return time.Time{}
	}
	return stampBase.Add(time.Duration(n - 1))
}

// Done is closed once the exit has been recorded.
func (s *Session) Done() <-chan struct{} { return s.done }

// screenText is the visible grid as plain text, one line per row.
func (s *Session) screenText() string {
	s.ioMu.Lock() // CellAt hands out a live cell pointer: read it with writes excluded
	defer s.ioMu.Unlock()
	var b strings.Builder
	w, h := s.emu.Width(), s.emu.Height()
	for y := range h {
		for x := range w {
			if c := s.emu.CellAt(x, y); c != nil && c.Content != "" {
				b.WriteString(c.Content)
			} else {
				b.WriteByte(' ')
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

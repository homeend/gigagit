package termprocs

import (
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
)

// inPTY runs an sh script as the leader of its own terminal.
func inPTY(t *testing.T, dir, script string) int {
	t.Helper()
	cmd := exec.Command("/bin/sh", "-c", script)
	cmd.Dir = dir
	f, err := pty.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		f.Close()
		_ = cmd.Wait()
	})
	return cmd.Process.Pid
}

func find(ps []Proc, args ...string) *Proc {
	for i := range ps {
		if slices.Equal(ps[i].Args, args) {
			return &ps[i]
		}
	}
	return nil
}

func waitFor(t *testing.T, root int, args ...string) ([]Proc, *Proc) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		ps, err := List(root)
		if err != nil {
			t.Fatal(err)
		}
		if p := find(ps, args...); p != nil {
			return ps, p
		}
	}
	t.Fatalf("%v never ran", args)
	return nil, nil
}

func TestListSeesForegroundChild(t *testing.T) {
	t.Parallel()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := inPTY(t, dir, "sleep 30; true")
	_, p := waitFor(t, root, "sleep", "30")
	if !p.Foreground || p.Cwd != dir || p.PPID != root || p.PID == root || time.Since(p.Started).Abs() > time.Minute {
		t.Errorf("%+v", p)
	}
}

func TestListWalksDeepParentsFirst(t *testing.T) {
	t.Parallel()
	root := inPTY(t, t.TempDir(), `sh -c "sleep 31; true"; true`)
	ps, p := waitFor(t, root, "sleep", "31")
	if len(ps) != 2 || ps[1].PID != p.PID || p.PPID != ps[0].PID || ps[0].PPID != root {
		t.Errorf("%+v", ps)
	}
}

func TestBackgroundChildIsNotForeground(t *testing.T) {
	t.Parallel()
	root := inPTY(t, t.TempDir(), "set -m; sleep 32 & sleep 33; true")
	if _, p := waitFor(t, root, "sleep", "33"); !p.Foreground {
		t.Error("the foreground job")
	}
	if _, p := waitFor(t, root, "sleep", "32"); p.Foreground {
		t.Error("the background job")
	}
}

func TestOtherTerminalExcluded(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("setsid"); err != nil {
		t.Skip("no setsid")
	}
	root := inPTY(t, t.TempDir(), "setsid sleep 34 & sleep 35; true")
	time.Sleep(200 * time.Millisecond) // both had time to start
	ps, _ := waitFor(t, root, "sleep", "35")
	if find(ps, "sleep", "34") != nil {
		t.Errorf("a program that left the terminal is listed: %+v", ps)
	}
}

func TestGoneRoot(t *testing.T) {
	t.Parallel()
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	for _, pid := range []int{cmd.Process.Pid, 0, -1} {
		if ps, err := List(pid); err == nil || ps != nil {
			t.Errorf("List(%d) = %v, %v", pid, ps, err)
		}
	}
}

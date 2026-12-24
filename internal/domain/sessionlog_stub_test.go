package domain

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/homeend/gigagit/internal/agenthist"
	"github.com/homeend/gigagit/internal/agentsession"
)

// stubAgentMain is an agent without a shell script, for Windows too: it runs
// the hook its settings file names through the shell GG_TEST_STUB_AGENT
// names (cmd, bash or powershell), as the real agents do, and stays open.
func stubAgentMain() {
	var file string
	for i, a := range os.Args {
		if a == "--settings" && i+1 < len(os.Args) {
			file = os.Args[i+1]
		} else if v, ok := strings.CutPrefix(a, "--config-location="); ok {
			file = v
		}
	}
	var conf struct {
		Hooks map[string][]struct {
			Hooks []struct{ Command string }
		}
	}
	data, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(data, &conf) != nil {
		os.Exit(3)
	}
	cmd := hookShell(os.Getenv("GG_TEST_STUB_AGENT"), conf.Hooks["UserPromptSubmit"][0].Hooks[0].Command)
	cmd.Stdin = strings.NewReader(`{"session_id":"` + stubConv + `","prompt":"why is it red"}`)
	if cmd.Run() != nil {
		os.Exit(4)
	}
	time.Sleep(30 * time.Second)
	os.Exit(0)
}

// Serial: process-global session manager and state directory.
func TestStartedAgentIsRecordedOnEveryOS(t *testing.T) {
	shells := []string{"sh"}
	if runtime.GOOS == "windows" {
		shells = []string{"cmd", "bash", "powershell"} // Claude Code: Git Bash, or PowerShell where it finds none
	}
	for _, agent := range []string{"claude", "junie"} {
		for _, shell := range shells {
			t.Run(agent+" "+shell, func(t *testing.T) {
				if _, err := exec.LookPath(shell); err != nil {
					t.Skip(err)
				}
				t.Setenv("XDG_STATE_HOME", filepath.Join(t.TempDir(), "a state"))
				t.Setenv("GG_TEST_STUB_AGENT", shell)
				t.Cleanup(UseSessionManager(agentsession.NewManager()))
				t.Cleanup(func() { EndSessions(context.Background()) })
				st := agenthist.NewFileStore(sessionLogRoot(os.Getenv))
				name := agent
				if runtime.GOOS == "windows" {
					name += ".exe"
				}
				bin := filepath.Join(t.TempDir(), "a dir", name)
				copyExe(t, bin)
				dir := cleanDir(t)
				tc := sessionTool(`"` + bin + `"`)
				tc.Name = agent
				sess, _, err := Open(dir).StartAgentSession(context.Background(), tc, dir, "", 80, 20, nil, "", SpawnRecord{Record: true}, "")
				if err != nil {
					t.Fatal(err)
				}
				eventually(t, "recorded", func() bool {
					if i := sess.Info(); i.State == agentsession.Exited {
						t.Fatalf("the agent ended: exit %d\n%s", i.ExitCode, strings.Join(sess.Screen().Lines, "\n"))
					}
					_, cs, _ := st.Load()
					return len(cs) == 1 && cs[0].Key() == agent+"/"+stubConv && cs[0].Title == "why is it red"
				})
			})
		}
	}
}

func copyExe(t *testing.T, to string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}

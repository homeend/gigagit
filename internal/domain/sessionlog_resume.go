package domain

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/homeend/gigagit/internal/agenthist"
	"github.com/homeend/gigagit/internal/config"
	"github.com/homeend/gigagit/internal/exttool"
)

var (
	// ErrSessionRunning: the conversation is open in a session already.
	ErrSessionRunning = agenthist.ErrRunning
	// ErrNoResume: gg cannot build a command that reopens the conversation.
	ErrNoResume = errors.New("this session's command cannot be resumed")
)

// ResumePlan is how a listed conversation is reopened. Build it with
// PlanResume, have the user approve Approve, run it with ResumeSession.
type ResumePlan struct {
	Tool config.ToolCommand // the command that runs, the conversation's id in it
	// Approve is the command to ask about: the saved one in the asked mode,
	// without an id, so each mode is approved once per repository.
	Approve string

	agent, conv, name string
	sub               string // the folder in the worktree it is held in
	yolo              bool
}

// PlanResume builds the command that reopens a listed session in the asked
// mode, from the row alone: nothing is read, so a UI thread may ask. A session
// from Start agent uses its command as launched; a typed one the configured
// command of that agent, else the plain program. frontend is "tui" or "web":
// whose configured commands count.
func PlanResume(cfg config.Config, frontend string, row SessionLogRow, yolo bool) (ResumePlan, error) {
	return planResume(SessionCommands(cfg, frontend), row.conv, yolo)
}

func planResume(configured []config.ToolCommand, c agenthist.Conversation, yolo bool) (ResumePlan, error) {
	if c.NoResume != "" || !agenthist.ValidConvID(c.ID) {
		return ResumePlan{}, ErrNoResume
	}
	command := c.Command
	if command == "" {
		command = exttool.PlainCommand(c.Agent)
		found := false
		for _, tc := range configured {
			// The command of the asked mode, else the other one's, switched.
			if same := exttool.HasYolo(c.Agent, tc.Command) == yolo; ToolAgentID(tc) == c.Agent && (same || !found) {
				command, found = tc.Command, true
				if same {
					break
				}
			}
		}
	}
	command = exttool.SetYolo(c.Agent, command, yolo)
	if exttool.HasYolo(c.Agent, command) != yolo {
		return ResumePlan{}, ErrNoResume // a wrapper gg cannot switch: never the wrong mode
	}
	const mark = " (yolo)"
	tool := config.ToolCommand{Category: string(exttool.CatSession), Mode: string(exttool.ModeSession), Name: strings.TrimSuffix(c.Label, mark)}
	if yolo {
		tool.Name += mark
	}
	for _, tc := range configured {
		if tc.Command == command {
			tool = tc // its name and its screen rules
			break
		}
	}
	line, ok := exttool.Resume(c.Agent, command, c.ID)
	if !ok {
		return ResumePlan{}, ErrNoResume
	}
	tool.Command = line
	return ResumePlan{Tool: tool, Approve: command, agent: c.Agent, conv: c.ID, name: c.Name, sub: c.Sub, yolo: yolo}, nil
}

// ResumeSession starts plan in worktreeDir; ErrSessionRunning when the
// conversation was opened meanwhile, here or in another gg. It starts in the
// folder of the worktree the conversation is held in, when that is there.
func (s *Service) ResumeSession(ctx context.Context, plan ResumePlan, worktreeDir, cwd string, cols, rows int, env []string, mcpURL string) (*AgentSession, error) {
	if plan.sub != "" && filepath.IsLocal(filepath.FromSlash(plan.sub)) {
		in := cwd
		if in == "" {
			in = worktreeDir
		}
		in = filepath.Join(in, filepath.FromSlash(plan.sub))
		if fi, err := os.Stat(in); err == nil && fi.IsDir() {
			cwd = in
		}
	}
	sess, _, err := s.StartAgentSession(ctx, plan.Tool, worktreeDir, cwd, cols, rows, env, mcpURL,
		SpawnRecord{Name: plan.name, Record: true, resume: &plan}, "")
	return sess, err
}

// SwitchesYolo reports an agent that can be resumed in the other mode.
func SwitchesYolo(agentID string) bool { return exttool.SwitchesYolo(agentID) }

// ResumesElsewhere reports an agent that reopens a conversation in another
// folder than its own.
func ResumesElsewhere(agentID string) bool { return exttool.ResumesElsewhere(agentID) }

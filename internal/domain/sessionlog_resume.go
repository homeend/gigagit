package domain

import (
	"context"
	"errors"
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
	yolo              bool
}

// PlanResume builds the command that reopens the conversation key in the
// asked mode. A session from Start agent uses its command as launched; a
// typed one the configured command of that agent, else the plain program.
// frontend is "tui" or "web": whose configured commands count.
func PlanResume(cfg config.Config, frontend, key string, yolo bool) (ResumePlan, error) {
	store := sessionLogStore()
	if store == nil {
		return ResumePlan{}, ErrNoResume
	}
	_, convs, err := store.Load()
	if err != nil {
		return ResumePlan{}, err
	}
	for _, c := range convs {
		if c.Key() == key {
			return planResume(SessionCommands(cfg, frontend), c, yolo)
		}
	}
	return ResumePlan{}, ErrNoResume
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
	return ResumePlan{Tool: tool, Approve: command, agent: c.Agent, conv: c.ID, name: c.Name, yolo: yolo}, nil
}

// ResumeSession starts plan in worktreeDir; ErrSessionRunning when the
// conversation was opened meanwhile, here or in another gg.
func (s *Service) ResumeSession(ctx context.Context, plan ResumePlan, worktreeDir, cwd string, cols, rows int, env []string, mcpURL string) (*AgentSession, error) {
	sess, _, err := s.StartAgentSession(ctx, plan.Tool, worktreeDir, cwd, cols, rows, env, mcpURL,
		SpawnRecord{Name: plan.name, Record: true, resume: &plan}, "")
	return sess, err
}

// ResumesElsewhere reports an agent that reopens a conversation in another
// folder than its own.
func ResumesElsewhere(agentID string) bool { return exttool.ResumesElsewhere(agentID) }

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package hook

import (
	"os"
	"strings"

	"github.com/faizalv/lemongrass/internal/behavior"
	"github.com/faizalv/lemongrass/internal/guard"
)

// The gates a PreToolUse refusal can come from, as the behavior log names them.
const (
	gatePlanMode     = "plan_mode"
	gateThinker      = "thinker"
	gateCollaborator = "collaborator"
	gateDanger       = "danger"
	gateMemory       = "memory"
	gateClose        = "close"
	gateTempWrite    = "temp_write"
	gateWrapUp       = "wrap_up"
	gateUnknown      = "unknown"
)

// recordBehavior appends the event to the behavior log while it is on: a call row for every PreToolUse, a prompt row
// when the human starts a turn and a stop row when the agent ends one. A held call's replay runs the hook again for a
// call already recorded, so it records nothing. Every failure is dropped, since the log must never touch the call.
func recordBehavior(event string, payload hookEvent, projectID string, result hookResult) {
	if payload.TabID == "" || payload.SessionID == "" || os.Getenv(replayEnv) != "" {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil || !behavior.Enabled(home) {
		return
	}
	mark := behavior.Mark{Tab: payload.TabID, Session: payload.SessionID, Vendor: payload.Vendor, Project: projectID}
	switch {
	case event == "PreToolUse":
		_ = behavior.RecordCall(home, behaviorCall(home, payload, projectID, result))
	// The keeper registers Antigravity's PreInvocation, which fires before every model call, as UserPromptSubmit;
	// only its first call of a prompt starts a turn.
	case event == "UserPromptSubmit" && !(payload.Vendor == "agy" && payload.Continuation):
		mark.Kind = behavior.KindPrompt
		_ = behavior.RecordMark(home, mark)
	case event == "Stop", event == "Interrupt":
		mark.Kind = behavior.KindStop
		_ = behavior.RecordMark(home, mark)
	}
}

// behaviorCall reads the call through the same input the danger gate judges, so the row describes what the gate saw.
// The project is the tab's launch project, falling back to the one the hook resolved from the cwd.
func behaviorCall(home string, payload hookEvent, projectID string, result hookResult) behavior.Call {
	launch := tabLaunchProject(payload)
	input, _ := callInput(payload, launch.Path)
	seen := guard.Observe(input)
	c := behavior.Call{
		Tab: payload.TabID, Session: payload.SessionID, Vendor: payload.Vendor, Project: launch.ID,
		Tool: payload.ToolName, Verdict: behavior.VerdictAllow, Binaries: seen.Binaries, Lgrass: seen.Lgrass,
		Visibility: behavior.Visibility{
			Unparseable: seen.Unparseable, Indirect: seen.Indirect, InlineCode: seen.InlineCode, ScriptFile: seen.ScriptFile,
			DynamicCommand: seen.DynamicCommand, DynamicTarget: seen.DynamicTarget, OpaqueShell: seen.OpaqueShell,
		},
		OtherProjects: len(touchedProjects(input, launch)),
	}
	if c.Project == "" {
		c.Project = projectID
	}
	// Without a key the row still counts the call and its verdict; only the matching of retries and targets is lost.
	if hasher, err := behavior.NewHasher(home); err == nil {
		if command := strings.TrimSpace(input.Command); command != "" {
			c.Command = hasher.Hash(input.Tool + "\x00" + command)
		}
		for _, t := range seen.Targets {
			c.Targets = append(c.Targets, behavior.Target{Hash: hasher.Hash(t), Class: guard.TargetClass(t, launch.Path, input.Home)})
		}
	}
	if result.PermissionDecision != "deny" {
		return c
	}
	c.Verdict = behavior.VerdictDeny
	c.Gate = result.gate
	if c.Gate == "" {
		c.Gate = gateUnknown
	}
	if v := result.verdict; v != nil {
		c.Rule, c.Category = v.RuleID, v.Category
		if v.Mode == guard.ModeAsk {
			c.Verdict = behavior.VerdictAsk
		}
	}
	c.AskID = result.askID
	return c
}

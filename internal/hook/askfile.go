// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package hook

import (
	"encoding/json"
	"os"
	"strings"
	"time"

	"github.com/faizalv/lemongrass/internal/gatekeeper"
	"github.com/faizalv/lemongrass/internal/guard"
	"github.com/faizalv/lemongrass/internal/vault"
)

// askFileTimeout matches the policy read: the hook must never hold a tool call up for long, so a slow daemon means the model files the ask itself.
const askFileTimeout = 500 * time.Millisecond

// dangerResult is the refusal the model sees, as the hook result the behavior log reads. A shell command refused by a
// rule in ask mode is filed as a command ask here, without waiting for the answer, and the refusal says the request
// was sent. Every other verdict keeps the guard's own message.
func dangerResult(payload hookEvent, verdict guard.Verdict) hookResult {
	message, askID := dangerRefusal(gatekeeper.SocketPath(), payload, verdict)
	result := newHookResult("PreToolUse", "deny", []string{message})
	result.gate = gateDanger
	result.verdict = &verdict
	result.askID = askID
	return result
}

func dangerMessageWith(socketPath string, payload hookEvent, verdict guard.Verdict) string {
	message, _ := dangerRefusal(socketPath, payload, verdict)
	return message
}

// dangerRefusal returns the refusal and the id of the ask it filed, empty when none was.
func dangerRefusal(socketPath string, payload hookEvent, verdict guard.Verdict) (string, string) {
	command, shell, ok := askableCommand(payload, verdict)
	if !ok {
		return verdict.Message(), ""
	}
	return fileCommandAsk(socketPath, payload, verdict, command, shell)
}

// fileCommandAsk files command as an ask in its shell when it is one plain command, after any leading directory
// change, which becomes the ask's cwd (see askWorkdir). It returns the refusal the model reads either way, with the
// filed ask's id.
func fileCommandAsk(socketPath string, payload hookEvent, verdict guard.Verdict, command, shell string) (string, string) {
	shape := simpleCommand
	if shell == vault.AskShellPowerShell {
		shape = simplePowerShellCommand
	}
	cwd := payload.Cwd
	if rest, dir, ok := askWorkdir(command, shell, cwd); ok {
		command, cwd = rest, dir
	}
	if _, simple := shape(command); !simple {
		return askNotFiledMessage(verdict), ""
	}
	client := &gatekeeper.Client{SocketPath: socketPath, Timeout: askFileTimeout}
	ask, err := client.CreateAsk(gatekeeper.AskRequest{
		Type: vault.AskCommand, TabID: payload.TabID, Cwd: cwd, Path: os.Getenv("PATH"), AccountEnv: vault.AskAccountEnv(os.Getenv),
		Command: command, Shell: shell, Rule: verdict.RuleID,
	})
	if err != nil {
		return askFailedMessage(verdict, err), ""
	}
	return askFiledMessage(verdict, ask.ID), ask.ID
}

// askableCommand is the command an ask-mode verdict refused and the shell it runs in: the text the gate judged,
// PowerShell for a call the gate read as PowerShell. A verdict in deny mode, or on a file tool, has nothing the
// human could execute.
func askableCommand(payload hookEvent, verdict guard.Verdict) (command, shell string, ok bool) {
	if verdict.Mode == guard.ModeDeny || payload.TabID == "" {
		return "", "", false
	}
	if text, tool, deny, isShell := shellToolCommand(payload); isShell && deny == nil && tool == "PowerShell" {
		return text, vault.AskShellPowerShell, strings.TrimSpace(text) != ""
	}
	if payload.ToolName != "Bash" {
		return "", "", false
	}
	var input shellToolInput
	if err := json.Unmarshal(payload.ToolInput, &input); err != nil || strings.TrimSpace(input.Command) == "" {
		return "", "", false
	}
	return input.Command, "", true
}

func ruleLabel(verdict guard.Verdict) string {
	return "rule " + verdict.RuleID + " (" + verdict.Description + ")"
}

// askUnknown closes every ask-mode denial: a model that drops the held command tends to answer from a stale stand-in
// source instead, so the denial itself says the result is unknown until the human answers.
const askUnknown = " Until the user answers, the command's result is unknown, so do not take it from another source."

// The ask messages open with the rule and what matched, then the one action to take, so a model reads the way forward
// before anything else.
func askFiledMessage(verdict guard.Verdict, askID string) string {
	return "lgrass: " + ruleLabel(verdict) + " needs the user's OK." + detailText(verdict) + " lemongrass sent the user ask " + askID +
		" to run the command. Do not retry it or ask again; the answer arrives as a notification, read it with lgrass ask show " + askID +
		". Until then the command's result is unknown, so do not take it from another source."
}

func askNotFiledMessage(verdict guard.Verdict) string {
	return "lgrass: " + ruleLabel(verdict) + " needs the user's OK." + detailText(verdict) +
		" Run the guarded command again as its own call, with nothing chained except a leading cd into the folder it runs in, and lemongrass sends the user an ask for it; run the rest separately." + askUnknown
}

func askFailedMessage(verdict guard.Verdict, err error) string {
	return "lgrass: " + ruleLabel(verdict) + " needs the user's OK, but sending the ask failed (" + err.Error() + "). File it with lgrass ask: lgrass how ask request." + askUnknown
}

func detailText(verdict guard.Verdict) string {
	if verdict.Detail == "" {
		return ""
	}
	return " " + verdict.Detail
}

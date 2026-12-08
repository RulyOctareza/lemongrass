// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package hook

import (
	"strings"

	"github.com/faizalv/lemongrass/internal/session"
	"github.com/faizalv/lemongrass/internal/threadsvc"
	"github.com/faizalv/lemongrass/internal/workgroup"
)

// Records which of the agent's own hook events fired last for the tab, so a typed nudge never lands on an open permission prompt or question picker.
func recordTabState(store *session.Store, event string, payload hookEvent) {
	if payload.Vendor == "agy" && event == "UserPromptSubmit" && payload.Continuation {
		return
	}
	tab := payload.TabID
	if tab == "" {
		return
	}
	before, _ := store.TabState(tab)
	defer func() {
		// Only a change is sent, so the tool calls of a running turn cost no socket call.
		if after, err := store.TabState(tab); err == nil && after != before {
			workgroup.TabState(workgroup.AppSocketPath(), tab, after)
		}
	}()
	switch event {
	case "SessionStart":
		store.SetTabState(tab, session.StateIdle)
	case "SessionEnd":
		store.ClearTabState(tab)
	case "PreToolUse":
		// The question picker takes an Enter as a choice, so it blocks typing like a permission prompt until its PostToolUse.
		if payload.ToolName == "AskUserQuestion" {
			store.SetActiveTabState(tab, session.StatePrompting)
		} else {
			store.SetActiveTabState(tab, session.StateWorking)
		}
	case "PostToolUse", "PostToolUseFailure", "UserPromptSubmit":
		store.SetActiveTabState(tab, session.StateWorking)
	case "PermissionRequest":
		store.SetTabState(tab, session.StatePrompting)
	case "Notification":
		if isPermissionPrompt(payload) {
			store.SetTabState(tab, session.StatePrompting)
		} else if payload.NotificationType == "idle_prompt" {
			store.SetTabState(tab, session.StateIdle)
			wakeIfOwed(store, tab)
		}
	case "Stop", "Interrupt":
		store.SetTabState(tab, session.StateIdle)
		wakeIfOwed(store, tab)
	}
}

// A var so tests can observe idle-transition wakes without dialing the live daemon socket.
var wakeThreadService = func() {
	threadsvc.Wake(threadsvc.SocketPath())
}

func wakeIfOwed(store *session.Store, tab string) {
	if pending, err := store.PendingForTab(tab); err == nil && !pending.Empty() {
		wakeThreadService()
	}
}

// Leans towards a prompt when the type is missing, since a nudge typed into one could answer it.
func isPermissionPrompt(payload hookEvent) bool {
	if payload.NotificationType != "" {
		return payload.NotificationType == "permission_prompt"
	}
	return strings.Contains(strings.ToLower(payload.Message), "permission")
}

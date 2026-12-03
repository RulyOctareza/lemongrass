// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package hook

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/faizalv/lemongrass/internal/session"
)

// The line the app types when the human presses Wrap up (wrapUpLine in ui/src/main/wrapUp.ts starts with it). Seeing
// it as a prompt tells the hook the request reached the agent.
const wrapUpLinePrefix = "[lg] the human asks you to wrap up now"

const wrapUpDeny = "lgrass: the human asked you to wrap up. Until their next prompt only lgrass commands, reads and edits under biblio/ are allowed."

// Commands that only read, allowed during a wrap-up so a Codex tab, which reads files through its shell, can still
// read its task files.
var wrapUpReadCommands = map[string]bool{"lgrass": true, "cd": true, "cat": true, "head": true, "tail": true, "ls": true,
	"grep": true, "rg": true, "wc": true, "sed": true}

// wrapUpPrompt follows a wrap-up across prompts: the typed line marks it delivered, and the human's next own prompt
// after that ends it. An Antigravity call above the first of its prompt carries a stale lastUserInput, and a nudge is
// not the human, so neither ends it.
func wrapUpPrompt(store *session.Store, payload hookEvent) {
	if payload.TabID == "" || (payload.Vendor == "agy" && payload.Continuation) {
		return
	}
	marks, err := store.Marks(payload.TabID)
	if err != nil || !marks[session.WrapUpMark] {
		return
	}
	prompt := strings.TrimSpace(payload.Prompt)
	switch {
	case strings.HasPrefix(prompt, wrapUpLinePrefix):
		store.MarkReady(payload.TabID, session.WrapUpDeliveredMark)
	case !strings.HasPrefix(prompt, "[lg]") && marks[session.WrapUpDeliveredMark]:
		store.Unmark(payload.TabID, session.WrapUpMark, session.WrapUpDeliveredMark)
	}
}

// wrapUpGateDeny refuses a tool call the wrap-up does not need. Refusing, never terminating, is what ends a running
// Antigravity turn: a terminated background-task wake is retried without end.
func wrapUpGateDeny(store *session.Store, payload hookEvent, roots []string) string {
	if payload.TabID == "" {
		return ""
	}
	marks, err := store.Marks(payload.TabID)
	if err != nil || !marks[session.WrapUpMark] || wrapUpAllows(payload, roots) {
		return ""
	}
	return wrapUpDeny
}

func wrapUpAllows(payload hookEvent, roots []string) bool {
	switch payload.ToolName {
	case "Read", "Grep", "Glob", "LS":
		return true
	case "Bash":
		var in shellToolInput
		if err := json.Unmarshal(payload.ToolInput, &in); err != nil {
			return false
		}
		return readOnlyCommand(in.Command)
	}
	if !isFileEdit(payload) {
		return false
	}
	paths := absolutePaths(toolFilePaths(payload), payload.Cwd)
	if len(paths) == 0 {
		return false
	}
	for _, p := range paths {
		if !underBiblio(p, roots) {
			return false
		}
	}
	return true
}

// readOnlyCommand accepts a command whose every segment starts with an lgrass call or a plain read, with no
// redirection or substitution that could write elsewhere.
func readOnlyCommand(command string) bool {
	if strings.TrimSpace(command) == "" || strings.ContainsAny(command, ">`") || strings.Contains(command, "$(") {
		return false
	}
	for _, segment := range shellSegmentStop.Split(command, -1) {
		fields := strings.Fields(segment)
		if len(fields) == 0 {
			continue
		}
		if !wrapUpReadCommands[fields[0]] {
			return false
		}
		if fields[0] == "sed" && (!containsField(fields, "-n") || hasInPlaceFlag(fields)) {
			return false
		}
	}
	return true
}

func containsField(fields []string, want string) bool {
	for _, f := range fields {
		if f == want {
			return true
		}
	}
	return false
}

func hasInPlaceFlag(fields []string) bool {
	for _, f := range fields[1:] {
		if strings.HasPrefix(f, "-i") || strings.HasPrefix(f, "--in-place") {
			return true
		}
	}
	return false
}

func underBiblio(path string, roots []string) bool {
	clean := filepath.Clean(path)
	for _, root := range roots {
		if root == "" {
			continue
		}
		rel, err := filepath.Rel(filepath.Join(root, "biblio"), clean)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

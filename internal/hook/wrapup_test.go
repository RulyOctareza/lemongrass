// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package hook

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/faizalv/lemongrass/internal/session"
)

func TestReadOnlyCommand(t *testing.T) {
	cases := map[string]bool{
		"lgrass how work wrapping fix-x":            true,
		"cd /p && lgrass thread read abc":           true,
		"cat biblio/scratchpad/x/prd.md | head -20": true,
		"sed -n 1,40p biblio/scratchpad/x/prd.md":   true,
		"sed -i 's/a/b/' src/main.go":               false,
		"sed 's/a/b/' src/main.go":                  false,
		"go test ./...":                             false,
		"cat x > biblio/scratchpad/x/notes.md":      false,
		"lgrass version && rm -f src/main.go":       false,
		"echo $(lgrass version)":                    false,
		"":                                          false,
	}
	for command, want := range cases {
		if got := readOnlyCommand(command); got != want {
			t.Errorf("readOnlyCommand(%q) = %v, want %v", command, got, want)
		}
	}
}

func TestWrapUpGateLimitsToolsUntilTheHumansNextPrompt(t *testing.T) {
	store := openHookTestStore(t)
	projectPath := t.TempDir()
	if err := os.MkdirAll(filepath.Join(projectPath, "biblio"), 0o755); err != nil {
		t.Fatal(err)
	}
	call := func(tool string, input any) hookEvent {
		raw, _ := json.Marshal(input)
		return hookEvent{SessionID: "s", TabID: "tab-a", ToolName: tool, ToolInput: raw, Cwd: projectPath}
	}
	prompt := func(text string) hookEvent {
		return hookEvent{SessionID: "s", TabID: "tab-a", Prompt: text, Cwd: projectPath}
	}
	refused := func(e hookEvent) bool {
		return wrapUpGateDeny(store, e, []string{projectPath}) != ""
	}
	edit := call("Edit", map[string]string{"file_path": "src/main.go", "old_string": "a", "new_string": "b"})
	note := call("Write", map[string]string{"file_path": filepath.Join(projectPath, "biblio", "handover", "x.md"), "content": "c"})
	escape := call("Write", map[string]string{"file_path": filepath.Join(projectPath, "biblio", "..", "src", "x.go"), "content": "c"})
	how := call("Bash", map[string]string{"command": "lgrass how work wrapping x"})
	build := call("Bash", map[string]string{"command": "go build ./..."})

	if refused(edit) {
		t.Fatal("a call was refused before Wrap up was pressed")
	}
	store.MarkReady("tab-a", session.WrapUpMark)
	for name, e := range map[string]hookEvent{"code edit": edit, "edit escaping biblio": escape, "build": build} {
		if !refused(e) {
			t.Errorf("%s was allowed during the wrap-up", name)
		}
	}
	for name, e := range map[string]hookEvent{"biblio write": note, "lgrass how": how, "read": call("Read", map[string]string{"file_path": "src/main.go"})} {
		if refused(e) {
			t.Errorf("%s was refused during the wrap-up", name)
		}
	}

	// A prompt before the line arrives, a nudge, and the line itself keep the wrap-up.
	wrapUpPrompt(store, prompt("earlier prompt replayed"))
	wrapUpPrompt(store, prompt("[lg] the human asks you to wrap up now: run lgrass how work wrapping x and follow it."))
	wrapUpPrompt(store, prompt("[lg] thread abc: 1 for you from 1234abcd"))
	if !refused(build) {
		t.Fatal("the wrap-up ended before the human's own prompt")
	}
	// An Antigravity call above the first of its prompt carries a stale input and never ends it.
	stale := prompt("carry on")
	stale.Vendor, stale.Continuation = "agy", true
	wrapUpPrompt(store, stale)
	if !refused(build) {
		t.Fatal("a stale Antigravity input ended the wrap-up")
	}
	wrapUpPrompt(store, prompt("thanks, now fix the build"))
	if refused(build) {
		t.Fatal("the human's next prompt did not end the wrap-up")
	}
}

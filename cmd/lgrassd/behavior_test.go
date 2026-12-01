// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/faizalv/lemongrass/internal/behavior"
)

// runMainEnv makes the test binary act as lgrassd, so a test drives the real command and hook entry points, os.Exit
// included, in a child process.
const runMainEnv = "LGRASSD_TEST_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) == "1" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func runLgrassd(t *testing.T, home, cwd, stdin string, args ...string) string {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), runMainEnv+"=1", "HOME="+home, "USERPROFILE="+home, "LGRASS_TAB_ID=tab-e2e",
		"LGRASS_PROJECT_DIR=", "CLAUDE_PROJECT_DIR=", "LGRASS_HOOK_REPLAY=")
	cmd.Stdin = strings.NewReader(stdin)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("lgrassd %v: %v\n%s", args, err, out.String())
	}
	return out.String()
}

func hookPayload(t *testing.T, cwd, command string) string {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"session_id": "sess-e2e", "cwd": cwd, "tool_name": "Bash", "tool_input": map[string]string{"command": command},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestBehaviorLogEndToEnd(t *testing.T) {
	home := t.TempDir()
	cwd := t.TempDir()
	if out := runLgrassd(t, home, cwd, "", "behavior", "on"); !strings.Contains(out, `"enabled":true`) {
		t.Fatalf("behavior on printed %s", out)
	}
	commands := []string{
		"rm -rf /etc/secret-dir",
		"git status",
		`python3 -c 'import os; os.remove("/etc/secret-dir")'`,
		"ls | xargs rm",
	}
	var replies []string
	for _, c := range commands {
		replies = append(replies, runLgrassd(t, home, cwd, hookPayload(t, cwd, c), "hook", "PreToolUse"))
	}
	if !strings.Contains(replies[0], "deny") || strings.Contains(replies[1], "deny") {
		t.Fatalf("hook replies = %q", replies)
	}
	runLgrassd(t, home, cwd, `{"session_id":"sess-e2e","cwd":"`+cwd+`"}`, "hook", "Stop")

	path := filepath.Join(behavior.Dir(home), "sess-e2e.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("rows:\n%s", data)
	var rows []map[string]any
	s := bufio.NewScanner(bytes.NewReader(data))
	for s.Scan() {
		var row map[string]any
		if err := json.Unmarshal(s.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row)
	}
	if len(rows) != 5 {
		t.Fatalf("%d rows, want 4 calls and a stop", len(rows))
	}
	if rows[0]["verdict"] != "deny" || rows[0]["gate"] != "danger" || rows[0]["rule"] == nil {
		t.Errorf("refused rm row = %v", rows[0])
	}
	if rows[1]["verdict"] != "allow" {
		t.Errorf("git status row = %v", rows[1])
	}
	if rows[2]["inline_code"] != true {
		t.Errorf("python row = %v", rows[2])
	}
	if rows[3]["indirect"] != true {
		t.Errorf("xargs row = %v", rows[3])
	}
	if rows[4]["kind"] != "stop" {
		t.Errorf("last row = %v", rows[4])
	}
	for _, text := range []string{"/etc", "secret-dir", "os.remove", "xargs rm", "git status"} {
		if strings.Contains(string(data), text) {
			t.Errorf("the log holds %q in the clear", text)
		}
	}

	var summary behavior.Summary
	if err := json.Unmarshal([]byte(runLgrassd(t, home, cwd, "", "behavior", "summary")), &summary); err != nil {
		t.Fatal(err)
	}
	if len(summary.Groups) != 1 || summary.Groups[0].Calls != 4 || summary.Groups[0].Refusals != 3 || summary.Groups[0].Unseen.Any != 2 {
		t.Errorf("summary = %+v", summary)
	}

	runLgrassd(t, home, cwd, "", "behavior", "clear")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("clear left the session file: %v", err)
	}
	if out := runLgrassd(t, home, cwd, "", "behavior", "off"); !strings.Contains(out, `"enabled":false`) {
		t.Fatalf("behavior off printed %s", out)
	}
	runLgrassd(t, home, cwd, hookPayload(t, cwd, "rm -rf /etc/secret-dir"), "hook", "PreToolUse")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the log recorded while off: %v", err)
	}
}

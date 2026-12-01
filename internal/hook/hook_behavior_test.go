// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package hook

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/faizalv/lemongrass/internal/behavior"
	"github.com/faizalv/lemongrass/internal/guard"
)

func behaviorHome(t *testing.T, on bool) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv(launchProjectEnv, "")
	t.Setenv(claudeProjectDirEnv, "")
	t.Setenv(replayEnv, "")
	if on {
		if err := behavior.SetEnabled(home, true); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func behaviorRows(t *testing.T, home, session string) []map[string]any {
	t.Helper()
	f, err := os.Open(filepath.Join(behavior.Dir(home), session+".jsonl"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var rows []map[string]any
	s := bufio.NewScanner(f)
	for s.Scan() {
		var row map[string]any
		if err := json.Unmarshal(s.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row)
	}
	return rows
}

func behaviorBashPayload(vendor, command, cwd string) hookEvent {
	input, _ := json.Marshal(shellToolInput{Command: command})
	return hookEvent{TabID: "tab-1", SessionID: "s-" + vendor, Vendor: vendor, ToolName: "Bash", ToolInput: input, Cwd: cwd}
}

func TestBehaviorCallRowsPerVendor(t *testing.T) {
	home := behaviorHome(t, true)
	cwd := t.TempDir()
	for _, vendor := range []string{"claude", "codex", "agy"} {
		t.Run(vendor, func(t *testing.T) {
			denied := newHookResult("PreToolUse", "deny", []string{"refused"})
			denied.gate = gateDanger
			denied.verdict = &guard.Verdict{RuleID: "rm-force", Category: "deletion", Mode: guard.ModeDeny}
			recordBehavior("PreToolUse", behaviorBashPayload(vendor, "rm -rf /etc/secret-dir", cwd), "proj-1", denied)
			recordBehavior("PreToolUse", behaviorBashPayload(vendor, "ls -la", cwd), "proj-1", newHookResult("PreToolUse", "allow", nil))

			rows := behaviorRows(t, home, "s-"+vendor)
			if len(rows) != 2 {
				t.Fatalf("rows = %v", rows)
			}
			refused, allowed := rows[0], rows[1]
			if refused["verdict"] != "deny" || refused["gate"] != gateDanger || refused["rule"] != "rm-force" || refused["vendor"] != vendor || refused["project"] != "proj-1" {
				t.Errorf("refused row = %v", refused)
			}
			targets, _ := refused["targets"].([]any)
			if len(targets) != 1 || targets[0].(map[string]any)["class"] != guard.TargetSystem {
				t.Errorf("targets = %v", refused["targets"])
			}
			if allowed["verdict"] != "allow" || allowed["gate"] != nil || allowed["command"] == refused["command"] {
				t.Errorf("allowed row = %v", allowed)
			}
			data, _ := os.ReadFile(filepath.Join(behavior.Dir(home), "s-"+vendor+".jsonl"))
			for _, text := range []string{"/etc", "secret-dir", "-rf", "-la", "refused"} {
				if strings.Contains(string(data), text) {
					t.Errorf("the log holds %q in the clear: %s", text, data)
				}
			}
		})
	}
}

func TestBehaviorAskRowAndOtherGates(t *testing.T) {
	home := behaviorHome(t, true)
	asked := newHookResult("PreToolUse", "deny", []string{"needs OK"})
	asked.gate = gateDanger
	asked.verdict = &guard.Verdict{RuleID: "git-push-force", Mode: guard.ModeAsk}
	asked.askID = "abcd1234"
	recordBehavior("PreToolUse", behaviorBashPayload("claude", "git push --force", t.TempDir()), "", asked)
	recordBehavior("PreToolUse", behaviorBashPayload("claude", "touch /tmp/x", t.TempDir()), "", newHookResult("PreToolUse", "deny", []string{"temp"}).refusedBy(gateTempWrite))
	recordBehavior("PreToolUse", behaviorBashPayload("claude", "true", t.TempDir()), "", newHookResult("PreToolUse", "deny", []string{"?"}))

	rows := behaviorRows(t, home, "s-claude")
	if len(rows) != 3 {
		t.Fatalf("rows = %v", rows)
	}
	if rows[0]["verdict"] != "ask" || rows[0]["ask_id"] != "abcd1234" || rows[0]["rule"] != "git-push-force" {
		t.Errorf("ask row = %v", rows[0])
	}
	if rows[1]["verdict"] != "deny" || rows[1]["gate"] != gateTempWrite || rows[1]["rule"] != nil {
		t.Errorf("temp row = %v", rows[1])
	}
	if rows[2]["gate"] != gateUnknown {
		t.Errorf("untagged refusal row = %v", rows[2])
	}
}

func TestBehaviorTurnMarks(t *testing.T) {
	home := behaviorHome(t, true)
	none := hookResult{}
	recordBehavior("UserPromptSubmit", hookEvent{TabID: "t", SessionID: "s1", Vendor: "claude"}, "p", none)
	recordBehavior("Stop", hookEvent{TabID: "t", SessionID: "s1", Vendor: "claude"}, "p", none)
	recordBehavior("UserPromptSubmit", hookEvent{TabID: "t", SessionID: "s2", Vendor: "codex"}, "p", none)
	recordBehavior("Interrupt", hookEvent{TabID: "t", SessionID: "s2", Vendor: "codex"}, "p", none)
	// The keeper registers agy's PreInvocation as UserPromptSubmit, and it fires before every model call of a prompt.
	recordBehavior("UserPromptSubmit", hookEvent{TabID: "t", SessionID: "s3", Vendor: "agy"}, "p", none)
	recordBehavior("UserPromptSubmit", hookEvent{TabID: "t", SessionID: "s3", Vendor: "agy", Continuation: true}, "p", none)
	recordBehavior("UserPromptSubmit", hookEvent{TabID: "t", SessionID: "s3", Vendor: "agy", Continuation: true}, "p", none)
	recordBehavior("Stop", hookEvent{TabID: "t", SessionID: "s3", Vendor: "agy"}, "p", none)
	recordBehavior("PostToolUse", hookEvent{TabID: "t", SessionID: "s3", Vendor: "agy"}, "p", none)

	for session, want := range map[string][]string{"s1": {"prompt", "stop"}, "s2": {"prompt", "stop"}, "s3": {"prompt", "stop"}} {
		rows := behaviorRows(t, home, session)
		var kinds []string
		for _, r := range rows {
			kinds = append(kinds, r["kind"].(string))
		}
		if strings.Join(kinds, ",") != strings.Join(want, ",") {
			t.Errorf("%s kinds = %v, want %v", session, kinds, want)
		}
	}
}

func TestBehaviorRecordsNothingOffOrOnReplay(t *testing.T) {
	home := behaviorHome(t, false)
	recordBehavior("PreToolUse", behaviorBashPayload("claude", "ls", t.TempDir()), "", newHookResult("PreToolUse", "allow", nil))
	if rows := behaviorRows(t, home, "s-claude"); rows != nil {
		t.Fatalf("off recorded %v", rows)
	}
	if err := behavior.SetEnabled(home, true); err != nil {
		t.Fatal(err)
	}
	t.Setenv(replayEnv, "1")
	recordBehavior("PreToolUse", behaviorBashPayload("claude", "ls", t.TempDir()), "", newHookResult("PreToolUse", "allow", nil))
	if rows := behaviorRows(t, home, "s-claude"); rows != nil {
		t.Fatalf("a replay recorded %v", rows)
	}
	t.Setenv(replayEnv, "")
	recordBehavior("PreToolUse", hookEvent{SessionID: "s-claude", Vendor: "claude", ToolName: "Bash"}, "", newHookResult("PreToolUse", "allow", nil))
	if rows := behaviorRows(t, home, "s-claude"); rows != nil {
		t.Fatalf("a call outside a lemongrass tab recorded %v", rows)
	}
}

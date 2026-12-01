// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package agentusage

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/faizalv/lemongrass/internal/behavior"
)

// behaviorOnSince switches the behavior log on as if it had been on since the given time, so fixture requests with
// fixed timestamps count as recorded while it was on.
func behaviorOnSince(t *testing.T, home string, since time.Time) {
	t.Helper()
	if err := behavior.SetEnabled(home, true); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(home, ".lemongrass", "behavior-on"), since, since); err != nil {
		t.Fatal(err)
	}
}

func requestRows(t *testing.T, home, session string) []behavior.Request {
	t.Helper()
	f, err := os.Open(filepath.Join(behavior.Dir(home), session+".jsonl"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var rows []behavior.Request
	s := bufio.NewScanner(f)
	for s.Scan() {
		var r behavior.Request
		if err := json.Unmarshal(s.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, r)
	}
	return rows
}

func TestRecordTurnsLogsClaudeRequestsOnce(t *testing.T) {
	home := t.TempDir()
	behaviorOnSince(t, home, time.Date(2026, 11, 30, 10, 0, 1, 0, time.UTC))
	logPath := filepath.Join(t.TempDir(), "s1.jsonl")
	split := `{"type":"assistant","timestamp":"2026-11-30T10:00:03Z","message":{"id":"m2","model":"claude-x","usage":{"input_tokens":4,"cache_creation_input_tokens":6,"cache_read_input_tokens":90,"output_tokens":7,"cache_creation":{"ephemeral_5m_input_tokens":0,"ephemeral_1h_input_tokens":6}}}}` + "\n"
	appendLog(t, logPath,
		claudePromptLine("first"),
		claudeAssistantLine("m1", "2026-11-30T10:00:00Z", 10, 0, 0), // before the log was switched on
		split, split,
	)
	if err := RecordTurns(home, "tab-1", "s1", "claude", logPath); err != nil {
		t.Fatal(err)
	}
	rows := requestRows(t, home, "s1")
	if len(rows) != 1 {
		t.Fatalf("rows = %+v", rows)
	}
	r := rows[0]
	if r.Kind != behavior.KindRequest || r.Model != "claude-x" || r.Turn != 1 || r.Input != 100 || r.CacheRead != 90 ||
		r.CacheWrite5m == nil || *r.CacheWrite5m != 0 || r.CacheWrite1h == nil || *r.CacheWrite1h != 6 || r.Output == nil || *r.Output != 7 {
		t.Errorf("row = %+v", r)
	}

	// A second Stop with nothing new, then a log replaced underneath, which rescans from the start.
	if err := RecordTurns(home, "tab-1", "s1", "claude", logPath); err != nil {
		t.Fatal(err)
	}
	rewritten := filepath.Join(t.TempDir(), "s1.jsonl")
	appendLog(t, rewritten, claudePromptLine("first"), split, claudeAssistantLine("m3", "2026-11-30T10:00:09Z", 1, 0, 0))
	if err := RecordTurns(home, "tab-1", "s1", "claude", rewritten); err != nil {
		t.Fatal(err)
	}
	rows = requestRows(t, home, "s1")
	if len(rows) != 2 || rows[1].CacheWrite1h != nil || rows[1].Output == nil {
		t.Fatalf("after a rescan rows = %+v", rows)
	}
}

func TestRecordTurnsLogsCodexAndAgyRequests(t *testing.T) {
	home := t.TempDir()
	behaviorOnSince(t, home, time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC))

	codexSession := "0199aaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	codexLog := filepath.Join(t.TempDir(), "rollout-2026-11-30T10-00-00-"+codexSession+".jsonl")
	appendLog(t, codexLog,
		`{"timestamp":"2026-11-30T10:00:00Z","type":"turn_context","payload":{"model":"gpt-x"}}`+"\n",
		`{"timestamp":"2026-11-30T10:00:00Z","type":"event_msg","payload":{"type":"task_started"}}`+"\n",
		`{"timestamp":"2026-11-30T10:00:02Z","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"total_tokens":120},"last_token_usage":{"input_tokens":100,"cached_input_tokens":80,"output_tokens":20}}}}`+"\n",
	)
	if err := RecordTurns(home, "tab-1", codexSession, codexVendor, codexLog); err != nil {
		t.Fatal(err)
	}
	rows := requestRows(t, home, codexSession)
	if len(rows) != 1 || rows[0].Model != "gpt-x" || rows[0].Input != 100 || rows[0].CacheRead != 80 || *rows[0].Output != 20 || rows[0].CacheWrite5m != nil {
		t.Errorf("codex rows = %+v", rows)
	}

	agyLog := filepath.Join(t.TempDir(), "transcript_full.jsonl")
	appendLog(t, agyLog,
		`{"step_index":1,"source":"USER_EXPLICIT","type":"USER_INPUT","created_at":"2026-11-30T10:00:00Z"}`+"\n",
		`{"step_index":2,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-30T10:00:05Z","input_tokens":2000,"cache_read_tokens":16000,"output_tokens":127}`+"\n",
	)
	if err := RecordTurns(home, "tab-2", "agy-1", agyVendor, agyLog); err != nil {
		t.Fatal(err)
	}
	rows = requestRows(t, home, "agy-1")
	if len(rows) != 1 || rows[0].Input != 18000 || rows[0].CacheRead != 16000 || *rows[0].Output != 127 || rows[0].Model != "" {
		t.Errorf("agy rows = %+v", rows)
	}
}

func TestRecordTurnsLogsNothingWhileOff(t *testing.T) {
	home := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "s1.jsonl")
	appendLog(t, logPath, claudePromptLine("first"), claudeAssistantLine("m1", "2026-11-30T10:00:00Z", 10, 0, 0))
	if err := RecordTurns(home, "tab-1", "s1", "claude", logPath); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(behavior.Dir(home)); !os.IsNotExist(err) {
		t.Fatalf("the behavior log exists while off: %v", err)
	}
}

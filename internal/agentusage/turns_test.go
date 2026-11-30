// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package agentusage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func claudePromptLine(text string) string {
	return fmt.Sprintf(`{"type":"user","timestamp":"2026-11-30T10:00:00Z","message":{"role":"user","content":%q}}`+"\n", text)
}

func claudeToolResultLine() string {
	return `{"type":"user","timestamp":"2026-11-30T10:00:01Z","toolUseResult":{},"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]}}` + "\n"
}

func claudeAssistantLine(id, at string, input, write, read int64) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"id":%q,"usage":{"input_tokens":%d,"cache_creation_input_tokens":%d,"cache_read_input_tokens":%d,"output_tokens":5}}}`+"\n", at, id, input, write, read)
}

func appendLog(t *testing.T, path string, lines ...string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, l := range lines {
		if _, err := f.WriteString(l); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRecordTurnsClaude(t *testing.T) {
	home := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "s1.jsonl")
	appendLog(t, logPath,
		claudeAssistantLine("m0", "2026-11-30T09:00:00Z", 1, 0, 100), // before any prompt in the log
		claudePromptLine("first"),
		claudeAssistantLine("m1", "2026-11-30T10:00:02Z", 10, 90, 0),
		claudeAssistantLine("m1", "2026-11-30T10:00:02Z", 10, 90, 0), // same message on a second line
		claudeToolResultLine(),
		`{"type":"assistant","isSidechain":true,"timestamp":"2026-11-30T10:00:03Z","message":{"id":"side","usage":{"input_tokens":500}}}`+"\n",
		`{"type":"user","isMeta":true,"message":{"content":"meta"}}`+"\n",
		claudeAssistantLine("m2", "2026-11-30T10:00:04Z", 5, 5, 90),
		claudePromptLine("<command-name>/model</command-name>"),
		claudePromptLine("second"),
		claudeAssistantLine("m3", "2026-11-30T11:00:00Z", 20, 0, 80),
	)
	if err := RecordTurns(home, "tab-1", "s1", "claude", logPath); err != nil {
		t.Fatal(err)
	}
	got := MergeTurns(home, map[string]string{"tab-1": "s1"})["tab-1"]
	want := []Turn{
		{Number: 1, EndedAt: 1796032804, Input: 200, CacheRead: 90},
		{Number: 2, EndedAt: 1796036400, Input: 100, CacheRead: 80},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("turns = %+v, want %+v", got, want)
	}
}

func TestRecordTurnsReadsOnlyNewBytes(t *testing.T) {
	home := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "s1.jsonl")
	appendLog(t, logPath, claudePromptLine("one"), claudeAssistantLine("m1", "2026-11-30T10:00:00Z", 10, 0, 0))
	// A line the agent has not finished writing is left for the next Stop.
	appendLog(t, logPath, `{"type":"assistant","timestamp":"2026-11-30T10:00:01Z","message":{"id":"m2","usage":{"input_tokens":1`)
	if err := RecordTurns(home, "tab-1", "s1", "claude", logPath); err != nil {
		t.Fatal(err)
	}
	if got := MergeTurns(home, map[string]string{"tab-1": "s1"})["tab-1"]; len(got) != 1 || got[0].Input != 10 {
		t.Fatalf("first scan = %+v", got)
	}
	appendLog(t, logPath, `0,"cache_read_input_tokens":90}}}`+"\n", claudePromptLine("two"), claudeAssistantLine("m3", "2026-11-30T10:05:00Z", 1, 0, 99))
	if err := RecordTurns(home, "tab-1", "s1", "claude", logPath); err != nil {
		t.Fatal(err)
	}
	got := MergeTurns(home, map[string]string{"tab-1": "s1"})["tab-1"]
	want := []Turn{{Number: 1, EndedAt: 1796032801, Input: 110, CacheRead: 90}, {Number: 2, EndedAt: 1796033100, Input: 100, CacheRead: 99}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("turns = %+v, want %+v", got, want)
	}
}

func TestRecordTurnsRescansARewrittenLog(t *testing.T) {
	home := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "s1.jsonl")
	appendLog(t, logPath, claudePromptLine("one"), claudeAssistantLine("m1", "2026-11-30T10:00:00Z", 10, 0, 0))
	if err := RecordTurns(home, "tab-1", "s1", "claude", logPath); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, []byte(claudePromptLine("new")+claudeAssistantLine("n1", "2026-11-30T12:00:00Z", 2, 0, 8)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RecordTurns(home, "tab-1", "s1", "claude", logPath); err != nil {
		t.Fatal(err)
	}
	got := MergeTurns(home, map[string]string{"tab-1": "s1"})["tab-1"]
	if want := []Turn{{Number: 1, EndedAt: 1796040000, Input: 10, CacheRead: 8}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("turns = %+v, want %+v", got, want)
	}
}

func TestRecordTurnsAgy(t *testing.T) {
	home := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "transcript_full.jsonl")
	appendLog(t, logPath,
		`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","created_at":"2026-11-30T10:00:00Z"}`+"\n",
		`{"step_index":1,"source":"SYSTEM_SDK","type":"SYSTEM_MESSAGE","created_at":"2026-11-30T10:00:00Z"}`+"\n",
		`{"step_index":2,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-30T10:00:05Z","input_tokens":16242,"cache_read_tokens":0}`+"\n",
		`{"step_index":3,"source":"MODEL","type":"GENERIC","created_at":"2026-11-30T10:00:06Z"}`+"\n",
		`{"step_index":4,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-30T10:00:09Z","input_tokens":2110,"cache_read_tokens":16243}`+"\n",
		`{"step_index":5,"source":"USER_EXPLICIT","type":"USER_INPUT","created_at":"2026-11-30T11:00:00Z"}`+"\n",
	)
	if err := RecordTurns(home, "tab-1", "conv-1", "agy", logPath); err != nil {
		t.Fatal(err)
	}
	got := MergeTurns(home, map[string]string{"tab-1": "conv-1"})["tab-1"]
	if want := []Turn{{Number: 1, EndedAt: 1796032809, Input: 34595, CacheRead: 16243}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("turns = %+v, want %+v", got, want)
	}
}

func TestMergeTurnsKeepsTheCurrentSessionAndTheLastTen(t *testing.T) {
	home := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "s1.jsonl")
	for i := range 12 {
		appendLog(t, logPath, claudePromptLine("p"), claudeAssistantLine(fmt.Sprintf("m%d", i), "2026-11-30T10:00:00Z", int64(i+1), 0, 0))
	}
	if err := RecordTurns(home, "tab-1", "s1", "claude", logPath); err != nil {
		t.Fatal(err)
	}
	got := MergeTurns(home, map[string]string{"tab-1": "s1"})["tab-1"]
	if len(got) != turnsKept || got[0].Input != 3 || got[0].Number != 3 || got[turnsKept-1].Number != 12 {
		t.Fatalf("turns = %+v", got)
	}
	// The window rolls with the latest turn and keeps each turn's number.
	appendLog(t, logPath, claudePromptLine("p"), claudeAssistantLine("m12", "2026-11-30T10:00:00Z", 13, 0, 0))
	if err := RecordTurns(home, "tab-1", "s1", "claude", logPath); err != nil {
		t.Fatal(err)
	}
	got = MergeTurns(home, map[string]string{"tab-1": "s1"})["tab-1"]
	if len(got) != turnsKept || got[0].Number != 4 || got[turnsKept-1].Number != 13 || got[turnsKept-1].Input != 13 {
		t.Fatalf("rolled turns = %+v", got)
	}
	if other := MergeTurns(home, map[string]string{"tab-1": "s2"}); len(other) != 0 {
		t.Fatalf("a switched session showed %+v", other)
	}
	if err := RecordTurns(home, "tab-1", "s1", "codex", logPath); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(turnsPath(home, "s1")); err != nil {
		t.Fatal(err)
	}
	contexts, err := ReadContexts(home)
	if err != nil || len(contexts) != 0 {
		t.Fatalf("turn log read as a context record: %+v %v", contexts, err)
	}
}

func TestTurnLogIsKeptPerSession(t *testing.T) {
	home := t.TempDir()
	dir := t.TempDir()
	first := filepath.Join(dir, "s1.jsonl")
	second := filepath.Join(dir, "s2.jsonl")
	appendLog(t, first, claudePromptLine("a"), claudeAssistantLine("m1", "2026-11-30T10:00:00Z", 10, 0, 0))
	appendLog(t, second, claudePromptLine("b"), claudeAssistantLine("m2", "2026-11-30T10:00:00Z", 20, 0, 0))
	for _, step := range []struct{ session, path string }{{"s1", first}, {"s2", second}} {
		if err := RecordTurns(home, "tab-1", step.session, "claude", step.path); err != nil {
			t.Fatal(err)
		}
	}
	// Switching back carries on from the stored offset and number.
	appendLog(t, first, claudePromptLine("c"), claudeAssistantLine("m3", "2026-11-30T10:00:00Z", 30, 0, 0))
	if err := RecordTurns(home, "tab-1", "s1", "claude", first); err != nil {
		t.Fatal(err)
	}
	got := MergeTurns(home, map[string]string{"tab-1": "s1"})["tab-1"]
	if len(got) != 2 || got[1].Number != 2 || got[1].Input != 30 {
		t.Fatalf("turns = %+v", got)
	}
}

func TestRecordTurnsAdoptsALegacyTabLog(t *testing.T) {
	home := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "s1.jsonl")
	appendLog(t, logPath, claudePromptLine("a"), claudeAssistantLine("m1", "2026-11-30T10:00:00Z", 10, 0, 0))
	info, err := os.Stat(logPath)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(logPath)
	if err != nil {
		t.Fatal(err)
	}
	legacy := turnLog{
		Session: "s1", Vendor: "claude", Path: logPath, Offset: info.Size(), LastMessage: "m1",
		HeadHash: rangeHash(f, 0, min(info.Size(), 256)), BoundaryHash: rangeHash(f, max(info.Size()-256, 0), info.Size()),
		// The input differs from the log's, so a rescan would show.
		Turns: []Turn{{EndedAt: 1, Input: 7, CacheRead: 1}},
	}
	f.Close()
	data, _ := json.Marshal(legacy)
	if err := os.MkdirAll(ContextDir(home), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyTurnsPath(home, "tab-1"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	appendLog(t, logPath, claudePromptLine("b"), claudeAssistantLine("m2", "2026-11-30T10:00:00Z", 20, 0, 0))
	if err := RecordTurns(home, "tab-1", "s1", "claude", logPath); err != nil {
		t.Fatal(err)
	}
	got := MergeTurns(home, map[string]string{"tab-1": "s1"})["tab-1"]
	if len(got) != 2 || got[0].Number != 1 || got[0].Input != 7 || got[1].Number != 2 || got[1].Input != 20 {
		t.Fatalf("turns = %+v", got)
	}
}

func TestStaleTurnLogsArePruned(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(ContextDir(home), 0o755); err != nil {
		t.Fatal(err)
	}
	stale := turnsPath(home, "old-session")
	fresh := contextPath(home, "tab-2")
	for _, p := range []string{stale, fresh} {
		if err := os.WriteFile(p, []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-turnLogKeep - time.Hour)
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	logPath := filepath.Join(t.TempDir(), "s1.jsonl")
	appendLog(t, logPath, claudePromptLine("a"), claudeAssistantLine("m1", "2026-11-30T10:00:00Z", 10, 0, 0))
	if err := RecordTurns(home, "tab-1", "s1", "claude", logPath); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("a turn log idle past %v was kept: %v", turnLogKeep, err)
	}
	// A context record keeps its own, longer lifetime.
	if _, err := os.Stat(fresh); err != nil {
		t.Fatal(err)
	}
}

func codexTurnStart(trigger string) string {
	return fmt.Sprintf(`{"timestamp":"2026-11-30T10:00:00Z","type":"event_msg","payload":{"type":"task_started","turn_attribution":{"turn_trigger":%q}}}`+"\n", trigger)
}

func codexUsage(at string, total, input, cached int64) string {
	return fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"total_tokens":%d},"last_token_usage":{"input_tokens":%d,"cached_input_tokens":%d},"model_context_window":475000}}}`+"\n", at, total, input, cached)
}

func TestRecordTurnsCodex(t *testing.T) {
	home := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "rollout-2026-11-30-s1.jsonl")
	appendLog(t, logPath,
		codexTurnStart("user"),
		codexUsage("2026-11-30T10:00:05Z", 100, 100, 0),
		codexUsage("2026-11-30T10:00:05Z", 100, 100, 0), // the same usage logged again
		codexTurnStart("agent"),                         // not a human prompt, so it stays in this turn
		codexUsage("2026-11-30T10:00:09Z", 300, 200, 150),
		codexTurnStart("user"),
		codexUsage("2026-11-30T11:10:00Z", 900, 600, 597),
	)
	if err := RecordTurns(home, "tab-1", "s1", "codex", logPath); err != nil {
		t.Fatal(err)
	}
	got := MergeTurns(home, map[string]string{"tab-1": "s1"})["tab-1"]
	want := []Turn{{Number: 1, EndedAt: 1796032809, Input: 300, CacheRead: 150}, {Number: 2, EndedAt: 1796037000, Input: 600, CacheRead: 597}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("turns = %+v, want %+v", got, want)
	}
	// A rollout named for another conversation is never read.
	if err := RecordTurns(t.TempDir(), "tab-1", "s2", "codex", logPath); err != nil {
		t.Fatal(err)
	}
}

func TestMarkCodexTurnSurvivesNewSamples(t *testing.T) {
	home := t.TempDir()
	rollout := filepath.Join(home, "rollout-1-session-a.jsonl")
	writeCodexContextRollout(t, rollout, codexContextEvent(1000, 475_000))
	if err := RecordCodexContext(home, "tab-1", "session-a", rollout, "", true); err != nil {
		t.Fatal(err)
	}
	if err := MarkCodexTurn(home, "tab-1", "session-a", 1234); err != nil {
		t.Fatal(err)
	}
	writeCodexContextRollout(t, rollout, codexContextEvent(2000, 475_000))
	if err := RecordCodexContext(home, "tab-1", "session-a", rollout, "", false); err != nil {
		t.Fatal(err)
	}
	tabs := map[string]Context{}
	MergeCodexContexts(home, tabs, map[string]string{"tab-1": "session-a"})
	if tabs["tab-1"].UsedTokens != 2000 || tabs["tab-1"].TurnEndedAt != 1234 {
		t.Fatalf("after a new sample: %+v", tabs["tab-1"])
	}
	if err := MarkCodexTurn(home, "tab-1", "session-a", 0); err != nil {
		t.Fatal(err)
	}
	MergeCodexContexts(home, tabs, map[string]string{"tab-1": "session-a"})
	if tabs["tab-1"].TurnEndedAt != 0 {
		t.Fatalf("a new turn kept the old end: %+v", tabs["tab-1"])
	}
	if err := MarkCodexTurn(home, "tab-1", "session-b", 99); err != nil {
		t.Fatal(err)
	}
	tabs = map[string]Context{}
	MergeCodexContexts(home, tabs, map[string]string{"tab-1": "session-b"})
	if len(tabs) != 0 {
		t.Fatalf("a conversation without a record got one: %+v", tabs)
	}
}

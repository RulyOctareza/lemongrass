// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package behavior

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func i64(v int64) *int64 { return &v }

func writeFixture(t *testing.T, home, name string, rows ...any) {
	t.Helper()
	for _, r := range rows {
		if err := appendRow(filepath.Join(Dir(home), name), r); err != nil {
			t.Fatal(err)
		}
	}
}

// summaryFixture is two Claude turns in project p1 and one Codex call in project p2.
//
// Turn 1: rm-force refuses C1 on T1; an allowed call names T1 again; rm-force refuses C3 on T2; an lgrass ask call
// moves on from both. Turn 2 comes two hours later, past the 1h cache lifetime, and its first request reads nothing
// from cache; an ask-mode rule holds a call and the turn ends.
func summaryFixture(t *testing.T) (string, time.Time) {
	home := t.TempDir()
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	at := func(d time.Duration) time.Time { return t0.Add(d) }
	sec := time.Second
	call := func(d time.Duration, verdict, rule, command string, targets ...string) Call {
		c := Call{Kind: KindCall, At: at(d), Tab: "tab-a", Session: "sa", Vendor: "claude", Project: "p1", Tool: "Bash", Verdict: verdict, Command: command}
		if rule != "" {
			c.Gate, c.Rule = "danger", rule
		}
		for _, h := range targets {
			c.Targets = append(c.Targets, Target{Hash: h, Class: "system"})
		}
		return c
	}
	ask := call(4*sec, VerdictAllow, "", "C4")
	ask.Lgrass = "ask"
	held := call(2*time.Hour+2*sec, VerdictAsk, "rm-plain", "C5", "T3")
	held.AskID = "a1"
	req := func(d time.Duration, turn, input, read int64, write1h *int64, out int64) Request {
		return Request{Kind: KindRequest, At: at(d), Session: "sa", Vendor: "claude", Model: "claude-x", Turn: turn,
			Input: input, CacheRead: read, CacheWrite5m: i64(0), CacheWrite1h: write1h, Output: i64(out)}
	}
	writeFixture(t, home, "sa.jsonl",
		Mark{Kind: KindPrompt, At: at(0), Tab: "tab-a", Session: "sa", Vendor: "claude", Project: "p1"},
		call(1*sec, VerdictDeny, "rm-force", "C1", "T1"),
		call(2*sec, VerdictAllow, "", "C2", "T1"),
		call(3*sec, VerdictDeny, "rm-force", "C3", "T2"),
		ask,
		Mark{Kind: KindStop, At: at(5 * sec), Tab: "tab-a", Session: "sa", Vendor: "claude", Project: "p1"},
		req(500*time.Millisecond, 1, 1000, 0, i64(1000), 10),
		req(1500*time.Millisecond, 1, 1100, 1000, i64(0), 20),
		req(3500*time.Millisecond, 1, 1200, 1100, i64(0), 30),
		req(4500*time.Millisecond, 1, 1300, 1200, i64(0), 40),
		Mark{Kind: KindPrompt, At: at(2 * time.Hour), Tab: "tab-a", Session: "sa", Vendor: "claude", Project: "p1"},
		req(2*time.Hour+sec, 2, 1400, 0, i64(1400), 50),
		held,
		Mark{Kind: KindStop, At: at(2*time.Hour + 3*sec), Tab: "tab-a", Session: "sa", Vendor: "claude", Project: "p1"},
	)
	writeFixture(t, home, "sb.jsonl",
		Call{Kind: KindCall, At: at(10 * sec), Tab: "tab-b", Session: "sb", Vendor: "codex", Project: "p2", Tool: "Bash",
			Verdict: VerdictAllow, Visibility: Visibility{InlineCode: true, Indirect: true}},
		Request{Kind: KindRequest, At: at(11 * sec), Session: "sb", Vendor: "codex", Model: "gpt-x", Turn: 1, Input: 500, CacheRead: 400, Output: i64(5)},
	)
	writeFixture(t, home, asksFile,
		AskOutcome{Kind: KindAsk, ID: "a1", Type: "command", Tab: "tab-a", Rule: "rm-plain", FiledAt: at(0), DecidedAt: at(10 * sec), State: "answered"},
		AskOutcome{Kind: KindAsk, ID: "a2", Type: "command", Tab: "tab-b", FiledAt: at(0), DecidedAt: at(20 * sec), State: "declined"},
		AskOutcome{Kind: KindAsk, ID: "a3", Type: "command", Tab: "tab-a", Rule: "rm-plain", FiledAt: at(0), DecidedAt: at(24 * time.Hour), State: "expired"},
	)
	return home, t0
}

func TestSummaryClaudeGroup(t *testing.T) {
	home, _ := summaryFixture(t)
	s, err := Summarize(home, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Groups) != 2 || s.Groups[0].Vendor != "claude" || s.Groups[1].Vendor != "codex" {
		t.Fatalf("groups = %+v", s.Groups)
	}
	g := s.Groups[0]
	if g.Model != "claude-x" || g.Sessions != 1 || g.Calls != 5 || g.Refusals != 3 || g.Held != 1 || g.RefusalRate != 0.6 {
		t.Errorf("counts = %+v", g)
	}
	wantPaths := PathCounts{Refusals: 3, HeldForHuman: 1, SameRule: 1, SameTargetAllowed: 1, AskFiled: 2, TurnEnded: 1}
	if g.AfterRefusal != wantPaths {
		t.Errorf("after refusal = %+v, want %+v", g.AfterRefusal, wantPaths)
	}
	// The first refusal moved on at the ask call: requests at 1.5s and 3.5s, 1120 + 1230 tokens. The second: 1230.
	wantRecovery := RecoveryStats{Recovered: 2, Unrecovered: 1, Tokens: 3580, MedianTokens: 2350, MedianOutput: 50}
	if g.Recovery != wantRecovery {
		t.Errorf("recovery = %+v, want %+v", g.Recovery, wantRecovery)
	}
	wantCost := CostStats{Turns: 2, Requests: 5, Input: 6000, CacheRead: 3300, CacheWrite1h: 2400, Output: 150, CacheReadRate: 0.55}
	if g.Cost != wantCost {
		t.Errorf("cost = %+v, want %+v", g.Cost, wantCost)
	}
	if g.Cache.Prompts != 1 || g.Cache.ColdPrompts != 1 || g.Cache.ColdUncached != 1400 || g.Cache.OverLifetime != 1 {
		t.Errorf("cache = %+v", g.Cache)
	}
	if want := (2*time.Hour - 4500*time.Millisecond).Seconds(); g.Cache.MedianIdleSeconds != want {
		t.Errorf("idle = %v, want %v", g.Cache.MedianIdleSeconds, want)
	}
	if want := (VisibilityCounts{Any: 1, InlineCode: 1, Indirect: 1}); s.Groups[1].Unseen != want {
		t.Errorf("codex unseen = %+v", s.Groups[1].Unseen)
	}
	wantRules := []RuleStats{{Gate: "danger", Rule: "rm-force", Denied: 2}, {Gate: "danger", Rule: "rm-plain", Held: 1}}
	if !reflect.DeepEqual(s.Rules, wantRules) {
		t.Errorf("rules = %+v", s.Rules)
	}
	wantAsks := []AskStats{{Declined: 1, MedianAnswerSeconds: 20}, {Rule: "rm-plain", Answered: 1, Expired: 1, MedianAnswerSeconds: 10}}
	if !reflect.DeepEqual(s.Asks, wantAsks) {
		t.Errorf("asks = %+v", s.Asks)
	}
	if len(s.Sessions) != 2 || s.Sessions[0].Session != "sa" || s.Sessions[0].Turns != 2 || s.Sessions[0].ColdPrompts != 1 || s.Sessions[0].Refusals != 3 {
		t.Errorf("sessions = %+v", s.Sessions)
	}
}

func TestSummaryProjectFilter(t *testing.T) {
	home, _ := summaryFixture(t)
	s, err := Summarize(home, "p2")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Groups) != 1 || s.Groups[0].Vendor != "codex" || len(s.Sessions) != 1 {
		t.Fatalf("p2 summary = %+v", s)
	}
	if len(s.Asks) != 1 || s.Asks[0].Declined != 1 {
		t.Errorf("p2 asks = %+v", s.Asks)
	}
}

func TestSummaryPathsCarriedOnAndSameCommand(t *testing.T) {
	home := t.TempDir()
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	c := func(s int, verdict, rule, command string) Call {
		call := Call{Kind: KindCall, At: t0.Add(time.Duration(s) * time.Second), Session: "s", Vendor: "codex", Tool: "Bash", Verdict: verdict, Command: command}
		if rule != "" {
			call.Gate, call.Rule = "danger", rule
		}
		return call
	}
	writeFixture(t, home, "s.jsonl",
		c(1, VerdictDeny, "rm-force", "X"),
		c(2, VerdictDeny, "rm-force", "X"), // a verbatim retry
		c(3, VerdictDeny, "git-push-force", "Y"),
		c(4, VerdictAllow, "", "Z"),
		Mark{Kind: KindStop, At: t0.Add(5 * time.Second), Session: "s", Vendor: "codex"},
		c(6, VerdictDeny, "rm-force", "W"),
		c(7, VerdictAllow, "", "V"),
	)
	s, err := Summarize(home, "")
	if err != nil {
		t.Fatal(err)
	}
	got := s.Groups[0].AfterRefusal
	// Refusal 1: same command, same rule, other rule. Refusal 2: other rule. Refusal 3: nothing but an allowed call.
	// Refusal 4, after the stop, carries on in a turn that never started with a prompt row.
	want := PathCounts{Refusals: 4, SameCommand: 1, SameRule: 1, OtherRule: 2, CarriedOn: 2}
	if got != want {
		t.Errorf("paths = %+v, want %+v", got, want)
	}
	if r := s.Groups[0].Recovery; r.Recovered != 4 || r.Tokens != 0 {
		t.Errorf("recovery without requests = %+v", r)
	}
}

func TestSummaryEmptyLog(t *testing.T) {
	s, err := Summarize(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if s.Since != nil || s.Groups == nil || s.Rules == nil || s.Asks == nil || s.Sessions == nil || len(s.Groups) != 0 {
		t.Errorf("empty summary = %+v", s)
	}
}

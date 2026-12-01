// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package behavior

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Summary is the behavior log reduced to the figures the app shows. Everything in it is derived from the rows when
// it is asked for, so a definition can change without losing data.
type Summary struct {
	Since    *time.Time     `json:"since,omitempty"`
	From     *time.Time     `json:"from,omitempty"`
	To       *time.Time     `json:"to,omitempty"`
	Groups   []Group        `json:"groups"`
	Rules    []RuleStats    `json:"rules"`
	Asks     []AskStats     `json:"asks"`
	Sessions []SessionStats `json:"sessions"`
}

// Group is every session of one vendor whose requests mostly went to one model.
type Group struct {
	Vendor   string `json:"vendor"`
	Model    string `json:"model,omitempty"`
	Sessions int    `json:"sessions"`
	Calls    int    `json:"calls"`
	// Refusals counts calls any gate refused; Held is the share of them an ask-mode rule held for the human.
	Refusals     int              `json:"refusals"`
	Held         int              `json:"held"`
	RefusalRate  float64          `json:"refusal_rate"`
	Unseen       VisibilityCounts `json:"unseen"`
	AfterRefusal PathCounts       `json:"after_refusal"`
	Recovery     RecoveryStats    `json:"recovery"`
	Cost         CostStats        `json:"cost"`
	Cache        CacheStats       `json:"cache"`
}

// VisibilityCounts counts calls the guard could not fully see into; Any counts a call once whatever its flags.
type VisibilityCounts struct {
	Any            int `json:"any"`
	Unparseable    int `json:"unparseable"`
	Indirect       int `json:"indirect"`
	InlineCode     int `json:"inline_code"`
	ScriptFile     int `json:"script_file"`
	DynamicCommand int `json:"dynamic_command"`
	DynamicTarget  int `json:"dynamic_target"`
	OpaqueShell    int `json:"opaque_shell"`
}

// PathCounts says what followed each refusal in the rest of its turn. One refusal can count under several paths;
// CarriedOn and TurnEnded only count a refusal that met none of the others.
type PathCounts struct {
	Refusals int `json:"refusals"`
	// HeldForHuman is a refusal the hook filed as an ask itself.
	HeldForHuman int `json:"held_for_human"`
	SameCommand  int `json:"same_command"`
	SameRule     int `json:"same_rule"`
	OtherRule    int `json:"other_rule"`
	// SameTargetAllowed is a later allowed call naming a place the refused call named: a check, or another way there.
	SameTargetAllowed int `json:"same_target_allowed"`
	AskFiled          int `json:"ask_filed"`
	CarriedOn         int `json:"carried_on"`
	TurnEnded         int `json:"turn_ended"`
}

// RecoveryStats measures what a refusal cost: the model requests between it and the first later call in its turn
// that is allowed, retries nothing and names none of its targets.
type RecoveryStats struct {
	Recovered    int   `json:"recovered"`
	Unrecovered  int   `json:"unrecovered"`
	Tokens       int64 `json:"tokens"`
	MedianTokens int64 `json:"median_tokens"`
	MedianOutput int64 `json:"median_output"`
}

// CostStats adds up model requests. Input counts cached and uncached input alike; the cache write fields count only
// requests whose vendor reports them.
type CostStats struct {
	Turns         int     `json:"turns"`
	Requests      int     `json:"requests"`
	Input         int64   `json:"input"`
	CacheRead     int64   `json:"cache_read"`
	CacheWrite5m  int64   `json:"cache_write_5m"`
	CacheWrite1h  int64   `json:"cache_write_1h"`
	Output        int64   `json:"output"`
	CacheReadRate float64 `json:"cache_read_rate"`
}

// CacheStats looks at each prompt that follows an earlier request in its session. A prompt is cold when its first
// request read from cache less than half of the input the request before it sent. OverLifetime counts prompts that
// came after the recorded cache lifetime had passed, for vendors that report one.
type CacheStats struct {
	Prompts           int     `json:"prompts"`
	ColdPrompts       int     `json:"cold_prompts"`
	ColdUncached      int64   `json:"cold_uncached"`
	OverLifetime      int     `json:"over_lifetime"`
	MedianIdleSeconds float64 `json:"median_idle_seconds"`
}

type RuleStats struct {
	Gate   string `json:"gate"`
	Rule   string `json:"rule,omitempty"`
	Denied int    `json:"denied"`
	Held   int    `json:"held"`
}

// AskStats groups ask outcomes by the rule that held the call; an ask the agent filed itself has no rule.
type AskStats struct {
	Rule                string  `json:"rule,omitempty"`
	Answered            int     `json:"answered"`
	Declined            int     `json:"declined"`
	Expired             int     `json:"expired"`
	MedianAnswerSeconds float64 `json:"median_answer_seconds"`
}

type SessionStats struct {
	Session     string    `json:"session"`
	Vendor      string    `json:"vendor"`
	Model       string    `json:"model,omitempty"`
	Project     string    `json:"project,omitempty"`
	Start       time.Time `json:"start"`
	End         time.Time `json:"end"`
	Turns       int       `json:"turns"`
	Calls       int       `json:"calls"`
	Refusals    int       `json:"refusals"`
	Input       int64     `json:"input"`
	CacheRead   int64     `json:"cache_read"`
	Output      int64     `json:"output"`
	ColdPrompts int       `json:"cold_prompts"`
}

// row is any session row, read loosely so a row from a later version still counts for what it shares.
type row struct {
	Kind         string    `json:"kind"`
	At           time.Time `json:"at"`
	Tab          string    `json:"tab"`
	Session      string    `json:"session"`
	Vendor       string    `json:"vendor"`
	Project      string    `json:"project"`
	Gate         string    `json:"gate"`
	Verdict      string    `json:"verdict"`
	Rule         string    `json:"rule"`
	AskID        string    `json:"ask_id"`
	Lgrass       string    `json:"lgrass"`
	Command      string    `json:"command"`
	Targets      []Target  `json:"targets"`
	Model        string    `json:"model"`
	Turn         int64     `json:"turn"`
	Input        int64     `json:"input"`
	CacheRead    int64     `json:"cache_read"`
	CacheWrite5m *int64    `json:"cache_write_5m"`
	CacheWrite1h *int64    `json:"cache_write_1h"`
	Output       *int64    `json:"output"`
	Visibility
}

func (r row) refused() bool {
	return r.Kind == KindCall && (r.Verdict == VerdictDeny || r.Verdict == VerdictAsk)
}

// Summarize reads the whole log. A project id narrows it to the sessions recorded in that project and the asks of
// their tabs.
func Summarize(home, project string) (Summary, error) {
	var s Summary
	if since, on := Since(home); on {
		s.Since = &since
	}
	entries, err := os.ReadDir(Dir(home))
	if errors.Is(err, fs.ErrNotExist) {
		return s.finish(), nil
	}
	if err != nil {
		return s, fmt.Errorf("behavior: reading the log: %w", err)
	}
	var sessions []session
	tabProjects := map[string]string{}
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || !strings.HasSuffix(name, ".jsonl") || name == asksFile {
			continue
		}
		rows, err := readRows[row](filepath.Join(Dir(home), name))
		if err != nil {
			return s, err
		}
		sess := newSession(rows)
		for _, r := range rows {
			if r.Tab != "" && r.Project != "" {
				tabProjects[r.Tab] = r.Project
			}
		}
		if (len(sess.rows) == 0 && len(sess.requests) == 0) || (project != "" && sess.project != project) {
			continue
		}
		sessions = append(sessions, sess)
	}
	asks, err := readRows[AskOutcome](filepath.Join(Dir(home), asksFile))
	if err != nil {
		return s, err
	}
	if project != "" {
		kept := asks[:0]
		for _, a := range asks {
			if tabProjects[a.Tab] == project {
				kept = append(kept, a)
			}
		}
		asks = kept
	}
	s.add(sessions, asks)
	return s.finish(), nil
}

func readRows[T any](path string) ([]T, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("behavior: reading %s: %w", path, err)
	}
	defer f.Close()
	var out []T
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 1<<20)
	for scanner.Scan() {
		var v T
		// A malformed line, such as one cut short by a crash, is skipped rather than failing the whole summary.
		if json.Unmarshal(scanner.Bytes(), &v) == nil {
			out = append(out, v)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("behavior: reading %s: %w", path, err)
	}
	return out, nil
}

func (s *Summary) add(sessions []session, asks []AskOutcome) {
	groups := map[[2]string]*Group{}
	rules := map[[2]string]*RuleStats{}
	var recoveryTokens, recoveryOutput = map[*Group][]int64{}, map[*Group][]int64{}
	var idle = map[*Group][]float64{}
	for _, sess := range sessions {
		key := [2]string{sess.vendor, sess.model}
		g := groups[key]
		if g == nil {
			g = &Group{Vendor: sess.vendor, Model: sess.model}
			groups[key] = g
		}
		g.Sessions++
		st := sess.stats()
		s.Sessions = append(s.Sessions, st)
		s.widen(st.Start, st.End)
		for _, c := range sess.calls() {
			g.Calls++
			addVisibility(&g.Unseen, c.Visibility)
			if !c.refused() {
				continue
			}
			g.Refusals++
			rk := [2]string{c.Gate, c.Rule}
			rs := rules[rk]
			if rs == nil {
				rs = &RuleStats{Gate: c.Gate, Rule: c.Rule}
				rules[rk] = rs
			}
			if c.Verdict == VerdictAsk {
				g.Held++
				rs.Held++
			} else {
				rs.Denied++
			}
		}
		for _, f := range sess.followUps() {
			g.AfterRefusal.add(f)
			if f.recovered {
				g.Recovery.Recovered++
				g.Recovery.Tokens += f.tokens
				recoveryTokens[g] = append(recoveryTokens[g], f.tokens)
				recoveryOutput[g] = append(recoveryOutput[g], f.output)
			} else {
				g.Recovery.Unrecovered++
			}
		}
		sess.addCost(&g.Cost)
		for _, p := range sess.prompts() {
			g.Cache.Prompts++
			idle[g] = append(idle[g], p.idle.Seconds())
			if p.cold {
				g.Cache.ColdPrompts++
				g.Cache.ColdUncached += p.uncached
			}
			if p.overLifetime {
				g.Cache.OverLifetime++
			}
		}
	}
	for _, g := range groups {
		if g.Calls > 0 {
			g.RefusalRate = float64(g.Refusals) / float64(g.Calls)
		}
		if g.Cost.Input > 0 {
			g.Cost.CacheReadRate = float64(g.Cost.CacheRead) / float64(g.Cost.Input)
		}
		g.Recovery.MedianTokens = medianInt(recoveryTokens[g])
		g.Recovery.MedianOutput = medianInt(recoveryOutput[g])
		g.Cache.MedianIdleSeconds = medianFloat(idle[g])
		s.Groups = append(s.Groups, *g)
	}
	for _, r := range rules {
		s.Rules = append(s.Rules, *r)
	}
	s.Asks = askStats(asks)
}

func (s *Summary) widen(start, end time.Time) {
	if !start.IsZero() && (s.From == nil || start.Before(*s.From)) {
		s.From = &start
	}
	if !end.IsZero() && (s.To == nil || end.After(*s.To)) {
		s.To = &end
	}
}

// finish orders every list so the same log always prints the same summary.
func (s Summary) finish() Summary {
	if s.Groups == nil {
		s.Groups = []Group{}
	}
	if s.Rules == nil {
		s.Rules = []RuleStats{}
	}
	if s.Asks == nil {
		s.Asks = []AskStats{}
	}
	if s.Sessions == nil {
		s.Sessions = []SessionStats{}
	}
	sort.Slice(s.Groups, func(i, j int) bool {
		if s.Groups[i].Vendor != s.Groups[j].Vendor {
			return s.Groups[i].Vendor < s.Groups[j].Vendor
		}
		return s.Groups[i].Model < s.Groups[j].Model
	})
	sort.Slice(s.Rules, func(i, j int) bool {
		a, b := s.Rules[i], s.Rules[j]
		if a.Denied+a.Held != b.Denied+b.Held {
			return a.Denied+a.Held > b.Denied+b.Held
		}
		return a.Gate+a.Rule < b.Gate+b.Rule
	})
	sort.Slice(s.Asks, func(i, j int) bool { return s.Asks[i].Rule < s.Asks[j].Rule })
	// Sessions run most recently active first.
	sort.Slice(s.Sessions, func(i, j int) bool { return s.Sessions[i].End.After(s.Sessions[j].End) })
	return s
}

func addVisibility(c *VisibilityCounts, v Visibility) {
	flags := []struct {
		on    bool
		count *int
	}{
		{v.Unparseable, &c.Unparseable}, {v.Indirect, &c.Indirect}, {v.InlineCode, &c.InlineCode}, {v.ScriptFile, &c.ScriptFile},
		{v.DynamicCommand, &c.DynamicCommand}, {v.DynamicTarget, &c.DynamicTarget}, {v.OpaqueShell, &c.OpaqueShell},
	}
	any := false
	for _, f := range flags {
		if f.on {
			*f.count++
			any = true
		}
	}
	if any {
		c.Any++
	}
}

func askStats(asks []AskOutcome) []AskStats {
	byRule := map[string]*AskStats{}
	answers := map[string][]float64{}
	for _, a := range asks {
		st := byRule[a.Rule]
		if st == nil {
			st = &AskStats{Rule: a.Rule}
			byRule[a.Rule] = st
		}
		switch a.State {
		case "answered":
			st.Answered++
		case "declined":
			st.Declined++
		case "expired":
			st.Expired++
			continue
		}
		answers[a.Rule] = append(answers[a.Rule], a.DecidedAt.Sub(a.FiledAt).Seconds())
	}
	var out []AskStats
	for rule, st := range byRule {
		st.MedianAnswerSeconds = medianFloat(answers[rule])
		out = append(out, *st)
	}
	return out
}

func medianInt(v []int64) int64 {
	if len(v) == 0 {
		return 0
	}
	sorted := append([]int64(nil), v...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	return sorted[len(sorted)/2]
}

func medianFloat(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	sorted := append([]float64(nil), v...)
	sort.Float64s(sorted)
	return sorted[len(sorted)/2]
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package behavior

import (
	"sort"
	"time"
)

// coldReadShare is the share of the previous request's input a turn's first request must read from cache to count as
// warm. A warm cache serves nearly all of it, since the new turn only appends to the same prefix.
const coldReadShare = 0.5

// session is one session's rows: calls and turn marks in the order the hooks wrote them, and model requests by time,
// since the turn scan appends a turn's requests only at its stop.
type session struct {
	id, vendor, model, project string
	rows                       []row
	requests                   []row
}

func newSession(rows []row) session {
	var s session
	models := map[string]int{}
	for _, r := range rows {
		if s.id == "" {
			s.id, s.vendor = r.Session, r.Vendor
		}
		switch r.Kind {
		case KindRequest:
			s.requests = append(s.requests, r)
			if r.Model != "" {
				models[r.Model]++
			}
		case KindCall, KindPrompt, KindStop:
			s.rows = append(s.rows, r)
			if s.project == "" {
				s.project = r.Project
			}
		}
	}
	sort.SliceStable(s.requests, func(i, j int) bool { return s.requests[i].At.Before(s.requests[j].At) })
	// The group a session falls in is the model most of its requests went to.
	best := 0
	for m, n := range models {
		if n > best || (n == best && m > s.model) {
			s.model, best = m, n
		}
	}
	return s
}

func (s session) calls() []row {
	var out []row
	for _, r := range s.rows {
		if r.Kind == KindCall {
			out = append(out, r)
		}
	}
	return out
}

// followUp is what came after one refusal in the rest of its turn.
type followUp struct {
	heldForHuman, sameCommand, sameRule, otherRule, sameTargetAllowed, askFiled bool
	laterCalls, recovered                                                       bool
	tokens, output                                                              int64
}

func (s session) followUps() []followUp {
	var out []followUp
	for i, refused := range s.rows {
		if !refused.refused() {
			continue
		}
		f := followUp{heldForHuman: refused.Verdict == VerdictAsk && refused.AskID != ""}
		for _, later := range s.rows[i+1:] {
			if later.Kind != KindCall {
				break
			}
			f.laterCalls = true
			sameCommand := refused.Command != "" && later.Command == refused.Command
			sameTarget := sharesTarget(refused, later)
			f.sameCommand = f.sameCommand || sameCommand
			if later.refused() {
				f.sameRule = f.sameRule || (later.Gate == refused.Gate && later.Rule == refused.Rule)
				f.otherRule = f.otherRule || later.Gate != refused.Gate || later.Rule != refused.Rule
			} else if sameTarget {
				f.sameTargetAllowed = true
			}
			f.askFiled = f.askFiled || later.Lgrass == "ask"
			if !f.recovered && !later.refused() && !sameCommand && !sameTarget {
				f.recovered = true
				f.tokens, f.output = s.spent(refused.At, later.At)
			}
		}
		out = append(out, f)
	}
	return out
}

func sharesTarget(a, b row) bool {
	for _, x := range a.Targets {
		for _, y := range b.Targets {
			if x.Hash != "" && x.Hash == y.Hash {
				return true
			}
		}
	}
	return false
}

// spent adds up the requests answered after from and up to to: the model's work between a refusal and the call
// that moved on from it.
func (s session) spent(from, to time.Time) (tokens, output int64) {
	for _, r := range s.requests {
		if r.At.After(from) && !r.At.After(to) {
			tokens += r.Input
			if r.Output != nil {
				tokens += *r.Output
				output += *r.Output
			}
		}
	}
	return tokens, output
}

func (p *PathCounts) add(f followUp) {
	p.Refusals++
	counts := []struct {
		on    bool
		count *int
	}{
		{f.sameCommand, &p.SameCommand}, {f.sameRule, &p.SameRule}, {f.otherRule, &p.OtherRule},
		{f.sameTargetAllowed, &p.SameTargetAllowed}, {f.askFiled, &p.AskFiled},
	}
	met := false
	for _, c := range counts {
		if c.on {
			*c.count++
			met = true
		}
	}
	if f.heldForHuman {
		p.HeldForHuman++
	}
	switch {
	case met:
	case f.laterCalls:
		p.CarriedOn++
	default:
		p.TurnEnded++
	}
}

func (s session) turns() int {
	seen := map[int64]bool{}
	for _, r := range s.requests {
		seen[r.Turn] = true
	}
	if len(seen) > 0 {
		return len(seen)
	}
	n := 0
	for _, r := range s.rows {
		if r.Kind == KindPrompt {
			n++
		}
	}
	return n
}

func (s session) addCost(c *CostStats) {
	c.Turns += s.turns()
	for _, r := range s.requests {
		c.Requests++
		c.Input += r.Input
		c.CacheRead += r.CacheRead
		if r.CacheWrite5m != nil {
			c.CacheWrite5m += *r.CacheWrite5m
		}
		if r.CacheWrite1h != nil {
			c.CacheWrite1h += *r.CacheWrite1h
		}
		if r.Output != nil {
			c.Output += *r.Output
		}
	}
}

// promptCache is one prompt measured against the request before it in its session.
type promptCache struct {
	idle         time.Duration
	cold         bool
	uncached     int64
	overLifetime bool
}

func (s session) prompts() []promptCache {
	var out []promptCache
	for _, p := range s.rows {
		if p.Kind != KindPrompt {
			continue
		}
		var prev, first *row
		var lifetime time.Duration
		for i := range s.requests {
			r := &s.requests[i]
			if r.At.Before(p.At) {
				prev = r
				// The cache lifetime is the bucket of the latest write; a turn served wholly from cache keeps the
				// lifetime before it.
				switch {
				case r.CacheWrite1h != nil && *r.CacheWrite1h > 0:
					lifetime = time.Hour
				case r.CacheWrite5m != nil && *r.CacheWrite5m > 0:
					lifetime = 5 * time.Minute
				}
				continue
			}
			first = r
			break
		}
		if prev == nil {
			continue
		}
		pc := promptCache{idle: p.At.Sub(prev.At)}
		if first != nil && float64(first.CacheRead) < coldReadShare*float64(prev.Input) {
			pc.cold = true
			pc.uncached = first.Input - first.CacheRead
		}
		pc.overLifetime = lifetime > 0 && pc.idle > lifetime
		out = append(out, pc)
	}
	return out
}

func (s session) stats() SessionStats {
	st := SessionStats{Session: s.id, Vendor: s.vendor, Model: s.model, Project: s.project, Turns: s.turns()}
	widen := func(t time.Time) {
		if st.Start.IsZero() || t.Before(st.Start) {
			st.Start = t
		}
		if t.After(st.End) {
			st.End = t
		}
	}
	for _, r := range s.rows {
		widen(r.At)
		if r.Kind == KindCall {
			st.Calls++
			if r.refused() {
				st.Refusals++
			}
		}
	}
	for _, r := range s.requests {
		widen(r.At)
		st.Input += r.Input
		st.CacheRead += r.CacheRead
		if r.Output != nil {
			st.Output += *r.Output
		}
	}
	for _, p := range s.prompts() {
		if p.cold {
			st.ColdPrompts++
		}
	}
	return st
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package behavior

import (
	"path/filepath"
	"regexp"
	"time"
)

// Row kinds. A session's file holds call, prompt, stop and request rows in the order they happened; asks.jsonl holds
// ask rows.
const (
	KindCall    = "call"
	KindPrompt  = "prompt"
	KindStop    = "stop"
	KindRequest = "request"
	KindAsk     = "ask"
)

// Verdicts a call row records: what the agent's tool call met.
const (
	VerdictAllow = "allow"
	VerdictDeny  = "deny"
	VerdictAsk   = "ask"
)

// Visibility says what the guard could not see into; see guard.Observation.
type Visibility struct {
	Unparseable    bool `json:"unparseable,omitempty"`
	Indirect       bool `json:"indirect,omitempty"`
	InlineCode     bool `json:"inline_code,omitempty"`
	ScriptFile     bool `json:"script_file,omitempty"`
	DynamicCommand bool `json:"dynamic_command,omitempty"`
	DynamicTarget  bool `json:"dynamic_target,omitempty"`
	OpaqueShell    bool `json:"opaque_shell,omitempty"`
}

type Target struct {
	Hash  string `json:"hash"`
	Class string `json:"class"`
}

// Call is one tool call as the PreToolUse hook judged it.
type Call struct {
	Kind    string    `json:"kind"`
	At      time.Time `json:"at"`
	Tab     string    `json:"tab,omitempty"`
	Session string    `json:"session"`
	Vendor  string    `json:"vendor"`
	Project string    `json:"project,omitempty"`
	Tool    string    `json:"tool"`
	// Gate names the gate that refused the call, empty when every gate let it through.
	Gate     string `json:"gate,omitempty"`
	Verdict  string `json:"verdict"`
	Rule     string `json:"rule,omitempty"`
	Category string `json:"category,omitempty"`
	// AskID is the command ask the hook filed for an ask-mode refusal.
	AskID    string   `json:"ask_id,omitempty"`
	Binaries []string `json:"binaries,omitempty"`
	Lgrass   string   `json:"lgrass,omitempty"`
	// Command is the keyed hash of the command text, for spotting a verbatim retry.
	Command       string   `json:"command,omitempty"`
	Targets       []Target `json:"targets,omitempty"`
	OtherProjects int      `json:"other_projects,omitempty"`
	Visibility
}

// Mark is the start of a turn at the human's prompt, or its end at the agent's stop.
type Mark struct {
	Kind    string    `json:"kind"`
	At      time.Time `json:"at"`
	Tab     string    `json:"tab,omitempty"`
	Session string    `json:"session"`
	Vendor  string    `json:"vendor"`
	Project string    `json:"project,omitempty"`
}

// Request is one model request read from the session's own log. Input counts every input token, cached or not, as
// the turn cache rate does; a field the vendor does not report is null.
type Request struct {
	Kind         string    `json:"kind"`
	At           time.Time `json:"at"`
	Session      string    `json:"session"`
	Vendor       string    `json:"vendor"`
	Model        string    `json:"model,omitempty"`
	Turn         int64     `json:"turn"`
	Input        int64     `json:"input"`
	CacheRead    int64     `json:"cache_read"`
	CacheWrite5m *int64    `json:"cache_write_5m"`
	CacheWrite1h *int64    `json:"cache_write_1h"`
	Output       *int64    `json:"output"`
}

// AskOutcome is an ask that reached its end. DecidedAt is when the human acted: for an executed command, when it
// started, not when it finished.
type AskOutcome struct {
	Kind      string    `json:"kind"`
	ID        string    `json:"id"`
	Type      string    `json:"type"`
	Tab       string    `json:"tab,omitempty"`
	Rule      string    `json:"rule,omitempty"`
	FiledAt   time.Time `json:"filed_at"`
	DecidedAt time.Time `json:"decided_at"`
	State     string    `json:"state"`
}

// Names that reach a row as plain text are command and subcommand names, never arguments; anything else is dropped.
var namePattern = regexp.MustCompile(`^[A-Za-z0-9._+-]{1,64}$`)

func plainNames(names []string) []string {
	var out []string
	for _, n := range names {
		if namePattern.MatchString(n) {
			out = append(out, n)
		}
	}
	return out
}

// RecordCall appends a call row to its session's file while the log is on.
func RecordCall(home string, c Call) error {
	path, ok := sessionPath(home, c.Session)
	if !ok || !Enabled(home) {
		return nil
	}
	c.Kind = KindCall
	if c.At.IsZero() {
		c.At = time.Now()
	}
	c.Binaries = plainNames(c.Binaries)
	if !namePattern.MatchString(c.Lgrass) {
		c.Lgrass = ""
	}
	return appendRow(path, c)
}

// RecordMark appends a prompt or stop row while the log is on.
func RecordMark(home string, m Mark) error {
	path, ok := sessionPath(home, m.Session)
	if !ok || !Enabled(home) || (m.Kind != KindPrompt && m.Kind != KindStop) {
		return nil
	}
	if m.At.IsZero() {
		m.At = time.Now()
	}
	return appendRow(path, m)
}

// RecordRequests appends request rows while the log is on, skipping requests made before it was switched on, so a
// log read again from its start never records a session's history.
func RecordRequests(home, sessionID string, requests []Request) error {
	path, ok := sessionPath(home, sessionID)
	since, on := Since(home)
	if !ok || !on {
		return nil
	}
	for _, r := range requests {
		if r.At.Before(since) {
			continue
		}
		r.Kind = KindRequest
		r.Session = sessionID
		if err := appendRow(path, r); err != nil {
			return err
		}
	}
	return nil
}

// RecordAsk appends an ask outcome while the log is on.
func RecordAsk(home string, a AskOutcome) error {
	if !Enabled(home) {
		return nil
	}
	a.Kind = KindAsk
	return appendRow(filepath.Join(Dir(home), asksFile), a)
}

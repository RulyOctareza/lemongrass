// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package agentusage

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/faizalv/lemongrass/internal/agentconf"
	"github.com/faizalv/lemongrass/internal/behavior"
)

// Turn is one exchange from a human prompt to the agent's stop: the input all its model requests sent, and how much
// of that input the vendor served from its prompt cache.
type Turn struct {
	// Number counts the turn within its session, so the window of recent turns keeps its place as it rolls.
	Number    int64 `json:"turn"`
	EndedAt   int64 `json:"ended_at"`
	Input     int64 `json:"input_tokens"`
	CacheRead int64 `json:"cache_read_tokens"`
}

const turnsKept = 10

// A turn log nobody has written for this long belongs to a session that is gone.
const turnLogKeep = 3 * 24 * time.Hour

// turnLog is one session's scan of its log, kept per session so a tab that switches back to an earlier session
// carries on from where it stopped instead of reading the log again. A long Claude session's last ten turns can span tens of MB,
// so each Stop reads only the bytes added since the previous one, and the hashes around the offset catch a log that
// was replaced or truncated underneath it.
type turnLog struct {
	Session      string `json:"session"`
	Vendor       string `json:"vendor"`
	Path         string `json:"path"`
	Offset       int64  `json:"offset"`
	HeadHash     string `json:"head_hash"`
	BoundaryHash string `json:"boundary_hash"`
	// LastMessage identifies the latest request counted, since Claude writes one message over several lines that
	// repeat its usage and Codex can log the same usage twice: a Claude message id, or Codex's running token total.
	LastMessage string `json:"last_message,omitempty"`
	// Turns ends with the current turn, which may still be empty or growing.
	Turns []Turn `json:"turns"`
	// LoggedAt is the time of the latest request handed to the behavior log, kept across a rescan so a log read
	// again from its start never records a request twice.
	LoggedAt time.Time `json:"logged_at,omitzero"`
	// Model is the latest model a Codex rollout named, which its token counts do not carry.
	Model string `json:"model,omitempty"`
	// requests are the requests read in this scan, for the behavior log.
	requests []behavior.Request
}

// requestUsage is one model request as a vendor's log reports it; a nil field is one the vendor does not report.
type requestUsage struct {
	input, cacheRead         int64
	write5m, write1h, output *int64
	model                    string
}

// Turn logs sit in the context directory because the app watches it for changes, and the name carries a dot, so
// ReadContexts never takes one for a tab's context record.
func turnsPath(home, sessionID string) string {
	return filepath.Join(ContextDir(home), sessionID+".turns.json")
}

// Before turn logs were kept per session, each tab had one, named by its tab id.
func legacyTurnsPath(home, tabID string) string {
	return filepath.Join(ContextDir(home), tabID+".turns.json")
}

// RecordTurns brings the tab's turn log up to date with its session log: a Claude transcript, an Antigravity
// transcript or a Codex rollout.
func RecordTurns(home, tabID, sessionID, vendor, logPath string) error {
	if !tabIDPattern.MatchString(tabID) || !sessionIDPattern.MatchString(sessionID) || logPath == "" {
		return nil
	}
	var parse func(*turnLog, []byte)
	switch vendor {
	case "claude":
		parse = claudeTurnLine
	case agyVendor:
		parse = agyTurnLine
	case codexVendor:
		name := filepath.Base(logPath)
		if !strings.HasPrefix(name, "rollout-") || !strings.HasSuffix(name, "-"+sessionID+".jsonl") {
			return nil
		}
		parse = codexTurnLine
	default:
		return nil
	}
	f, err := os.Open(logPath)
	if err != nil {
		return nil
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	path := turnsPath(home, sessionID)
	old, err := readTurnLog(path)
	if err != nil {
		// A tab's log from before is adopted rather than rebuilt from the session log, so its kept turns are
		// numbered from 1 once.
		if legacy, err := readTurnLog(legacyTurnsPath(home, tabID)); err == nil && legacy.Session == sessionID {
			old = legacy
			for i := range old.Turns {
				old.Turns[i].Number = int64(i + 1)
			}
		}
	}
	log := old
	log.Turns = append([]Turn(nil), old.Turns...)
	if log.Session != sessionID || log.Vendor != vendor || log.Path != logPath || log.Offset > info.Size() ||
		log.HeadHash != rangeHash(f, 0, min(log.Offset, 256)) ||
		log.BoundaryHash != rangeHash(f, max(log.Offset-256, 0), log.Offset) {
		log = turnLog{Session: sessionID, Vendor: vendor, Path: logPath, LoggedAt: old.LoggedAt}
	}
	if _, err := f.Seek(log.Offset, io.SeekStart); err != nil {
		return nil
	}
	reader := bufio.NewReaderSize(io.LimitReader(f, info.Size()-log.Offset), 1<<20)
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			// A partial last line is read again on the next Stop, once the agent has finished writing it.
			break
		}
		log.Offset += int64(len(line))
		parse(&log, line)
	}
	if len(log.requests) > 0 && behavior.RecordRequests(home, sessionID, log.requests) == nil {
		log.LoggedAt = log.requests[len(log.requests)-1].At
	}
	if n := len(log.Turns); n > turnsKept+1 {
		log.Turns = log.Turns[n-turnsKept-1:]
	}
	log.HeadHash = rangeHash(f, 0, min(log.Offset, 256))
	log.BoundaryHash = rangeHash(f, max(log.Offset-256, 0), log.Offset)
	data, err := json.Marshal(log)
	if err != nil {
		return err
	}
	if prev, err := os.ReadFile(path); err == nil && bytes.Equal(prev, append(data, '\n')) {
		return nil
	}
	if err := agentconf.WriteAtomic(path, append(data, '\n'), 0o600); err != nil {
		return err
	}
	pruneContexts(home, time.Now())
	return nil
}

// MergeTurns returns the latest completed turns, oldest first, of each tab whose log belongs to the session the tab
// is registered with now, so a switched conversation never shows turns from the one before.
func MergeTurns(home string, sessions map[string]string) map[string][]Turn {
	out := map[string][]Turn{}
	for tabID, sessionID := range sessions {
		if !tabIDPattern.MatchString(tabID) || !sessionIDPattern.MatchString(sessionID) {
			continue
		}
		log, err := readTurnLog(turnsPath(home, sessionID))
		if err != nil || log.Session != sessionID {
			continue
		}
		var turns []Turn
		for _, t := range log.Turns {
			if t.Input > 0 {
				turns = append(turns, t)
			}
		}
		if n := len(turns); n > turnsKept {
			turns = turns[n-turnsKept:]
		}
		if len(turns) > 0 {
			out[tabID] = turns
		}
	}
	return out
}

func readTurnLog(path string) (turnLog, error) {
	var log turnLog
	data, err := os.ReadFile(path)
	if err != nil {
		return log, err
	}
	err = json.Unmarshal(data, &log)
	return log, err
}

func rangeHash(f *os.File, start, end int64) string {
	data := make([]byte, max(end-start, 0))
	if _, err := f.ReadAt(data, start); err != nil && len(data) > 0 {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// startTurn opens a new turn, reusing the current one when no request was made in it, such as after a slash command
// or an interruption.
func (l *turnLog) startTurn() {
	n := len(l.Turns)
	if n > 0 && l.Turns[n-1].Input == 0 {
		return
	}
	next := int64(1)
	if n > 0 {
		next = l.Turns[n-1].Number + 1
	}
	l.Turns = append(l.Turns, Turn{Number: next})
}

// addRequest counts one model request in the current turn and keeps it for the behavior log when it is newer than
// the last request logged. Requests before the first prompt in the log, such as those of a resumed session's earlier
// part, belong to no turn.
func (l *turnLog) addRequest(u requestUsage, at string) {
	n := len(l.Turns)
	if n == 0 || u.input <= 0 {
		return
	}
	t := &l.Turns[n-1]
	t.Input += u.input
	t.CacheRead += u.cacheRead
	ts, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return
	}
	t.EndedAt = ts.Unix()
	if !ts.After(l.LoggedAt) {
		return
	}
	l.requests = append(l.requests, behavior.Request{
		At: ts, Vendor: l.Vendor, Model: u.model, Turn: t.Number, Input: u.input, CacheRead: u.cacheRead,
		CacheWrite5m: u.write5m, CacheWrite1h: u.write1h, Output: u.output,
	})
}

type claudeLogLine struct {
	Type             string `json:"type"`
	Timestamp        string `json:"timestamp"`
	IsMeta           bool   `json:"isMeta"`
	IsSidechain      bool   `json:"isSidechain"`
	IsCompactSummary bool   `json:"isCompactSummary"`
	Message          *struct {
		ID      string          `json:"id"`
		Model   string          `json:"model"`
		Content json.RawMessage `json:"content"`
		Usage   *struct {
			Input         int64 `json:"input_tokens"`
			CacheCreation int64 `json:"cache_creation_input_tokens"`
			CacheRead     int64 `json:"cache_read_input_tokens"`
			Output        int64 `json:"output_tokens"`
			// Split is the cache write by lifetime; older transcripts lack it.
			Split *struct {
				Write5m int64 `json:"ephemeral_5m_input_tokens"`
				Write1h int64 `json:"ephemeral_1h_input_tokens"`
			} `json:"cache_creation"`
		} `json:"usage"`
	} `json:"message"`
}

// claudeTurnLine reads one Claude Code transcript line. A turn starts at a prompt line, a user line that is not only
// tool results; input is every request's uncached input, cache writes and cache reads.
func claudeTurnLine(l *turnLog, raw []byte) {
	if !bytes.Contains(raw, []byte(`"user"`)) && !bytes.Contains(raw, []byte(`"assistant"`)) {
		return
	}
	var line claudeLogLine
	if json.Unmarshal(raw, &line) != nil || line.Message == nil || line.IsSidechain {
		return
	}
	switch line.Type {
	case "user":
		if !line.IsMeta && !line.IsCompactSummary && claudePrompt(line.Message.Content) {
			l.startTurn()
		}
	case "assistant":
		u := line.Message.Usage
		if u == nil || line.Message.ID == "" || line.Message.ID == l.LastMessage {
			return
		}
		l.LastMessage = line.Message.ID
		// Every line of one message repeats its final usage, so the first line seen is complete.
		req := requestUsage{input: u.Input + u.CacheCreation + u.CacheRead, cacheRead: u.CacheRead, output: &u.Output, model: line.Message.Model}
		if u.Split != nil {
			req.write5m, req.write1h = &u.Split.Write5m, &u.Split.Write1h
		}
		l.addRequest(req, line.Timestamp)
	}
}

func claudePrompt(content json.RawMessage) bool {
	content = bytes.TrimSpace(content)
	if len(content) > 0 && content[0] == '"' {
		return true
	}
	var blocks []struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(content, &blocks) != nil {
		return false
	}
	for _, b := range blocks {
		if b.Type != "tool_result" {
			return true
		}
	}
	return false
}

type agyLogStep struct {
	Source    string `json:"source"`
	Type      string `json:"type"`
	CreatedAt string `json:"created_at"`
	Input     int64  `json:"input_tokens"`
	CacheRead int64  `json:"cache_read_tokens"`
	Output    *int64 `json:"output_tokens"`
}

// agyTurnLine reads one Antigravity transcript step. Its input_tokens counts only the uncached part, so a request's
// input is input_tokens plus cache_read_tokens.
func agyTurnLine(l *turnLog, raw []byte) {
	if !bytes.Contains(raw, []byte(`"USER_INPUT"`)) && !bytes.Contains(raw, []byte(`"PLANNER_RESPONSE"`)) {
		return
	}
	var step agyLogStep
	if json.Unmarshal(raw, &step) != nil {
		return
	}
	switch {
	case step.Source == "USER_EXPLICIT" && step.Type == "USER_INPUT":
		l.startTurn()
	case step.Source == "MODEL" && step.Type == "PLANNER_RESPONSE":
		l.addRequest(requestUsage{input: step.Input + step.CacheRead, cacheRead: step.CacheRead, output: step.Output}, step.CreatedAt)
	}
}

type codexLogLine struct {
	Timestamp string `json:"timestamp"`
	Type      string `json:"type"`
	Payload   struct {
		Type            string `json:"type"`
		Model           string `json:"model"`
		TurnAttribution *struct {
			Trigger string `json:"turn_trigger"`
		} `json:"turn_attribution"`
		Info *struct {
			Total *struct {
				Tokens int64 `json:"total_tokens"`
			} `json:"total_token_usage"`
			Last *struct {
				Input  int64  `json:"input_tokens"`
				Cached int64  `json:"cached_input_tokens"`
				Output *int64 `json:"output_tokens"`
			} `json:"last_token_usage"`
		} `json:"info"`
	} `json:"payload"`
}

// codexTurnLine reads one Codex rollout line. A turn starts when the human starts a task, and each token_count is
// one response, whose input_tokens already includes its cached_input_tokens.
func codexTurnLine(l *turnLog, raw []byte) {
	if !bytes.Contains(raw, []byte(`"task_started"`)) && !bytes.Contains(raw, []byte(`"token_count"`)) && !bytes.Contains(raw, []byte(`"turn_context"`)) {
		return
	}
	var line codexLogLine
	if json.Unmarshal(raw, &line) != nil {
		return
	}
	if line.Type == "turn_context" {
		if line.Payload.Model != "" {
			l.Model = line.Payload.Model
		}
		return
	}
	if line.Type != "event_msg" {
		return
	}
	switch line.Payload.Type {
	case "task_started":
		if a := line.Payload.TurnAttribution; a == nil || a.Trigger == "user" {
			l.startTurn()
		}
	case "token_count":
		info := line.Payload.Info
		if info == nil || info.Total == nil || info.Last == nil {
			return
		}
		total := strconv.FormatInt(info.Total.Tokens, 10)
		if total == l.LastMessage {
			return
		}
		l.LastMessage = total
		l.addRequest(requestUsage{input: info.Last.Input, cacheRead: info.Last.Cached, output: info.Last.Output, model: l.Model}, line.Timestamp)
	}
}

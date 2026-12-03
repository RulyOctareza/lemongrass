// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package agentusage

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// CompactionEnv is set to CompactionManaged in the environment of a tab lemongrass launched with the vendor's
// compaction point raised to the top of its window. The statusline and hook processes inherit it, and a managed
// tab's record carries no compaction point, so the app shows the long-session levels instead.
const (
	CompactionEnv     = "LGRASS_COMPACTION"
	CompactionManaged = "managed"
)

// Antigravity has no compaction setting. It reports a 1,048,576-token window but compacted right after 511,822 tokens
// in an observed session, so this is where its summary replaces the conversation.
const agyCompactAt = 512_000

// Claude Code documents compaction at "about 367K" for its 400K default window and "about 967K" for a 1M window and
// gives no formula, so the point is taken as the window minus this gap.
const claudeCompactGap = 33_000

// The default compaction window on a 1M-context model; smaller models compact at their own window.
const (
	claudeLongWindow    = 1_000_000
	claudeDefaultWindow = 400_000
)

// getenv reads the session's environment, which the statusline and hook processes inherit from the agent.
var getenv = os.Getenv

// claudeCompactAt returns the token count at which Claude Code will auto-compact this session, 0 when lemongrass
// manages compaction, the user turned it off, or the window is unknown. It reads only what Claude Code documents for
// the user: the session's environment and the user, project and local settings files. Managed settings are not
// read, so an administrator's window can differ from the one shown.
func claudeCompactAt(home, projectDir, model string, window int64) int64 {
	if window <= 0 || getenv(CompactionEnv) == CompactionManaged {
		return 0
	}
	if truthy(getenv("DISABLE_AUTO_COMPACT")) || truthy(getenv("DISABLE_COMPACT")) {
		return 0
	}
	enabled, configured := claudeSettingsWindow(home, projectDir, model)
	if !enabled {
		return 0
	}
	// The variable outranks the settings keys and the /autocompact command.
	if v, ok := parseTokens(getenv("CLAUDE_CODE_AUTO_COMPACT_WINDOW")); ok {
		configured = v
	}
	if configured == 0 {
		configured = window
		if window >= claudeLongWindow {
			configured = claudeDefaultWindow
		}
	}
	return max(min(configured, window)-claudeCompactGap, 0)
}

// claudeSettingsWindow merges autoCompactEnabled and the compaction window from the settings scopes, lowest first, so
// a later scope's key replaces an earlier one's. A model's own modelSettings window, which /autocompact writes,
// replaces the general autoCompactWindow of the same scope.
func claudeSettingsWindow(home, projectDir, model string) (enabled bool, window int64) {
	configDir := getenv("CLAUDE_CONFIG_DIR")
	if configDir == "" {
		configDir = filepath.Join(home, ".claude")
	}
	files := []string{filepath.Join(configDir, "settings.json")}
	if projectDir != "" {
		files = append(files, filepath.Join(projectDir, ".claude", "settings.json"),
			filepath.Join(projectDir, ".claude", "settings.local.json"))
	}
	enabled = true
	base := baseModel(model)
	for _, path := range files {
		var s struct {
			AutoCompactEnabled *bool           `json:"autoCompactEnabled"`
			AutoCompactWindow  json.RawMessage `json:"autoCompactWindow"`
			ModelSettings      map[string]struct {
				AutoCompactWindow json.RawMessage `json:"autoCompactWindow"`
			} `json:"modelSettings"`
		}
		data, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(data, &s) != nil {
			continue
		}
		if s.AutoCompactEnabled != nil {
			enabled = *s.AutoCompactEnabled
		}
		if v, ok := rawTokens(s.AutoCompactWindow); ok {
			window = v
		}
		for name, m := range s.ModelSettings {
			if baseModel(name) != base {
				continue
			}
			if v, ok := rawTokens(m.AutoCompactWindow); ok {
				window = v
			}
		}
	}
	return enabled, window
}

// baseModel drops a context-size suffix such as "[1m]" that a model id can carry.
func baseModel(id string) string {
	if i := strings.IndexByte(id, '['); i >= 0 {
		id = id[:i]
	}
	return strings.ToLower(strings.TrimSpace(id))
}

// rawTokens reads a window stored in a settings file: a number of tokens, or a string with a k or M suffix. "auto"
// and anything unreadable leave the window to the default.
func rawTokens(raw json.RawMessage) (int64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var n float64
	if json.Unmarshal(raw, &n) == nil {
		return int64(n), n > 0
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return parseTokens(s)
	}
	return 0, false
}

// parseTokens reads "400000", "400k" or "1M". A bare number is a token count, as the environment variable takes it.
func parseTokens(s string) (int64, bool) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" || s == "auto" {
		return 0, false
	}
	scale := 1.0
	switch {
	case strings.HasSuffix(s, "k"):
		scale, s = 1_000, strings.TrimSuffix(s, "k")
	case strings.HasSuffix(s, "m"):
		scale, s = 1_000_000, strings.TrimSuffix(s, "m")
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f <= 0 || math.IsInf(f, 0) {
		return 0, false
	}
	return int64(f * scale), true
}

func truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package agentusage

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const codexCompactionConfigEnv = "LGRASS_CODEX_COMPACTION_CONFIG"

type codexCompactionConfig struct {
	Window int64  `json:"window"`
	Limit  *int64 `json:"limit"`
	Scope  string `json:"scope"`
}

type codexCompactionModel struct {
	Slug                   string `json:"slug"`
	MaxContextWindow       int64  `json:"max_context_window"`
	EffectiveWindowPercent *int64 `json:"effective_context_window_percent"`
	AutoCompactTokenLimit  *int64 `json:"auto_compact_token_limit"`
}

func codexCompactAt(codexHome, model string, usableWindow int64, config string) int64 {
	if usableWindow <= 0 {
		return 0
	}
	var launch codexCompactionConfig
	if json.Unmarshal([]byte(config), &launch) != nil || launch.Window <= 0 {
		return 0
	}
	switch launch.Scope {
	case "body_after_prefix":
		// Rollout usage does not include the carried-prefix baseline.
		return usableWindow
	case "total":
		return codexTotalCompactAt(codexHome, model, usableWindow, launch)
	default:
		return 0
	}
}

func codexTotalCompactAt(codexHome, model string, usableWindow int64, launch codexCompactionConfig) int64 {
	if model == "" {
		return 0
	}
	data, err := os.ReadFile(filepath.Join(codexHome, "models_cache.json"))
	if err != nil {
		return 0
	}
	var catalog struct {
		Models []codexCompactionModel `json:"models"`
	}
	if json.Unmarshal(data, &catalog) != nil {
		return 0
	}
	for _, entry := range catalog.Models {
		if entry.Slug != model {
			continue
		}
		rawWindow := launch.Window
		if entry.MaxContextWindow > 0 {
			rawWindow = min(rawWindow, entry.MaxContextWindow)
		}
		usablePercent := int64(95)
		if entry.EffectiveWindowPercent != nil {
			usablePercent = *entry.EffectiveWindowPercent
		}
		// Confirm the live window agrees with the launch and catalog before using their threshold.
		if usablePercent <= 0 || usablePercent > 100 || tokenPercent(rawWindow, usablePercent) != usableWindow {
			return 0
		}
		limit := launch.Limit
		if limit == nil {
			limit = entry.AutoCompactTokenLimit
		}
		compactAt := min(usableWindow, tokenPercent(rawWindow, 90))
		if limit != nil {
			compactAt = min(compactAt, *limit)
		}
		return max(compactAt, 0)
	}
	return 0
}

func tokenPercent(tokens, percent int64) int64 {
	return tokens/100*percent + (tokens%100)*percent/100
}

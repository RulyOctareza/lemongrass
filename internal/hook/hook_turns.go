// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package hook

import (
	"os"

	"github.com/faizalv/lemongrass/internal/agentusage"
	"github.com/faizalv/lemongrass/internal/session"
)

// Every vendor has written a turn's last request to its session log by the time Stop fires.
func recordTurns(store *session.Store, event string, payload hookEvent) {
	if event != "Stop" || (payload.Vendor != "claude" && payload.Vendor != "agy" && payload.Vendor != "codex") || payload.TabID == "" || payload.SessionID == "" {
		return
	}
	current, err := store.SessionForTab(payload.TabID)
	if err != nil || current != payload.SessionID {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	_ = agentusage.RecordTurns(home, payload.TabID, current, payload.Vendor, payload.TranscriptPath)
}

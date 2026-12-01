// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/faizalv/lemongrass/internal/behavior"
	"github.com/faizalv/lemongrass/internal/vault"
)

type behaviorState struct {
	Enabled bool       `json:"enabled"`
	Since   *time.Time `json:"since,omitempty"`
}

// cmdBehavior reads or flips the behavior log switch and clears the log, for the app's Settings and its tab.
func cmdBehavior(args []string) {
	home, err := os.UserHomeDir()
	if err != nil {
		fail(err)
	}
	if len(args) > 0 && args[0] == "summary" {
		cmdBehaviorSummary(home, args[1:])
		return
	}
	switch {
	case len(args) == 0:
	case len(args) == 1 && (args[0] == "on" || args[0] == "off"):
		if err := behavior.SetEnabled(home, args[0] == "on"); err != nil {
			fail(err)
		}
	case len(args) == 1 && args[0] == "clear":
		if err := behavior.Clear(home); err != nil {
			fail(err)
		}
	default:
		fmt.Fprintln(os.Stderr, "usage: lgrassd behavior [on|off|clear|summary [--project <id>]]")
		os.Exit(1)
	}
	var state behaviorState
	if since, on := behavior.Since(home); on {
		state = behaviorState{Enabled: true, Since: &since}
	}
	if err := json.NewEncoder(os.Stdout).Encode(state); err != nil {
		fail(err)
	}
}

// cmdBehaviorSummary prints the log's summary as JSON, for one project when --project names it.
func cmdBehaviorSummary(home string, args []string) {
	project := ""
	switch {
	case len(args) == 0:
	case len(args) == 2 && args[0] == "--project" && args[1] != "":
		project = args[1]
	default:
		fmt.Fprintln(os.Stderr, "usage: lgrassd behavior summary [--project <id>]")
		os.Exit(1)
	}
	summary, err := behavior.Summarize(home, project)
	if err != nil {
		fail(err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(summary); err != nil {
		fail(err)
	}
}

// recordAskOutcome hands an ended ask to the behavior log, which drops it while the log is off. The command, reason
// and note stay out of the log.
func recordAskOutcome(a vault.Ask, decidedAt time.Time) {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	_ = behavior.RecordAsk(home, behavior.AskOutcome{
		ID: a.ID, Type: a.Type, Tab: a.TabID, Rule: a.Rule, FiledAt: a.CreatedAt, DecidedAt: decidedAt, State: a.State,
	})
}

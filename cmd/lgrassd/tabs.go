// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/faizalv/lemongrass/internal/project"
	"github.com/faizalv/lemongrass/internal/session"
	"github.com/faizalv/lemongrass/internal/threadsvc"
)

func fail(err error) {
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(1)
}

func openStore() *session.Store {
	proj, err := project.ResolveCwd()
	if err != nil {
		fail(err)
	}
	store, err := session.Open(session.DBPath(), proj.ID)
	if err != nil {
		fail(err)
	}
	return store
}

func cmdTabs(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: lgrassd tabs <list|states|owners|register|title|clear|forget|interrupted|wrapup|wrapping> ...")
		os.Exit(1)
	}
	store := openStore()
	defer store.Close()

	switch args[0] {
	case "list":
		tabs, err := store.TabSessions()
		if err != nil {
			fail(err)
		}
		json.NewEncoder(os.Stdout).Encode(tabs)
	case "states":
		states, err := store.TabStates()
		if err != nil {
			fail(err)
		}
		json.NewEncoder(os.Stdout).Encode(states)
	case "owners":
		proj, err := project.ResolveCwd()
		if err != nil {
			fail(err)
		}
		owners, err := store.TaskOwners(proj.Path)
		if err != nil {
			fail(err)
		}
		json.NewEncoder(os.Stdout).Encode(owners)
	case "register":
		if len(args) != 3 {
			fmt.Fprintln(os.Stderr, "usage: lgrassd tabs register <tab-id> <vendor>")
			os.Exit(1)
		}
		if err := store.RegisterTab(args[1], args[2]); err != nil {
			fail(err)
		}
	case "title":
		if len(args) != 3 {
			fmt.Fprintln(os.Stderr, "usage: lgrassd tabs title <tab-id> <title>")
			os.Exit(1)
		}
		if err := store.SetTabTitle(args[1], args[2]); err != nil {
			fail(err)
		}
	case "clear":
		if err := store.ClearTabs(); err != nil {
			fail(err)
		}
	case "interrupted":
		if len(args) != 2 {
			fmt.Fprintln(os.Stderr, "usage: lgrassd tabs interrupted <tab-id>")
			os.Exit(1)
		}
		changed, err := store.InterruptTab(args[1])
		if err != nil {
			fail(err)
		}
		if changed {
			if pending, err := store.PendingForTab(args[1]); err == nil && !pending.Empty() {
				threadsvc.Wake(threadsvc.SocketPath())
			}
		}
		json.NewEncoder(os.Stdout).Encode(map[string]bool{"changed": changed})
	case "wrapup":
		// The human pressed Wrap up: the hook limits the tab's tool calls until the human's next own prompt.
		if len(args) != 2 {
			fmt.Fprintln(os.Stderr, "usage: lgrassd tabs wrapup <tab-id>")
			os.Exit(1)
		}
		if err := store.MarkReady(args[1], session.WrapUpMark); err != nil {
			fail(err)
		}
	case "wrapping":
		if len(args) != 2 {
			fmt.Fprintln(os.Stderr, "usage: lgrassd tabs wrapping <tab-id>")
			os.Exit(1)
		}
		on, err := store.WrappingUp(args[1])
		if err != nil {
			fail(err)
		}
		json.NewEncoder(os.Stdout).Encode(map[string]bool{"wrapping": on})
	case "forget":
		if len(args) != 2 {
			fmt.Fprintln(os.Stderr, "usage: lgrassd tabs forget <tab-id>")
			os.Exit(1)
		}
		if err := store.ForgetTab(args[1]); err != nil {
			fail(err)
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown tabs command: %s\n", args[0])
		os.Exit(1)
	}
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"

	"github.com/faizalv/lemongrass/internal/bibliohistory"
	"github.com/faizalv/lemongrass/internal/project"
	"github.com/faizalv/lemongrass/internal/session"
)

const projectUsage = `usage: lgrassd project <command>
  purge <project-id>
  link <anchor-id> <sibling-id>
  unlink <sibling-id>
  dissolve <anchor-id>
  focus <project-id>
  working [<tab-id>...]
  owners <project-id>`

func cmdProject(args []string) {
	if len(args) == 0 {
		projectUsageExit()
	}
	one := func() string {
		if len(args) != 2 {
			projectUsageExit()
		}
		return args[1]
	}
	switch args[0] {
	case "purge":
		if err := purgeProject(one()); err != nil {
			fail(err)
		}
	case "link":
		if len(args) != 3 {
			projectUsageExit()
		}
		printResult(linkProjects(args[1], args[2]))
	case "unlink":
		printResult(unlinkProject(one()))
	case "dissolve":
		printResult(dissolveGroup(one()))
	case "focus":
		if err := focusProject(one()); err != nil {
			fail(err)
		}
	case "working":
		printResult(workingProjects(args[1:]))
	case "owners":
		printResult(groupTaskOwners(one()))
	default:
		projectUsageExit()
	}
}

func projectUsageExit() {
	fmt.Fprintln(os.Stderr, projectUsage)
	os.Exit(1)
}

// printResult prints v as JSON, then fails on err: a registry change that succeeded still reports its result when a
// later step, such as a notice, failed, while a refusal returns the zero value and prints nothing.
func printResult[T any](v T, err error) {
	if !reflect.ValueOf(&v).Elem().IsZero() {
		if data, jerr := json.Marshal(v); jerr == nil {
			fmt.Println(string(data))
		}
	}
	if err != nil {
		fail(err)
	}
}

// purgeProject removes the Go-owned data of a deleted project: its session store rows and its biblio history.
// The app removes its own files and the registry entry after this succeeds, so a failure here is retried on its next
// purge run. A project that is not marked deleted is refused, so a stray call never wipes a live project.
func purgeProject(id string) error {
	projects, err := project.ListAll()
	if err != nil {
		return err
	}
	var found *project.Project
	for i := range projects {
		if projects[i].ID == id {
			found = &projects[i]
		}
	}
	if found == nil {
		return fmt.Errorf("project %q is not registered", id)
	}
	if found.DeletedAt == "" {
		return errors.New("project is not deleted, refusing to purge it")
	}

	store, err := session.Open(session.DBPath(), id)
	if err != nil {
		return err
	}
	defer store.Close()
	if err := store.PurgeProject(); err != nil {
		return err
	}
	return os.RemoveAll(bibliohistory.GitDir(id))
}

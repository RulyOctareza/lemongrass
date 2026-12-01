// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"fmt"
	"os"

	"github.com/faizalv/lemongrass/internal/project"
	"github.com/faizalv/lemongrass/internal/session"
)

// Set by the app on every agent tab to the folder the tab launched in, which a cd inside the session never moves.
const launchDirEnv = "LGRASS_PROJECT_DIR"

// A tab's own state (threads, sessions, workgroups, signatures, tips, held calls) lives in the store of the project
// it launched in, the same store the hooks write, so it resolves from the launch folder whatever the shell's cwd.
// Project content (biblio, how, toolbox) follows the tab's working project when the launch project is in a sibling
// group, since every group tab launches at the anchor. Outside a group, and for a session with no tab, both
// resolve from the cwd as they always have.

// launchProject is the project whose store holds this tab's state. Exits the process on failure, since every
// caller would.
func launchProject() project.Project {
	p, err := resolveLaunch(tabID, os.Getenv(launchDirEnv))
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	return p
}

// workingProject is the project `lgrass biblio`, `how` and `toolbox` act on. Exits the process on failure.
func workingProject() project.Project {
	p, err := resolveWorking(tabID, os.Getenv(launchDirEnv))
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	return p
}

// resolveLaunch falls back to the cwd when the launch folder is unset or unregistered, as for a shell tab the app
// does not give one.
func resolveLaunch(tab, launchDir string) (project.Project, error) {
	if tab != "" && launchDir != "" {
		if p, err := project.Resolve(launchDir); err == nil {
			return p, nil
		}
	}
	return project.ResolveCwd()
}

func resolveWorking(tab, launchDir string) (project.Project, error) {
	if tab == "" {
		return project.ResolveCwd()
	}
	launch, err := resolveLaunch(tab, launchDir)
	if err != nil {
		return launch, err
	}
	_, members, ok := project.Group(launch)
	if !ok {
		return project.ResolveCwd()
	}
	return tabWorkingProject(tab, launch, members), nil
}

// tabWorkingProject is the tab's stored working project when it is still a member of the group, so a decouple that
// raced the reset can never leave a tab acting on a project outside its group; the launch project otherwise.
func tabWorkingProject(tab string, launch project.Project, members []project.Project) project.Project {
	store, err := session.Open(session.DBPath(), launch.ID)
	if err != nil {
		return launch
	}
	defer store.Close()
	id, ok, err := store.WorkingProject(tab)
	if err != nil || !ok {
		return launch
	}
	for _, m := range members {
		if m.ID == id {
			return m
		}
	}
	return launch
}

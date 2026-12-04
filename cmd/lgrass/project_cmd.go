// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/faizalv/lemongrass/internal/project"
	"github.com/faizalv/lemongrass/internal/session"
)

const projectUsage = `usage:
  lgrass project                  List the linked projects and which one you and the human are on
  lgrass project switch <name>    Work on <name>: lgrass biblio, how and toolbox then act on it
  lgrass project sibling <name>   Show the same briefing on <name> without switching`

func cmdProject(args []string) {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Println(projectUsage)
		return
	}
	out, err := runProject(tabID, os.Getenv(launchDirEnv), args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(out)
}

// projectGroup is what every project subcommand works from: the tab's launch project, its group, and the project the
// tab works on, which is the launch project for a session with no tab.
type projectGroup struct {
	launch  project.Project
	anchor  project.Project
	members []project.Project
	working project.Project
	grouped bool
}

func loadProjectGroup(tab, launchDir string) (projectGroup, error) {
	launch, err := resolveLaunch(tab, launchDir)
	if err != nil {
		return projectGroup{}, err
	}
	g := projectGroup{launch: launch, working: launch}
	g.anchor, g.members, g.grouped = project.Group(launch)
	if g.grouped && tab != "" {
		g.working = tabWorkingProject(tab, launch, g.members)
	}
	return g, nil
}

func runProject(tab, launchDir string, args []string) (string, error) {
	g, err := loadProjectGroup(tab, launchDir)
	if err != nil {
		return "", err
	}
	if len(args) == 0 {
		return projectList(g, tab), nil
	}
	switch args[0] {
	case "switch", "sibling":
		if len(args) != 2 {
			return "", fmt.Errorf("lgrass project %s takes one project name\n%s", args[0], projectUsage)
		}
		if !g.grouped {
			return "", fmt.Errorf("%s is not linked with any sibling project", g.launch.Name)
		}
		target, err := memberByName(g.members, args[1])
		if err != nil {
			return "", err
		}
		if args[0] == "switch" {
			return projectSwitch(g, tab, target)
		}
		return briefing(g, tab, target, false), nil
	default:
		return "", fmt.Errorf("unknown project command %q\n%s", args[0], projectUsage)
	}
}

// projectList names the anchor by where every tab of the group starts, since the model never needs the word.
func projectList(g projectGroup, tab string) string {
	if !g.grouped {
		return fmt.Sprintf("%s (`%s`) is not linked with any sibling project.\n", g.launch.Name, g.launch.Path)
	}
	focus := humanFocus(g.anchor)
	var b strings.Builder
	b.WriteString("Linked projects:\n")
	for _, m := range g.members {
		var marks []string
		if m.ID == g.anchor.ID {
			marks = append(marks, "where every tab of the group starts")
		}
		if tab != "" && m.ID == g.working.ID {
			marks = append(marks, "you are working on it")
		}
		if m.ID == focus {
			marks = append(marks, "the human is on it")
		}
		fmt.Fprintf(&b, "- %s at `%s`", m.Name, m.Path)
		if len(marks) > 0 {
			fmt.Fprintf(&b, ": %s", strings.Join(marks, "; "))
		}
		b.WriteString(".\n")
	}
	return b.String()
}

// humanFocus is the id of the project the human is on, kept in the anchor's store; the anchor when nothing is
// recorded or the record names a project that has since left the group.
func humanFocus(anchor project.Project) string {
	store, err := session.Open(session.DBPath(), anchor.ID)
	if err != nil {
		return anchor.ID
	}
	defer store.Close()
	id, ok, err := store.GroupFocus()
	if err != nil || !ok {
		return anchor.ID
	}
	return id
}

// memberByName matches exactly first, then ignoring case, so two members differing only in case stay reachable.
func memberByName(members []project.Project, name string) (project.Project, error) {
	for _, m := range members {
		if m.Name == name {
			return m, nil
		}
	}
	var found []project.Project
	for _, m := range members {
		if strings.EqualFold(m.Name, name) {
			found = append(found, m)
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	names := make([]string, len(members))
	for i, m := range members {
		names[i] = m.Name
	}
	if len(found) > 1 {
		return project.Project{}, fmt.Errorf("more than one linked project is named %q; the group's projects are %s", name, strings.Join(names, ", "))
	}
	return project.Project{}, fmt.Errorf("no linked project is named %q; the group's projects are %s", name, strings.Join(names, ", "))
}

func projectSwitch(g projectGroup, tab string, target project.Project) (string, error) {
	if tab == "" {
		return "", fmt.Errorf("lgrass project switch works only in a lemongrass tab; lgrass project sibling %s shows the same briefing", target.Name)
	}
	// A switch to the project the tab already works on changes nothing, so it gets one line, not the briefing again.
	if target.ID == g.working.ID {
		return fmt.Sprintf(alreadyWorkingLine, target.Name), nil
	}
	store, err := session.Open(session.DBPath(), g.launch.ID)
	if err != nil {
		return "", err
	}
	err = store.SetWorkingProject(tab, target.ID)
	store.Close()
	if err != nil {
		return "", err
	}
	g.working = target
	return briefing(g, tab, target, true), nil
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"errors"
	"fmt"

	"github.com/faizalv/lemongrass/internal/grouplaws"
	"github.com/faizalv/lemongrass/internal/project"
	"github.com/faizalv/lemongrass/internal/session"
)

// A sibling group's tab state is spread over its members' stores: a tab opened after the link lives in the anchor's
// store, while a tab kept from a sibling at link stays in that sibling's. Every group notice and reset therefore runs
// over each member's store.

type groupMember struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Path   string `json:"path"`
	Anchor bool   `json:"anchor"`
}

type groupView struct {
	Anchor  string        `json:"anchor"`
	Members []groupMember `json:"members"`
}

func viewOf(members []project.Project) groupView {
	v := groupView{Anchor: members[0].ID}
	for i, p := range members {
		v.Members = append(v.Members, groupMember{ID: p.ID, Name: p.Name, Path: p.Path, Anchor: i == 0})
	}
	return v
}

// withStore opens the store of one project for fn.
func withStore(projectID string, fn func(*session.Store) error) error {
	store, err := session.Open(session.DBPath(), projectID)
	if err != nil {
		return err
	}
	defer store.Close()
	return fn(store)
}

// noticeOpenTabs inserts one row of source for each open agent tab of the given projects' stores.
func noticeOpenTabs(projects []project.Project, source string, refFor func(launch project.Project, tab string) (string, bool)) error {
	var errs []error
	for _, p := range projects {
		errs = append(errs, withStore(p.ID, func(store *session.Store) error {
			tabs, err := store.OpenAgentTabs()
			if err != nil || len(tabs) == 0 {
				return err
			}
			_, err = store.InsertTabNotices(source, tabs, func(tab string) (string, bool) { return refFor(p, tab) })
			return err
		}))
	}
	return errors.Join(errs...)
}

// refreshGroupLaws recompiles the group's laws and tells its running tabs the changed lines.
func refreshGroupLaws(members []project.Project) error {
	change, err := grouplaws.Refresh(members)
	if err != nil || change.Empty() {
		return err
	}
	ref := session.LawsChange{Added: change.Added, Removed: change.Removed}.Ref()
	return noticeOpenTabs(members, session.SourceLaws, func(project.Project, string) (string, bool) { return ref, true })
}

// refreshGroupOf is the biblio watcher's trigger: a member's laws may have changed, so its group is recompiled. A
// project in no group costs one registry read.
func refreshGroupOf(p project.Project) error {
	_, members, ok := project.Group(p)
	if !ok {
		return nil
	}
	return refreshGroupLaws(members)
}

func linkProjects(anchorID, siblingID string) (groupView, error) {
	if err := project.Link(anchorID, siblingID); err != nil {
		return groupView{}, err
	}
	anchor, members, ok := project.GroupByID(anchorID)
	if !ok {
		return groupView{}, errors.New("lgrassd: the group did not resolve after the link")
	}
	sibling, _ := project.ByID(siblingID)
	// The sibling's own tabs learn of the anchor, every other member's tabs of the sibling.
	err := noticeOpenTabs(members, session.SourceLink, func(launch project.Project, _ string) (string, bool) {
		named := sibling
		if launch.ID == sibling.ID {
			named = anchor
		}
		return session.ProjectNotice{Name: named.Name, Path: named.Path}.Ref(), true
	})
	return viewOf(members), errors.Join(err, refreshGroupLaws(members))
}

type unlinkResult struct {
	ResetTabs []string `json:"resetTabs"`
}

func unlinkProject(siblingID string) (unlinkResult, error) {
	anchor, members, ok := project.GroupByID(siblingID)
	if !ok || anchor.ID == siblingID {
		return unlinkResult{}, fmt.Errorf("lgrassd: project %q is not linked as a sibling", siblingID)
	}
	sibling, _ := project.ByID(siblingID)
	if err := project.Unlink(siblingID); err != nil {
		return unlinkResult{}, err
	}
	var remaining []project.Project
	for _, p := range members {
		if p.ID != siblingID {
			remaining = append(remaining, p)
		}
	}
	result := unlinkResult{ResetTabs: []string{}}
	var errs []error

	// Tabs of the remaining members lose the sibling; the sibling's own tabs lose every other member.
	reset := map[string]bool{}
	for _, p := range members {
		lost := []project.Project{sibling}
		if p.ID == siblingID {
			lost = remaining
		}
		errs = append(errs, withStore(p.ID, func(store *session.Store) error {
			for _, l := range lost {
				tabs, err := store.ResetWorkingProjectsOn(l.ID)
				if err != nil {
					return err
				}
				for _, tab := range tabs {
					reset[tab] = true
					result.ResetTabs = append(result.ResetTabs, tab)
				}
			}
			return nil
		}))
	}
	errs = append(errs, noticeOpenTabs(members, session.SourceDecouple, func(launch project.Project, tab string) (string, bool) {
		named := sibling
		if launch.ID == siblingID {
			named = anchor
		}
		n := session.ProjectNotice{Name: named.Name, Path: named.Path}
		if reset[tab] {
			n.ResetTo = launch.Name
		}
		return n.Ref(), true
	}))

	// The human's pick ends with the group or with the sibling it named.
	errs = append(errs, withStore(anchor.ID, func(store *session.Store) error {
		focus, _, err := store.GroupFocus()
		if err != nil || (focus != siblingID && len(remaining) > 1) {
			return err
		}
		return store.ClearGroupFocus()
	}))
	if len(remaining) > 1 {
		errs = append(errs, refreshGroupLaws(remaining))
	} else {
		errs = append(errs, grouplaws.Remove(anchor.ID))
	}
	return result, errors.Join(errs...)
}

// dissolveGroup decouples every sibling of the anchor the way a single unlink does.
func dissolveGroup(anchorID string) (unlinkResult, error) {
	_, members, ok := project.GroupByID(anchorID)
	if !ok || members[0].ID != anchorID {
		return unlinkResult{}, fmt.Errorf("lgrassd: project %q anchors no group", anchorID)
	}
	result := unlinkResult{ResetTabs: []string{}}
	var errs []error
	for _, p := range members[1:] {
		r, err := unlinkProject(p.ID)
		result.ResetTabs = append(result.ResetTabs, r.ResetTabs...)
		errs = append(errs, err)
	}
	return result, errors.Join(errs...)
}

// focusProject records the project the human is on in its group, and tells the group's running tabs once, with their
// next prompt, when it changed.
func focusProject(projectID string) error {
	anchor, members, ok := project.GroupByID(projectID)
	if !ok {
		return fmt.Errorf("lgrassd: project %q is in no group", projectID)
	}
	picked, _ := project.ByID(projectID)
	var previous string
	if err := withStore(anchor.ID, func(store *session.Store) error {
		var err error
		previous, err = store.SetGroupFocus(projectID)
		return err
	}); err != nil {
		return err
	}
	if previous == projectID {
		return nil
	}
	ref := session.FocusChange{From: previous, To: projectID, Name: picked.Name}.Ref()
	return noticeOpenTabs(members, session.SourceFocus, func(project.Project, string) (string, bool) { return ref, true })
}

// workingProjects maps each given tab, or every tab when none is given, to its working project where it is not the
// tab's launch project.
func workingProjects(tabs []string) (map[string]string, error) {
	out := map[string]string{}
	err := withStore("", func(store *session.Store) error {
		all, err := store.WorkingProjectsAllProjects()
		if err != nil {
			return err
		}
		if len(tabs) == 0 {
			out = all
			return nil
		}
		for _, tab := range tabs {
			if id, ok := all[tab]; ok {
				out[tab] = id
			}
		}
		return nil
	})
	return out, err
}

// groupTaskOwners maps each tab of the project's group to the live task it owns under the project's scratchpad. Every
// member store is read, since an anchor tab that edits in the sibling logs the edit in the anchor's store.
func groupTaskOwners(projectID string) (map[string]string, error) {
	target, ok := project.ByID(projectID)
	if !ok {
		return nil, fmt.Errorf("lgrassd: project %q is not registered", projectID)
	}
	stores := []project.Project{target}
	if _, members, ok := project.Group(target); ok {
		stores = members
	}
	out := map[string]string{}
	var errs []error
	for _, p := range stores {
		errs = append(errs, withStore(p.ID, func(store *session.Store) error {
			owners, err := store.TaskOwners(target.Path)
			for tab, slug := range owners {
				out[tab] = slug
			}
			return err
		}))
	}
	return out, errors.Join(errs...)
}

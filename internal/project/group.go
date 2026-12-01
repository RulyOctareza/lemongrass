// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package project

import (
	"errors"
	"fmt"
)

// A sibling group is an anchor and the projects whose Anchor names it. A project belongs to at most one group and a
// sibling is never itself an anchor, so a group is always one level deep and resolves from any of its members.

// Group returns the anchor and the members of p's group, anchor first and siblings in registry order. ok is false
// when p is in no group or the registry cannot be read. A sibling whose anchor is deleted or missing is in no group.
func Group(p Project) (anchor Project, members []Project, ok bool) {
	projects, err := List()
	if err != nil {
		return Project{}, nil, false
	}
	return groupIn(projects, p.ID)
}

// GroupByID is Group for a project id.
func GroupByID(id string) (anchor Project, members []Project, ok bool) {
	return Group(Project{ID: id})
}

func groupIn(projects []Project, id string) (Project, []Project, bool) {
	self, found := byID(projects, id)
	if !found {
		return Project{}, nil, false
	}
	anchorID := self.ID
	if self.Anchor != "" {
		anchorID = self.Anchor
	}
	anchor, found := byID(projects, anchorID)
	if !found || anchor.Anchor != "" {
		return Project{}, nil, false
	}
	members := []Project{anchor}
	for _, p := range projects {
		if p.Anchor == anchor.ID {
			members = append(members, p)
		}
	}
	if len(members) == 1 {
		return Project{}, nil, false
	}
	return anchor, members, true
}

func byID(projects []Project, id string) (Project, bool) {
	for _, p := range projects {
		if p.ID == id {
			return p, true
		}
	}
	return Project{}, false
}

// Link makes sibling a member of anchor's group. It refuses a project linked to itself, an unknown or deleted
// project, a sibling already in a group, and an anchor that is itself a sibling, so groups never nest.
func Link(anchorID, siblingID string) error {
	if anchorID == siblingID {
		return errors.New("project: a project cannot be linked to itself")
	}
	all, err := loadAll()
	if err != nil {
		return err
	}
	live := active(all)
	anchor, ok := byID(live, anchorID)
	if !ok {
		return fmt.Errorf("project: %q is not a registered project", anchorID)
	}
	sibling, ok := byID(live, siblingID)
	if !ok {
		return fmt.Errorf("project: %q is not a registered project", siblingID)
	}
	if anchor.Anchor != "" {
		return fmt.Errorf("project: %s is linked to another project, so it cannot be an anchor", anchor.Name)
	}
	if _, _, inGroup := groupIn(live, sibling.ID); inGroup || sibling.Anchor != "" {
		return fmt.Errorf("project: %s is already in a group", sibling.Name)
	}
	for i := range all {
		if all[i].ID == siblingID {
			all[i].Anchor = anchorID
		}
	}
	return saveAll(all)
}

// Unlink takes a sibling out of its group. A project that is no sibling is refused, so an anchor is never unlinked
// by mistake; Dissolve ends a whole group.
func Unlink(siblingID string) error {
	all, err := loadAll()
	if err != nil {
		return err
	}
	for i := range all {
		if all[i].ID != siblingID {
			continue
		}
		if all[i].Anchor == "" {
			return fmt.Errorf("project: %s is not linked as a sibling", all[i].Name)
		}
		all[i].Anchor = ""
		return saveAll(all)
	}
	return fmt.Errorf("project: %q is not a registered project", siblingID)
}

// Dissolve unlinks every sibling of anchorID and returns them, deleted ones included so none keeps a stale anchor.
func Dissolve(anchorID string) ([]Project, error) {
	all, err := loadAll()
	if err != nil {
		return nil, err
	}
	var out []Project
	for i := range all {
		if all[i].Anchor == anchorID {
			out = append(out, all[i])
			all[i].Anchor = ""
		}
	}
	if len(out) == 0 {
		return nil, errors.New("project: the project has no linked siblings")
	}
	return out, saveAll(all)
}

// ByID returns the registered, not deleted project with this id.
func ByID(id string) (Project, bool) {
	projects, err := List()
	if err != nil {
		return Project{}, false
	}
	return byID(projects, id)
}

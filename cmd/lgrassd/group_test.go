// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/faizalv/lemongrass/internal/grouplaws"
	"github.com/faizalv/lemongrass/internal/project"
	"github.com/faizalv/lemongrass/internal/session"
	"github.com/faizalv/lemongrass/internal/testenv"
)

const (
	anchorTab  = "11111111-1111-4111-8111-111111111111"
	siblingTab = "22222222-2222-4222-8222-222222222222"
	otherTab   = "33333333-3333-4333-8333-333333333333"
)

func groupFixture(t *testing.T) (project.Project, project.Project) {
	t.Helper()
	testenv.Home(t)
	var out [2]project.Project
	for i, summary := range []string{"- Alpha rule. -- biblio/laws/a.md\n", "- Beta rule. -- biblio/laws/b.md\n"} {
		root := t.TempDir()
		os.MkdirAll(filepath.Join(root, "biblio", "laws"), 0o755)
		os.WriteFile(filepath.Join(root, "biblio", "laws", "summary.md"), []byte(summary), 0o644)
		p, err := project.Register(root)
		if err != nil {
			t.Fatal(err)
		}
		out[i] = p
	}
	// A running tab in each store: one opened in the anchor and one kept from the sibling.
	for _, pair := range []struct {
		p   project.Project
		tab string
	}{{out[0], anchorTab}, {out[1], siblingTab}} {
		withStore(pair.p.ID, func(store *session.Store) error {
			store.RegisterTab(pair.tab, "claude")
			return store.SetActiveTabState(pair.tab, session.StateIdle)
		})
	}
	return out[0], out[1]
}

func pendingText(t *testing.T, tab string) string {
	t.Helper()
	var text string
	withStore("", func(store *session.Store) error {
		pending, err := store.SurfaceableForTab(tab)
		if err != nil {
			t.Fatal(err)
		}
		text = store.NotificationText(pending)
		return store.MarkNotificationsSent(pending.RowIDs())
	})
	return text
}

func TestLinkWritesRegistryGroupFilesAndNotes(t *testing.T) {
	x, y := groupFixture(t)
	view, err := linkProjects(x.ID, y.ID)
	if err != nil {
		t.Fatal(err)
	}
	if view.Anchor != x.ID || len(view.Members) != 2 || !view.Members[0].Anchor {
		t.Errorf("view = %+v", view)
	}
	if got, _ := project.ByID(y.ID); got.Anchor != x.ID {
		t.Errorf("registry anchor = %q, want %q", got.Anchor, x.ID)
	}
	if !strings.Contains(grouplaws.Laws(x.ID), "In "+y.Name+": Beta rule.") {
		t.Errorf("group laws = %q", grouplaws.Laws(x.ID))
	}
	if _, err := os.Stat(filepath.Join(grouplaws.Dir(x.ID), grouplaws.SourcesFile)); err != nil {
		t.Errorf("sources.json: %v", err)
	}
	anchorNote := pendingText(t, anchorTab)
	if !strings.Contains(anchorNote, "linked with "+y.Name) || !strings.Contains(anchorNote, "Beta rule.") {
		t.Errorf("anchor tab notes = %q, want the link and the new law", anchorNote)
	}
	if siblingNote := pendingText(t, siblingTab); !strings.Contains(siblingNote, "linked with "+x.Name) {
		t.Errorf("sibling tab notes = %q, want the anchor named", siblingNote)
	}
	if _, err := linkProjects(x.ID, y.ID); err == nil {
		t.Error("a second link of the same sibling was allowed")
	}
}

func TestFocusInsertsOneNoticePerTab(t *testing.T) {
	x, y := groupFixture(t)
	linkProjects(x.ID, y.ID)
	pendingText(t, anchorTab)
	pendingText(t, siblingTab)

	if err := focusProject(y.ID); err != nil {
		t.Fatal(err)
	}
	focusProject(y.ID)
	for _, tab := range []string{anchorTab, siblingTab} {
		var count int
		withStore("", func(store *session.Store) error {
			pending, _ := store.SurfaceableForTab(tab)
			count = len(pending.Events)
			return nil
		})
		if count != 1 {
			t.Errorf("tab %s holds %d focus rows, want 1", tab, count)
		}
	}
	if text := pendingText(t, anchorTab); !strings.Contains(text, "The human switched to "+y.Name) {
		t.Errorf("focus note = %q", text)
	}
	if err := focusProject(otherTab); err == nil {
		t.Error("focus on a project in no group was allowed")
	}
}

func TestUnlinkResetsWorkingProjectsAndRemovesGroup(t *testing.T) {
	x, y := groupFixture(t)
	linkProjects(x.ID, y.ID)
	focusProject(y.ID)
	pendingText(t, anchorTab)
	withStore(x.ID, func(store *session.Store) error { return store.SetWorkingProject(anchorTab, y.ID) })
	withStore(y.ID, func(store *session.Store) error { return store.SetWorkingProject(siblingTab, x.ID) })

	result, err := unlinkProject(y.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.ResetTabs) != 2 {
		t.Errorf("reset tabs = %v, want both", result.ResetTabs)
	}
	working, _ := workingProjects(nil)
	if len(working) != 0 {
		t.Errorf("working projects after unlink = %v", working)
	}
	if note := pendingText(t, anchorTab); !strings.Contains(note, "no longer linked") || !strings.Contains(note, "Your working project is "+x.Name+" again.") {
		t.Errorf("anchor tab note = %q", note)
	}
	if _, err := os.Stat(grouplaws.Dir(x.ID)); !os.IsNotExist(err) {
		t.Error("the group folder survived the last unlink")
	}
	withStore(x.ID, func(store *session.Store) error {
		if _, ok, _ := store.GroupFocus(); ok {
			t.Error("the focus survived the group")
		}
		return nil
	})
	if _, err := unlinkProject(y.ID); err == nil {
		t.Error("unlinking a project in no group was allowed")
	}
}

func TestWorkingReadsTabsAcrossStores(t *testing.T) {
	x, y := groupFixture(t)
	linkProjects(x.ID, y.ID)
	withStore(x.ID, func(store *session.Store) error { return store.SetWorkingProject(anchorTab, y.ID) })
	got, err := workingProjects([]string{anchorTab, siblingTab})
	if err != nil || len(got) != 1 || got[anchorTab] != y.ID {
		t.Errorf("working = %v, %v, want only the anchor tab on the sibling", got, err)
	}
}

func TestGroupTaskOwnersReadsEveryMemberStore(t *testing.T) {
	x, y := groupFixture(t)
	linkProjects(x.ID, y.ID)
	task := filepath.Join(y.Path, "biblio", "scratchpad", "beta-task")
	os.MkdirAll(task, 0o755)
	withStore(x.ID, func(store *session.Store) error {
		store.RecordTabSession(anchorTab, "s-anchor")
		return store.LogFileActivity("s-anchor", filepath.Join(task, "prd.md"))
	})
	owners, err := groupTaskOwners(y.ID)
	if err != nil || owners[anchorTab] != "beta-task" {
		t.Errorf("owners = %v, %v, want the anchor tab on beta-task", owners, err)
	}
}

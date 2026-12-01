// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package session

import (
	"sort"
	"strings"
	"testing"
	"time"
)

func TestWorkingProjectDefaultsToLaunchAndSurvivesCompaction(t *testing.T) {
	store := openTestStore(t)
	if _, ok, err := store.WorkingProject(tabA); err != nil || ok {
		t.Fatalf("WorkingProject before a switch = ok %v, %v, want the launch project", ok, err)
	}
	if err := store.SetWorkingProject(tabA, "sibling"); err != nil {
		t.Fatal(err)
	}
	// A compaction reruns SessionStart, which clears the session's marks and laws record but never the working project.
	store.ClearMarks(tabA)
	store.ClearLawsRead("session-a")
	if id, ok, _ := store.WorkingProject(tabA); !ok || id != "sibling" {
		t.Errorf("WorkingProject after compaction = %q %v, want sibling", id, ok)
	}
	if err := store.SetWorkingProject(tabA, testProjectID); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := store.WorkingProject(tabA); ok {
		t.Error("switching back to the launch project kept a row")
	}
}

func TestResetWorkingProjectsOnReturnsOnlyThatProjectsTabs(t *testing.T) {
	store := openTestStore(t)
	store.SetWorkingProject(tabA, "y")
	store.SetWorkingProject(tabB, "z")
	tabs, err := store.ResetWorkingProjectsOn("y")
	if err != nil || len(tabs) != 1 || tabs[0] != tabA {
		t.Fatalf("reset = %v, %v, want only tabA", tabs, err)
	}
	if _, ok, _ := store.WorkingProject(tabA); ok {
		t.Error("tabA still works on y after the reset")
	}
	if id, _, _ := store.WorkingProject(tabB); id != "z" {
		t.Errorf("tabB = %q, want z untouched", id)
	}
	all, _ := store.WorkingProjectsAllProjects()
	if len(all) != 1 || all[tabB] != "z" {
		t.Errorf("all working projects = %v", all)
	}
}

func TestLawsRecordIsPerSessionAndResets(t *testing.T) {
	store := openTestStore(t)
	hash := LawsHash([]byte("- a law\n"))
	if len(hash) != 64 {
		t.Fatalf("LawsHash length = %d, want hex sha256", len(hash))
	}
	if _, ok, _ := store.LawsRead("s1", "y"); ok {
		t.Fatal("a fresh session holds laws")
	}
	store.RecordLaws("s1", "y", hash)
	if got, ok, _ := store.LawsRead("s1", "y"); !ok || got != hash {
		t.Errorf("LawsRead = %q %v, want the recorded hash", got, ok)
	}
	if _, ok, _ := store.LawsRead("s2", "y"); ok {
		t.Error("another session sees s1's record")
	}
	store.ClearLawsRead("s1")
	if _, ok, _ := store.LawsRead("s1", "y"); ok {
		t.Error("the record survived its reset")
	}
}

func TestGroupFocus(t *testing.T) {
	store := openTestStore(t)
	if _, ok, _ := store.GroupFocus(); ok {
		t.Fatal("a fresh group has a focus off the anchor")
	}
	prev, err := store.SetGroupFocus("y")
	if err != nil || prev != testProjectID {
		t.Fatalf("SetGroupFocus = %q, %v, want the anchor as previous", prev, err)
	}
	if id, ok, _ := store.GroupFocus(); !ok || id != "y" {
		t.Errorf("GroupFocus = %q %v, want y", id, ok)
	}
	store.SetGroupFocus(testProjectID)
	if _, ok, _ := store.GroupFocus(); ok {
		t.Error("focus back on the anchor still reads as a sibling")
	}
}

func TestGroupNoticesReachEveryOpenAgentTab(t *testing.T) {
	store := openTestStore(t)
	const tabRestored, tabClosed = "restored-tab", "closed-tab"
	for tab, vendor := range map[string]string{tabA: "claude", tabCodex: "codex", tabCursor: "cursor", tabStale: "claude", tabRestored: "claude", tabClosed: "codex"} {
		store.RegisterTab(tab, vendor)
	}
	setTabActiveAge(t, store, tabA, time.Minute)
	setTabActiveAge(t, store, tabStale, 13*time.Hour)
	// A tab restored by an app restart has a state from SessionStart but no activity yet.
	store.SetTabState(tabRestored, StateIdle)
	store.ForgetTab(tabClosed)

	open, err := store.OpenAgentTabs()
	want := []string{tabA, tabCodex, tabStale, tabRestored}
	sort.Strings(want)
	if err != nil || strings.Join(open, ",") != strings.Join(want, ",") {
		t.Fatalf("open agent tabs = %v, %v, want %v", open, err, want)
	}
}

func TestFocusNoticeOncePerTabAtPromptOnly(t *testing.T) {
	store := openTestStore(t)
	for tab, vendor := range map[string]string{tabA: "claude", tabCodex: "codex", tabCursor: "cursor"} {
		store.RegisterTab(tab, vendor)
	}

	open, err := store.OpenAgentTabs()
	if err != nil || len(open) != 2 {
		t.Fatalf("open agent tabs = %v, %v, want the claude and codex tabs", open, err)
	}
	ref := FocusChange{From: testProjectID, To: "y", Name: "beta"}.Ref()
	tabs, err := store.InsertTabNotices(SourceFocus, open, func(string) (string, bool) { return ref, true })
	if err != nil || len(tabs) != 2 {
		t.Fatalf("inserted for %v, %v", tabs, err)
	}
	if pending, _ := store.PendingForTab(tabA); !pending.Empty() {
		t.Errorf("a focus row wakes the tab: %+v", pending)
	}
	if pending, _ := store.SurfaceableAtTool(tabA); !pending.Empty() {
		t.Errorf("a focus row surfaces at a tool call: %+v", pending)
	}
	pending, _ := store.SurfaceableForTab(tabA)
	text := store.NotificationText(pending)
	want := "[lg] The human switched to beta in the app. A request that names no project is about beta. Run `lgrass project switch beta` before you work there."
	if text != want {
		t.Errorf("note = %q, want %q", text, want)
	}
	store.MarkNotificationsSent(pending.RowIDs())
	if pending, _ := store.SurfaceableForTab(tabA); !pending.Empty() {
		t.Error("the note is delivered twice")
	}
}

func TestFocusPicksThatEndWhereTheyStartedSayNothing(t *testing.T) {
	store := openTestStore(t)
	to := FocusChange{From: testProjectID, To: "y", Name: "beta"}.Ref()
	back := FocusChange{From: "y", To: testProjectID, Name: "alpha"}.Ref()
	for _, ref := range []string{to, back} {
		store.InsertTabNotices(SourceFocus, []string{tabA}, func(string) (string, bool) { return ref, true })
	}
	pending, _ := store.SurfaceableForTab(tabA)
	if text := store.NotificationText(pending); text != "" {
		t.Errorf("a round trip says %q, want nothing", text)
	}
	store.InsertTabNotices(SourceFocus, []string{tabA}, func(string) (string, bool) { return to, true })
	store.InsertTabNotices(SourceFocus, []string{tabA}, func(string) (string, bool) {
		return FocusChange{From: "y", To: "z", Name: "gamma"}.Ref(), true
	})
	store.MarkNotificationsSent(pending.RowIDs())
	pending, _ = store.SurfaceableForTab(tabA)
	if text := store.NotificationText(pending); !strings.Contains(text, "switched to gamma") || strings.Contains(text, "beta") {
		t.Errorf("two picks say %q, want only the last", text)
	}
}

func TestGroupNoticesSurfaceAtToolCalls(t *testing.T) {
	store := openTestStore(t)
	store.InsertTabNotices(SourceLaws, []string{tabA}, func(string) (string, bool) {
		return LawsChange{Added: []string{"- In beta: never x."}, Removed: []string{"- old rule"}}.Ref(), true
	})
	store.InsertTabNotices(SourceDecouple, []string{tabA}, func(string) (string, bool) {
		return ProjectNotice{Name: "beta", Path: "/p/beta", ResetTo: "alpha"}.Ref(), true
	})
	pending, _ := store.SurfaceableAtTool(tabA)
	text := store.NotificationText(pending)
	for _, want := range []string{"- In beta: never x.", "- old rule", "beta at `/p/beta`", "Your working project is alpha again."} {
		if !strings.Contains(text, want) {
			t.Errorf("notes %q lack %q", text, want)
		}
	}
	if woken, _ := store.PendingForTab(tabA); !woken.Empty() {
		t.Error("a group notice wakes the tab")
	}
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package hook

import (
	"strings"
	"testing"
	"time"

	"github.com/faizalv/lemongrass/internal/session"
)

const (
	notifyTabAuthor = "aaaaaaaa-1111-4111-8111-111111111111"
	notifyTabTarget = "bbbbbbbb-2222-4222-8222-222222222222"
)

func storeWithPendingMention(t *testing.T) *session.Store {
	t.Helper()
	store := openHookTestStore(t)
	store.RegisterTab(notifyTabAuthor, "claude")
	store.RegisterTab(notifyTabTarget, "codex")
	if _, err := store.CreateThread(notifyTabAuthor, "Review", "hi !>>"+notifyTabTarget+"<<!"); err != nil {
		t.Fatalf("CreateThread: %v", err)
	}
	return store
}

func TestNotificationContextSurfacesOnceThenMarksSent(t *testing.T) {
	store := storeWithPendingMention(t)

	first := notificationContext(store, notifyTabTarget, true)
	if len(first) != 1 || !strings.Contains(first[0], ": 1 for you") || strings.Contains(first[0], "hi !>>") {
		t.Fatalf("first = %q, want one content-free nudge", first)
	}
	if again := notificationContext(store, notifyTabTarget, true); len(again) != 0 {
		t.Errorf("second call repeated the nudge: %q", again)
	}
}

// A tab mid-turn gets the branch line at its next tool call, after its thread line.
func TestNotificationContextCarriesTheBranchLine(t *testing.T) {
	store := storeWithPendingMention(t)
	store.SetActiveTabState(notifyTabTarget, session.StateWorking)
	if _, err := store.InsertBranchChanged(session.BranchChange{From: "main", To: "fix-1", Carry: session.CarryConflict}, time.Now()); err != nil {
		t.Fatalf("InsertBranchChanged: %v", err)
	}

	got := notificationContext(store, notifyTabTarget, true)
	if len(got) != 1 {
		t.Fatalf("context = %q, want one block", got)
	}
	lines := strings.Split(got[0], "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], ": 1 for you") || lines[1] != "[lg] the human moved the branch from main to fix-1 and the carried changes conflicted, so the stash was kept. The human is resolving this conflict. Do not edit the conflicted files or run stash, merge or rebase commands unless the conflict is handed to you." {
		t.Errorf("context = %q, want the thread line then the branch line", got[0])
	}
	if again := notificationContext(store, notifyTabTarget, true); len(again) != 0 {
		t.Errorf("the next tool call repeated it: %q", again)
	}
}

// A switch and its undo give no context, and their rows are settled so the next tool call stays quiet too.
func TestNotificationContextIsEmptyForABranchRoundTrip(t *testing.T) {
	store := openHookTestStore(t)
	store.RegisterTab(notifyTabTarget, "codex")
	store.SetActiveTabState(notifyTabTarget, session.StateWorking)
	for _, move := range [][2]string{{"feature", "staging"}, {"staging", "feature"}} {
		if _, err := store.InsertBranchChanged(session.BranchChange{From: move[0], To: move[1], Carry: session.CarryNone}, time.Now()); err != nil {
			t.Fatalf("InsertBranchChanged: %v", err)
		}
	}
	if got := notificationContext(store, notifyTabTarget, true); len(got) != 0 {
		t.Errorf("context = %q, want none", got)
	}
	if surfaced, _ := store.SurfaceableForTab(notifyTabTarget); !surfaced.Empty() {
		t.Errorf("rows left pending: %+v", surfaced)
	}
}

func TestNotificationContextIgnoresTabsWithNothingOrNoTab(t *testing.T) {
	store := storeWithPendingMention(t)

	if got := notificationContext(store, notifyTabAuthor, true); len(got) != 0 {
		t.Errorf("the author was nudged: %q", got)
	}
	if got := notificationContext(store, "", true); len(got) != 0 {
		t.Errorf("a call with no tab id was nudged: %q", got)
	}
}

func TestUserPromptSubmitCarriesHeldNotifications(t *testing.T) {
	store := storeWithPendingMention(t)

	result := hookUserPromptSubmit(store, hookEvent{SessionID: "s", TabID: notifyTabTarget})
	if result.EventName != "UserPromptSubmit" || !strings.Contains(result.AdditionalContext, ": 1 for you") {
		t.Fatalf("UserPromptSubmit = %+v, want the held nudge", result)
	}
	if again := hookUserPromptSubmit(store, hookEvent{SessionID: "s", TabID: notifyTabTarget}); again.hasOutput() {
		t.Errorf("the next prompt repeated the nudge: %q", again.AdditionalContext)
	}
}

func TestPostToolUseAndSessionStartCarryTheNudge(t *testing.T) {
	store := storeWithPendingMention(t)

	result := hookPostToolUse(store, hookEvent{SessionID: "s", ToolName: "Bash", TabID: notifyTabTarget}, t.TempDir())
	if !strings.Contains(result.AdditionalContext, ": 1 for you") {
		t.Errorf("PostToolUse context = %q, want the nudge", result.AdditionalContext)
	}

	store.CreateThread(notifyTabAuthor, "Second", "again !>>"+notifyTabTarget+"<<!")
	start := hookSessionStart(store, hookEvent{SessionID: "s2", TabID: notifyTabTarget}, t.TempDir())
	if !strings.Contains(start.AdditionalContext, ": 1 for you") {
		t.Errorf("SessionStart context = %q, want the pending nudge", start.AdditionalContext)
	}
}

func TestSessionStartTeachesThePrefixToLemongrassTabsOnly(t *testing.T) {
	store := openHookTestStore(t)
	withTab := hookSessionStart(store, hookEvent{SessionID: "s1", TabID: notifyTabTarget}, t.TempDir())
	if !strings.Contains(withTab.AdditionalContext, session.FormatPrefixNote()) {
		t.Errorf("SessionStart context = %q, want the prefix note", withTab.AdditionalContext)
	}
	without := hookSessionStart(store, hookEvent{SessionID: "s2"}, t.TempDir())
	if strings.Contains(without.AdditionalContext, session.Prefix) {
		t.Errorf("SessionStart context without a tab = %q, want no prefix note", without.AdditionalContext)
	}
}

// A message on a thread whose line is still in the tab's input is not typed again, so the tool hook carries it once.
func TestNotificationContextCarriesMessagesBehindATypedLine(t *testing.T) {
	store := storeWithPendingMention(t)
	if _, ok := store.ConsumePending(notifyTabTarget); !ok {
		t.Fatal("first message not typed")
	}
	threads, _ := store.ListThreads(1)
	store.PostMessage(notifyTabAuthor, threads[0].ID, "more !>>"+notifyTabTarget+"<<!")
	if _, ok := store.ConsumePending(notifyTabTarget); ok {
		t.Fatal("the gated thread was typed again")
	}
	got := notificationContext(store, notifyTabTarget, false)
	if len(got) != 1 || !strings.Contains(got[0], ": 1 for you from aaaaaaaa") {
		t.Fatalf("context = %q, want the new message once", got)
	}
	if again := notificationContext(store, notifyTabTarget, false); len(again) != 0 {
		t.Errorf("repeated: %q", again)
	}
}

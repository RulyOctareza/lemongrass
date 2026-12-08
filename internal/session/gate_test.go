// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package session

import (
	"strings"
	"testing"
	"time"
)

func rowStates(t *testing.T, store *Store, tab string) map[string]int {
	t.Helper()
	rows, err := store.db.Query(`SELECT state, attempts FROM lg_notifications WHERE target_tab_id = ?`, tab)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var state string
		var attempts int
		rows.Scan(&state, &attempts)
		out[state]++
	}
	return out
}

// While a line for a thread is in the tab's input, later messages on that thread are not typed again: they reach the
// model once as hook context.
func TestTypedLineGatesItsThreadAndLeavesNewMessagesToTheHook(t *testing.T) {
	store := openTestStore(t)
	seedTabs(store)
	id, _ := store.CreateThread(tabA, "Review", "one !>>"+tabB+"<<!")
	if _, ok := store.ConsumePending(tabB); !ok {
		t.Fatal("first message not typed")
	}
	store.PostMessage(tabC, id, "two !>>"+tabB+"<<!")
	store.PostMessage(tabA, id, "three !>>"+tabB+"<<!")

	if line, ok := store.ConsumePending(tabB); ok {
		t.Errorf("a gated thread was typed again: %q", line)
	}
	if tabs, _ := store.PendingTabs(); len(tabs) != 0 {
		t.Errorf("PendingTabs = %v, want the gated tab left out", tabs)
	}
	surfaced, _ := store.SurfaceableAtTool(tabB)
	if len(surfaced.Threads) != 1 || surfaced.Threads[0].You.Count != 2 {
		t.Fatalf("hook context = %+v, want the two new messages", surfaced.Threads)
	}
	store.MarkNotificationsSent(surfaced.RowIDs())
	if again, _ := store.SurfaceableAtTool(tabB); !again.Empty() {
		t.Errorf("hook context repeated: %+v", again)
	}

	other, _ := store.CreateThread(tabA, "Other", "elsewhere !>>"+tabB+"<<!")
	line, ok := store.ConsumePending(tabB)
	if !ok || !strings.Contains(line, "thread "+other) || strings.Contains(line, "thread "+id) {
		t.Errorf("line = %q, %v, want only the other thread, which has no line in flight", line, ok)
	}
}

// A working tab is never retyped; once idle, one line names every unread sender on the thread.
func TestRetypeWaitsForIdleAndNamesEveryUnreadSender(t *testing.T) {
	store := openTestStore(t)
	seedTabs(store)
	id, _ := store.CreateThread(tabA, "Review", "one !>>"+tabB+"<<!")
	store.ConsumePending(tabB)
	store.PostMessage(tabC, id, "two !>>"+tabB+"<<!")
	surfaced, _ := store.SurfaceableAtTool(tabB)
	store.MarkNotificationsSent(surfaced.RowIDs())
	store.PostMessage(tabA, id, "three, to all")

	store.SetActiveTabState(tabB, StateWorking)
	ageTypedRows(t, store, tabB)
	if _, ok := store.ConsumePending(tabB); ok {
		t.Error("a working tab was retyped")
	}
	if tabs, _ := store.PendingTabs(); len(tabs) != 0 {
		t.Errorf("PendingTabs = %v while working", tabs)
	}
	store.SetTabState(tabB, StatePrompting)
	if _, ok := store.ConsumePending(tabB); ok {
		t.Error("a prompting tab was retyped")
	}

	store.SetTabState(tabB, StateIdle)
	if tabs, _ := store.PendingTabs(); len(tabs) != 1 {
		t.Errorf("PendingTabs = %v, want the idle tab owed its rescue", tabs)
	}
	line, ok := store.ConsumePending(tabB)
	if !ok || strings.Count(line, "\n") != 0 || !strings.Contains(line, "2 for you from aaaaaaaa, bbbbbbbb") || !strings.Contains(line, "1 new from aaaaaaaa") {
		t.Fatalf("rescue line = %q, %v, want one line naming every unread sender", line, ok)
	}
	if states := rowStates(t, store, tabB); states["typed"] != 3 {
		t.Errorf("states after rescue = %v, want all three rows typed", states)
	}
	var low, high int
	store.db.QueryRow(`SELECT MIN(attempts), MAX(attempts) FROM lg_notifications WHERE target_tab_id = ?`, tabB).Scan(&low, &high)
	if low != 2 || high != 2 {
		t.Errorf("attempts %d..%d, want every row of the thread at 2", low, high)
	}

	ageTypedRows(t, store, tabB)
	if _, ok := store.ConsumePending(tabB); !ok {
		t.Error("third typing not composed")
	}
	ageTypedRows(t, store, tabB)
	if _, ok := store.ConsumePending(tabB); ok {
		t.Errorf("rescued past %d typings", MaxTypings)
	}
}

// Reading settles typed, sent and pending rows alike and reopens the gate.
func TestReadSettlesEveryRowAndReopensTheGate(t *testing.T) {
	store := openTestStore(t)
	seedTabs(store)
	id, _ := store.CreateThread(tabA, "Review", "one !>>"+tabB+"<<!")
	store.ConsumePending(tabB)
	store.PostMessage(tabC, id, "two !>>"+tabB+"<<!")
	surfaced, _ := store.SurfaceableAtTool(tabB)
	store.MarkNotificationsSent(surfaced.RowIDs())
	store.PostMessage(tabA, id, "three !>>"+tabB+"<<!")

	msgs, _, _ := store.ReadUnread(id, tabB, 0, MaxUnreadRead)
	ids := make([]int64, len(msgs))
	for i, m := range msgs {
		ids[i] = m.ID
	}
	store.MarkMessagesRead(tabB, ids)
	if states := rowStates(t, store, tabB); states["read"] != 3 || len(states) != 1 {
		t.Errorf("states after reading = %v, want all read", states)
	}
	store.PostMessage(tabA, id, "four !>>"+tabB+"<<!")
	if _, ok := store.ConsumePending(tabB); !ok {
		t.Error("a new message after the read was not typed")
	}
}

// A line that used its typings no longer holds the thread, or every later message would wait for a read that may
// never come.
func TestExhaustedLineDoesNotGate(t *testing.T) {
	store := openTestStore(t)
	seedTabs(store)
	id, _ := store.CreateThread(tabA, "Review", "one !>>"+tabB+"<<!")
	store.ConsumePending(tabB)
	if _, err := store.db.Exec(`UPDATE lg_notifications SET attempts = ? WHERE target_tab_id = ?`, MaxTypings, tabB); err != nil {
		t.Fatal(err)
	}
	store.PostMessage(tabA, id, "two !>>"+tabB+"<<!")
	line, ok := store.ConsumePending(tabB)
	if !ok || !strings.Contains(line, "1 for you") {
		t.Errorf("line = %q, %v, want the new message typed", line, ok)
	}
}

// An unread read takes the oldest unread window, so moving the cursor to the newest shown skips nothing.
func TestReadUnreadTakesTheOldestWindow(t *testing.T) {
	store := openTestStore(t)
	seedTabs(store)
	id, _ := store.CreateThread(tabB, "Review", "mine")
	var posted []int64
	for i := 0; i < 15; i++ {
		m, _ := store.PostMessage(tabA, id, "burst")
		posted = append(posted, m.ID)
	}
	first, _, err := store.ReadUnread(id, tabB, 0, 10)
	if err != nil || len(first) != 10 {
		t.Fatalf("first window = %d, %v", len(first), err)
	}
	if first[0].ID != posted[9] || first[9].ID != posted[0] {
		t.Errorf("first window %d..%d, want %d..%d newest first", first[9].ID, first[0].ID, posted[0], posted[9])
	}
	rest, _, _ := store.ReadUnread(id, tabB, first[0].ID, 10)
	if len(rest) != 5 || rest[0].ID != posted[14] || rest[4].ID != posted[10] {
		t.Errorf("second window = %d messages, want the 5 newer ones", len(rest))
	}
	all, _, _ := store.ReadUnread(id, tabB, 0, MaxUnreadRead)
	if len(all) != 15 {
		t.Errorf("a read at MaxUnreadRead returned %d, want the whole burst", len(all))
	}
}

func ageSentRows(t *testing.T, store *Store, tab string) {
	t.Helper()
	past := time.Now().Add(-RetypeAfter - time.Second).UTC().Format(time.RFC3339Nano)
	if _, err := store.db.Exec(`UPDATE lg_notifications SET sent_at = ? WHERE target_tab_id = ? AND state = 'sent'`, past, tab); err != nil {
		t.Fatalf("aging sent rows: %v", err)
	}
}

// A working tab gets notifications through hooks, never stdin; once idle, unseen pending rows wake it at once.
func TestWorkingTabHoldsStdinNudgesUntilIdle(t *testing.T) {
	store := openTestStore(t)
	seedTabs(store)
	store.SetActiveTabState(tabB, StateWorking)

	id, _ := store.CreateThread(tabA, "Review", "one !>>"+tabB+"<<!")
	store.PostMessage(tabC, id, "two !>>"+tabB+"<<!")
	if ok, err := store.InsertAskAnswered(tabB, "abcd2345"); err != nil || !ok {
		t.Fatalf("InsertAskAnswered = %v, %v", ok, err)
	}

	if pending, _ := store.PendingForTab(tabB); !pending.Empty() {
		t.Errorf("working tab PendingForTab = %+v, want empty", pending)
	}
	if tabs, _ := store.PendingTabs(); len(tabs) != 0 {
		t.Errorf("working tab PendingTabs = %v, want empty", tabs)
	}
	if line, ok := store.ConsumePending(tabB); ok {
		t.Errorf("working tab ConsumePending = %q, want nothing typed", line)
	}
	if surfaced, _ := store.SurfaceableAtTool(tabB); len(surfaced.Threads) != 1 || surfaced.Threads[0].You.Count != 2 || len(surfaced.Events) != 1 {
		t.Fatalf("hook context = %+v, want thread burst and ask", surfaced)
	}

	store.SetTabState(tabB, StateIdle)
	if tabs, _ := store.PendingTabs(); len(tabs) != 1 || tabs[0] != tabB {
		t.Fatalf("idle PendingTabs = %v, want tabB", tabs)
	}
	line, ok := store.ConsumePending(tabB)
	if !ok || !strings.Contains(line, "2 for you from aaaaaaaa, bbbbbbbb") || !strings.Contains(line, "ask abcd2345") {
		t.Errorf("idle ConsumePending = %q, %v, want coalesced thread and ask lines", line, ok)
	}
}

// Reading a thread mid-turn settles hook-delivered messages and leaves nothing owed when the turn finishes.
func TestMidTurnReadsLeaveNothingOwedOnIdle(t *testing.T) {
	store := openTestStore(t)
	seedTabs(store)
	store.SetActiveTabState(tabB, StateWorking)

	id, _ := store.CreateThread(tabA, "Review", "one !>>"+tabB+"<<!")
	surfaced, _ := store.SurfaceableAtTool(tabB)
	store.MarkNotificationsSent(surfaced.RowIDs())
	msgs, _, _ := store.ReadUnread(id, tabB, 0, MaxUnreadRead)
	store.MarkMessagesRead(tabB, []int64{msgs[0].ID})

	store.PostMessage(tabC, id, "two !>>"+tabB+"<<!")
	if line, ok := store.ConsumePending(tabB); ok {
		t.Fatalf("mid-turn post after read typed %q", line)
	}
	msgs, _, _ = store.ReadUnread(id, tabB, msgs[0].ID, MaxUnreadRead)
	store.MarkMessagesRead(tabB, []int64{msgs[0].ID})

	store.SetTabState(tabB, StateIdle)
	if line, ok := store.ConsumePending(tabB); ok {
		t.Errorf("after mid-turn reads and idle, ConsumePending = %q, want empty", line)
	}
}

// A thread surfaced via hook context that stays unread rescues once RetypeAfter passes while idle, bounded by MaxTypings.
func TestUnreadSentRowsRescueAfterRetypeWindowWhenIdle(t *testing.T) {
	store := openTestStore(t)
	seedTabs(store)
	store.SetActiveTabState(tabB, StateWorking)

	store.CreateThread(tabA, "Review", "one !>>"+tabB+"<<!")
	surfaced, _ := store.SurfaceableAtTool(tabB)
	store.MarkNotificationsSent(surfaced.RowIDs())

	store.SetTabState(tabB, StateIdle)
	if tabs, _ := store.PendingTabs(); len(tabs) != 0 {
		t.Errorf("fresh sent row PendingTabs = %v, want empty before RetypeAfter", tabs)
	}
	if line, ok := store.ConsumePending(tabB); ok {
		t.Errorf("fresh sent row ConsumePending = %q, want empty before RetypeAfter", line)
	}

	ageSentRows(t, store, tabB)
	if tabs, _ := store.PendingTabs(); len(tabs) != 1 || tabs[0] != tabB {
		t.Fatalf("aged sent row PendingTabs = %v, want tabB", tabs)
	}
	line, ok := store.ConsumePending(tabB)
	if !ok || !strings.Contains(line, "1 for you from aaaaaaaa") {
		t.Fatalf("rescue line = %q, %v, want the unread sender", line, ok)
	}
	var attempts int
	store.db.QueryRow(`SELECT attempts FROM lg_notifications WHERE target_tab_id = ?`, tabB).Scan(&attempts)
	if attempts != 2 {
		t.Errorf("attempts after sent rescue = %d, want 2", attempts)
	}

	ageTypedRows(t, store, tabB)
	if _, ok := store.ConsumePending(tabB); !ok {
		t.Error("final rescue up to MaxTypings not composed")
	}
	ageTypedRows(t, store, tabB)
	if _, ok := store.ConsumePending(tabB); ok {
		t.Errorf("rescued past %d typings", MaxTypings)
	}
}

// An unseen pending row on an idle tab is never blocked by an earlier hook-sent row on the same thread.
func TestFreshSentRowDoesNotBlockPendingRowOnIdle(t *testing.T) {
	store := openTestStore(t)
	seedTabs(store)
	store.SetActiveTabState(tabB, StateWorking)

	id, _ := store.CreateThread(tabA, "Review", "one !>>"+tabB+"<<!")
	surfaced, _ := store.SurfaceableAtTool(tabB)
	store.MarkNotificationsSent(surfaced.RowIDs())
	store.PostMessage(tabC, id, "two !>>"+tabB+"<<!")

	store.SetTabState(tabB, StateIdle)
	if tabs, _ := store.PendingTabs(); len(tabs) != 1 || tabs[0] != tabB {
		t.Fatalf("PendingTabs = %v, want tabB owed immediately", tabs)
	}
	line, ok := store.ConsumePending(tabB)
	if !ok || !strings.Contains(line, "2 for you from aaaaaaaa, bbbbbbbb") {
		t.Fatalf("line = %q, %v, want both unread senders coalesced", line, ok)
	}
	var low, high int
	store.db.QueryRow(`SELECT MIN(attempts), MAX(attempts) FROM lg_notifications WHERE target_tab_id = ?`, tabB).Scan(&low, &high)
	if low != 1 || high != 1 {
		t.Errorf("attempts %d..%d, want first stdin typing at 1", low, high)
	}
}

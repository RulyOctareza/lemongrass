// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/faizalv/lemongrass/internal/session"
)

func TestPrintThreadUnreadShowsTheWholeBurstWithoutSkipping(t *testing.T) {
	store, g := storeWithKindsGroup(t)
	tabID = kindsOne
	t.Cleanup(func() { tabID = "" })
	args := threadArgs{limit: defaultThreadReadLimit}
	captureStdout(t, func() { printThread(store, g.ThreadID, args, nil) })

	total := session.MaxUnreadRead + 5
	for i := 1; i <= total; i++ {
		store.PostMessage(kindsLeader, g.ThreadID, fmt.Sprintf("burst %03d", i))
	}
	first := captureStdout(t, func() { printThread(store, g.ThreadID, args, nil) })
	if !strings.Contains(first, "burst 001") || !strings.Contains(first, fmt.Sprintf("burst %03d", session.MaxUnreadRead)) {
		t.Fatalf("first unread read lacks the oldest window: %q", first)
	}
	if strings.Contains(first, fmt.Sprintf("burst %03d", session.MaxUnreadRead+1)) || !strings.Contains(first, "newer unread messages remain") {
		t.Fatalf("first unread read went past the cap or did not say more remain: %q", first)
	}
	second := captureStdout(t, func() { printThread(store, g.ThreadID, args, nil) })
	for i := session.MaxUnreadRead + 1; i <= total; i++ {
		if !strings.Contains(second, fmt.Sprintf("burst %03d", i)) {
			t.Errorf("second unread read lacks burst %03d: %q", i, second)
		}
	}
	if strings.Contains(second, "burst 001") || strings.Contains(second, "newer unread messages remain") {
		t.Errorf("second unread read repeated old messages or claimed more: %q", second)
	}

	explicit := threadArgs{limit: 3, limitGiven: true}
	for i := 1; i <= 5; i++ {
		store.PostMessage(kindsLeader, g.ThreadID, fmt.Sprintf("later %d", i))
	}
	capped := captureStdout(t, func() { printThread(store, g.ThreadID, explicit, nil) })
	if !strings.Contains(capped, "later 1") || strings.Contains(capped, "later 4") || !strings.Contains(capped, "newer unread messages remain") {
		t.Errorf("an explicit --limit read = %q, want the oldest 3 unread and a remain line", capped)
	}
}

func TestThreadReadShowsAHeaderForALongMessageAndJSONShowsItWhole(t *testing.T) {
	store, g := storeWithKindsGroup(t)
	root := t.TempDir()
	store.SetRoot(root)
	storeRoot = root
	t.Cleanup(func() { storeRoot = "" })
	tabID = kindsOne
	t.Cleanup(func() { tabID = "" })

	long := "Plan for the reader\n" + strings.Repeat("x", session.MaxMessageRunes) + " !>>" + kindsOne + "<<!"
	msg, err := store.PostMessage(kindsLeader, g.ThreadID, long)
	if err != nil {
		t.Fatalf("PostMessage: %v", err)
	}
	file := filepath.Join(root, "biblio", "threads", g.ThreadID, fmt.Sprintf("%d.md", msg.ID))

	plain := captureStdout(t, func() { printThread(store, g.ThreadID, threadArgs{limit: defaultThreadReadLimit, all: true}, nil) })
	if !strings.Contains(plain, "saved in "+file) || !strings.Contains(plain, "first line: Plan for the reader") || !strings.Contains(plain, "(mentions "+session.TabLabel(kindsOne)+")") {
		t.Fatalf("plain read = %q, want the header with mentions, the file and the first line", plain)
	}
	if strings.Contains(plain, strings.Repeat("x", 200)) {
		t.Errorf("plain read printed the long body inline: %q", plain)
	}

	var got jsonThread
	out := captureStdout(t, func() { printThreadJSON(store, g.ThreadID, threadArgs{limit: defaultThreadReadLimit}) })
	if err := json.Unmarshal([]byte(out), &got); err != nil || len(got.Messages) != 1 {
		t.Fatalf("JSON read = %q (%v)", out, err)
	}
	if strings.TrimSpace(got.Messages[0].Body) != strings.TrimSpace(long) {
		t.Errorf("JSON body is %d characters, want the whole message", len(got.Messages[0].Body))
	}

	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	gone := captureStdout(t, func() { printThread(store, g.ThreadID, threadArgs{limit: defaultThreadReadLimit, all: true}, nil) })
	if !strings.Contains(gone, "its file "+file+" is missing") {
		t.Errorf("read after the file went = %q, want the missing notice", gone)
	}
}

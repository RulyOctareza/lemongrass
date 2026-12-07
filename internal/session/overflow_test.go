// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func rootedStore(t *testing.T) (*Store, string) {
	t.Helper()
	store := openTestStore(t)
	root := t.TempDir()
	store.SetRoot(root)
	return store, root
}

// A body of title line, filler past the cap, and a mention at its very end.
func longBody(mention string) string {
	return "\n  Findings on the store  \n" + strings.Repeat("word ", MaxMessageRunes/5+10) + "\nfor " + mention
}

func TestLongMessageIsSavedToAFileWithItsMentionsAndFirstLine(t *testing.T) {
	store, root := rootedStore(t)
	seedTabs(store)
	id, _ := store.CreateThread(tabA, "Review", "short")
	body := longBody("!>>" + tabB + "<<!")

	msg, err := store.PostMessage(tabA, id, body)
	if err != nil {
		t.Fatalf("PostMessage: %v", err)
	}
	rel := "threads/" + id + "/" + itoa(msg.ID) + ".md"
	if msg.BodyFile != rel || msg.BodyChars != len([]rune(body)) || msg.Body != "Findings on the store" {
		t.Errorf("posted = file %q chars %d body %q", msg.BodyFile, msg.BodyChars, msg.Body)
	}
	if len(msg.Mentions) != 1 || msg.Mentions[0] != tabB {
		t.Errorf("mentions = %v, want the tab named at the end of the full body", msg.Mentions)
	}
	saved, err := os.ReadFile(filepath.Join(root, "biblio", filepath.FromSlash(rel)))
	if err != nil || string(saved) != body {
		t.Errorf("saved file = %v, want the whole body", err)
	}
	ignore, _ := os.ReadFile(filepath.Join(root, ".gitignore"))
	if !strings.Contains(string(ignore), "biblio/") {
		t.Errorf(".gitignore = %q, want biblio/ added by the init routine", ignore)
	}
	if _, err := os.Stat(filepath.Join(root, "biblio", "books", "toc.md")); err != nil {
		t.Errorf("the init routine did not lay out biblio/: %v", err)
	}

	msgs, _, _ := store.ReadThread(id, 0, 10)
	if msgs[0].BodyFile != rel || msgs[0].BodyChars != msg.BodyChars || msgs[0].Body != "Findings on the store" {
		t.Errorf("read back = %+v", msgs[0])
	}
	ResolveOffloads(root, msgs)
	abs := filepath.Join(root, "biblio", filepath.FromSlash(rel))
	if msgs[0].BodyPath != abs || msgs[0].BodyMissing {
		t.Errorf("resolved path %q missing %v", msgs[0].BodyPath, msgs[0].BodyMissing)
	}
	thread, _ := store.ThreadByID(id)
	out := FormatThreadRead(thread, msgs, false, false)
	if !strings.Contains(out, "long message, "+groupDigits(msg.BodyChars)+" characters, saved in "+abs+"\nfirst line: Findings on the store") {
		t.Errorf("read output lacks the offload header:\n%s", out)
	}
	if strings.Contains(out, "word word") {
		t.Error("read output carries the long body")
	}

	full := HydrateOffloads(root, msgs)
	if full[0].Body != body || msgs[0].Body != "Findings on the store" {
		t.Error("hydration did not return the whole body in a copy")
	}

	os.Remove(abs)
	ResolveOffloads(root, msgs)
	if !msgs[0].BodyMissing || !strings.Contains(FormatThreadRead(thread, msgs, false, false), "its file "+abs+" is missing") {
		t.Error("a missing file was not reported")
	}
	if gone := HydrateOffloads(root, msgs); !gone[0].BodyMissing || gone[0].Body != "Findings on the store" {
		t.Errorf("hydrating a missing file = %+v, want the clipped line marked missing", gone[0])
	}
}

func TestMessageAtTheCapStaysInTheStore(t *testing.T) {
	store, root := rootedStore(t)
	body := strings.Repeat("é", MaxMessageRunes)
	id, err := store.CreateThread(tabA, "title", body)
	if err != nil {
		t.Fatalf("CreateThread: %v", err)
	}
	msgs, _, _ := store.ReadThread(id, 0, 1)
	if msgs[0].Body != body || msgs[0].BodyFile != "" {
		t.Errorf("message at the cap was offloaded: %+v", msgs[0].BodyFile)
	}
	if _, err := os.Stat(filepath.Join(root, "biblio")); err == nil {
		t.Error("a message at the cap set up biblio/")
	}
}

func TestBadMentionInALongMessageRefusesItBeforeAnyFile(t *testing.T) {
	store, root := rootedStore(t)
	seedTabs(store)
	id, _ := store.CreateThread(tabA, "Review", "short")
	if _, err := store.PostMessage(tabA, id, longBody("!>>lead")); err == nil {
		t.Fatal("a long message with a label mention was accepted")
	}
	if _, err := os.Stat(filepath.Join(root, "biblio")); err == nil {
		t.Error("a refused post wrote under biblio/")
	}
}

func TestFailedFileWriteRollsThePostBack(t *testing.T) {
	store, root := rootedStore(t)
	id, _ := store.CreateThread(tabA, "Review", "short")
	if err := os.WriteFile(filepath.Join(root, "biblio"), []byte("not a folder"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.PostMessage(tabA, id, longBody("")); err == nil {
		t.Fatal("a post whose file could not be written was accepted")
	}
	if th, _ := store.ThreadByID(id); th.MessageCount != 1 {
		t.Errorf("message count = %d, want the failed post rolled back", th.MessageCount)
	}
}

func TestUnregisteredProjectRefusesALongMessage(t *testing.T) {
	store := openTestStore(t)
	id, _ := store.CreateThread(tabA, "Review", "short")
	if _, err := store.PostMessage(tabA, id, longBody("")); err == nil || !strings.Contains(err.Error(), "not registered") {
		t.Errorf("error = %v, want the project named as unregistered", err)
	}
}

func TestLongConflictPostsAreSavedToFiles(t *testing.T) {
	store, root := rootedStore(t)
	for _, tab := range []string{tabA, tabB} {
		store.RegisterTab(tab, "claude")
	}
	th, _ := store.OpenConflict(conflictScope, tabA, "")
	long := "Why both\n" + strings.Repeat("because ", 300)

	human, err := store.PostHumanMessages(conflictScope, []HumanMessage{{Body: long}})
	if err != nil || human[0].BodyFile == "" {
		t.Fatalf("PostHumanMessages = %+v, %v, want an offloaded message", human, err)
	}
	if p := ownedRows(t, store, tabA); len(p.Threads) != 1 || p.Threads[0].You.Count != 1 {
		t.Errorf("assignee owed %+v, want the long message's mention", p.Threads)
	}
	reply, err := store.PostConflictReply(tabA, human[0].ID, long)
	if err != nil || reply.BodyFile == "" || reply.Body != "Why both" {
		t.Errorf("PostConflictReply = %+v, %v", reply, err)
	}
	decision, err := store.PostDecision(tabA, "a.go", 1, long)
	if err != nil || decision.BodyFile == "" {
		t.Errorf("PostDecision = %+v, %v", decision, err)
	}
	question, err := store.PostQuestion(tabA, "a.go", 2, long, []string{"ours", "theirs"})
	if err != nil || question.BodyFile == "" {
		t.Errorf("PostQuestion = %+v, %v", question, err)
	}
	if _, err := store.PostQuestion(tabA, "a.go", 3, "short", []string{strings.Repeat("o", maxOptionRunes+1)}); err == nil {
		t.Error("an option over its cap was accepted")
	}
	if _, err := store.PostMessage(tabA, th.ID, long+" !>>"+tabB+"<<!"); err == nil {
		t.Error("a long conflict post with a mention at its end was accepted")
	}

	msgs, _, _ := store.ReadThread(th.ID, 0, 10)
	ResolveOffloads(root, msgs)
	out := FormatThreadRead(th, msgs, false, false)
	if !strings.Contains(out, "question on a.go block 2:\nlong message, ") || !strings.Contains(out, "option 2: theirs") {
		t.Errorf("question read lacks the offload header or its options:\n%s", out)
	}
}

func TestLongVerdictTextIsSavedPerBlock(t *testing.T) {
	store, root := rootedStore(t)
	store.RegisterTab(tabA, "claude")
	th, _ := store.OpenConflict(conflictScope, tabA, "")
	long := "Not this way\n" + strings.Repeat("reason ", 400)
	msg, err := store.PostVerdicts(conflictScope, Verdicts{Path: "a.go", Verdicts: []Verdict{
		{Block: 1, Verdict: VerdictAccepted, Digest: "d"},
		{Block: 2, Verdict: VerdictRejected, Text: long, TextFile: "../../etc/passwd"},
		{Block: 3, Verdict: VerdictAsked, Text: "short ask"},
	}}, false)
	if err != nil {
		t.Fatalf("PostVerdicts: %v", err)
	}
	var batch Verdicts
	json.Unmarshal([]byte(msg.Data), &batch)
	rel := "threads/" + th.ID + "/" + itoa(msg.ID) + "-block-2.md"
	v := batch.Verdicts[1]
	if v.TextFile != rel || v.Text != "Not this way" || v.TextChars != len([]rune(strings.TrimSpace(long))) {
		t.Errorf("stored verdict = %+v", v)
	}
	if batch.Verdicts[2].TextFile != "" || batch.Verdicts[2].Text != "short ask" {
		t.Errorf("short verdict = %+v", batch.Verdicts[2])
	}
	abs := filepath.Join(root, "biblio", filepath.FromSlash(rel))
	if saved, err := os.ReadFile(abs); err != nil || string(saved) != strings.TrimSpace(long) {
		t.Errorf("block file = %v", err)
	}

	msgs, _, _ := store.ReadThread(th.ID, 0, 10)
	ResolveOffloads(root, msgs)
	out := FormatThreadRead(th, msgs, false, false)
	if !strings.Contains(out, "block 2: rejected, revise it and decide again: Not this way ("+groupDigits(v.TextChars)+" characters, full text in "+abs+")") {
		t.Errorf("verdict read lacks the file:\n%s", out)
	}
	full := HydrateOffloads(root, msgs)
	var hydrated Verdicts
	json.Unmarshal([]byte(full[0].Data), &hydrated)
	if hydrated.Verdicts[1].Text != strings.TrimSpace(long) || hydrated.Verdicts[1].TextMissing {
		t.Errorf("hydrated verdict = %+v", hydrated.Verdicts[1].TextFile)
	}
	os.Remove(abs)
	json.Unmarshal([]byte(HydrateOffloads(root, msgs)[0].Data), &hydrated)
	if !hydrated.Verdicts[1].TextMissing || hydrated.Verdicts[1].Text != "Not this way" {
		t.Errorf("hydrated missing verdict = %+v", hydrated.Verdicts[1])
	}
	if out := FormatThreadRead(th, msgs, false, false); !strings.Contains(out, "its file "+abs+" is missing") {
		t.Errorf("missing verdict file not reported:\n%s", out)
	}
}

func TestClipFirstLine(t *testing.T) {
	long := strings.Repeat("a", ClipRunes+10)
	cases := map[string]string{
		"\n\n  first  \nsecond": "first",
		long:                    strings.Repeat("a", ClipRunes) + "…",
		"   \n":                 "",
	}
	for in, want := range cases {
		if got := clipFirstLine(in); got != want {
			t.Errorf("clipFirstLine(%q) = %q, want %q", in, got, want)
		}
	}
	if groupDigits(5432) != "5,432" || groupDigits(2001) != "2,001" || groupDigits(123456) != "123,456" || groupDigits(999) != "999" {
		t.Error("groupDigits")
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package behavior

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func readTestRows(t *testing.T, path string) []map[string]any {
	t.Helper()
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var rows []map[string]any
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		var row map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			t.Fatalf("malformed row %q: %v", scanner.Text(), err)
		}
		rows = append(rows, row)
	}
	return rows
}

func TestOffRecordsNothing(t *testing.T) {
	home := t.TempDir()
	if err := RecordCall(home, Call{Session: "s1", Tool: "Bash", Verdict: VerdictAllow}); err != nil {
		t.Fatal(err)
	}
	if err := RecordMark(home, Mark{Kind: KindPrompt, Session: "s1"}); err != nil {
		t.Fatal(err)
	}
	if err := RecordAsk(home, AskOutcome{ID: "a"}); err != nil {
		t.Fatal(err)
	}
	if err := RecordRequests(home, "s1", []Request{{At: time.Now(), Input: 1}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(Dir(home)); !os.IsNotExist(err) {
		t.Fatalf("the log directory exists while off: %v", err)
	}
}

func TestOnRecordsAndClearKeepsKeyAndSwitch(t *testing.T) {
	home := t.TempDir()
	if err := SetEnabled(home, true); err != nil {
		t.Fatal(err)
	}
	h1, err := NewHasher(home)
	if err != nil {
		t.Fatal(err)
	}
	if err := RecordCall(home, Call{Session: "s1", Tool: "Bash", Verdict: VerdictDeny, Rule: "rm-force", Command: h1.Hash("rm -rf /")}); err != nil {
		t.Fatal(err)
	}
	if err := RecordAsk(home, AskOutcome{ID: "a", State: "declined"}); err != nil {
		t.Fatal(err)
	}
	rows := readTestRows(t, filepath.Join(Dir(home), "s1.jsonl"))
	if len(rows) != 1 || rows[0]["kind"] != KindCall || rows[0]["rule"] != "rm-force" {
		t.Fatalf("rows = %v", rows)
	}
	if err := Clear(home); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"s1.jsonl", asksFile} {
		if _, err := os.Stat(filepath.Join(Dir(home), name)); !os.IsNotExist(err) {
			t.Errorf("%s survived the clear", name)
		}
	}
	if !Enabled(home) {
		t.Error("clear switched the log off")
	}
	h2, err := NewHasher(home)
	if err != nil {
		t.Fatal(err)
	}
	if h1.Hash("rm -rf /") != h2.Hash("rm -rf /") {
		t.Error("clear replaced the key")
	}
	if err := SetEnabled(home, false); err != nil || Enabled(home) {
		t.Fatalf("switching off: %v", err)
	}
}

func TestHashIsKeyedAndHoldsNoText(t *testing.T) {
	a, err := NewHasher(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewHasher(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cmd := "cat ~/.ssh/id_ed25519"
	if a.Hash(cmd) == b.Hash(cmd) {
		t.Error("two installs hash alike")
	}
	if a.Hash(cmd) != a.Hash(cmd) || a.Hash(cmd) == a.Hash(cmd+" ") {
		t.Error("hash is not a stable function of the text")
	}
	if len(a.Hash(cmd)) != hashChars || strings.Contains(a.Hash(cmd), "ssh") || a.Hash("") != "" {
		t.Errorf("hash %q", a.Hash(cmd))
	}
}

func TestKeyFileMode(t *testing.T) {
	home := t.TempDir()
	if _, err := NewHasher(home); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(Dir(home), keyFile))
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode&0o077 != 0 && os.PathSeparator == '/' {
		t.Errorf("key mode %o", mode)
	}
}

func TestConcurrentAppendsStayWhole(t *testing.T) {
	home := t.TempDir()
	if err := SetEnabled(home, true); err != nil {
		t.Fatal(err)
	}
	const writers, each = 16, 50
	var wg sync.WaitGroup
	for w := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range each {
				bins := []string{strings.Repeat("b", 60), strings.Repeat("c", 60), string(rune('a' + w))}
				if err := RecordCall(home, Call{Session: "s1", Tool: "Bash", Verdict: VerdictAllow, Binaries: bins}); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
	if rows := readTestRows(t, filepath.Join(Dir(home), "s1.jsonl")); len(rows) != writers*each {
		t.Fatalf("%d rows, want %d", len(rows), writers*each)
	}
}

func TestRowsDropTextThatIsNotAName(t *testing.T) {
	home := t.TempDir()
	if err := SetEnabled(home, true); err != nil {
		t.Fatal(err)
	}
	c := Call{Session: "s1", Tool: "Bash", Verdict: VerdictAllow, Binaries: []string{"git", "echo secret value"}, Lgrass: "ask; rm -rf"}
	if err := RecordCall(home, c); err != nil {
		t.Fatal(err)
	}
	if err := RecordCall(home, Call{Session: "../escape", Tool: "Bash"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(Dir(home), "s1.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "secret") || strings.Contains(string(data), "rm -rf") || !strings.Contains(string(data), `"git"`) {
		t.Errorf("row %s", data)
	}
	if _, err := os.Stat(filepath.Join(home, ".lemongrass", "escape.jsonl")); !os.IsNotExist(err) {
		t.Error("a malformed session id reached the file system")
	}
}

func TestRequestsBeforeSwitchOnAreSkipped(t *testing.T) {
	home := t.TempDir()
	if err := SetEnabled(home, true); err != nil {
		t.Fatal(err)
	}
	since, _ := Since(home)
	five := int64(5)
	reqs := []Request{
		{At: since.Add(-time.Hour), Input: 1},
		{At: since.Add(time.Second), Input: 2, CacheWrite5m: &five},
	}
	if err := RecordRequests(home, "s1", reqs); err != nil {
		t.Fatal(err)
	}
	rows := readTestRows(t, filepath.Join(Dir(home), "s1.jsonl"))
	if len(rows) != 1 || rows[0]["input"] != float64(2) || rows[0]["cache_write_5m"] != float64(5) || rows[0]["cache_write_1h"] != nil {
		t.Fatalf("rows = %v", rows)
	}
}

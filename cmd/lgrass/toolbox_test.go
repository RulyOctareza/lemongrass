// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/faizalv/lemongrass/internal/guard"
)

func TestToolboxLimitMatchesTheGuard(t *testing.T) {
	if toolboxLimit != guard.ToolboxLimit {
		t.Errorf("toolboxLimit %d, guard.ToolboxLimit %d", toolboxLimit, guard.ToolboxLimit)
	}
}

// list builds the listing from each item folder's about.md, sorted by slug, and names an item that has none.
func TestToolboxListReadsEachItem(t *testing.T) {
	root := t.TempDir()
	box := filepath.Join(root, "biblio", "toolbox")
	if err := os.MkdirAll(box, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, _ := toolboxList(root, nil); !strings.Contains(out, "empty") {
		t.Errorf("empty list = %q", out)
	}
	for slug, about := range map[string]string{"zeta": "[db] Second.\nmore text", "alpha": "[sh,ci] First.", "bare": ""} {
		if err := os.MkdirAll(filepath.Join(box, slug), 0o755); err != nil {
			t.Fatal(err)
		}
		if about != "" {
			if err := os.WriteFile(filepath.Join(box, slug, "about.md"), []byte(about), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.WriteFile(filepath.Join(box, "loose.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := toolboxList(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"3 of 40", "alpha [sh,ci] First.", "zeta [db] Second.", "bare (no about.md yet)"} {
		if !strings.Contains(out, want) {
			t.Errorf("list lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "more text") || strings.Contains(out, "loose") {
		t.Errorf("list shows more than first lines of items:\n%s", out)
	}
	if strings.Index(out, "alpha") > strings.Index(out, "zeta") {
		t.Errorf("list not sorted:\n%s", out)
	}
	if _, err := toolboxList(t.TempDir(), nil); err == nil || !strings.Contains(err.Error(), "lgrass biblio init") {
		t.Errorf("no biblio: err %v", err)
	}
	if _, err := toolboxList(root, []string{"x"}); err == nil {
		t.Errorf("list with an argument passed")
	}
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package how

import (
	"strings"
	"testing"
)

func TestToolboxManuals(t *testing.T) {
	root := biblioRoot(t)
	wantAll(t, render(t, root, "toolbox"), "add", "update", "remove", "list")
	for action, want := range map[string]string{
		"add":    "Make the item.",
		"update": "Change the item's files in place",
		"remove": "deleting its folder",
		"list":   "lgrass toolbox list",
	} {
		wantAll(t, render(t, root, "toolbox", action), want, "holds at most 40", "Every folder in `biblio/toolbox/` counts as an item", "about.md")
	}
	if _, err := Render(t.TempDir(), []string{"toolbox", "add"}); err == nil || !strings.Contains(err.Error(), "lgrass biblio init") {
		t.Errorf("toolbox add without biblio/: err %v", err)
	}
}

// The tag rules have one home, write/tags.md, and are printed in full wherever a tagged line is written.
func TestTagRulesPrintWhereTagsAreWritten(t *testing.T) {
	root := biblioRoot(t)
	const rule = "A tag is one token, lowercase or camelCase"
	for _, args := range [][]string{{"write", "tags"}, {"write", "book"}, {"write", "handover"}, {"toolbox", "add"}} {
		wantAll(t, render(t, root, args...), rule)
	}
	if strings.Contains(fragment("write/chapter-rules.md", nil), "camelCase") {
		t.Errorf("chapter-rules.md still holds its own copy of the tag rules")
	}
}

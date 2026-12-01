// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/faizalv/lemongrass/internal/grouplaws"
	"github.com/faizalv/lemongrass/internal/project"
)

// The approved orientation paragraph (biblio sibling-projects notes, Guidance wording) for a group of X and Y.
const approvedGroupParagraph = "This project is linked with sibling projects: X at `/path/X`, where every tab of the group starts, and Y at `/path/Y`. You may read and change any of them, and each keeps its own `biblio`, laws, books and tasks; work in a project follows that project's laws. Before you work in a project other than the one you are on, switch to it with `lgrass project switch <name>`. It prepares you for that project, and `lgrass biblio`, `how` and `toolbox` then act on it. `lgrass project` lists the group and shows which project you and the human are on."

func TestGroupTemplateIsInstalledBesideTheOrientation(t *testing.T) {
	k, _ := fakeHome(t)
	if err := k.reconcile(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(k.orientationDir(), groupTemplateFile))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(groupParagraph) {
		t.Error("the installed group template differs from its embedded copy")
	}
	if groupTemplateFile != grouplaws.TemplateFile {
		t.Errorf("installed as %s, lgrassd reads %s", groupTemplateFile, grouplaws.TemplateFile)
	}
}

func TestGroupTemplateRendersTheApprovedParagraph(t *testing.T) {
	members := []project.Project{{Name: "X", Path: "/path/X"}, {Name: "Y", Path: "/path/Y"}}
	if got := grouplaws.RenderParagraph(string(groupParagraph[:len(groupParagraph)-1]), members); got != approvedGroupParagraph {
		t.Errorf("rendered = %q\nwant       %q", got, approvedGroupParagraph)
	}
}

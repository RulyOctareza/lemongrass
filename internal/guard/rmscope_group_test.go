// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

//go:build !windows

package guard

import (
	"os"
	"path/filepath"
	"testing"
)

// groupProjects is a launch project, a linked sibling and an unrelated project.
func groupProjects(t *testing.T) (root, sibling, unrelated, home string) {
	t.Helper()
	root, home, _ = rmProject(t)
	sibling = filepath.Join(home, "work", "web")
	unrelated = filepath.Join(home, "work", "other")
	for _, dir := range []string{filepath.Join(sibling, "dist"), filepath.Join(sibling, ".git"), filepath.Join(sibling, "biblio", "books"),
		filepath.Join(sibling, "biblio", "scratchpad", "task"), filepath.Join(unrelated, "dist")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root, sibling, unrelated, home
}

func TestDeletionExemptionCoversTheGroup(t *testing.T) {
	root, sibling, unrelated, home := groupProjects(t)
	cases := []struct {
		command string
		cwd     string
		want    string
	}{
		{"rm -rf " + filepath.Join(sibling, "dist"), root, ""},
		{"cd " + sibling + " && rm -rf dist", root, ""},
		{"rm -rf dist", sibling, ""},
		{"find " + filepath.Join(sibling, "dist") + " -delete", root, ""},
		{"rm -rf " + filepath.Join(sibling, "biblio", "scratchpad", "task"), root, ""},
		{"rm -rf " + filepath.Join(unrelated, "dist"), root, "rm-force"},
		{"cd " + unrelated + " && rm -rf dist", root, "rm-force"},
		{"rm -rf dist", unrelated, "rm-force"},
		{"rm -rf " + sibling, root, "rm-force"},
		{"rm -rf " + filepath.Join(sibling, ".git"), root, "rm-force"},
		{"rm -rf " + filepath.Join(sibling, "biblio", "books"), root, "rm-force"},
	}
	for _, tc := range cases {
		t.Run(tc.command+" in "+tc.cwd, func(t *testing.T) {
			in := Input{Tool: "Bash", Command: tc.command, Cwd: tc.cwd, Home: home, ProjectRoot: root, GroupRoots: []string{sibling}}
			if got := ruleOf(Decide(in, Policy{})); got != tc.want {
				t.Errorf("rule = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDeletionInSiblingNeedsTheGroup(t *testing.T) {
	root, sibling, _, home := groupProjects(t)
	in := Input{Tool: "Bash", Command: "rm -rf " + filepath.Join(sibling, "dist"), Cwd: root, Home: home, ProjectRoot: root}
	if got := ruleOf(Decide(in, Policy{})); got != "rm-force" {
		t.Errorf("rule without the group = %q, want rm-force", got)
	}
}

func TestPowerShellDeletionExemptionCoversTheGroup(t *testing.T) {
	psJudgeReady(t)
	root, sibling, unrelated, home := groupProjects(t)
	for _, tc := range []struct{ ps, want string }{
		{"Remove-Item -Recurse -Force " + filepath.Join(sibling, "dist"), ""},
		{"Remove-Item -Recurse -Force " + filepath.Join(unrelated, "dist"), "rm-force"},
	} {
		in := Input{Tool: "PowerShell", Command: tc.ps, Cwd: root, Home: home, ProjectRoot: root, GroupRoots: []string{sibling}}
		if got := ruleOf(psDecide(in, Policy{})); got != tc.want {
			t.Errorf("%s: rule = %q (%s), want %q", tc.ps, got, psDetail(psDecide(in, Policy{})), tc.want)
		}
	}
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package guard

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestObserveFlags(t *testing.T) {
	cwd := t.TempDir()
	home := t.TempDir()
	cases := []struct {
		name    string
		tool    string
		command string
		check   func(Observation) bool
	}{
		{"indirect", "Bash", "ls | xargs rm", func(o Observation) bool { return o.Indirect }},
		{"inline code", "Bash", "python3 -c 'print(1)'", func(o Observation) bool { return o.InlineCode && !o.ScriptFile }},
		{"inline code is no target", "Bash", `python3 -c 'import os; os.remove("/etc/x")'`, func(o Observation) bool { return o.InlineCode && len(o.Targets) == 0 }},
		{"heredoc code", "Bash", "python3 - <<'EOF'\nprint(1)\nEOF", func(o Observation) bool { return o.InlineCode }},
		{"script file", "Bash", "python3 ./tool.py", func(o Observation) bool { return o.ScriptFile && !o.InlineCode }},
		{"dynamic target", "Bash", `rm -rf "$TMP/x"`, func(o Observation) bool { return o.DynamicTarget && !o.DynamicCommand }},
		{"dynamic command", "Bash", "$CMD foo", func(o Observation) bool { return o.DynamicCommand && len(o.Binaries) == 0 }},
		{"opaque shell", "Bash", "cmd /c dir", func(o Observation) bool { return o.OpaqueShell }},
		{"unparseable", "Bash", "echo 'unclosed", func(o Observation) bool { return o.Unparseable }},
		{"plain", "Bash", "ls -la", func(o Observation) bool {
			return !o.Indirect && !o.InlineCode && !o.ScriptFile && !o.DynamicTarget && !o.DynamicCommand && !o.OpaqueShell && !o.Unparseable
		}},
		{"lgrass subcommand", "Bash", "cd /tmp && lgrass ask ask.yaml", func(o Observation) bool { return o.Lgrass == "ask" }},
		{"binaries once in order", "Bash", "git status && ls && git diff", func(o Observation) bool {
			return slices.Equal(o.Binaries, []string{"git", "ls"})
		}},
		{"powershell", "PowerShell", "Get-ChildItem", func(o Observation) bool { return len(o.Binaries) == 1 && !o.Unparseable }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := Observe(Input{Tool: tc.tool, Command: tc.command, Cwd: cwd, Home: home})
			if !tc.check(o) {
				t.Fatalf("Observe(%q) = %+v", tc.command, o)
			}
		})
	}
}

func TestObserveTargets(t *testing.T) {
	cwd := ResolveDir(t.TempDir())
	home := ResolveDir(t.TempDir())
	if err := os.WriteFile(filepath.Join(cwd, "notes.md"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	o := Observe(Input{Tool: "Bash", Command: "rm notes.md missing.md /etc/hosts ~/x > out/log.txt; git commit -m message", Cwd: cwd, Home: home})
	want := []string{filepath.Join(cwd, "notes.md"), "/etc/hosts", filepath.Join(home, "x"), filepath.Join(cwd, "out/log.txt")}
	for _, w := range want {
		if !slices.Contains(o.Targets, w) {
			t.Errorf("targets %v miss %s", o.Targets, w)
		}
	}
	for _, unwanted := range []string{filepath.Join(cwd, "missing.md"), filepath.Join(cwd, "message"), cwd} {
		if slices.Contains(o.Targets, unwanted) {
			t.Errorf("targets %v hold %s", o.Targets, unwanted)
		}
	}

	file := Observe(Input{Tool: "Edit", Paths: []string{"src/a.go"}, Cwd: cwd, Home: home})
	if !slices.Equal(file.Targets, []string{filepath.Join(cwd, "src/a.go")}) {
		t.Errorf("file tool targets = %v", file.Targets)
	}
}

func TestTargetClass(t *testing.T) {
	home := ResolveDir(t.TempDir())
	root := filepath.Join(home, "proj")
	cases := map[string]string{
		filepath.Join(root, "biblio", "books", "toc.md"): TargetBiblio,
		filepath.Join(root, "main.go"):                   TargetProject,
		root:                                             TargetProject,
		filepath.Join(home, ".bashrc"):                   TargetHome,
		"/etc/hosts":                                     TargetSystem,
	}
	for target, want := range cases {
		if got := TargetClass(target, root, home); got != want {
			t.Errorf("TargetClass(%s) = %s, want %s", target, got, want)
		}
	}
	if got := TargetClass(filepath.Join(ResolveDir(os.TempDir()), "scratch"), "", ""); got != TargetTemp {
		t.Errorf("temp target = %s", got)
	}
}

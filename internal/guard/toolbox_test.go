// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package guard

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// toolboxProject makes a project whose toolbox holds items x and, to reach items in all, filler items, beside a
// scratchpad item folder and a loose file to copy in.
func toolboxProject(t *testing.T, items int) string {
	t.Helper()
	root := t.TempDir()
	mustWrite := func(rel string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"s.mjs", "run.sh", "q.py", "r.ps1", "about.md"} {
		mustWrite("biblio/toolbox/x/" + name)
	}
	for i := 1; i < items; i++ {
		mustWrite(fmt.Sprintf("biblio/toolbox/filler%02d/about.md", i))
	}
	mustWrite("biblio/scratchpad/t/item/a.sh")
	mustWrite("a.sh")
	return root
}

type toolboxCall struct {
	tool    string
	command string
	paths   []string
}

func judgeToolbox(t *testing.T, root string, c toolboxCall) string {
	t.Helper()
	in := Input{Tool: c.tool, Command: c.command, Paths: c.paths, Writes: len(c.paths) > 0, Cwd: root, ProjectRoot: root, Home: t.TempDir()}
	if v := Decide(in, Policy{}); v != nil {
		return v.RuleID
	}
	return "pass"
}

func bash(command string) toolboxCall { return toolboxCall{tool: "Bash", command: command} }
func pwsh(command string) toolboxCall { return toolboxCall{tool: "PowerShell", command: command} }
func write(path string) toolboxCall   { return toolboxCall{tool: "Write", paths: []string{path}} }

// Under the limit the toolbox is a plain folder: items are read, run, edited, made and removed with normal tools.
func TestToolboxIsAPlainFolderUnderTheLimit(t *testing.T) {
	root := toolboxProject(t, 1)
	item := filepath.Join(root, "biblio/toolbox/x/s.mjs")
	for _, c := range []toolboxCall{
		bash("cat biblio/toolbox/x/run.sh"),
		bash("find biblio/toolbox -type f"),
		bash("tree biblio/toolbox"),
		bash("lgrass biblio log biblio/toolbox"),
		bash("OUT=o timeout 150 node biblio/toolbox/x/s.mjs a 1"),
		bash("cd biblio/scratchpad/t && timeout 150 node " + item + " a 1"),
		bash("cp biblio/toolbox/x/run.sh out.sh"),
		bash("echo x >> biblio/toolbox/x/notes.md"),
		bash("sed -i s/a/b/ biblio/toolbox/x/run.sh"),
		bash("mkdir -p biblio/toolbox/y/sub"),
		bash("cp -r biblio/scratchpad/t/item biblio/toolbox/"),
		bash("mv biblio/scratchpad/t/item biblio/toolbox/item2"),
		bash("rm -r biblio/toolbox/x"),
		bash("python3 - <<'EOF'\nopen('biblio/toolbox/x/q.sql', 'w').write('select 1')\nEOF"),
		write("biblio/toolbox/x/run.sh"),
		write("biblio/toolbox/new/run.sh"),
		{tool: "Edit", paths: []string{"biblio/toolbox/x/s.mjs"}},
		{tool: "Read", paths: []string{"biblio/toolbox/x/s.mjs"}},
		pwsh("node biblio/toolbox/x/s.mjs a 1"),
		pwsh("Get-Content biblio/toolbox/x/about.md"),
		pwsh("Get-ChildItem biblio/toolbox -Recurse"),
		pwsh("Set-Content biblio/toolbox/x/notes.md x"),
		pwsh("Copy-Item a.sh biblio/toolbox/x/"),
		pwsh("New-Item -ItemType Directory biblio/toolbox/y"),
		pwsh("Remove-Item -Recurse biblio/toolbox/x"),
	} {
		if got := judgeToolbox(t, root, c); got != "pass" {
			t.Errorf("%s %q %v = %s, want pass", c.tool, c.command, c.paths, got)
		}
	}
}

// A file at the top of the toolbox belongs to no item, so making one is refused at any count, while removing a file passes.
func TestToolboxRefusesALooseFile(t *testing.T) {
	root := toolboxProject(t, 1)
	for _, c := range []toolboxCall{
		bash("echo x > biblio/toolbox/loose.md"),
		bash("touch biblio/toolbox/loose.md"),
		bash("cp a.sh biblio/toolbox/"),
		bash("nice cp a.sh biblio/toolbox/loose.sh"),
		write("biblio/toolbox/loose.md"),
		pwsh("Set-Content biblio/toolbox/loose.md x"),
		pwsh("Copy-Item a.sh biblio/toolbox/"),
	} {
		if got := judgeToolbox(t, root, c); got != toolboxRule {
			t.Errorf("%s %q %v = %s, want %s", c.tool, c.command, c.paths, got, toolboxRule)
		}
	}
	if got := judgeToolbox(t, root, bash("rm biblio/toolbox/x/run.sh")); got != "pass" {
		t.Errorf("removing a file = %s, want pass", got)
	}
	if got := judgeToolbox(t, root, bash("rm -r biblio/toolbox")); got == "pass" {
		t.Errorf("removing the toolbox itself passed, want it refused")
	}
}

// At ToolboxLimit items a new item is refused, counting every new item the whole command makes, while work inside the
// items that exist goes on.
func TestToolboxRefusesANewItemAtTheLimit(t *testing.T) {
	full := toolboxProject(t, ToolboxLimit)
	for _, c := range []toolboxCall{
		bash("mkdir biblio/toolbox/new"),
		bash("timeout 5 mkdir -p biblio/toolbox/new/sub"),
		bash("cp -r biblio/scratchpad/t/item biblio/toolbox/"),
		bash("mv biblio/scratchpad/t/item biblio/toolbox/new"),
		write("biblio/toolbox/new/run.sh"),
		pwsh("New-Item -ItemType Directory biblio/toolbox/new"),
		pwsh("Copy-Item -Recurse biblio/scratchpad/t/item biblio/toolbox/"),
	} {
		if got := judgeToolbox(t, full, c); got != toolboxRule {
			t.Errorf("full: %s %q %v = %s, want %s", c.tool, c.command, c.paths, got, toolboxRule)
		}
	}
	for _, c := range []toolboxCall{
		bash("echo x >> biblio/toolbox/x/notes.md"),
		bash("rm -r biblio/toolbox/x"),
		write("biblio/toolbox/x/run.sh"),
		pwsh("Set-Content biblio/toolbox/x/notes.md x"),
	} {
		if got := judgeToolbox(t, full, c); got != "pass" {
			t.Errorf("full: %s %q %v = %s, want pass", c.tool, c.command, c.paths, got)
		}
	}
	oneLeft := toolboxProject(t, ToolboxLimit-1)
	if got := judgeToolbox(t, oneLeft, bash("mkdir biblio/toolbox/a")); got != "pass" {
		t.Errorf("one slot left, one new item = %s, want pass", got)
	}
	for _, c := range []toolboxCall{
		bash("mkdir biblio/toolbox/a biblio/toolbox/b"),
		bash("mkdir biblio/toolbox/a && mkdir biblio/toolbox/b"),
	} {
		if got := judgeToolbox(t, oneLeft, c); got != toolboxRule {
			t.Errorf("one slot left: %q = %s, want %s", c.command, got, toolboxRule)
		}
	}
}

// A wrapper's wrapped command is path-checked as its own call, so the wrapper adds no write the command does not make.
func TestWrapperArgumentsAreJudgedOnTheWrappedCall(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	judge := func(command string) string {
		if v := Decide(Input{Tool: "Bash", Command: command, Cwd: root, ProjectRoot: root, Home: home}, Policy{}); v != nil {
			return v.RuleID
		}
		return "pass"
	}
	for _, command := range []string{"timeout 5 cat ~/.bashrc", "nice -n 5 grep x ~/.zshrc", "nohup cat ~/.bashrc"} {
		if got := judge(command); got != "pass" {
			t.Errorf("%q = %s, want pass", command, got)
		}
	}
	for _, command := range []string{"timeout 5 tee -a ~/.bashrc", "nice cp hook .git/hooks/pre-commit"} {
		if got := judge(command); got != "persistence-write" {
			t.Errorf("%q = %s, want persistence-write", command, got)
		}
	}
	if got := judge("timeout 5 cat ~/.ssh/id_rsa"); got != "secret-path" {
		t.Errorf("timeout cat of a key = %s, want secret-path", got)
	}
}

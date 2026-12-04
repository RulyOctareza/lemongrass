// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/faizalv/lemongrass/internal/berries"
	"github.com/faizalv/lemongrass/internal/project"
	"github.com/faizalv/lemongrass/internal/session"
	"github.com/faizalv/lemongrass/internal/testenv"
)

type groupFixture struct {
	anchor, sibling, loner project.Project
}

// newGroupFixture registers three projects under a fresh home and links the second to the first; the third stays
// outside any group.
func newGroupFixture(t *testing.T) groupFixture {
	t.Helper()
	testenv.Home(t)
	t.Setenv(groupLawsInPromptEnv, "")
	base := t.TempDir()
	reg := func(name string) project.Project {
		dir := filepath.Join(base, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		p, err := project.Register(dir)
		if err != nil {
			t.Fatalf("Register %s: %v", name, err)
		}
		return p
	}
	f := groupFixture{anchor: reg("alpha"), sibling: reg("beta"), loner: reg("gamma")}
	if err := project.Link(f.anchor.ID, f.sibling.ID); err != nil {
		t.Fatalf("Link: %v", err)
	}
	return f
}

func registerTab(t *testing.T, proj project.Project, tab, vendor, sessionID string) {
	t.Helper()
	store, err := session.Open(session.DBPath(), proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.RegisterTab(tab, vendor); err != nil {
		t.Fatal(err)
	}
	if sessionID != "" {
		if err := store.RecordTabSession(tab, sessionID); err != nil {
			t.Fatal(err)
		}
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestGroupTabResolvesContentFromWorkingProjectAndStateFromLaunch(t *testing.T) {
	f := newGroupFixture(t)
	t.Chdir(f.loner.Path)
	registerTab(t, f.anchor, "tab1", "claude", "s1")

	if got, _ := resolveWorking("tab1", f.anchor.Path); got.ID != f.anchor.ID {
		t.Fatalf("working before switch = %s, want the launch project", got.Name)
	}
	if _, err := runProject("tab1", f.anchor.Path, []string{"switch", "beta"}); err != nil {
		t.Fatalf("switch: %v", err)
	}
	if got, _ := resolveWorking("tab1", f.anchor.Path); got.ID != f.sibling.ID {
		t.Fatalf("working after switch = %s, want beta", got.Name)
	}
	if got, _ := resolveLaunch("tab1", f.anchor.Path); got.ID != f.anchor.ID {
		t.Fatalf("launch = %s, want alpha whatever the cwd", got.Name)
	}

	// berries reads the working project's access map, which only beta has here.
	writeFile(t, filepath.Join(f.sibling.Path, berries.MapFile), "roles: [user]\nroutes:\n  - route: GET /items\n    allow: [user]\n    source: prd\n    status: proposed\n")
	working, _ := resolveWorking("tab1", f.anchor.Path)
	store := berries.Store{Dir: t.TempDir()}
	if _, err := runBerries(nil, working, store, []string{"seeds"}); err != nil {
		t.Fatalf("berries on the working project: %v", err)
	}
}

func TestWorkingProjectOutsideTheGroupFallsBackToLaunch(t *testing.T) {
	f := newGroupFixture(t)
	store, err := session.Open(session.DBPath(), f.anchor.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetWorkingProject("tab1", f.loner.ID); err != nil {
		t.Fatal(err)
	}
	store.Close()
	if got, _ := resolveWorking("tab1", f.anchor.Path); got.ID != f.anchor.ID {
		t.Fatalf("working = %s, want alpha since gamma is not in the group", got.Name)
	}
}

func TestTabOutsideGroupKeepsCwdForContent(t *testing.T) {
	f := newGroupFixture(t)
	t.Chdir(f.anchor.Path)
	if got, _ := resolveWorking("tab1", f.loner.Path); got.ID != f.anchor.ID {
		t.Fatalf("working = %s, want the cwd project alpha", got.Name)
	}
	if got, _ := resolveLaunch("tab1", f.loner.Path); got.ID != f.loner.ID {
		t.Fatalf("launch = %s, want gamma", got.Name)
	}
}

func TestTablessSessionResolvesFromCwd(t *testing.T) {
	f := newGroupFixture(t)
	t.Chdir(f.sibling.Path)
	if got, _ := resolveWorking("", f.anchor.Path); got.ID != f.sibling.ID {
		t.Fatalf("working = %s, want beta", got.Name)
	}
	if got, _ := resolveLaunch("", f.anchor.Path); got.ID != f.sibling.ID {
		t.Fatalf("launch = %s, want beta", got.Name)
	}
	if _, err := runProject("", f.anchor.Path, []string{"switch", "beta"}); err == nil {
		t.Fatal("switch without a tab succeeded")
	}
}

func TestProjectListMarksAnchorTabAndHuman(t *testing.T) {
	f := newGroupFixture(t)
	runProject("tab1", f.anchor.Path, []string{"switch", "beta"})
	store, _ := session.Open(session.DBPath(), f.anchor.ID)
	if _, err := store.SetGroupFocus(f.sibling.ID); err != nil {
		t.Fatal(err)
	}
	store.Close()

	out, err := runProject("tab1", f.anchor.Path, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "Linked projects:\n" +
		"- alpha at `" + f.anchor.Path + "`: where every tab of the group starts.\n" +
		"- beta at `" + f.sibling.Path + "`: you are working on it; the human is on it.\n"
	if out != want {
		t.Fatalf("list =\n%s\nwant\n%s", out, want)
	}

	out, _ = runProject("tab1", f.loner.Path, nil)
	if !strings.Contains(out, "is not linked with any sibling project") {
		t.Fatalf("loner list = %q", out)
	}
}

func TestProjectNameErrors(t *testing.T) {
	f := newGroupFixture(t)
	if _, err := runProject("tab1", f.anchor.Path, []string{"sibling", "gamma"}); err == nil || !strings.Contains(err.Error(), "alpha, beta") {
		t.Fatalf("unknown name err = %v", err)
	}
	if _, err := runProject("tab1", f.loner.Path, []string{"switch", "alpha"}); err == nil {
		t.Fatal("switch outside a group succeeded")
	}
	if _, err := runProject("tab1", f.anchor.Path, []string{"sibling", "BETA"}); err != nil {
		t.Fatalf("case-insensitive name: %v", err)
	}
}

func TestSiblingDoesNotSwitch(t *testing.T) {
	f := newGroupFixture(t)
	registerTab(t, f.anchor, "tab1", "claude", "s1")
	out, err := runProject("tab1", f.anchor.Path, []string{"sibling", "beta"})
	if err != nil {
		t.Fatal(err)
	}
	first := "beta at `" + f.sibling.Path + "`. You are still working on alpha; run `lgrass project switch beta` before you work there."
	if !strings.HasPrefix(out, first+"\n") {
		t.Fatalf("sibling first line:\n%s", out)
	}
	if got, _ := resolveWorking("tab1", f.anchor.Path); got.ID != f.anchor.ID {
		t.Fatalf("sibling switched the tab to %s", got.Name)
	}
}

func TestLawsPrintedOncePerSessionAndAgainAfterChangeOrCompaction(t *testing.T) {
	f := newGroupFixture(t)
	registerTab(t, f.anchor, "tab1", "claude", "s1")
	summary := filepath.Join(f.sibling.Path, "biblio", "laws", "summary.md")
	writeFile(t, summary, "# Laws summary\n\nPreamble.\n\n- Rule one. -- biblio/laws/one.md\n")

	sibling := func() string {
		out, err := runProject("tab1", f.anchor.Path, []string{"sibling", "beta"})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	printed := "beta's laws, which work in beta follows:\n- Rule one. -- biblio/laws/one.md"
	unchanged := "beta's laws are unchanged since this session read them."

	if out := sibling(); !strings.Contains(out, printed) || strings.Contains(out, "Preamble") {
		t.Fatalf("first call should print the rule lines only:\n%s", out)
	}
	if out := sibling(); !strings.Contains(out, unchanged) {
		t.Fatalf("second call should say unchanged:\n%s", out)
	}

	writeFile(t, summary, "# Laws summary\n\n- Rule one. -- biblio/laws/one.md\n- Rule two. -- biblio/laws/two.md\n")
	if out := sibling(); !strings.Contains(out, "- Rule two.") {
		t.Fatalf("a changed summary should print again:\n%s", out)
	}
	if out := sibling(); !strings.Contains(out, unchanged) {
		t.Fatalf("after reprinting it should say unchanged:\n%s", out)
	}

	store, _ := session.Open(session.DBPath(), f.anchor.ID)
	if err := store.ClearLawsRead("s1"); err != nil {
		t.Fatal(err)
	}
	store.Close()
	if out := sibling(); !strings.Contains(out, "- Rule two.") {
		t.Fatalf("after a compaction the laws should print again:\n%s", out)
	}

	registerTab(t, f.anchor, "tab2", "claude", "s2")
	out, _ := runProject("tab2", f.anchor.Path, []string{"sibling", "beta"})
	if !strings.Contains(out, "- Rule two.") {
		t.Fatalf("another session should get the laws printed:\n%s", out)
	}
}

func TestLawsInGroupSummaryPromptAreNotPrinted(t *testing.T) {
	f := newGroupFixture(t)
	registerTab(t, f.anchor, "tab1", "codex", "s1")
	data := "- Rule one. -- biblio/laws/one.md\n"
	writeFile(t, filepath.Join(f.sibling.Path, "biblio", "laws", "summary.md"), data)
	t.Setenv(groupLawsInPromptEnv, f.anchor.ID+":abc,"+f.sibling.ID+":"+session.LawsHash([]byte(data)))

	out, _ := runProject("tab1", f.anchor.Path, []string{"switch", "beta"})
	if !strings.Contains(out, "beta's laws are in your system prompt, in the group laws summary.") || strings.Contains(out, "Rule one") {
		t.Fatalf("group summary tab:\n%s", out)
	}

	writeFile(t, filepath.Join(f.sibling.Path, "biblio", "laws", "summary.md"), data+"- Rule two.\n")
	out, _ = runProject("tab1", f.anchor.Path, []string{"sibling", "beta"})
	if !strings.Contains(out, "Rule two") {
		t.Fatalf("laws changed since the prompt was compiled should print:\n%s", out)
	}
}

func TestSwitchBackToLaunchProjectOmitsShellRuleAndInstructionFiles(t *testing.T) {
	f := newGroupFixture(t)
	registerTab(t, f.anchor, "tab1", "claude", "s1")
	writeFile(t, filepath.Join(f.anchor.Path, "CLAUDE.md"), "x")
	writeFile(t, filepath.Join(f.anchor.Path, "biblio", "laws", "summary.md"), "- Rule.\n")
	runProject("tab1", f.anchor.Path, []string{"switch", "beta"})
	out, _ := runProject("tab1", f.anchor.Path, []string{"switch", "alpha"})
	if strings.Contains(out, "does not last") || strings.Contains(out, "instruction files") {
		t.Fatalf("launch project briefing has a shell rule or instruction files:\n%s", out)
	}
	if !strings.Contains(out, "alpha's laws are unchanged since this session read them.") {
		t.Fatalf("launch project laws:\n%s", out)
	}
	if got, _ := resolveWorking("tab1", f.anchor.Path); got.ID != f.anchor.ID {
		t.Fatalf("working = %s after switching back", got.Name)
	}
}

func TestBriefingOrderAndContent(t *testing.T) {
	f := newGroupFixture(t)
	registerTab(t, f.anchor, "tab1", "claude", "s1")
	root := f.sibling.Path
	writeFile(t, filepath.Join(root, "AGENTS.md"), "x")
	writeFile(t, filepath.Join(root, "CLAUDE.md"), "x")
	writeFile(t, filepath.Join(root, "README.md"), "# Beta\n\n[![ci](x)](y)\n\nBeta serves the\nshop's orders.\n\nMore.\n")
	writeFile(t, filepath.Join(root, "biblio", "handover", "whiteboard.md"), "1. task-a [x] -> task-a.md\n")
	git := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q", "-b", "main")
	git("add", "README.md")
	git("commit", "-q", "-m", "first commit")

	out, err := runProject("tab1", f.anchor.Path, []string{"switch", "beta"})
	if err != nil {
		t.Fatal(err)
	}
	want := "You are now working on beta (`" + root + "`), and `lgrass biblio`, `how` and `toolbox` act on beta until you switch again.\n\n" +
		"A `cd` into beta does not last, so start each shell command with `cd " + root + " &&` and use absolute paths.\n\n" +
		"Read beta's instruction files before changing code in beta, since this session did not load them: `" + filepath.Join(root, "AGENTS.md") + "`, `" + filepath.Join(root, "CLAUDE.md") + "`.\n\n" +
		"beta has no laws.\n\n" +
		"Git: branch `main`, last commit \"first commit\", 3 uncommitted files.\n" +
		"README: Beta serves the shop's orders.\n" +
		"beta has `biblio/`.\n\n" +
		"beta's whiteboard:\n  1. task-a [x] -> task-a.md\n\n" +
		"Reaching beta never needs a change to how the session was launched. When a path in beta is refused, tell the human what was refused, and never add directories to the session, link folders, edit the agent's settings or hooks, or ask for a restart.\n"
	if out != want {
		t.Fatalf("briefing =\n%s\nwant\n%s", out, want)
	}
}

func TestShellRulePerVendor(t *testing.T) {
	cases := map[string][]string{
		"claude": {"A `cd` into beta does not last, so start each shell command with `cd /b &&` and use absolute paths."},
		"codex":  {"Run shell commands with `/b` as the call's working directory and use absolute paths in patches."},
		"agy":    {"Run each command with `/b` as its working directory and use absolute paths in file edits."},
		"": {
			"Claude: A `cd` into beta does not last, so start each shell command with `cd /b &&` and use absolute paths.",
			"Codex: Run shell commands with `/b` as the call's working directory and use absolute paths in patches.",
		},
	}
	for vendor, want := range cases {
		got := shellRules(vendor, "beta", "/b")
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("vendor %q: got %q", vendor, got)
		}
	}
}

func TestReadmeDescription(t *testing.T) {
	cases := map[string]string{
		"Title\n=====\n\nFirst para\ncontinues.\n\nSecond.": "First para continues.",
		"<p align=center><img></p>\n\n## Intro\n\nHello.":   "Hello.",
		"```\ncode\n```\n\nAfter code.":                     "After code.",
		"# Only a title\n":                                  "",
	}
	for readme, want := range cases {
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, "readme.md"), readme)
		if got := readmeDescription(dir); got != want {
			t.Errorf("readme %q: got %q, want %q", readme, got, want)
		}
	}
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "README.md"), strings.Repeat("word ", 100))
	if got := readmeDescription(dir); len([]rune(got)) > readmeDescriptionMax+3 || !strings.HasSuffix(got, "...") {
		t.Errorf("long description not capped: %d runes", len([]rune(got)))
	}
}

func TestGitLineOutsideARepo(t *testing.T) {
	if got := gitLine(t.TempDir()); got != "Git: not a git repository." {
		t.Fatalf("got %q", got)
	}
}

func TestSwitchToTheWorkingProjectSaysSoInOneLine(t *testing.T) {
	f := newGroupFixture(t)
	registerTab(t, f.anchor, "tab1", "claude", "s1")
	out, err := runProject("tab1", f.anchor.Path, []string{"switch", "alpha"})
	if err != nil || out != "You are already working on alpha.\n" {
		t.Fatalf("switch to the working project = %q, %v", out, err)
	}
	runProject("tab1", f.anchor.Path, []string{"switch", "beta"})
	if out, _ := runProject("tab1", f.anchor.Path, []string{"switch", "beta"}); out != "You are already working on beta.\n" {
		t.Fatalf("second switch to beta = %q", out)
	}
}

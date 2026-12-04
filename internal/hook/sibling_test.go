// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package hook

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/faizalv/lemongrass/internal/grouplaws"
	"github.com/faizalv/lemongrass/internal/project"
	"github.com/faizalv/lemongrass/internal/session"
	"github.com/faizalv/lemongrass/internal/testenv"
)

const siblingTab = "12121212-1212-4212-8212-121212121212"

// siblingGroup registers an anchor with laws and a sibling with laws, links them and opens the anchor's store.
func siblingGroup(t *testing.T, linked bool) (project.Project, project.Project, *session.Store, string) {
	t.Helper()
	home := testenv.Home(t)
	var out [2]project.Project
	for i, rule := range []string{"- Alpha rule. -- biblio/laws/a.md\n", "- Beta rule. -- biblio/laws/b.md\n"} {
		root := t.TempDir()
		os.MkdirAll(filepath.Join(root, "biblio", "laws"), 0o755)
		os.WriteFile(filepath.Join(root, "biblio", "laws", "summary.md"), []byte(rule), 0o644)
		p, err := project.Register(root)
		if err != nil {
			t.Fatal(err)
		}
		out[i] = p
	}
	if linked {
		if err := project.Link(out[0].ID, out[1].ID); err != nil {
			t.Fatal(err)
		}
		os.MkdirAll(filepath.Join(home, ".lemongrass", "orientation"), 0o755)
		if _, err := grouplaws.Refresh([]project.Project{out[0], out[1]}); err != nil {
			t.Fatal(err)
		}
	}
	store, err := session.Open(session.DBPath(), out[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return out[0], out[1], store, home
}

func contextOf(result hookResult) string { return result.AdditionalContext }

func TestFocusNoteArrivesWithThePromptOnly(t *testing.T) {
	_, y, store, _ := siblingGroup(t, true)
	ref := session.FocusChange{From: "x", To: y.ID, Name: y.Name}.Ref()
	store.InsertTabNotices(session.SourceFocus, []string{siblingTab}, func(string) (string, bool) { return ref, true })
	if pending, _ := store.PendingForTab(siblingTab); !pending.Empty() {
		t.Fatal("the focus row would wake the tab")
	}
	if got := notificationContext(store, siblingTab, false); len(got) != 0 {
		t.Errorf("a tool call surfaced the focus note: %v", got)
	}
	payload := hookEvent{SessionID: "s1", TabID: siblingTab, Vendor: "claude"}
	want := "[lg] The human switched to " + y.Name + " in the app. A request that names no project is about " + y.Name + ". Run `lgrass project switch " + y.Name + "` before you work there."
	if got := contextOf(hookUserPromptSubmit(store, payload)); !strings.Contains(got, want) {
		t.Errorf("prompt context = %q, want %q", got, want)
	}
	if got := contextOf(hookUserPromptSubmit(store, payload)); strings.Contains(got, "switched") {
		t.Error("the focus note arrived twice")
	}
}

func TestWriteTipOncePerSiblingWhileWorkingElsewhere(t *testing.T) {
	x, y, store, _ := siblingGroup(t, true)
	written := []string{filepath.Join(y.Path, "src", "app.go")}
	tips := writeTips(store, siblingTab, x, written)
	want := "[lg] You changed a file in " + y.Name + " while your working project is " + x.Name + ". Run `lgrass project switch " + y.Name + "` so `lgrass` commands act on " + y.Name + "."
	if len(tips) != 1 || tips[0] != want {
		t.Fatalf("tips = %q, want %q", tips, want)
	}
	if again := writeTips(store, siblingTab, x, written); len(again) != 0 {
		t.Errorf("the tip repeated: %v", again)
	}
	if own := writeTips(store, siblingTab, x, []string{filepath.Join(x.Path, "main.go")}); len(own) != 0 {
		t.Errorf("a write in the working project got a tip: %v", own)
	}
	store.SetWorkingProject(siblingTab, y.ID)
	if onY := writeTips(store, siblingTab, x, written); len(onY) != 0 {
		t.Errorf("a write in the working project y got a tip: %v", onY)
	}
}

func TestWriteTipNeedsAGroup(t *testing.T) {
	x, y, store, _ := siblingGroup(t, false)
	if tips := writeTips(store, siblingTab, x, []string{filepath.Join(y.Path, "a.go")}); len(tips) != 0 {
		t.Errorf("an unlinked project got a tip: %v", tips)
	}
}

func TestPostToolUseCarriesTheWriteTip(t *testing.T) {
	x, y, store, _ := siblingGroup(t, true)
	input, _ := json.Marshal(map[string]string{"file_path": filepath.Join(y.Path, "a.go")})
	payload := hookEvent{SessionID: "s1", TabID: siblingTab, Vendor: "claude", ToolName: "Write", ToolInput: input, Cwd: x.Path}
	if got := contextOf(hookPostToolUse(store, payload, x.Path)); !strings.Contains(got, "You changed a file in "+y.Name) {
		t.Errorf("PostToolUse context = %q, want the write tip", got)
	}
}

func TestLawsAndLinkNotesArriveAtToolCalls(t *testing.T) {
	_, y, store, _ := siblingGroup(t, true)
	store.InsertTabNotices(session.SourceLaws, []string{siblingTab}, func(string) (string, bool) {
		return session.LawsChange{Added: []string{"- In " + y.Name + ": Beta rule."}}.Ref(), true
	})
	store.InsertTabNotices(session.SourceLink, []string{siblingTab}, func(string) (string, bool) {
		return session.ProjectNotice{Name: y.Name, Path: y.Path}.Ref(), true
	})
	got := strings.Join(notificationContext(store, siblingTab, false), "\n")
	for _, want := range []string{"- In " + y.Name + ": Beta rule.", "The project " + y.Name + " at `" + y.Path + "` is now a sibling of this project. Sibling projects are your responsibility too"} {
		if !strings.Contains(got, want) {
			t.Errorf("tool call context %q lacks %q", got, want)
		}
	}
}

func TestSessionStartAfterCompactionNamesTheWorkingProject(t *testing.T) {
	x, y, store, _ := siblingGroup(t, true)
	store.RecordLaws("s1", y.ID, "hash")
	payload := hookEvent{SessionID: "s1", TabID: siblingTab, Vendor: "claude", SessionSource: "compact"}
	if got := contextOf(hookSessionStart(store, payload, x.Path)); strings.Contains(got, "your working project") {
		t.Errorf("a tab on its launch project was told %q", got)
	}
	if _, ok, _ := store.LawsRead("s1", y.ID); ok {
		t.Error("compaction kept the laws record")
	}
	store.SetWorkingProject(siblingTab, y.ID)
	store.RecordLaws("s1", y.ID, "hash")
	want := "[lg] your working project is " + y.Name + " (`" + y.Path + "`)"
	if got := contextOf(hookSessionStart(store, payload, x.Path)); !strings.Contains(got, want) {
		t.Errorf("compaction context = %q, want %q", got, want)
	}
	if id, ok, _ := store.WorkingProject(siblingTab); !ok || id != y.ID {
		t.Error("compaction reset the working project")
	}
	store.RecordLaws("s1", y.ID, "hash")
	payload.SessionSource = "resume"
	hookSessionStart(store, payload, x.Path)
	if _, ok, _ := store.LawsRead("s1", y.ID); !ok {
		t.Error("a resume cleared the laws record")
	}
}

func TestAgySessionStartCarriesGroupLawsAndTheStartLine(t *testing.T) {
	x, y, store, home := siblingGroup(t, true)
	orientation := "# Orientation\n\n## Where you are\n\nYou run in a tab.\n\n## What reaches you\n\nHooks.\n"
	os.WriteFile(filepath.Join(home, ".lemongrass", "orientation", "agy-tab.md"), []byte(orientation), 0o644)
	payload := hookEvent{SessionID: "s1", TabID: siblingTab, Vendor: "agy", PreserveSessionState: true}
	got := contextOf(hookSessionStart(store, payload, x.Path))
	if !strings.HasPrefix(got, strings.TrimSpace(orientation)+"\n\n") {
		t.Errorf("agy orientation = %q, want it unchanged", got)
	}
	if !strings.Contains(got, "In "+y.Name+": Beta rule.") || !strings.Contains(got, "# Group laws summary") {
		t.Errorf("agy context lacks the group laws: %q", got)
	}
	if !strings.Contains(got, "[lg] Your working project is "+x.Name) {
		t.Errorf("agy context lacks the start line: %q", got)
	}
}

func TestAgySessionStartOutsideAGroupIsUnchanged(t *testing.T) {
	x, _, store, home := siblingGroup(t, false)
	orientation := "## Where you are\n\nYou run in a tab.\n"
	os.MkdirAll(filepath.Join(home, ".lemongrass", "orientation"), 0o755)
	os.WriteFile(filepath.Join(home, ".lemongrass", "orientation", "agy-tab.md"), []byte(orientation), 0o644)
	payload := hookEvent{SessionID: "s1", TabID: siblingTab, Vendor: "agy", PreserveSessionState: true}
	got := contextOf(hookSessionStart(store, payload, x.Path))
	if !strings.HasPrefix(got, strings.TrimSpace(orientation)+"\n\n- Alpha rule.") {
		t.Errorf("context outside a group = %q, want the orientation then the project's own laws", got)
	}
	if strings.Contains(got, "working project") {
		t.Errorf("a tab outside a group got the start line: %q", got)
	}
}

func TestSessionStartNamesTheHumansProject(t *testing.T) {
	x, y, store, _ := siblingGroup(t, true)
	payload := hookEvent{SessionID: "s1", TabID: siblingTab, Vendor: "claude", SessionSource: "startup"}
	here := "[lg] Your working project is " + x.Name + " at `" + x.Path + "`. It has 1 sibling project, listed by `lgrass project`. Sibling projects are your responsibility too, even though they often share no code or access, so never assume one can use another's. Run `lgrass project switch <name>` before you work in one."
	if got := contextOf(hookSessionStart(store, payload, x.Path)); !strings.Contains(got, here) {
		t.Errorf("start context = %q, want %q", got, here)
	}

	store.SetGroupFocus(y.ID)
	ref := session.FocusChange{From: x.ID, To: y.ID, Name: y.Name}.Ref()
	store.InsertTabNotices(session.SourceFocus, []string{siblingTab}, func(string) (string, bool) { return ref, true })
	elsewhere := "[lg] Your working project is " + x.Name + " at `" + x.Path + "`. It has 1 sibling project, listed by `lgrass project`. Sibling projects are your responsibility too, even though they often share no code or access, so never assume one can use another's. Run `lgrass project switch <name>` before you work in one. The human is in the project " + y.Name + " at `" + y.Path + "`, so what they mention without naming a project is there."
	got := contextOf(hookSessionStart(store, payload, x.Path))
	if !strings.Contains(got, elsewhere) {
		t.Errorf("start context = %q, want %q", got, elsewhere)
	}
	if line, reminder := strings.Index(got, elsewhere), strings.Index(got, "lgrass how work"); reminder >= 0 && line > reminder {
		t.Error("the start line comes after the how reminder")
	}
	if got := contextOf(hookUserPromptSubmit(store, payload)); strings.Contains(got, "switched") {
		t.Errorf("the focus note repeated what the start line said: %q", got)
	}

	store.SetWorkingProject(siblingTab, y.ID)
	onY := "[lg] Your working project is " + y.Name + " at `" + y.Path + "`. It has 1 sibling project"
	if got := contextOf(hookSessionStart(store, payload, x.Path)); !strings.Contains(got, onY) || strings.Contains(got, "The human is in") {
		t.Errorf("start context on the sibling = %q", got)
	}
}

func TestSessionStartLineNeedsATab(t *testing.T) {
	x, _, store, _ := siblingGroup(t, true)
	payload := hookEvent{SessionID: "s1", Vendor: "claude", SessionSource: "startup"}
	if got := contextOf(hookSessionStart(store, payload, x.Path)); strings.Contains(got, "working project") {
		t.Errorf("a session outside a tab got the start line: %q", got)
	}
}

func TestGroupStartCountsSiblings(t *testing.T) {
	got := session.FormatGroupStart("app", "/p/app", 10, "", "")
	if !strings.Contains(got, "It has 10 sibling projects, listed by") {
		t.Errorf("ten siblings = %q", got)
	}
}

func TestAgyResumeCarriesTheStartLine(t *testing.T) {
	x, y, store, _ := siblingGroup(t, true)
	store.SetGroupFocus(y.ID)
	t.Setenv(agyResumedEnv, "resumed-launch")
	payload := hookEvent{SessionID: "s1", TabID: siblingTab, Vendor: "agy", Cwd: x.Path}
	got := contextOf(hookUserPromptSubmit(store, payload))
	if !strings.Contains(got, "[lg] Your working project is "+x.Name) || !strings.Contains(got, "The human is in the project "+y.Name) {
		t.Errorf("agy resume context = %q, want the start line", got)
	}
	if again := contextOf(hookUserPromptSubmit(store, payload)); strings.Contains(again, "Your working project") {
		t.Error("the start line repeated within one launch")
	}
}

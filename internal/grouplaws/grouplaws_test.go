// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package grouplaws

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/faizalv/lemongrass/internal/project"
	"github.com/faizalv/lemongrass/internal/session"
	"github.com/faizalv/lemongrass/internal/testenv"
)

func member(t *testing.T, id, name, summary string) project.Project {
	t.Helper()
	root := filepath.Join(t.TempDir(), name)
	if summary != "" {
		if err := os.MkdirAll(filepath.Join(root, "biblio", "laws"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "biblio", "laws", "summary.md"), []byte(summary), 0o644); err != nil {
			t.Fatal(err)
		}
	} else if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	return project.Project{ID: id, Name: name, Path: root}
}

const header = "# Laws summary\n\nOne line per law.\n\n"

func TestIdenticalLinesMergeCitingEverySource(t *testing.T) {
	x := member(t, "x", "alpha", header+"- Never use em dashes in any output. -- biblio/laws/no_em_dash.md\n")
	y := member(t, "y", "beta", header+"- never use  em dashes in any output -- biblio/laws/dashes.md\n")
	c, err := Compile([]project.Project{x, y})
	if err != nil {
		t.Fatal(err)
	}
	want := "- Never use em dashes in any output. -- " + filepath.Join(x.Path, "biblio/laws/no_em_dash.md") + ", " + filepath.Join(y.Path, "biblio/laws/dashes.md")
	if !strings.Contains(c.Text, want+"\n") {
		t.Errorf("compiled:\n%s\nwant the line\n%s", c.Text, want)
	}
	if strings.Count(c.Text, "\n- ") != 1 {
		t.Errorf("compiled holds %d law lines, want one merged line", strings.Count(c.Text, "\n- "))
	}
}

func TestOneWordDifferenceStaysScoped(t *testing.T) {
	x := member(t, "x", "alpha", header+"- Always run the formatter on touched files. -- biblio/laws/a.md\n")
	y := member(t, "y", "beta", header+"- Never run the formatter on touched files. -- biblio/laws/b.md\n")
	c, err := Compile([]project.Project{x, y})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"- In alpha: Always run the formatter on touched files. -- " + filepath.Join(x.Path, "biblio/laws/a.md"),
		"- In beta: Never run the formatter on touched files. -- " + filepath.Join(y.Path, "biblio/laws/b.md"),
	} {
		if !strings.Contains(c.Text, want) {
			t.Errorf("compiled:\n%s\nlacks %q", c.Text, want)
		}
	}
}

func TestPointersAreSetAsideWhenComparing(t *testing.T) {
	x := member(t, "x", "alpha", header+"- Keep it short. -- biblio/laws/short.md\n")
	y := member(t, "y", "beta", header+"- Keep it short. — biblio/laws/brief.md\n")
	c, _ := Compile([]project.Project{x, y})
	if strings.Contains(c.Text, "In alpha") || strings.Contains(c.Text, "In beta") {
		t.Errorf("lines differing only by pointer stayed scoped:\n%s", c.Text)
	}
}

func TestSourcesHashEverySummary(t *testing.T) {
	summary := header + "- A rule. -- biblio/laws/a.md\n"
	x := member(t, "x", "alpha", summary)
	y := member(t, "y", "beta", "")
	c, _ := Compile([]project.Project{x, y})
	if len(c.Sources) != 1 || c.Sources["x"] != session.LawsHash([]byte(summary)) {
		t.Errorf("sources = %v, want only alpha's hash", c.Sources)
	}
}

func TestParagraphRendersTheApprovedSentenceForOneSibling(t *testing.T) {
	template := "This project is linked with sibling projects: {projects}. You may read and change any of them."
	x := project.Project{Name: "X", Path: "/path/X"}
	y := project.Project{Name: "Y", Path: "/path/Y"}
	got := RenderParagraph(template, []project.Project{x, y})
	want := "This project is linked with sibling projects: X at `/path/X`, where every tab of the group starts, and Y at `/path/Y`. You may read and change any of them."
	if got != want {
		t.Errorf("paragraph = %q\nwant        %q", got, want)
	}
	z := project.Project{Name: "Z", Path: "/path/Z"}
	if got := RenderParagraph(template, []project.Project{x, y, z}); !strings.Contains(got, "starts, Y at `/path/Y`, and Z at `/path/Z`.") {
		t.Errorf("three members = %q", got)
	}
}

func TestRefreshWritesFilesAndReportsOnlyChangedLines(t *testing.T) {
	testenv.Home(t)
	x := member(t, "x", "alpha", header+"- Shared rule. -- biblio/laws/s.md\n- Alpha rule. -- biblio/laws/a.md\n")
	y := member(t, "y", "beta", header+"- Shared rule. -- biblio/laws/s.md\n")
	os.MkdirAll(filepath.Dir(TemplatePath()), 0o755)
	os.WriteFile(TemplatePath(), []byte("Linked: {projects}.\n"), 0o644)

	change, err := Refresh([]project.Project{x, y})
	if err != nil {
		t.Fatal(err)
	}
	// Against the anchor alone, alpha's own line keeps its text and only the shared line changes.
	if len(change.Added) != 1 || !strings.HasPrefix(change.Added[0], "- Shared rule.") || len(change.Removed) != 1 {
		t.Errorf("link change = %+v, want the shared line re-cited", change)
	}
	if !strings.Contains(Laws("x"), "- In alpha: Alpha rule.") {
		t.Errorf("laws.md = %q", Laws("x"))
	}
	if !strings.HasPrefix(Paragraph("x"), "Linked: alpha at `") {
		t.Errorf("paragraph.md = %q", Paragraph("x"))
	}
	var sources map[string]string
	data, _ := os.ReadFile(filepath.Join(Dir("x"), SourcesFile))
	if err := json.Unmarshal(data, &sources); err != nil || len(sources) != 2 {
		t.Errorf("sources.json = %s, %v", data, err)
	}

	if change, _ := Refresh([]project.Project{x, y}); !change.Empty() {
		t.Errorf("an unchanged refresh reports %+v", change)
	}

	os.WriteFile(filepath.Join(y.Path, "biblio", "laws", "summary.md"), []byte(header+"- Shared rule. -- biblio/laws/s.md\n- Beta rule. -- biblio/laws/b.md\n"), 0o644)
	change, _ = Refresh([]project.Project{x, y})
	if len(change.Added) != 1 || !strings.HasPrefix(change.Added[0], "- In beta: Beta rule.") || len(change.Removed) != 0 {
		t.Errorf("law change = %+v, want only beta's new line", change)
	}

	if err := Remove("x"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(Dir("x")); !os.IsNotExist(err) {
		t.Error("the group folder survived Remove")
	}
}

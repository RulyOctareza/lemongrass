// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// Package grouplaws compiles one laws summary for a sibling group from each member's biblio/laws/summary.md, and
// keeps it with the group's orientation paragraph under the lemongrass home. Every project's own summary stays the
// source and is never written; the group folder is a compiled copy the app puts in group tabs' system prompt.
package grouplaws

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/faizalv/lemongrass/internal/config"
	"github.com/faizalv/lemongrass/internal/project"
	"github.com/faizalv/lemongrass/internal/session"
)

const (
	LawsFile      = "laws.md"
	SourcesFile   = "sources.json"
	ParagraphFile = "paragraph.md"
	// TemplateFile is the paragraph's source, installed by lgrassconf beside the orientation files.
	TemplateFile = "group.md"
	// projectsMarker is replaced in the template by the group's names and paths.
	projectsMarker = "{projects}"
)

// Pending the human's approval: each is one constant so the approved wording drops in unchanged.
const (
	lawsTitle = "# Group laws summary"
	// %s is the group's project names joined as a list.
	lawsIntro = "One line per law of the linked projects %s. A line that names a project applies to work in that project; a line that names none applies in every project of the group. Open the linked file only when the line is not enough."
	// %s is a project name.
	scopePrefix = "In %s: "
	// %[1]s is a name, %[2]s its path; the anchor's clause names where every tab starts.
	anchorClause  = "%[1]s at `%[2]s`, where every tab of the group starts"
	siblingClause = "%[1]s at `%[2]s`"
)

// Dir is the folder of the group anchored at anchorID.
func Dir(anchorID string) string {
	return filepath.Join(config.Dir(), "groups", anchorID)
}

// TemplatePath is where lgrassconf installs the paragraph template.
func TemplatePath() string {
	return filepath.Join(config.Dir(), "orientation", TemplateFile)
}

// A law line of one project's summary: the rule as written and the pointer to its file, absolute.
type law struct {
	rule    string
	pointer string
}

// A trailing pointer is a separator dash and a path to a markdown file; it is set aside before lines are compared.
var pointerPattern = regexp.MustCompile(`\s+(--|—|–)\s+(\S+\.md)\s*$`)

// readLaws returns the bullet lines of a project's summary.md, a wrapped bullet joined onto one line, and the raw
// bytes for its hash. A missing file is no laws.
func readLaws(root string) ([]law, []byte, error) {
	data, err := os.ReadFile(filepath.Join(root, "biblio", "laws", "summary.md"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var lines []string
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, "- "):
			lines = append(lines, strings.TrimSpace(strings.TrimPrefix(line, "- ")))
		case len(lines) > 0 && strings.TrimSpace(line) != "" && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")):
			lines[len(lines)-1] += " " + strings.TrimSpace(line)
		}
	}
	laws := make([]law, 0, len(lines))
	for _, line := range lines {
		l := law{rule: line}
		if m := pointerPattern.FindStringSubmatchIndex(line); m != nil {
			l.rule = strings.TrimSpace(line[:m[0]])
			l.pointer = line[m[4]:m[5]]
			if !filepath.IsAbs(l.pointer) {
				l.pointer = filepath.Join(root, filepath.FromSlash(l.pointer))
			}
		}
		laws = append(laws, l)
	}
	return laws, data, nil
}

// normalize is the comparison key: case, whitespace and punctuation are ignored, nothing else, since one word such as
// never or always flips a rule and fuzzy matching could merge opposites.
func normalize(rule string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToLower(rule) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(r)
		default:
			space = true
		}
	}
	return b.String()
}

// Compiled is a group's laws summary and the hash of each summary.md it was built from, by project id.
type Compiled struct {
	Text    string
	Sources map[string]string
}

type entry struct {
	rule     string
	owners   []int
	pointers []string
}

// Compile merges the members' laws: a line identical after normalizing becomes one unscoped line citing every source,
// any other line stays as written, scoped to its project. Lines keep the members' order, anchor first. Text is empty
// when no member has a law.
func Compile(members []project.Project) (Compiled, error) {
	return compile(members, len(members) > 1)
}

// compile scopes every unshared line when scoped is set, which a lone anchor needs to be compared with its group.
func compile(members []project.Project, scoped bool) (Compiled, error) {
	out := Compiled{Sources: map[string]string{}}
	var entries []*entry
	byKey := map[string]*entry{}
	for i, p := range members {
		laws, raw, err := readLaws(p.Path)
		if err != nil {
			return Compiled{}, err
		}
		if raw != nil {
			out.Sources[p.ID] = session.LawsHash(raw)
		}
		for _, l := range laws {
			key := normalize(l.rule)
			e, ok := byKey[key]
			if !ok {
				e = &entry{rule: l.rule}
				byKey[key] = e
				entries = append(entries, e)
			}
			if len(e.owners) == 0 || e.owners[len(e.owners)-1] != i {
				e.owners = append(e.owners, i)
			}
			if l.pointer != "" {
				e.pointers = append(e.pointers, l.pointer)
			}
		}
	}
	if len(entries) == 0 {
		return out, nil
	}
	names := make([]string, len(members))
	for i, p := range members {
		names[i] = p.Name
	}
	var b strings.Builder
	b.WriteString(lawsTitle + "\n\n")
	b.WriteString(fmt.Sprintf(lawsIntro, joinList(names)) + "\n\n")
	for _, e := range entries {
		b.WriteString(lawLine(e, members, scoped) + "\n")
	}
	out.Text = b.String()
	return out, nil
}

func lawLine(e *entry, members []project.Project, scoped bool) string {
	line := "- "
	if len(e.owners) == 1 && scoped {
		line += fmt.Sprintf(scopePrefix, members[e.owners[0]].Name)
	}
	line += e.rule
	if len(e.pointers) > 0 {
		line += " -- " + strings.Join(e.pointers, ", ")
	}
	return line
}

// joinList joins names as "a and b" or "a, b and c".
func joinList(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

// RenderParagraph fills the template's projects marker: the anchor's clause, then each sibling. One sibling reads as
// the approved paragraph does ("X at /x, where every tab of the group starts, and Y at /y").
func RenderParagraph(template string, members []project.Project) string {
	if len(members) == 0 {
		return ""
	}
	clauses := []string{fmt.Sprintf(anchorClause, members[0].Name, members[0].Path)}
	for _, p := range members[1:] {
		clauses = append(clauses, fmt.Sprintf(siblingClause, p.Name, p.Path))
	}
	list := clauses[0]
	if len(clauses) > 1 {
		rest := clauses[1:]
		last := rest[len(rest)-1]
		if len(rest) > 1 {
			list += ", " + strings.Join(rest[:len(rest)-1], ", ")
		}
		list += ", and " + last
	}
	return strings.Replace(template, projectsMarker, list, 1)
}

// Change is what Refresh changed in the laws text, as whole lines.
type Change struct {
	Added   []string
	Removed []string
}

func (c Change) Empty() bool { return len(c.Added) == 0 && len(c.Removed) == 0 }

// Diff lists the law lines of next that prev lacks and those of prev that next lacks.
func Diff(prev, next string) Change {
	prevSet, nextSet := lawLines(prev), lawLines(next)
	var c Change
	for _, l := range lawLineList(next) {
		if !prevSet[l] {
			c.Added = append(c.Added, l)
		}
	}
	for _, l := range lawLineList(prev) {
		if !nextSet[l] {
			c.Removed = append(c.Removed, l)
		}
	}
	return c
}

func lawLineList(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "- ") {
			out = append(out, line)
		}
	}
	return out
}

func lawLines(text string) map[string]bool {
	set := map[string]bool{}
	for _, l := range lawLineList(text) {
		set[l] = true
	}
	return set
}

// Refresh recompiles the group of anchor and members (anchor first) and writes its files when their bytes differ.
// The change is measured against the laws.md on disk, or, for a new group, against the anchor's laws alone, which
// is what the anchor's running tabs hold. A missing template leaves the paragraph out until a later refresh.
func Refresh(members []project.Project) (Change, error) {
	if len(members) == 0 {
		return Change{}, errors.New("grouplaws: a group needs an anchor")
	}
	dir := Dir(members[0].ID)
	prev, err := os.ReadFile(filepath.Join(dir, LawsFile))
	if errors.Is(err, fs.ErrNotExist) {
		prevText := ""
		if _, statErr := os.Stat(dir); errors.Is(statErr, fs.ErrNotExist) {
			alone, err := compile(members[:1], true)
			if err != nil {
				return Change{}, err
			}
			prevText = alone.Text
		}
		prev = []byte(prevText)
	} else if err != nil {
		return Change{}, err
	}
	compiled, err := Compile(members)
	if err != nil {
		return Change{}, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Change{}, err
	}
	if compiled.Text == "" {
		if err := os.Remove(filepath.Join(dir, LawsFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return Change{}, err
		}
	} else if err := writeIfChanged(filepath.Join(dir, LawsFile), []byte(compiled.Text)); err != nil {
		return Change{}, err
	}
	sources, err := json.MarshalIndent(compiled.Sources, "", "  ")
	if err != nil {
		return Change{}, err
	}
	if err := writeIfChanged(filepath.Join(dir, SourcesFile), append(sources, '\n')); err != nil {
		return Change{}, err
	}
	if template, err := os.ReadFile(TemplatePath()); err == nil {
		paragraph := RenderParagraph(strings.TrimSpace(string(template)), members) + "\n"
		if err := writeIfChanged(filepath.Join(dir, ParagraphFile), []byte(paragraph)); err != nil {
			return Change{}, err
		}
	}
	return Diff(string(prev), compiled.Text), nil
}

// Remove deletes the group folder, when the anchor has no sibling left.
func Remove(anchorID string) error {
	return os.RemoveAll(Dir(anchorID))
}

// Laws is the group's compiled laws text, empty when it has none.
func Laws(anchorID string) string {
	data, err := os.ReadFile(filepath.Join(Dir(anchorID), LawsFile))
	if err != nil {
		return ""
	}
	return string(data)
}

// Paragraph is the group's rendered orientation paragraph, empty when it was never rendered.
func Paragraph(anchorID string) string {
	data, err := os.ReadFile(filepath.Join(Dir(anchorID), ParagraphFile))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// The app reads these files while it spawns a tab, so a write never shows it a half-written file.
func writeIfChanged(path string, data []byte) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return nil
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

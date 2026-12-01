// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package hook

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/faizalv/lemongrass/internal/grouplaws"
	"github.com/faizalv/lemongrass/internal/project"
	"github.com/faizalv/lemongrass/internal/session"
)

// A tab is a group tab when its launch project is in a sibling group. Every new group tab launches at the anchor,
// while a tab kept from a sibling at link launched there; both read the group's compiled laws and paragraph.

// The approved write tip (biblio sibling-projects notes, Guidance wording): %[1]s is the written project, %[2]s the
// working one.
const writeTipText = "You changed a file in %[1]s while your working project is %[2]s. Run `lgrass project switch %[1]s` so `lgrass` commands act on %[1]s."

func writeTipMark(working, written string) string { return "write-tip:" + working + ":" + written }

// projectLaws is the laws text a session of the project at projectPath reads: the group's compiled summary for a
// group tab, the project's own summary otherwise.
func projectLaws(projectPath string) string {
	if p, err := project.Resolve(projectPath); err == nil {
		if anchor, _, ok := project.Group(p); ok {
			if laws := strings.TrimSpace(grouplaws.Laws(anchor.ID)); laws != "" {
				return laws
			}
		}
	}
	return lawsSummary(projectPath)
}

// withGroupParagraph inserts the group's paragraph at the end of the orientation's "Where you are" section, where
// the app puts it for Claude and Codex, for an Antigravity tab of a group. Other tabs get the text unchanged.
func withGroupParagraph(orientation, projectPath string) string {
	if orientation == "" {
		return orientation
	}
	p, err := project.Resolve(projectPath)
	if err != nil {
		return orientation
	}
	anchor, _, ok := project.Group(p)
	if !ok {
		return orientation
	}
	paragraph := grouplaws.Paragraph(anchor.ID)
	if paragraph == "" {
		return orientation
	}
	return insertInSection(orientation, "## Where you are", paragraph)
}

// insertInSection puts paragraph after the last paragraph of the section headed by heading, before the next heading.
func insertInSection(text, heading, paragraph string) string {
	start := strings.Index(text, heading+"\n")
	if start < 0 {
		return text
	}
	bodyStart := start + len(heading) + 1
	end := len(text)
	if next := strings.Index(text[bodyStart:], "\n## "); next >= 0 {
		end = bodyStart + next + 1
	}
	section := strings.TrimRight(text[bodyStart:end], "\n")
	return text[:bodyStart] + section + "\n\n" + paragraph + "\n\n" + text[end:]
}

// workingProjectNote names the tab's working project after a compaction, when it is not the launch project.
func workingProjectNote(store *session.Store, tab string) string {
	if tab == "" {
		return ""
	}
	id, ok, err := store.WorkingProject(tab)
	if err != nil || !ok {
		return ""
	}
	p, ok := project.ByID(id)
	if !ok {
		return ""
	}
	return session.FormatCompactionWorking(p.Name, p.Path)
}

// writeTips returns the tip for each group project the call wrote in that is not the tab's working project, once
// per pair in a session, so a tab that edits a sibling is pointed at the switch without being blocked.
func writeTips(store *session.Store, tab string, launch project.Project, written []string) []string {
	if tab == "" || launch.ID == "" || len(written) == 0 {
		return nil
	}
	_, members, ok := project.Group(launch)
	if !ok {
		return nil
	}
	working := launch
	if id, ok, err := store.WorkingProject(tab); err == nil && ok {
		for _, m := range members {
			if m.ID == id {
				working = m
			}
		}
	}
	inGroup := map[string]bool{}
	for _, m := range members {
		inGroup[m.ID] = true
	}
	var tips []string
	for _, p := range project.ResolveMany(written) {
		if !inGroup[p.ID] || p.ID == working.ID {
			continue
		}
		mark := writeTipMark(working.ID, p.ID)
		marks, err := store.Marks(tab)
		if err != nil || marks[mark] {
			continue
		}
		if store.MarkReady(tab, mark) != nil {
			continue
		}
		tips = append(tips, session.Prefix+" "+fmt.Sprintf(writeTipText, p.Name, working.Name))
	}
	return tips
}

// absolutePaths resolves a tool's file paths against the call's cwd, as apply_patch paths are relative to it.
func absolutePaths(paths []string, cwd string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if !filepath.IsAbs(p) {
			if cwd == "" {
				continue
			}
			p = filepath.Join(cwd, p)
		}
		out = append(out, p)
	}
	return out
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/faizalv/lemongrass/internal/project"
	"github.com/faizalv/lemongrass/internal/session"
)

// Set by the app on a group tab's spawn to the laws summaries its launch prompt file was compiled from, as
// `<project-id>:<hash>,...` read from the group's sources.json, so a project whose summary still has that hash is
// known to sit in the tab's system prompt.
const groupLawsInPromptEnv = "LGRASS_GROUP_LAWS_IN_PROMPT"

// Neither Claude nor Codex loads these from a project the session did not launch in, so the briefing names them.
var instructionFiles = []string{"AGENTS.md", "AGENTS.override.md", "CLAUDE.md"}

const readmeDescriptionMax = 240

type lawsKind int

const (
	lawsNone lawsKind = iota
	lawsPrinted
	lawsUnchanged
	lawsInGroupPrompt
)

// briefingFacts is everything the briefing prints, gathered first so the rendering stays a pure function of it.
type briefingFacts struct {
	target   project.Project
	working  project.Project
	switched bool
	// isLaunch marks the project the session launched in, which needs no shell rule or instruction files.
	isLaunch bool
	hasTab   bool
	vendor   string

	instructionFiles []string
	lawsKind         lawsKind
	lawLines         []string
	gitLine          string
	description      string
	hasBiblio        bool
	whiteboard       []string
}

func briefing(g projectGroup, tab string, target project.Project, switched bool) string {
	f := briefingFacts{
		target:   target,
		working:  g.working,
		switched: switched,
		isLaunch: target.ID == g.launch.ID,
		hasTab:   tab != "",
	}
	var vendor, sessionID string
	store, err := session.Open(session.DBPath(), g.launch.ID)
	if err == nil {
		defer store.Close()
		if tab != "" {
			vendor, _ = store.TabVendor(tab)
			sessionID, _ = store.SessionForTab(tab)
		}
	} else {
		store = nil
	}
	f.vendor = vendor
	if !f.isLaunch {
		f.instructionFiles = presentInstructionFiles(target.Path)
	}
	var rec lawsRecord
	if store != nil {
		rec = store
	}
	f.lawsKind, f.lawLines = projectLaws(target, f.isLaunch, sessionID, rec, parseLawsInPrompt(os.Getenv(groupLawsInPromptEnv)))
	f.gitLine = gitLine(target.Path)
	f.description = readmeDescription(target.Path)
	if info, err := os.Stat(filepath.Join(target.Path, "biblio")); err == nil && info.IsDir() {
		f.hasBiblio = true
		f.whiteboard = whiteboardRows(target.Path)
	}
	return renderBriefing(f)
}

// lawsRecord is the part of the launch store that remembers which laws text a session was shown.
type lawsRecord interface {
	LawsRead(sessionID, projectID string) (string, bool, error)
	RecordLaws(sessionID, projectID, hash string) error
}

// projectLaws decides whether the session needs the project's laws printed. They are held already when the group
// summary in the tab's system prompt was compiled from the same text, when this session was shown the same text
// before (the hook clears that record on a compaction), or when the project is the one the session launched in and
// the tab has no group summary, since its own laws reach it at launch. A session with no id records nothing and is
// always shown them.
func projectLaws(target project.Project, isLaunch bool, sessionID string, rec lawsRecord, inPrompt map[string]string) (lawsKind, []string) {
	data, err := os.ReadFile(filepath.Join(target.Path, "biblio", "laws", "summary.md"))
	lines := lawLines(string(data))
	if err != nil || len(lines) == 0 {
		return lawsNone, nil
	}
	hash := session.LawsHash(data)
	if h, ok := inPrompt[target.ID]; ok && h == hash {
		return lawsInGroupPrompt, nil
	}
	if rec != nil && sessionID != "" {
		if h, ok, err := rec.LawsRead(sessionID, target.ID); err == nil && ok && h == hash {
			return lawsUnchanged, nil
		}
	}
	if isLaunch && len(inPrompt) == 0 {
		return lawsUnchanged, nil
	}
	if rec != nil && sessionID != "" {
		rec.RecordLaws(sessionID, target.ID, hash)
	}
	return lawsPrinted, lines
}

// lawLines keeps a summary's rule lines and drops its title and preamble; a summary written without bullets is
// printed whole.
func lawLines(summary string) []string {
	var bullets, all []string
	for _, line := range strings.Split(summary, "\n") {
		line = strings.TrimRight(line, " \t\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		all = append(all, line)
		if strings.HasPrefix(line, "- ") {
			bullets = append(bullets, line)
		}
	}
	if len(bullets) > 0 {
		return bullets
	}
	return all
}

func parseLawsInPrompt(v string) map[string]string {
	out := map[string]string{}
	for _, pair := range strings.Split(v, ",") {
		id, hash, ok := strings.Cut(strings.TrimSpace(pair), ":")
		if ok && id != "" && hash != "" {
			out[id] = hash
		}
	}
	return out
}

func presentInstructionFiles(root string) []string {
	var found []string
	for _, name := range instructionFiles {
		p := filepath.Join(root, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			found = append(found, p)
		}
	}
	return found
}

func gitLine(root string) string {
	run := func(args ...string) (string, bool) {
		out, err := exec.Command("git", append([]string{"-C", root}, args...)...).Output()
		return strings.TrimRight(string(out), "\r\n"), err == nil
	}
	top, ok := run("rev-parse", "--show-toplevel")
	if !ok || top == "" {
		return "Git: not a git repository."
	}
	branch, _ := run("rev-parse", "--abbrev-ref", "HEAD")
	if branch == "HEAD" || branch == "" {
		branch = "detached HEAD"
	} else {
		branch = "branch `" + branch + "`"
	}
	subject, ok := run("log", "-1", "--format=%s")
	commit := "no commits yet"
	if ok && subject != "" {
		commit = fmt.Sprintf("last commit %q", subject)
	}
	status, _ := run("-c", "core.quotePath=false", "status", "--porcelain")
	n := 0
	for _, l := range strings.Split(status, "\n") {
		if strings.TrimSpace(l) != "" {
			n++
		}
	}
	files := "files"
	if n == 1 {
		files = "file"
	}
	return fmt.Sprintf("Git: %s, %s, %d uncommitted %s.", branch, commit, n, files)
}

// readmeDescription is the README's first prose paragraph on one line, skipping titles, badges, HTML, rules and
// tables, which say nothing about what the project is.
func readmeDescription(root string) string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return ""
	}
	var path string
	for _, e := range entries {
		name := strings.ToLower(e.Name())
		if !e.IsDir() && (name == "readme" || strings.HasPrefix(name, "readme.")) {
			path = filepath.Join(root, e.Name())
			break
		}
	}
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	if len(data) > 64<<10 {
		data = data[:64<<10]
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	var para []string
	inFence := false
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			inFence = !inFence
			if len(para) > 0 {
				break
			}
			continue
		}
		if inFence {
			continue
		}
		if line == "" {
			if len(para) > 0 {
				break
			}
			continue
		}
		if i+1 < len(lines) && isSetextUnderline(strings.TrimSpace(lines[i+1])) {
			if len(para) > 0 {
				break
			}
			i++
			continue
		}
		if strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") || strings.HasPrefix(line, "[![") ||
			strings.HasPrefix(line, "<") || strings.HasPrefix(line, "|") || isSetextUnderline(line) {
			if len(para) > 0 {
				break
			}
			continue
		}
		para = append(para, line)
	}
	desc := strings.Join(para, " ")
	if r := []rune(desc); len(r) > readmeDescriptionMax {
		desc = strings.TrimSpace(string(r[:readmeDescriptionMax])) + "..."
	}
	return desc
}

func isSetextUnderline(line string) bool {
	if len(line) < 3 {
		return false
	}
	return strings.Trim(line, "=") == "" || strings.Trim(line, "-") == "" || strings.Trim(line, "*") == ""
}

func whiteboardRows(root string) []string {
	data, err := os.ReadFile(filepath.Join(root, "biblio", "handover", "whiteboard.md"))
	if err != nil {
		return nil
	}
	var rows []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		rows = append(rows, line)
	}
	return rows
}

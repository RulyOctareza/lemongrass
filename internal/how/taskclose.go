// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package how

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// A PRD above either limit sends its task to the full close.
const (
	lightPlansLimit = 6
	lightWordsLimit = 500
)

var (
	whiteboardRow = regexp.MustCompile(`^\d+\.\s+(\S+)\s.*->\s*(\S+)\s*$`)
	plansItem     = regexp.MustCompile(`^\s*[-*]\s+\\?\[([ xX])\\?\]\s*(.*)$`)
	phaseHeading  = regexp.MustCompile(`^###\s+Phase\s+\d+\b`)
)

type closeFacts struct {
	slug        string
	kind        string // build, recon, debug or notes, from the reserved files the task holds
	handover    string
	age         taskAge
	related     []relatedTask
	plans       int
	phases      int
	words       int
	open        []string
	noRootCause bool
	footprint   footprint
}

func (f closeFacts) full() bool {
	return f.handover != "" || f.size() > lightPlansLimit || f.words > lightWordsLimit ||
		f.footprint.newFiles() > 0 || len(f.footprint.files)+len(f.footprint.elsewhere) > lightFilesLimit
}

// size counts phases when the PRD has phase headings and checkboxes otherwise, since a PRD in the phase shape gives
// every step its own checkbox and would otherwise reach the full close for a small task.
func (f closeFacts) size() int {
	if f.phases > 0 {
		return f.phases
	}
	return f.plans
}

// A step is one fragment followed by the lists the tool already gathered for it.
type closeStep struct {
	file     string
	sections []closeList
}

type closeList struct {
	lead  string
	items []string
}

func taskClose(env Env, args []string) (string, error) {
	slug, err := parseSlug(args, "lgrass how task close <slug>")
	if err != nil {
		return "", err
	}
	facts, err := inspectTask(env, slug)
	if err != nil {
		return "", err
	}
	if len(facts.open) > 0 || facts.noRootCause {
		return unfinishedNotice(facts), nil
	}
	root := env.Root
	dir := filepath.Join(root, "biblio", "scratchpad", slug)
	vars := map[string]string{"slug": slug, "handover": facts.handover}

	var relatedLines []string
	for _, r := range facts.related {
		relatedLines = append(relatedLines, r.String())
	}
	var editedLines, namedLines []string
	for i, f := range facts.footprint.files {
		if i == footprintListLimit {
			namedLines = append(namedLines, fmt.Sprintf("and %d more", len(facts.footprint.files)-i))
			break
		}
		line := "`" + f.path + "`"
		if f.state != "" {
			line += " " + f.state
		}
		if f.edited {
			editedLines = append(editedLines, line)
		} else {
			namedLines = append(namedLines, line)
		}
	}
	edited := closeList{"Files edited by the sessions that wrote this task's documents. A session that also worked other tasks brings their files too; leave those out:", editedLines}
	named := closeList{"Files the task's documents name:", namedLines}
	elsewhere := closeList{"Files the same sessions edited in other projects:", facts.footprint.elsewhere}
	var chapterLines []string
	for _, c := range relatedChapters(root, facts.footprint.paths()) {
		chapterLines = append(chapterLines, c.String())
	}
	docs := readText(filepath.Join(dir, "prd.md")) + "\n" + readText(filepath.Join(dir, "recon.md")) + "\n" + readText(filepath.Join(dir, "notes.md"))
	questions := closeList{"Lines that may hold an unsettled question; settle each, or leave it when it is not one:", matchingLines(docs, questionLine)}
	chapters := closeList{"Chapters that name these files. Check each against the code and correct a now-false fact in place:", chapterLines}
	stale := closeStep{"sweep.md", []closeList{
		{"Other active tasks that mention this one or that it names. Timing only suggests how they relate: judge it, name a likely parent or child in the report, and repoint each link to the archived path:", relatedLines},
		{"Other references found before the archive; fix each to point at the archived path or drop it:", staleRefs(root, slug, facts.handover)},
	}}

	full := facts.full()
	doneFile, booksFile := facts.kind+"-done.md", facts.kind+"-books.md"
	if facts.kind == "build" {
		doneFile, booksFile = "light-done.md", "light-books.md"
		if full {
			doneFile, booksFile = "full-done.md", "full-books.md"
		}
	}
	books := closeStep{booksFile, []closeList{chapters}}
	var toolbox []closeStep
	if files := taskWorkFiles(dir); len(files) > 0 {
		toolbox = []closeStep{{"toolbox.md", []closeList{{"Work files in the task directory:", files}}}}
	}

	var steps []closeStep
	if full {
		steps = append(steps, closeStep{doneFile, []closeList{questions}}, closeStep{"full-git.md", []closeList{edited, elsewhere, named}})
		steps = append(steps,
			closeStep{"full-scope.md", []closeList{{"Written in the PRD:", matchingLines(readText(filepath.Join(dir, "prd.md")), scopeLine)}}},
			closeStep{file: "full-docs.md"},
			books,
			closeStep{"full-laws.md", []closeList{{"Activity log lines that mention a correction:", matchingLines(readText(filepath.Join(dir, "activities.md")), correctionLine)}}})
		steps = append(steps, toolbox...)
		steps = append(steps, closeStep{file: "archive.md"})
		if facts.handover != "" {
			steps = append(steps, closeStep{file: "handover.md"})
		}
		steps = append(steps, stale, closeStep{file: "full-report.md"})
	} else {
		steps = []closeStep{{doneFile, []closeList{edited, elsewhere, named, questions}}, {file: "light-log.md"}, books}
		steps = append(steps, toolbox...)
		steps = append(steps, closeStep{file: "archive.md"}, stale, closeStep{file: "light-report.md"})
	}

	signature := closeSignature(full, steps)
	short := false
	if env.LastClose != nil {
		if at, ok := env.LastClose(slug, signature); ok && time.Since(at) < repeatWindow {
			short = true
		}
	}
	if env.RecordClose != nil {
		env.RecordClose(slug, signature)
	}

	var b strings.Builder
	b.WriteString(closeHeadline(facts, full))
	b.WriteString("\n\n")
	if short {
		b.WriteString("The steps are the same as in your last close of this task, a few minutes ago: follow them as printed then. Only the titles and the freshly gathered lists are shown.\n\n## Steps\n\n")
	} else {
		b.WriteString(fragment("task/close/bar.md", vars))
		b.WriteString("\n\n## Steps\n\n")
	}
	for i, step := range steps {
		text := fragment("task/close/"+step.file, vars)
		if short {
			text = stepTitle.FindString(text)
		}
		fmt.Fprintf(&b, "%d. %s\n", i+1, text)
		for _, list := range step.sections {
			if len(list.items) == 0 {
				continue
			}
			if list.lead != "" {
				fmt.Fprintf(&b, "   %s\n", list.lead)
			}
			for _, item := range list.items {
				fmt.Fprintf(&b, "   - %s\n", item)
			}
		}
	}
	if !short {
		b.WriteString("\n## Books\n\n")
		b.WriteString(chapterRules(vars))
		b.WriteString("\n")
	}
	return b.String(), nil
}

// A repeat call inside this window, with the same steps, prints only their titles.
const repeatWindow = 5 * time.Minute

var stepTitle = regexp.MustCompile(`^\*\*[^*]+\*\*`)

// closeSignature names the instructions a close prints, so a repeat call can tell whether they changed.
func closeSignature(full bool, steps []closeStep) string {
	h := sha256.New()
	fmt.Fprint(h, full)
	for _, st := range steps {
		fmt.Fprint(h, ",", st.file)
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// parseSlug accepts a task slug or a path to its directory.
func parseSlug(args []string, usage string) (string, error) {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return "", fmt.Errorf("how: usage: %s", usage)
	}
	slug := filepath.Base(strings.TrimRight(args[0], "/"))
	if slug == "." || slug == "archive" {
		return "", fmt.Errorf("how: usage: %s", usage)
	}
	return slug, nil
}

func inspectTask(env Env, slug string) (closeFacts, error) {
	dir := filepath.Join(env.Root, "biblio", "scratchpad", slug)
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return closeFacts{}, fmt.Errorf("how: no active task directory biblio/scratchpad/%s", slug)
	}
	facts := closeFacts{slug: slug, kind: taskKind(dir), handover: findHandover(env.Root, slug)}
	facts.age = ageOf(env, slug)
	facts.related = relatedTasks(env, slug, facts.age)
	facts.plans, facts.words, facts.open = readPRD(filepath.Join(dir, "prd.md"))
	facts.phases = countPhases(filepath.Join(dir, "prd.md"))
	if debug := filepath.Join(dir, "debug.md"); exists(debug) && !rootCause.MatchString(readText(debug)) {
		facts.noRootCause = true
	}
	facts.footprint = taskFootprint(env, slug, facts.age)
	return facts, nil
}

// The first reserved file present names the kind, so a recon that grew a PRD closes as the build it became.
func taskKind(dir string) string {
	for _, k := range []struct{ file, kind string }{{"prd.md", "build"}, {"recon.md", "recon"}, {"debug.md", "debug"}} {
		if exists(filepath.Join(dir, k.file)) {
			return k.kind
		}
	}
	return "notes"
}

// A whiteboard row names the handover file; a file named after the slug counts without one.
func findHandover(root, slug string) string {
	dir := filepath.Join(root, "biblio", "handover")
	if data, err := os.ReadFile(filepath.Join(dir, "whiteboard.md")); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if m := whiteboardRow.FindStringSubmatch(strings.TrimSpace(line)); m != nil && m[1] == slug {
				return m[2]
			}
		}
	}
	if _, err := os.Stat(filepath.Join(dir, slug+".md")); err == nil {
		return slug + ".md"
	}
	return ""
}

func countPhases(prdPath string) int {
	n := 0
	for _, line := range strings.Split(readText(prdPath), "\n") {
		if phaseHeading.MatchString(line) {
			n++
		}
	}
	return n
}

func readPRD(prdPath string) (plans, words int, open []string) {
	data, err := os.ReadFile(prdPath)
	if err != nil {
		return 0, 0, nil
	}
	words = len(strings.Fields(string(data)))
	for _, line := range strings.Split(string(data), "\n") {
		m := plansItem.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		plans++
		if m[1] == " " {
			open = append(open, strings.TrimSpace(m[2]))
		}
	}
	return plans, words, open
}

func closeHeadline(f closeFacts, full bool) string {
	var reasons []string
	if f.handover != "" {
		reasons = append(reasons, "handover "+f.handover)
	} else {
		reasons = append(reasons, "no handover")
	}
	if len(f.related) > 0 {
		reasons = append(reasons, fmt.Sprintf("%d related task(s)", len(f.related)))
	} else {
		reasons = append(reasons, "no related task")
	}
	reasons = append(reasons, fmt.Sprintf("%d PRD words", f.words), fmt.Sprintf("%d Plans item(s)", f.plans))
	if f.phases > 0 {
		reasons = append(reasons, fmt.Sprintf("%d phase(s)", f.phases))
	}
	switch {
	case len(f.footprint.files) == 0 && len(f.footprint.elsewhere) == 0:
		reasons = append(reasons, "no code files found")
	case len(f.footprint.files) == 0:
		reasons = append(reasons, fmt.Sprintf("%d code file(s) in other projects", len(f.footprint.elsewhere)))
	case f.footprint.newFiles() > 0:
		reasons = append(reasons, fmt.Sprintf("%d code file(s), %d new", len(f.footprint.files), f.footprint.newFiles()))
	default:
		reasons = append(reasons, fmt.Sprintf("%d code file(s)", len(f.footprint.files)))
	}
	if len(f.footprint.elsewhere) > 0 && len(f.footprint.files) > 0 {
		reasons = append(reasons, fmt.Sprintf("%d in other projects", len(f.footprint.elsewhere)))
	}
	if f.age.known {
		reasons = append(reasons, "started "+f.age.day())
	}
	path := "Light close"
	if full {
		path = "Full close"
	}
	return fmt.Sprintf("%s for %s, a %s task: %s.", path, f.slug, f.kind, strings.Join(reasons, ", "))
}

func unfinishedNotice(f closeFacts) string {
	var b strings.Builder
	if len(f.open) > 0 {
		fmt.Fprintf(&b, "%s is not ready to close. These Plans items are unchecked:\n", f.slug)
		for _, item := range f.open {
			fmt.Fprintf(&b, "- %s\n", item)
		}
		fmt.Fprintf(&b, "\nFinish each one, or mark it `[x]` if the code already shows it done, then run `lgrass how task close %s` again. If one cannot be finished, tell the user the task cannot close and why.\n", f.slug)
	}
	if f.noRootCause {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "%s is not ready to close: `biblio/scratchpad/%s/debug.md` names no root cause. Record the root cause, then run `lgrass how task close %s` again. If it was never found, tell the user the task cannot close and why.\n", f.slug, f.slug, f.slug)
	}
	return b.String()
}

// taskWorkFiles lists the files a task directory holds beyond its reserved documents and its wraps, the candidates
// the close offers for the toolbox.
func taskWorkFiles(dir string) []string {
	reserved := map[string]bool{"activities.md": true}
	for _, name := range taskKinds {
		reserved[name] = true
	}
	var files []string
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		if d.IsDir() {
			if rel == "wraps" {
				return filepath.SkipDir
			}
			return nil
		}
		if !reserved[rel] {
			files = append(files, "`"+filepath.ToSlash(rel)+"`")
		}
		return nil
	})
	return files
}

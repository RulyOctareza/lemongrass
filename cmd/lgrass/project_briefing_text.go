// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"fmt"
	"strings"
)

// The briefing's wording and order were approved by the human as the outline of `lgrass project switch`; a change to
// any sentence here goes back to the human (biblio law orientation_changes_are_high_risk).

const (
	alreadyWorkingLine  = "You are already working on %s.\n"
	switchedLine        = "You are now working on %[1]s (`%[2]s`), and `lgrass biblio`, `how` and `toolbox` act on %[1]s until you switch again."
	siblingLine         = "%[1]s at `%[2]s`. You are still working on %[3]s; run `lgrass project switch %[1]s` before you work there."
	siblingTablessLine  = "%[1]s at `%[2]s`."
	claudeShellRule     = "A `cd` into %[1]s does not last, so start each shell command with `cd %[2]s &&` and use absolute paths."
	codexShellRule      = "Run shell commands with `%[2]s` as the call's working directory and use absolute paths in patches."
	agyShellRule        = "Run each command with `%[2]s` as its working directory and use absolute paths in file edits."
	instructionFilesFmt = "Read %s's instruction files before changing code in %s, since this session did not load them: %s."
	lawsPrintedFmt      = "%s's laws, which work in %s follows:"
	lawsUnchangedFmt    = "%s's laws are unchanged since this session read them."
	lawsInPromptFmt     = "%s's laws are in your system prompt, in the group laws summary."
	lawsNoneFmt         = "%s has no laws."
	descriptionFmt      = "README: %s"
	hasBiblioFmt        = "%s has `biblio/`."
	noBiblioFmt         = "%s has no `biblio/`."
	whiteboardFmt       = "%s's whiteboard:"
	launchRuleFmt       = "Reaching %[1]s never needs a change to how the session was launched. When a path in %[1]s is refused, tell the human what was refused, and never add directories to the session, link folders, edit the agent's settings or hooks, or ask for a restart."
)

func renderBriefing(f briefingFacts) string {
	name, path := f.target.Name, f.target.Path
	var sections []string
	add := func(lines ...string) {
		if len(lines) > 0 {
			sections = append(sections, strings.Join(lines, "\n"))
		}
	}

	switch {
	case f.switched:
		add(fmt.Sprintf(switchedLine, name, path))
	case f.hasTab:
		add(fmt.Sprintf(siblingLine, name, path, f.working.Name))
	default:
		add(fmt.Sprintf(siblingTablessLine, name, path))
	}

	if !f.isLaunch {
		add(shellRules(f.vendor, name, path)...)
	}

	if len(f.instructionFiles) > 0 {
		quoted := make([]string, len(f.instructionFiles))
		for i, p := range f.instructionFiles {
			quoted[i] = "`" + p + "`"
		}
		add(fmt.Sprintf(instructionFilesFmt, name, name, strings.Join(quoted, ", ")))
	}

	switch f.lawsKind {
	case lawsPrinted:
		add(append([]string{fmt.Sprintf(lawsPrintedFmt, name, name)}, f.lawLines...)...)
	case lawsUnchanged:
		add(fmt.Sprintf(lawsUnchangedFmt, name))
	case lawsInGroupPrompt:
		add(fmt.Sprintf(lawsInPromptFmt, name))
	default:
		add(fmt.Sprintf(lawsNoneFmt, name))
	}

	about := []string{f.gitLine}
	if f.description != "" {
		about = append(about, fmt.Sprintf(descriptionFmt, f.description))
	}
	if f.hasBiblio {
		about = append(about, fmt.Sprintf(hasBiblioFmt, name))
	} else {
		about = append(about, fmt.Sprintf(noBiblioFmt, name))
	}
	add(about...)
	if len(f.whiteboard) > 0 {
		rows := []string{fmt.Sprintf(whiteboardFmt, name)}
		for _, r := range f.whiteboard {
			rows = append(rows, "  "+r)
		}
		add(rows...)
	}

	add(fmt.Sprintf(launchRuleFmt, name))
	return strings.Join(sections, "\n\n") + "\n"
}

// shellRules gives the tab's vendor its own rule only; a session lemongrass did not spawn, whose vendor is unknown,
// gets the Claude and Codex rules both.
func shellRules(vendor, name, path string) []string {
	switch vendor {
	case "claude":
		return []string{fmt.Sprintf(claudeShellRule, name, path)}
	case "codex":
		return []string{fmt.Sprintf(codexShellRule, name, path)}
	case "agy":
		return []string{fmt.Sprintf(agyShellRule, name, path)}
	default:
		return []string{
			"Claude: " + fmt.Sprintf(claudeShellRule, name, path),
			"Codex: " + fmt.Sprintf(codexShellRule, name, path),
		}
	}
}

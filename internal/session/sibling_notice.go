// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package session

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Ledger sources for a sibling group. None wakes a tab: a model woken by them answers eagerly, while the note costs
// no extra turn when it rides with the next prompt or tool call.
const (
	// The human picked another project of the group in the app. Delivered only with the next prompt, since the
	// human's next request is what it explains.
	SourceFocus = "focus"
	// The group laws summary changed; the ref holds only the changed lines.
	SourceLaws = "laws"
	// A project joined the tab's group.
	SourceLink = "link"
	// A project left the tab's group.
	SourceDecouple = "decouple"
)

// The approved switch note (biblio sibling-projects notes, Guidance wording); %[1]s is the project's name.
const focusNoteText = "The human switched to %[1]s in the app. A request that names no project is about %[1]s. Run `lgrass project switch %[1]s` before you work there."

// The approved start line of a group tab (biblio sibling-wording). Projects are always named as a project with a
// path, so a project called lemongrass is never read as the app the orientation introduces. The human's project comes
// last so "It" in the sibling sentence always means the working project, and is left out when it is the working
// project, since then the tab has nothing to act on.
const (
	// %[1]s is the working project's name, %[2]s its path, %[3]s the sibling count with its noun.
	groupStartText = "Your working project is %[1]s at `%[2]s`. It has %[3]s, listed by `lgrass project`."
	// %[1]s is the human's project's name, %[2]s its path.
	groupStartFocusText  = "The human is in the project %[1]s at `%[2]s`, so what they mention without naming a project is there."
	groupStartSwitchText = "Run `lgrass project switch <name>` before you work in one."
)

// siblingMeaningText says siblings are the tab's to work on while not being coupled in code: without it a model reads
// "sibling" as shared code, and once told otherwise it reads it as someone else's project.
const siblingMeaningText = "Sibling projects are your responsibility too, even though they often share no code or access, so never assume one can use another's."

// FormatGroupStart is the line every start of a group tab carries: where it works, how many siblings it has, what a
// sibling is, and which project the human is on. focusName is empty when the human is on the working project.
func FormatGroupStart(workingName, workingPath string, siblings int, focusName, focusPath string) string {
	count := fmt.Sprintf("%d sibling projects", siblings)
	if siblings == 1 {
		count = "1 sibling project"
	}
	line := Prefix + " " + fmt.Sprintf(groupStartText, workingName, workingPath, count) + " " + siblingMeaningText + " " + groupStartSwitchText
	if focusName != "" {
		line += " " + fmt.Sprintf(groupStartFocusText, focusName, focusPath)
	}
	return line
}

// Pending the human's approval: each is one constant so the approved wording drops in unchanged.
const (
	lawsChangeText     = "the laws of the linked projects changed."
	lawsAddedText      = "New or changed:"
	lawsRemovedText    = "Removed:"
	linkNoteText       = "The project %[1]s at `%[2]s` is now a sibling of this project. " + siblingMeaningText + " Run `lgrass project switch %[1]s` before you work in it."
	decoupleNoteText   = "%[1]s at `%[2]s` is no longer linked with this project, so you have no access to it any more."
	decoupleResetText  = "Your working project is %s again."
	compactionNoteText = "your working project is %[1]s (`%[2]s`), so `lgrass biblio`, `how` and `toolbox` act on %[1]s until you switch again."
)

// FocusChange is a focus row's ref: the project the human was on, the one they picked, and its name for the note.
type FocusChange struct {
	From string `json:"from"`
	To   string `json:"to"`
	Name string `json:"name"`
}

// LawsChange is a laws row's ref: the group summary lines added or changed, and those removed.
type LawsChange struct {
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
}

// ProjectNotice is a link or decouple row's ref. ResetTo names the launch project a decoupled tab works on again.
type ProjectNotice struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	ResetTo string `json:"resetTo,omitempty"`
}

func refJSON(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

func (c FocusChange) Ref() string   { return refJSON(c) }
func (c LawsChange) Ref() string    { return refJSON(c) }
func (n ProjectNotice) Ref() string { return refJSON(n) }

// combinedFocusLine reads several picks before the tab's next prompt as one, like branch moves: the first from, the
// last to. Picks that end where they started say nothing.
func combinedFocusLine(events []PendingEvent) (string, bool) {
	var combined FocusChange
	found := false
	for _, e := range events {
		if e.Source != SourceFocus {
			continue
		}
		var c FocusChange
		if err := json.Unmarshal([]byte(e.Ref), &c); err != nil {
			continue
		}
		if !found {
			combined = c
			found = true
			continue
		}
		combined.To, combined.Name = c.To, c.Name
	}
	if !found || combined.From == combined.To {
		return "", false
	}
	return Prefix + " " + fmt.Sprintf(focusNoteText, combined.Name), true
}

func formatLawsChange(ref string) string {
	var c LawsChange
	if err := json.Unmarshal([]byte(ref), &c); err != nil {
		return Prefix + " " + lawsChangeText
	}
	lines := []string{Prefix + " " + lawsChangeText}
	if len(c.Added) > 0 {
		lines = append(lines, lawsAddedText)
		lines = append(lines, c.Added...)
	}
	if len(c.Removed) > 0 {
		lines = append(lines, lawsRemovedText)
		lines = append(lines, c.Removed...)
	}
	return strings.Join(lines, "\n")
}

func formatLink(ref string) string {
	var n ProjectNotice
	json.Unmarshal([]byte(ref), &n)
	return Prefix + " " + fmt.Sprintf(linkNoteText, n.Name, n.Path)
}

func formatDecouple(ref string) string {
	var n ProjectNotice
	json.Unmarshal([]byte(ref), &n)
	line := Prefix + " " + fmt.Sprintf(decoupleNoteText, n.Name, n.Path)
	if n.ResetTo != "" {
		line += " " + fmt.Sprintf(decoupleResetText, n.ResetTo)
	}
	return line
}

// FormatCompactionWorking names the working project after a compaction, when it is not the launch project.
func FormatCompactionWorking(name, path string) string {
	return Prefix + " " + fmt.Sprintf(compactionNoteText, name, path)
}

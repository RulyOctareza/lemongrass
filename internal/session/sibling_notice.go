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

// Pending the human's approval: each is one constant so the approved wording drops in unchanged.
const (
	lawsChangeText     = "the laws of the linked projects changed."
	lawsAddedText      = "New or changed:"
	lawsRemovedText    = "Removed:"
	linkNoteText       = "this project is now linked with %[1]s at `%[2]s`. Before you work in it, switch to it with `lgrass project switch %[1]s`. `lgrass project` lists the group."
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

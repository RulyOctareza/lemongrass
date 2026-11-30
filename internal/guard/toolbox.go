// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package guard

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ToolboxLimit is the most items biblio/toolbox/ holds. The guard refuses an agent's call that would make more; what
// the human puts there by hand is theirs.
const ToolboxLimit = 40

const toolboxRule = "toolbox-limit"

// toolboxTarget is a path a call writes, and whether the write makes a directory there.
type toolboxTarget struct {
	path string
	dir  bool
}

// removers delete what they are given, which never adds an item or a loose file.
var removers = map[string]bool{"rm": true, "rmdir": true, "unlink": true, "shred": true}

// callToolboxTargets lists the paths call writes for the toolbox check. A copy or move into an existing directory
// lands at the directory joined with each source's name, and makes a directory where its source is one.
func (c checker) callToolboxTargets(call shellCall) []toolboxTarget {
	if removers[call.Name] || call.Name == "find" {
		return nil
	}
	if copyTools[call.Name] {
		sources, dest := copyOperands(call)
		if dest < 0 {
			return nil
		}
		var targets []toolboxTarget
		for _, d := range c.resolvedArg(call.Args[dest]) {
			if isDir(d) {
				for _, i := range sources {
					for _, src := range c.resolvedArg(call.Args[i]) {
						targets = append(targets, toolboxTarget{path: filepath.Join(d, filepath.Base(src)), dir: isDir(src)})
					}
				}
				continue
			}
			dir := false
			for _, i := range sources {
				for _, src := range c.resolvedArg(call.Args[i]) {
					dir = dir || isDir(src)
				}
			}
			targets = append(targets, toolboxTarget{path: d, dir: dir && call.Name != "ln"})
		}
		return targets
	}
	var targets []toolboxTarget
	for i := range writeArgIndexes(call) {
		for _, p := range c.resolvedArg(call.Args[i]) {
			targets = append(targets, toolboxTarget{path: p, dir: call.Name == "mkdir"})
		}
	}
	return targets
}

// fileTargets is a write of a file at p: a redirect or a file tool's write.
func (c checker) fileTargets(p string) []toolboxTarget {
	var targets []toolboxTarget
	for _, resolved := range c.resolvedArg(p) {
		targets = append(targets, toolboxTarget{path: resolved})
	}
	return targets
}

func (c checker) resolvedArg(arg string) []string {
	var out []string
	for _, candidate := range c.pathCandidates(arg) {
		out = append(out, ResolvePath(candidate, c.in.Cwd, c.home))
	}
	return out
}

// toolboxVerdicts refuses a new loose file at the top of a toolbox, and new items past ToolboxLimit, counting every
// new item the whole call makes. A write into an item that exists, or over a file that exists, always passes.
func (c checker) toolboxVerdicts(targets []toolboxTarget) []Verdict {
	var found []Verdict
	newItems := map[string]map[string]bool{}
	var boxes []string
	for _, t := range targets {
		box, rel, ok := toolboxOf(t.path)
		if !ok || rel == "" {
			continue
		}
		slug, rest, _ := strings.Cut(rel, "/")
		if _, err := os.Stat(filepath.Join(box, slug)); err == nil {
			continue
		}
		if rest == "" && !t.dir {
			found = append(found, ruleVerdict(toolboxRule, "Matched: "+t.path+" would be a loose file at the top of the toolbox. Put it in an item folder, biblio/toolbox/<slug>/."))
			continue
		}
		if newItems[box] == nil {
			newItems[box] = map[string]bool{}
			boxes = append(boxes, box)
		}
		newItems[box][slug] = true
	}
	for _, box := range boxes {
		if held := countItems(box); held+len(newItems[box]) > ToolboxLimit {
			found = append(found, ruleVerdict(toolboxRule, fmt.Sprintf("Matched: %s holds %d of %d items, and the call adds %d. Remove an item no longer used, or merge the new one into an item that does the same job.", box, held, ToolboxLimit, len(newItems[box]))))
		}
	}
	return found
}

// toolboxOf splits p into the biblio/toolbox directory it lies in and its slash path inside it.
func toolboxOf(p string) (box, rel string, ok bool) {
	slash := filepath.ToSlash(p)
	const marker = "/biblio/toolbox"
	i := strings.Index(slash+"/", marker+"/")
	if i < 0 {
		return "", "", false
	}
	return filepath.FromSlash(slash[:i+len(marker)]), strings.Trim(slash[i+len(marker):], "/"), true
}

func countItems(box string) int {
	entries, err := os.ReadDir(box)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if e.IsDir() {
			n++
		}
	}
	return n
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

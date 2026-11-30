// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// toolboxLimit is guard.ToolboxLimit, which the guard holds; it is repeated here so the lgrass binary does not link
// the guard, and a test keeps the two equal.
const toolboxLimit = 40

// toolboxAboutFile is the file each item describes itself in: its first line is `[tag,tag] One sentence.`
const toolboxAboutFile = "about.md"

const toolboxUsage = `usage:
  lgrass toolbox list`

func cmdToolbox(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, toolboxUsage)
		os.Exit(1)
	}
	var out string
	var err error
	switch args[0] {
	case "list":
		out, err = toolboxList(currentProject().Path, args[1:])
	default:
		err = fmt.Errorf("lgrass: unknown toolbox command %q\n%s", args[0], toolboxUsage)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(out)
}

func toolboxDir(root string) string {
	return filepath.Join(root, "biblio", "toolbox")
}

// toolboxAbout reads an item's description line, or "" when the item has none.
func toolboxAbout(itemDir string) string {
	f, err := os.Open(filepath.Join(itemDir, toolboxAboutFile))
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if sc.Scan() {
		return strings.TrimSpace(sc.Text())
	}
	return ""
}

func toolboxList(root string, args []string) (string, error) {
	if len(args) > 0 {
		return "", fmt.Errorf("lgrass: list takes no arguments\n%s", toolboxUsage)
	}
	if _, err := os.Stat(filepath.Join(root, "biblio")); errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("lgrass: this project has no biblio/ yet; run lgrass biblio init first")
	}
	entries, err := os.ReadDir(toolboxDir(root))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("lgrass: %w", err)
	}
	var lines []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		about := toolboxAbout(filepath.Join(toolboxDir(root), e.Name()))
		if about == "" {
			about = "(no " + toolboxAboutFile + " yet)"
		}
		lines = append(lines, e.Name()+" "+about)
	}
	sort.Strings(lines)
	if len(lines) == 0 {
		return fmt.Sprintf("The toolbox is empty (limit %d). Make an item as a folder biblio/toolbox/<slug>/ with an %s.\n", toolboxLimit, toolboxAboutFile), nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Toolbox, %d of %d items, in biblio/toolbox/<slug>/:\n", len(lines), toolboxLimit)
	for _, line := range lines {
		b.WriteString("  " + line + "\n")
	}
	return b.String(), nil
}

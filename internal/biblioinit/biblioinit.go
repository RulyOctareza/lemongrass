// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// Package biblioinit creates a project's biblio/ layout. `lgrass biblio init` and a thread post that saves a long
// message to biblio/threads/ both run Init, so a missing folder is created the same way from either.
package biblioinit

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The Biblio pane's "Set up biblio" button writes the same layout from the Electron main process
// (ui/src/main/biblio.ts, biblio:init), so a change here is made there too. threads holds the long thread messages
// saved whole, which the app's Biblio tree hides.
var Dirs = []string{"scratchpad", "laws", "handover", "books", "toolbox", "threads"}

// The index files start empty: the session hook delivers no laws block for an empty summary.md, and keeper sweep
// accepts an empty toc and whiteboard.
var Files = []string{"books/toc.md", "laws/summary.md", "handover/whiteboard.md"}

// Init creates what is missing of biblio/'s layout under root and lists it, leaving every existing file as it is, so
// running it again changes nothing.
func Init(root string) ([]string, error) {
	biblio := filepath.Join(root, "biblio")
	if info, err := os.Lstat(biblio); err == nil && !info.IsDir() {
		return nil, fmt.Errorf("biblioinit: %s exists and is not a folder", biblio)
	}
	var created []string
	for _, d := range Dirs {
		p := filepath.Join(biblio, d)
		if _, err := os.Stat(p); err == nil {
			continue
		}
		if err := os.MkdirAll(p, 0o755); err != nil {
			return created, fmt.Errorf("biblioinit: %w", err)
		}
		created = append(created, "biblio/"+d+"/")
	}
	for _, f := range Files {
		p := filepath.Join(biblio, filepath.FromSlash(f))
		file, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return created, fmt.Errorf("biblioinit: %w", err)
		}
		file.Close()
		created = append(created, "biblio/"+f)
	}
	added, err := ignoreBiblio(root)
	if err != nil {
		return created, err
	}
	if added {
		created = append(created, "biblio/ in .gitignore")
	}
	return created, nil
}

// ignoreBiblio appends biblio/ to the project's .gitignore unless a line already names it at the root, because
// biblio/ is each person's own working knowledge and is never committed.
func ignoreBiblio(root string) (bool, error) {
	path := filepath.Join(root, ".gitignore")
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("biblioinit: %w", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		switch strings.TrimSpace(line) {
		case "biblio", "biblio/", "/biblio", "/biblio/":
			return false, nil
		}
	}
	text := string(data)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if err := os.WriteFile(path, []byte(text+"biblio/\n"), 0o644); err != nil {
		return false, fmt.Errorf("biblioinit: %w", err)
	}
	return true, nil
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"embed"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/faizalv/lemongrass/internal/how"
)

//go:embed orientation
var orientationFS embed.FS

// Lemongrass's own biblio convention. Its folder layout and file names stay compatible with the public bibliothek
// skill, so a project works under either, but its wording follows lemongrass and is never synced from the skill.
//
//go:embed convention/biblio.md
var conventionText []byte

// The sibling group paragraph, with {projects} filled in per group by lgrassd (internal/grouplaws). It is installed
// once, outside the per-vendor loop, since it carries no vendor blocks and no convention text.
//
//go:embed group/paragraph.md
var groupParagraph []byte

// groupTemplateFile matches grouplaws.TemplateFile, the name lgrassd reads the template under.
const groupTemplateFile = "group.md"

func (k *keeper) orientationDir() string {
	return filepath.Join(k.home, ".lemongrass", "orientation")
}

const conventionHeading = "\n# The biblio convention\n\n"

// Each orientation source is installed once per vendor; Codex's and Antigravity's copies carry their prefix.
var orientationVendors = []struct{ name, prefix string }{{"claude", ""}, {"codex", "codex-"}, {"agy", "agy-"}}

const vendorBlockEnd = "<!-- end -->"

// forVendor keeps the lines outside any vendor block and the lines of this vendor's blocks. A block is a line
// such as "<!-- claude -->" or "<!-- codex agy -->", naming one or more vendors, through the next "<!-- end -->" line.
func forVendor(src []byte, vendor string) []byte {
	lines := strings.SplitAfter(string(src), "\n")
	var out strings.Builder
	inBlock, keep, dropped := false, true, false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case !inBlock && strings.HasPrefix(trimmed, "<!-- ") && strings.HasSuffix(trimmed, " -->") && trimmed != vendorBlockEnd:
			inBlock, keep = true, slices.Contains(strings.Fields(strings.TrimSuffix(strings.TrimPrefix(trimmed, "<!--"), "-->")), vendor)
			continue
		case inBlock && trimmed == vendorBlockEnd:
			// Only a block that stood as its own paragraph leaves a doubled gap behind.
			inBlock, dropped = false, !keep && (out.Len() == 0 || strings.HasSuffix(out.String(), "\n\n"))
			continue
		case inBlock && !keep:
			continue
		}
		if dropped && trimmed == "" {
			dropped = false
			continue
		}
		dropped = false
		out.WriteString(line)
	}
	return []byte(out.String())
}

const howDomainsMarker = "{how-domains}"

// installedOrientation is one vendor's orientation with the `lgrass how` domain list filled in from the how registry,
// so the cached orientation never drifts from what `lgrass how` prints, followed by the convention text.
func installedOrientation(src []byte, vendor string) []byte {
	var list strings.Builder
	for i, d := range how.Domains() {
		if i > 0 {
			list.WriteString("\n")
		}
		fmt.Fprintf(&list, "- `%s`: %s", d.Name, d.Summary)
	}
	text := strings.Replace(string(forVendor(src, vendor)), howDomainsMarker, list.String(), 1)
	return append(append([]byte(text), conventionHeading...), conventionText...)
}

// Each installed orientation is followed by the convention text, so a tab never loads the bibliothek skill.
func (k *keeper) loadOrientation() []skillFile {
	entries, err := fs.ReadDir(orientationFS, "orientation")
	if err != nil {
		panic(err)
	}
	var files []skillFile
	for _, e := range entries {
		data, err := orientationFS.ReadFile("orientation/" + e.Name())
		if err != nil {
			panic(err)
		}
		for _, v := range orientationVendors {
			content := installedOrientation(data, v.name)
			path := filepath.Join(k.orientationDir(), v.prefix+e.Name())
			files = append(files, skillFile{root: k.orientationDir(), path: path, content: content})
		}
	}
	return append(files, skillFile{root: k.orientationDir(), path: filepath.Join(k.orientationDir(), groupTemplateFile), content: groupParagraph})
}

func (k *keeper) managedFiles() []skillFile {
	files := make([]skillFile, 0, len(k.orientation)+len(k.plugin))
	return append(append(files, k.orientation...), k.plugin...)
}

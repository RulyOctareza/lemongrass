// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// Package plugins holds lemongrass's official plugins, each reaching the core only through plugins/sdk.
package plugins

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/faizalv/lemongrass/"

// A plugin that imports the core directly would break whenever the core changes and could reach what the sdk keeps
// from it, such as credentials, so every file under plugins/, tests included, may import only plugins/... from this
// module.
func TestPluginsImportNoCorePackage(t *testing.T) {
	checked := 0
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		checked++
		for _, imp := range file.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if strings.HasPrefix(p, module) && !strings.HasPrefix(p, module+"plugins/") {
				t.Errorf("%s imports %s; a plugin reaches the core only through plugins/sdk", path, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 3 {
		t.Fatalf("checked only %d files, the walk missed the plugins", checked)
	}
}

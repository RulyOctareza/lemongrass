// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReconcileRemovesTheRetiredGroupTemplate(t *testing.T) {
	k, _ := fakeHome(t)
	stale := filepath.Join(k.orientationDir(), retiredGroupTemplate)
	if err := os.MkdirAll(filepath.Dir(stale), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stale, []byte("This project is linked with sibling projects: {projects}.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := k.reconcile(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("the retired group template is still installed: %v", err)
	}
}

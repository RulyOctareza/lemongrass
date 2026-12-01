// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// Package project resolves a directory to its registered lemongrass project.
package project

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/faizalv/lemongrass/internal/config"
	"github.com/google/uuid"
)

// Project mirrors ui/src/main/projects.ts's shape in
// ~/.lemongrass/projects.json.
type Project struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
	// DeletedAt marks a project the human deleted. It stays registered, with its data, until the
	// app purges it 30 days later, so a CLI rewrite of the registry must carry it through.
	DeletedAt string `json:"deletedAt,omitempty"`
	// Trusted is the human's answer to the app's trust question, absent until answered, so a pointer keeps "not asked" apart from "no".
	Trusted *bool `json:"trusted,omitempty"`
	// Hue is the color the app assigned the project, kept so a CLI rewrite of the registry does not reset it.
	Hue string `json:"hue,omitempty"`
	// Anchor is the id of the project this one is linked to as a sibling. An anchor and an unlinked project hold none.
	Anchor string `json:"anchor,omitempty"`
}

func registryPath() string {
	return filepath.Join(config.Dir(), "projects.json")
}

func loadAll() ([]Project, error) {
	data, err := os.ReadFile(registryPath())
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var projects []Project
	if err := json.Unmarshal(data, &projects); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", registryPath(), err)
	}
	return projects, nil
}

// List returns every registered project not marked deleted, or none when the registry does not exist yet.
func List() ([]Project, error) {
	projects, err := loadAll()
	if err != nil {
		return nil, err
	}
	return active(projects), nil
}

// ListAll also returns deleted projects, for stores that must keep a deleted project's data until it is purged.
func ListAll() ([]Project, error) {
	return loadAll()
}

func active(projects []Project) []Project {
	out := make([]Project, 0, len(projects))
	for _, p := range projects {
		if p.DeletedAt == "" {
			out = append(out, p)
		}
	}
	return out
}

func saveAll(projects []Project) error {
	if err := os.MkdirAll(config.Dir(), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(projects, "", "  ")
	if err != nil {
		return err
	}
	// The app rewrites the same file, so a reader must never see it half written.
	tmp, err := os.CreateTemp(config.Dir(), "projects-*.json")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), registryPath()); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// Register adds dir to the project registry, deduped by symlink-resolved path, returning the existing entry if already
// registered. A deleted entry is restored under its id, so its data comes back with it.
func Register(dir string) (Project, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Project{}, err
	}
	abs = resolvePath(abs)

	projects, err := loadAll()
	if err != nil {
		return Project{}, err
	}
	for i, p := range projects {
		if !samePath(resolvePath(p.Path), abs) {
			continue
		}
		if p.DeletedAt == "" {
			return p, nil
		}
		projects[i].DeletedAt = ""
		if err := saveAll(projects); err != nil {
			return Project{}, err
		}
		return projects[i], nil
	}

	p := Project{ID: uuid.NewString(), Name: filepath.Base(abs), Path: abs}
	if err := saveAll(append(projects, p)); err != nil {
		return Project{}, err
	}
	return p, nil
}

// resolvePath cleans dir and resolves symlinks, falling back to the cleaned path if resolution fails.
func resolvePath(dir string) string {
	clean := filepath.Clean(dir)
	if resolved, err := filepath.EvalSymlinks(clean); err == nil {
		return resolved
	}
	return clean
}

// Resolve matches a directory to a registered project, both symlink-resolved: exact path first, then the nearest registered ancestor.
func Resolve(dir string) (Project, error) {
	projects, err := List()
	if err != nil {
		return Project{}, err
	}
	if len(projects) == 0 {
		return Project{}, fmt.Errorf("no projects registered in %s", registryPath())
	}

	abs, err := filepath.Abs(dir)
	if err != nil {
		return Project{}, err
	}
	if p, ok := matchProject(projects, resolvedProjectPaths(projects), resolvePath(abs)); ok {
		return p, nil
	}
	return Project{}, fmt.Errorf("%s is not inside a registered lemongrass project", dir)
}

// ResolveMany resolves each absolute path the way Resolve does, reading the registry once, and returns the distinct
// projects found in first-seen order. Paths inside no registered project are skipped.
func ResolveMany(paths []string) []Project {
	if len(paths) == 0 {
		return nil
	}
	projects, err := List()
	if err != nil || len(projects) == 0 {
		return nil
	}
	resolved := resolvedProjectPaths(projects)
	var out []Project
	seen := map[string]bool{}
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			continue
		}
		if p, ok := matchProject(projects, resolved, resolvePath(path)); ok && !seen[p.ID] {
			seen[p.ID] = true
			out = append(out, p)
		}
	}
	return out
}

func resolvedProjectPaths(projects []Project) []string {
	out := make([]string, len(projects))
	for i, p := range projects {
		out[i] = resolvePath(p.Path)
	}
	return out
}

// matchProject returns the project whose resolved path is abs or its nearest ancestor.
func matchProject(projects []Project, resolvedPaths []string, abs string) (Project, bool) {
	for {
		for i, p := range projects {
			if samePath(resolvedPaths[i], abs) {
				return p, true
			}
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return Project{}, false
		}
		abs = parent
	}
}

// ResolveCwd resolves the current working directory to its project.
func ResolveCwd() (Project, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return Project{}, err
	}
	return Resolve(cwd)
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package project

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/faizalv/lemongrass/internal/testenv"
)

func registerThree(t *testing.T) (Project, Project, Project) {
	t.Helper()
	testenv.Home(t)
	var out [3]Project
	for i := range out {
		p, err := Register(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		out[i] = p
	}
	return out[0], out[1], out[2]
}

func TestGroupResolvesFromAnyMember(t *testing.T) {
	x, y, z := registerThree(t)
	if err := Link(x.ID, y.ID); err != nil {
		t.Fatal(err)
	}
	if err := Link(x.ID, z.ID); err != nil {
		t.Fatal(err)
	}
	for _, from := range []Project{x, y, z} {
		anchor, members, ok := Group(from)
		if !ok {
			t.Fatalf("Group(%s) not in a group", from.Name)
		}
		if anchor.ID != x.ID {
			t.Errorf("anchor from %s = %s, want %s", from.Name, anchor.ID, x.ID)
		}
		if len(members) != 3 || members[0].ID != x.ID || members[1].ID != y.ID || members[2].ID != z.ID {
			t.Errorf("members from %s = %v, want anchor first then siblings in order", from.Name, members)
		}
	}
}

func TestUnlinkedProjectIsInNoGroup(t *testing.T) {
	x, _, _ := registerThree(t)
	if _, _, ok := Group(x); ok {
		t.Error("a project with no siblings is reported in a group")
	}
}

func TestLinkRefusals(t *testing.T) {
	x, y, z := registerThree(t)
	if err := Link(x.ID, x.ID); err == nil {
		t.Error("linking a project to itself was allowed")
	}
	if err := Link(x.ID, "missing"); err == nil {
		t.Error("linking an unknown project was allowed")
	}
	if err := Link(x.ID, y.ID); err != nil {
		t.Fatal(err)
	}
	if err := Link(z.ID, y.ID); err == nil {
		t.Error("linking a sibling already in a group was allowed")
	}
	if err := Link(z.ID, x.ID); err == nil {
		t.Error("linking an anchor into another group was allowed")
	}
	if err := Link(y.ID, z.ID); err == nil {
		t.Error("a sibling became an anchor, nesting groups")
	}
}

func TestUnlinkAndDissolve(t *testing.T) {
	x, y, z := registerThree(t)
	if err := Link(x.ID, y.ID); err != nil {
		t.Fatal(err)
	}
	if err := Link(x.ID, z.ID); err != nil {
		t.Fatal(err)
	}
	if err := Unlink(x.ID); err == nil {
		t.Error("unlinking the anchor was allowed")
	}
	if err := Unlink(y.ID); err != nil {
		t.Fatal(err)
	}
	if _, members, _ := Group(x); len(members) != 2 {
		t.Errorf("members after unlink = %d, want 2", len(members))
	}
	gone, err := Dissolve(x.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(gone) != 1 || gone[0].ID != z.ID {
		t.Errorf("dissolved = %v, want z", gone)
	}
	if _, _, ok := Group(z); ok {
		t.Error("a dissolved group still resolves")
	}
}

func TestDeletedAnchorLeavesNoGroup(t *testing.T) {
	x, y, _ := registerThree(t)
	if err := Link(x.ID, y.ID); err != nil {
		t.Fatal(err)
	}
	all, _ := loadAll()
	for i := range all {
		if all[i].ID == x.ID {
			all[i].DeletedAt = "2026-12-01T00:00:00Z"
		}
	}
	if err := saveAll(all); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := Group(y); ok {
		t.Error("a sibling of a deleted anchor still resolves to a group")
	}
}

func TestAnchorFieldRoundTripsInRegistry(t *testing.T) {
	x, y, _ := registerThree(t)
	if err := Link(x.ID, y.ID); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(registryPath())
	if err != nil {
		t.Fatal(err)
	}
	var raw []map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if raw[1]["anchor"] != x.ID {
		t.Errorf("registry anchor = %v, want %s", raw[1]["anchor"], x.ID)
	}
	if _, has := raw[0]["anchor"]; has {
		t.Error("an anchor carries an anchor field")
	}
}

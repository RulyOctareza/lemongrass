// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package session

import (
	"testing"
	"time"
)

func TestMarksRecordListAndClear(t *testing.T) {
	store := openTestStore(t)

	if marks, _ := store.Marks(tabA); len(marks) != 0 {
		t.Fatalf("fresh tab has marks: %v", marks)
	}
	store.MarkReady(tabA, SkillMark("lgrass-howtobe-thinker"))
	store.MarkReady(tabA, SkillMark("lgrass-howtobe-thinker"))
	store.MarkReady(tabA, TaskCloseMark("demo-task"))
	store.MarkReady(tabB, SkillMark("lgrass-howtobe-thinker"))

	marks, _ := store.Marks(tabA)
	if len(marks) != 2 || !marks["skill:lgrass-howtobe-thinker"] || !marks["task-close:demo-task"] {
		t.Errorf("marks = %v, want the skill and task-close marks once each", marks)
	}
	store.ClearMarks(tabA)
	if marks, _ := store.Marks(tabA); len(marks) != 0 {
		t.Errorf("marks after clear = %v", marks)
	}
	if marks, _ := store.Marks(tabB); len(marks) != 1 {
		t.Errorf("clearing one tab touched another: %v", marks)
	}
}

func TestForgetTabClearsMarksAndRegisterPrunesOrphanedOnes(t *testing.T) {
	store := openTestStore(t)
	store.RegisterTab(tabA, "claude")
	store.MarkReady(tabA, SkillMark("lgrass-howtobe-thinker"))
	store.ForgetTab(tabA)
	if marks, _ := store.Marks(tabA); len(marks) != 0 {
		t.Errorf("marks survived ForgetTab: %v", marks)
	}

	old := time.Now().Add(-tabRecordTTL - time.Hour).UTC().Format(time.RFC3339Nano)
	store.db.Exec(`INSERT INTO lg_ready_marks (project_id, tab_id, kind, marked_at) VALUES ('p', 'orphan-tab', 'skill:lgrass-howtobe-thinker', ?)`, old)
	store.RegisterTab(tabB, "codex")
	store.MarkReady(tabB, SkillMark("lgrass-howtobe-thinker"))
	store.db.Exec(`UPDATE lg_ready_marks SET marked_at = ? WHERE tab_id = ?`, old, tabB)
	store.RegisterTab(tabC, "codex")

	var count int
	store.db.QueryRow(`SELECT COUNT(*) FROM lg_ready_marks`).Scan(&count)
	if count != 1 {
		t.Errorf("marks after prune = %d, want only the old mark of a tab that still has a record", count)
	}
}

func TestMemberKeepsItsAssignmentAndSkills(t *testing.T) {
	store := openTestStore(t)
	g, err := store.CreateGroup("g", Member{TabID: tabA, Label: "lead", Vendor: "claude"}, []Member{
		{TabID: tabB, Label: "reviewer", Vendor: "claude", Prompt: "Review the diff.", Skills: []string{"lgrass-connector", "bibliothek"}, Commands: []string{"lgrass how work task a,b", "lgrass thread list"}},
		{TabID: tabC, Label: "tester", Vendor: "codex", Prompt: "Write tests."},
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	group, member, err := store.LiveMembership(tabB)
	if err != nil || group.ID != g.ID || member.Role != RoleThinker || member.Prompt != "Review the diff." {
		t.Fatalf("LiveMembership = %+v %+v %v", group, member, err)
	}
	if len(member.Skills) != 2 || member.Skills[0] != "lgrass-connector" || member.Skills[1] != "bibliothek" {
		t.Errorf("skills = %v", member.Skills)
	}
	if len(member.Commands) != 2 || member.Commands[0] != "lgrass how work task a,b" || member.Commands[1] != "lgrass thread list" {
		t.Errorf("commands = %q", member.Commands)
	}
	if _, m, _ := store.LiveMembership(tabC); len(m.Skills) != 0 || len(m.Commands) != 0 || m.Prompt != "Write tests." {
		t.Errorf("tester member = %+v, want no skills", m)
	}
	if _, m, _ := store.LiveMembership(tabA); m.Role != RoleLeader {
		t.Errorf("leader role = %q", m.Role)
	}
	store.DisbandGroup(g.ID)
	if _, _, err := store.LiveMembership(tabB); err != ErrNoSuchGroup {
		t.Errorf("LiveMembership after disband = %v, want ErrNoSuchGroup", err)
	}
}

func TestMigrationAddsMemberColumnsToAnOlderTable(t *testing.T) {
	store := openVersion1Store(t)
	dbPath := DBPath()
	store.db.Exec(`DROP TABLE lg_group_members`)
	store.db.Exec(`CREATE TABLE lg_group_members (group_id INTEGER NOT NULL, tab_id TEXT NOT NULL, role TEXT NOT NULL, label TEXT NOT NULL, vendor TEXT NOT NULL, PRIMARY KEY (group_id, tab_id))`)
	store.db.Exec(`INSERT INTO lg_group_members VALUES (1, 'old-tab', 'thinker', 'x', 'claude')`)
	store.db.Exec(`PRAGMA user_version = 0`)

	reopened, err := Open(dbPath, testProjectID)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer reopened.Close()
	members, err := reopened.GroupMembers(1)
	if err != nil || len(members) != 1 || members[0].Prompt != "" || len(members[0].Skills) != 0 {
		t.Errorf("members after migration = %+v, %v, want the old row with empty new columns", members, err)
	}
	again, err := Open(dbPath, testProjectID)
	if err != nil {
		t.Fatalf("a second open after migrating failed: %v", err)
	}
	// Windows cannot delete the temp home while the database is still open.
	again.Close()
}

func TestMarkedAt(t *testing.T) {
	store := openTestStore(t)
	kind := TaskCloseStepsMark("demo-task", "abc123")
	if _, ok, err := store.MarkedAt(tabA, kind); ok || err != nil {
		t.Fatalf("unmarked: ok=%v err=%v", ok, err)
	}
	store.MarkReady(tabA, kind)
	at, ok, err := store.MarkedAt(tabA, kind)
	if err != nil || !ok || time.Since(at) > time.Minute {
		t.Fatalf("marked: at=%v ok=%v err=%v", at, ok, err)
	}
	if _, ok, _ := store.MarkedAt(tabB, kind); ok {
		t.Fatal("another tab sees the mark")
	}
	store.ClearMarks(tabA)
	if _, ok, _ := store.MarkedAt(tabA, kind); ok {
		t.Fatal("mark survived a clear")
	}
}

func TestWrappingUpFollowsTheWrapUpMark(t *testing.T) {
	store := openTestStore(t)
	if on, err := store.WrappingUp(tabA); on || err != nil {
		t.Fatalf("fresh tab: on=%v err=%v", on, err)
	}
	store.MarkReady(tabA, WrapUpMark)
	if on, _ := store.WrappingUp(tabA); !on {
		t.Fatal("marked tab is not wrapping up")
	}
	if on, _ := store.WrappingUp(tabB); on {
		t.Fatal("another tab sees the wrap-up")
	}
	store.MarkReady(tabA, WrapUpDeliveredMark)
	store.Unmark(tabA, WrapUpMark, WrapUpDeliveredMark)
	if on, _ := store.WrappingUp(tabA); on {
		t.Fatal("wrap-up survived the human's prompt")
	}
}

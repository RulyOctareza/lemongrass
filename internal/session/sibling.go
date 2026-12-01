// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package session

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
)

// The working project is kept in the tab's launch store and changed only by `lgrass project switch`, so no hook,
// compaction or cwd moves it. A tab with no row works on its launch project.

// WorkingProject is the project id the tab works on; ok is false when it works on its launch project.
func (s *Store) WorkingProject(tabID string) (string, bool, error) {
	var id string
	err := s.db.QueryRow(`SELECT working_project_id FROM lg_working_projects WHERE project_id = ? AND tab_id = ?`,
		s.projectID, tabID).Scan(&id)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return id, true, nil
}

// SetWorkingProject records the tab's working project. The store's own project id clears the row, since that is the
// default.
func (s *Store) SetWorkingProject(tabID, projectID string) error {
	if projectID == s.projectID {
		_, err := s.db.Exec(`DELETE FROM lg_working_projects WHERE project_id = ? AND tab_id = ?`, s.projectID, tabID)
		return err
	}
	_, err := s.db.Exec(`
		INSERT INTO lg_working_projects (project_id, tab_id, working_project_id, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (project_id, tab_id) DO UPDATE SET
			working_project_id = excluded.working_project_id, updated_at = excluded.updated_at
	`, s.projectID, tabID, projectID, now())
	return err
}

// ResetWorkingProjectsOn sends every tab of this store working on projectID back to its launch project, and returns
// those tabs. A decouple calls it, since the tabs lose access to that project.
func (s *Store) ResetWorkingProjectsOn(projectID string) ([]string, error) {
	tabs, err := s.queryTabs(`SELECT tab_id FROM lg_working_projects WHERE project_id = ? AND working_project_id = ? ORDER BY tab_id`,
		s.projectID, projectID)
	if err != nil {
		return nil, err
	}
	_, err = s.db.Exec(`DELETE FROM lg_working_projects WHERE project_id = ? AND working_project_id = ?`, s.projectID, projectID)
	return tabs, err
}

// WorkingProjectsAllProjects maps every tab, in any project, to its working project when it is not its launch project.
// Tab ids are UUIDs, so they do not collide between projects.
func (s *Store) WorkingProjectsAllProjects() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT tab_id, working_project_id FROM lg_working_projects`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var tab, id string
		if err := rows.Scan(&tab, &id); err != nil {
			return nil, err
		}
		out[tab] = id
	}
	return out, rows.Err()
}

// LawsHash identifies one version of a laws summary: the hex sha256 of the file's raw bytes.
func LawsHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// LawsRead is the hash of the laws of lawsProjectID the session was last printed; ok is false when it was printed none.
func (s *Store) LawsRead(sessionID, lawsProjectID string) (string, bool, error) {
	var hash string
	err := s.db.QueryRow(`SELECT hash FROM lg_laws_read WHERE project_id = ? AND session_id = ? AND laws_project_id = ?`,
		s.projectID, sessionID, lawsProjectID).Scan(&hash)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return hash, true, nil
}

func (s *Store) RecordLaws(sessionID, lawsProjectID, hash string) error {
	_, err := s.db.Exec(`
		INSERT INTO lg_laws_read (project_id, session_id, laws_project_id, hash, read_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (project_id, session_id, laws_project_id) DO UPDATE SET hash = excluded.hash, read_at = excluded.read_at
	`, s.projectID, sessionID, lawsProjectID, hash, now())
	return err
}

// ClearLawsRead forgets what laws the session was printed. A compaction drops them from context, so SessionStart
// clears the record for every source but a resume, which replays the whole conversation.
func (s *Store) ClearLawsRead(sessionID string) error {
	_, err := s.db.Exec(`DELETE FROM lg_laws_read WHERE project_id = ? AND session_id = ?`, s.projectID, sessionID)
	return err
}

// GroupFocus is the project the human is on in the group this store's project anchors; ok is false when the human
// is on the anchor or never picked a sibling.
func (s *Store) GroupFocus() (string, bool, error) {
	var id string
	err := s.db.QueryRow(`SELECT focus_project_id FROM lg_group_focus WHERE project_id = ?`, s.projectID).Scan(&id)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return id, id != s.projectID, nil
}

// SetGroupFocus records the human's project and returns the one it replaces, the anchor when none was set.
func (s *Store) SetGroupFocus(projectID string) (string, error) {
	previous, ok, err := s.GroupFocus()
	if err != nil {
		return "", err
	}
	if !ok {
		previous = s.projectID
	}
	_, err = s.db.Exec(`
		INSERT INTO lg_group_focus (project_id, focus_project_id, updated_at) VALUES (?, ?, ?)
		ON CONFLICT (project_id) DO UPDATE SET focus_project_id = excluded.focus_project_id, updated_at = excluded.updated_at
	`, s.projectID, projectID, now())
	return previous, err
}

// ClearGroupFocus forgets the focus when the group ends or the focused sibling leaves it.
func (s *Store) ClearGroupFocus() error {
	_, err := s.db.Exec(`DELETE FROM lg_group_focus WHERE project_id = ?`, s.projectID)
	return err
}

// OpenAgentTabs are this store's registered Claude, Codex and Antigravity tabs, whatever their last activity. A group
// change alters what every open tab may reach, and a tab restored by an app restart has no activity until its first
// prompt, so an activity window would skip it; a notice never wakes a tab, so an idle one costs nothing until used.
func (s *Store) OpenAgentTabs() ([]string, error) {
	return s.queryTabs(`
		SELECT tab_id FROM lg_tabs
		WHERE project_id = ? AND vendor IN ('claude', 'codex', 'agy')
		ORDER BY tab_id
	`, s.projectID)
}

// InsertTabNotices inserts one row of source for each tab refFor gives a ref, never waking it (see wakesTab).
func (s *Store) InsertTabNotices(source string, tabs []string, refFor func(tab string) (string, bool)) ([]string, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	ts := now()
	var out []string
	for _, tab := range tabs {
		ref, ok := refFor(tab)
		if !ok {
			continue
		}
		if _, err := tx.Exec(`
			INSERT INTO lg_notifications (project_id, source, ref, target_tab_id, kind, created_at)
			VALUES (?, ?, ?, ?, ?, ?)
		`, s.projectID, source, ref, tab, KindYou, ts); err != nil {
			return nil, err
		}
		out = append(out, tab)
	}
	return out, tx.Commit()
}

func (s *Store) queryTabs(query string, args ...any) ([]string, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tabs []string
	for rows.Next() {
		var tab string
		if err := rows.Scan(&tab); err != nil {
			return nil, err
		}
		tabs = append(tabs, tab)
	}
	return tabs, rows.Err()
}

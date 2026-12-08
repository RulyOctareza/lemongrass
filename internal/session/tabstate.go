// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package session

import (
	"database/sql"
	"time"
)

const (
	StateWorking   = "working"
	StateIdle      = "idle"
	StatePrompting = "prompting"
)

// Which of the agent's own hook events last fired for the tab: a turn is running, the turn ended, or a permission prompt is open.
func (s *Store) SetTabState(tabID, state string) error {
	_, err := s.db.Exec(`
		INSERT INTO lg_tab_state (tab_id, state, updated_at) VALUES (?, ?, ?)
		ON CONFLICT (tab_id) DO UPDATE SET state = excluded.state, updated_at = excluded.updated_at
	`, tabID, state, now())
	return err
}

// SetTabState for a prompt or a tool call, which also records real activity. Session start, idle and stop never call this, so restoring a tab does not make it look active.
func (s *Store) SetActiveTabState(tabID, state string) error {
	ts := now()
	_, err := s.db.Exec(`
		INSERT INTO lg_tab_state (tab_id, state, updated_at, last_active_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (tab_id) DO UPDATE SET state = excluded.state, updated_at = excluded.updated_at, last_active_at = excluded.last_active_at
	`, tabID, state, ts, ts)
	return err
}

// False, no error, when the tab has had no prompt or tool call since its state was last cleared.
func (s *Store) TabLastActive(tabID string) (time.Time, bool, error) {
	var at sql.NullString
	err := s.db.QueryRow(`SELECT last_active_at FROM lg_tab_state WHERE tab_id = ?`, tabID).Scan(&at)
	if err == sql.ErrNoRows || (err == nil && !at.Valid) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	t, err := time.Parse(time.RFC3339Nano, at.String)
	return t, err == nil, err
}

// Marks a busy tab idle because the human interrupted its turn, which some agents report through no hook. False when the tab was not busy, so an interrupt key pressed between turns changes nothing.
func (s *Store) InterruptTab(tabID string) (bool, error) {
	res, err := s.db.Exec(`
		UPDATE lg_tab_state SET state = ?, updated_at = ?
		WHERE tab_id = ? AND state IN (?, ?)
	`, StateIdle, now(), tabID, StateWorking, StatePrompting)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (s *Store) ClearTabState(tabID string) error {
	_, err := s.db.Exec(`DELETE FROM lg_tab_state WHERE tab_id = ?`, tabID)
	return err
}

// Empty string, no error, when no hook has recorded a state for the tab.
func (s *Store) TabState(tabID string) (string, error) {
	var state string
	err := s.db.QueryRow(`SELECT state FROM lg_tab_state WHERE tab_id = ?`, tabID).Scan(&state)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return state, err
}

// Maps tab id to its recorded state for this project's registered tabs. A tab with no recorded state is left out.
func (s *Store) TabStates() (map[string]string, error) {
	rows, err := s.db.Query(`
		SELECT st.tab_id, st.state FROM lg_tab_state st
		JOIN lg_tabs t ON t.tab_id = st.tab_id
		WHERE t.project_id = ?
	`, s.projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]string{}
	for rows.Next() {
		var tabID, state string
		if err := rows.Scan(&tabID, &state); err != nil {
			return nil, err
		}
		out[tabID] = state
	}
	return out, rows.Err()
}

// True when the tab is idle or has no recorded state. A working tab receives notifications through hooks instead of
// stdin, and a prompting tab has an open permission prompt or question picker that a typed Enter would answer.
func (s *Store) TabReadyForNudge(tabID string) (bool, error) {
	state, err := s.TabState(tabID)
	if err != nil {
		return false, err
	}
	return state == "" || state == StateIdle, nil
}

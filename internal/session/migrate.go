// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package session

import (
	"context"
	"database/sql"
	"fmt"
)

// Satisfied by *sql.Conn and *sql.Tx, so a step runs on the connection that holds the migration's write lock.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// The step at index i takes the store from version i to i+1, kept in PRAGMA user_version. Steps are only ever appended: a released step is never edited, since stores already past it will not run it again.
var migrations = []func(execer) error{
	migrateV1,
	migrateV2,
	migrateV3,
	migrateV4,
	migrateV5,
	migrateV6,
	migrateV7,
	migrateV8,
	migrateV9,
	migrateV10,
	migrateV11,
}

// Version 1 is the schema as it stood before the store was versioned, applied idempotently so a store from any earlier release lands on the same tables.
func migrateV1(db execer) error {
	if err := dropLegacyThreads(db); err != nil {
		return err
	}
	if _, err := db.ExecContext(context.Background(), schema+threadSchema+legacyThreadDrop); err != nil {
		return err
	}
	return addMissingColumns(db)
}

// Version 2 makes the ledger hold notifications from any source: thread_id and message_id give way to source and ref, a thread row's ref being its message id.
func migrateV2(db execer) error {
	_, err := db.ExecContext(context.Background(), `
CREATE TABLE lg_notifications_v2 (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	project_id TEXT NOT NULL,
	source TEXT NOT NULL,
	ref TEXT NOT NULL,
	target_tab_id TEXT NOT NULL,
	kind TEXT NOT NULL DEFAULT 'all',
	state TEXT NOT NULL DEFAULT 'pending',
	attempts INTEGER NOT NULL DEFAULT 0,
	last_attempt_at TEXT,
	created_at TEXT NOT NULL,
	sent_at TEXT,
	read_at TEXT
);
INSERT INTO lg_notifications_v2 (id, project_id, source, ref, target_tab_id, kind, state, attempts, last_attempt_at, created_at, sent_at, read_at)
	SELECT id, project_id, 'thread', CAST(message_id AS TEXT), target_tab_id, kind, state, attempts, last_attempt_at, created_at, sent_at, read_at FROM lg_notifications;
DROP TABLE lg_notifications;
ALTER TABLE lg_notifications_v2 RENAME TO lg_notifications;
CREATE INDEX idx_lg_notifications_target ON lg_notifications(target_tab_id, state);
CREATE INDEX idx_lg_notifications_created ON lg_notifications(created_at);
CREATE INDEX idx_lg_notifications_source ON lg_notifications(source, ref);
`)
	return err
}

// Version 3 gives a workgroup member the lgrass commands its config requires it to run.
func migrateV3(db execer) error {
	_, err := db.ExecContext(context.Background(), `ALTER TABLE lg_group_members ADD COLUMN commands TEXT NOT NULL DEFAULT ''`)
	return err
}

// Version 4 adds conflict threads, one open per project and handed to one tab, and messages with a kind, a line anchor and the files a submission names.
func migrateV4(db execer) error {
	_, err := db.ExecContext(context.Background(), `
ALTER TABLE lg_threads ADD COLUMN kind TEXT NOT NULL DEFAULT 'adhoc';
ALTER TABLE lg_threads ADD COLUMN scope TEXT NOT NULL DEFAULT '';
ALTER TABLE lg_threads ADD COLUMN assignee TEXT NOT NULL DEFAULT '';
ALTER TABLE lg_threads ADD COLUMN closed_at TEXT;
ALTER TABLE lg_threads ADD COLUMN baseline TEXT NOT NULL DEFAULT '';
UPDATE lg_threads SET kind = 'workgroup' WHERE group_id IS NOT NULL;
CREATE UNIQUE INDEX idx_lg_threads_open_conflict ON lg_threads(project_id) WHERE kind = 'conflict' AND closed_at IS NULL;
ALTER TABLE lg_messages ADD COLUMN kind TEXT NOT NULL DEFAULT 'message';
ALTER TABLE lg_messages ADD COLUMN anchor_path TEXT;
ALTER TABLE lg_messages ADD COLUMN anchor_start INTEGER;
ALTER TABLE lg_messages ADD COLUMN anchor_end INTEGER;
ALTER TABLE lg_messages ADD COLUMN anchor_quote TEXT;
ALTER TABLE lg_messages ADD COLUMN files TEXT NOT NULL DEFAULT '';
`)
	return err
}

// Version 5 records when a tab last had real activity, a prompt or a tool call, apart from updated_at, which every hook moves. Existing rows start empty and count as inactive.
func migrateV5(db execer) error {
	_, err := db.ExecContext(context.Background(), `ALTER TABLE lg_tab_state ADD COLUMN last_active_at TEXT`)
	return err
}

// Version 6 lets a human message in a conflict thread answer one earlier message of the same thread, such as a note on a block.
func migrateV6(db execer) error {
	_, err := db.ExecContext(context.Background(), `ALTER TABLE lg_messages ADD COLUMN reply_to INTEGER`)
	return err
}

// Version 7 gives a conflict thread message a structured part, such as the block a model's decision is on or the human's verdicts on a file, as JSON.
func migrateV7(db execer) error {
	_, err := db.ExecContext(context.Background(), `ALTER TABLE lg_messages ADD COLUMN data TEXT`)
	return err
}

// Version 8 tells where in the resolver an anchored message was made: the pane (left, right, result or middle) and the git block number, so the app can place a comment's card and scope the chat without parsing text.
func migrateV8(db execer) error {
	_, err := db.ExecContext(context.Background(), `
ALTER TABLE lg_messages ADD COLUMN anchor_pane TEXT;
ALTER TABLE lg_messages ADD COLUMN anchor_block INTEGER;
`)
	return err
}

// Version 9 records when each running shell tool call started, so its PostToolUse can log the files it changed.
func migrateV9(db execer) error {
	_, err := db.ExecContext(context.Background(), `
CREATE TABLE lg_shell_calls (
	project_id TEXT NOT NULL,
	session_id TEXT NOT NULL,
	call_id TEXT NOT NULL,
	started_at TEXT NOT NULL,
	PRIMARY KEY (project_id, session_id, call_id)
);
`)
	return err
}

// Version 10 holds the sibling group state: each tab's working project in its launch store, the laws each session was
// printed, by content hash, and the project the human is on in a group, in the anchor's store.
func migrateV10(db execer) error {
	_, err := db.ExecContext(context.Background(), `
CREATE TABLE lg_working_projects (
	project_id TEXT NOT NULL,
	tab_id TEXT NOT NULL,
	working_project_id TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	PRIMARY KEY (project_id, tab_id)
);
CREATE TABLE lg_laws_read (
	project_id TEXT NOT NULL,
	session_id TEXT NOT NULL,
	laws_project_id TEXT NOT NULL,
	hash TEXT NOT NULL,
	read_at TEXT NOT NULL,
	PRIMARY KEY (project_id, session_id, laws_project_id)
);
CREATE TABLE lg_group_focus (
	project_id TEXT PRIMARY KEY,
	focus_project_id TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
`)
	return err
}

// Version 11 lets a message too long for the store live in a file under biblio/: body_file is its path relative to
// biblio/ and body_chars its length, while body keeps the clipped first line. Both are null on existing rows.
func migrateV11(db execer) error {
	_, err := db.ExecContext(context.Background(), `
ALTER TABLE lg_messages ADD COLUMN body_file TEXT;
ALTER TABLE lg_messages ADD COLUMN body_chars INTEGER;
`)
	return err
}

func userVersion(db execer) (int, error) {
	var v int
	err := db.QueryRowContext(context.Background(), `PRAGMA user_version`).Scan(&v)
	return v, err
}

// Costs one version read on a current store. A store written by a newer lemongrass is refused rather than used with a schema this binary does not know.
func migrate(db *sql.DB) error {
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	v, err := userVersion(conn)
	if err != nil {
		return err
	}
	if v > len(migrations) {
		return fmt.Errorf("session: store is at version %d, this lemongrass knows up to version %d", v, len(migrations))
	}
	for i := v; i < len(migrations); i++ {
		if err := applyStep(conn, i); err != nil {
			return fmt.Errorf("session: migrating to version %d: %w", i+1, err)
		}
	}
	return nil
}

// BEGIN IMMEDIATE takes the write lock up front, so of two processes opening the same old store one applies the step and the other, once it gets the lock, rereads the version and skips it.
func applyStep(conn *sql.Conn, i int) (err error) {
	ctx := context.Background()
	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			conn.ExecContext(ctx, `ROLLBACK`)
		}
	}()
	v, err := userVersion(conn)
	if err != nil {
		return err
	}
	if v > i {
		_, err = conn.ExecContext(ctx, `COMMIT`)
		return err
	}
	if err = migrations[i](conn); err != nil {
		return err
	}
	// PRAGMA takes no bound parameters; i+1 is an int, never outside input.
	if _, err = conn.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, i+1)); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, `COMMIT`)
	return err
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package session

import (
	"database/sql"
	"strconv"
	"strings"
	"time"
)

// Kept after being read so the ledger doubles as an audit trail.
const NotificationRetention = 30 * 24 * time.Hour

const (
	stateSent = "sent"
	stateRead = "read"
)

// A typed thread row stays owed until its tab reads the message, because typing into a terminal does not prove the line reached the model.
const (
	RetypeAfter = 2 * time.Minute
	MaxTypings  = 3
)

// A non-thread row is owed while pending, or while typed and still unread once RetypeAfter has passed and typings remain.
// Thread rows are judged per thread by owedThreads; PendingTabs also includes unread hook-sent thread rows past RetypeAfter.
const dueCondition = `(n.state = 'pending' OR (n.state = 'typed' AND n.attempts < ? AND n.sent_at < ?))`
const tabDueCondition = `(n.state = 'pending' OR (n.state = 'typed' AND n.attempts < ? AND n.sent_at < ?) OR (n.source = 'thread' AND n.state = 'sent' AND n.attempts < ? AND n.sent_at < ?))`

func dueArgs() []interface{} {
	return []interface{}{MaxTypings, retypeCutoff()}
}

func tabDueArgs() []interface{} {
	cutoff := retypeCutoff()
	return []interface{}{MaxTypings, cutoff, MaxTypings, cutoff}
}

func retypeCutoff() string {
	return time.Now().Add(-RetypeAfter).UTC().Format(time.RFC3339Nano)
}

// How a notification's target relates to its message.
const (
	KindYou   = "you"   // the target is mentioned
	KindAll   = "all"   // the message mentions nobody, so it is for everyone
	KindOther = "other" // the message mentions someone else and not the target
)

// The notifications of one kind for one thread. Tabs are the authors for you and all, and the mentioned tabs for other.
type KindPart struct {
	Count int
	Tabs  []string
}

func (k *KindPart) add(tab string) {
	k.Count++
	if !containsString(k.Tabs, tab) {
		k.Tabs = append(k.Tabs, tab)
	}
}

// The pending notifications of one tab for one thread.
type PendingThread struct {
	ThreadID string
	Title    string
	You      KindPart
	All      KindPart
	Other    KindPart
	RowIDs   []int64
	// The typings the thread's line has had so far, 0 for a first line; a rescue counts on from the typed rows.
	typings int
}

func (p PendingThread) Count() int { return len(p.RowIDs) }

// What a ledger row is about. A thread row's ref is its message id; any other source defines its own ref.
const (
	SourceThread = "thread"
	SourceBranch = "branch"
)

// A pending row from a source other than a thread. It is settled once sent, since there is nothing to read afterwards.
type PendingEvent struct {
	RowID  int64
	Source string
	Ref    string
}

// A tab's pending rows, thread rows grouped per thread and the rest one per row.
type Pending struct {
	Threads []PendingThread
	Events  []PendingEvent
}

func (p Pending) Empty() bool { return len(p.Threads) == 0 && len(p.Events) == 0 }

func (p Pending) RowIDs() []int64 {
	var ids []int64
	for _, t := range p.Threads {
		ids = append(ids, t.RowIDs...)
	}
	for _, e := range p.Events {
		ids = append(ids, e.RowID)
	}
	return ids
}

// A branch row never wakes or is typed: a woken tab spends a turn checking git, and in the middle of a human's merge it takes the conflict for its own. It reaches the tab as hook context at its next prompt or tool call. The sibling group rows follow the same rule, since a typed note makes the model answer it eagerly.
const wakesTab = `n.kind != 'other' AND n.source NOT IN ('branch', 'focus', 'laws', 'link', 'decouple')`

// The rows owed to a tab that may wake it by stdin, meaning every kind but other and every source but branch and
// sibling notes. A working tab receives notifications through hooks instead of stdin, so it is never owed a typed line.
// A tab id is globally unique, so this ignores the store's project.
func (s *Store) PendingForTab(tabID string) (Pending, error) {
	state, err := s.TabState(tabID)
	if err != nil {
		return Pending{}, err
	}
	if state == StateWorking {
		return Pending{}, nil
	}
	threads, err := s.owedThreads(tabID, state)
	if err != nil {
		return Pending{}, err
	}
	events, err := s.pendingEvents(tabID, `AND `+wakesTab+` AND `+dueCondition, dueArgs()...)
	if err != nil {
		return Pending{}, err
	}
	return Pending{Threads: threads, Events: events}, nil
}

// One stdin line per thread at a time, for idle tabs only (PendingForTab skips working tabs). While a live typed line
// is in flight (unread, typings left), new messages wait behind it until RetypeAfter passes while idle, when one rescue
// line names every unread sender on the thread. With no live typed line, any pending row wakes the tab at once alongside
// live unread hook-sent rows; if only unread hook-sent rows remain, one rescue line wakes the idle tab past RetypeAfter.
func (s *Store) owedThreads(tabID, state string) ([]PendingThread, error) {
	rows, err := s.threadRows(tabID, `AND `+wakesTab+` AND n.state IN ('pending', 'typed', 'sent')`)
	if err != nil {
		return nil, err
	}
	canRetype := state == "" || state == StateIdle
	cutoff := retypeCutoff()

	type gate struct {
		typedLive    bool
		typings      int
		newestAt     string
		hasPending   bool
		sentLive     bool
		sentAttempts int
		newestSentAt string
	}
	gates := map[string]*gate{}
	for _, r := range rows {
		g := gates[r.threadID]
		if g == nil {
			g = &gate{}
			gates[r.threadID] = g
		}
		switch r.state {
		case "typed":
			if r.attempts < MaxTypings {
				g.typedLive = true
				if r.attempts > g.typings {
					g.typings = r.attempts
				}
				if r.sentAt > g.newestAt {
					g.newestAt = r.sentAt
				}
			}
		case "pending":
			g.hasPending = true
		case "sent":
			if r.attempts < MaxTypings {
				g.sentLive = true
				if r.attempts > g.sentAttempts {
					g.sentAttempts = r.attempts
				}
				if r.sentAt > g.newestSentAt {
					g.newestSentAt = r.sentAt
				}
			}
		}
	}
	var owed []threadRow
	for _, r := range rows {
		g := gates[r.threadID]
		switch {
		case g.typedLive:
			if canRetype && g.newestAt < cutoff {
				owed = append(owed, r)
			}
		case g.hasPending:
			if r.state == "pending" || (r.state == "sent" && r.attempts < MaxTypings) {
				owed = append(owed, r)
			}
		case g.sentLive && canRetype && g.newestSentAt < cutoff:
			if r.state == "sent" && r.attempts < MaxTypings {
				owed = append(owed, r)
			}
		}
	}
	out, err := s.groupThreads(owed)
	if err != nil {
		return nil, err
	}
	for i := range out {
		g := gates[out[i].ThreadID]
		if g.typedLive {
			out[i].typings = g.typings
		} else if !g.hasPending && g.sentLive {
			out[i].typings = g.sentAttempts
		}
	}
	return out, nil
}

// Every pending row of the tab, other included, surfaced as hook context. A typed row is left out, since its line is already on its way.
func (s *Store) SurfaceableForTab(tabID string) (Pending, error) {
	return s.pendingRows(tabID, `AND n.state = 'pending'`)
}

// SurfaceableAtTool is SurfaceableForTab without focus rows, which wait for the human's next prompt: the switch note
// explains that prompt, and mid-turn it would redirect work the human asked for on another project.
func (s *Store) SurfaceableAtTool(tabID string) (Pending, error) {
	return s.pendingRows(tabID, `AND n.state = 'pending' AND n.source != 'focus'`)
}

func (s *Store) pendingRows(tabID, filter string, args ...interface{}) (Pending, error) {
	rows, err := s.threadRows(tabID, filter, args...)
	if err != nil {
		return Pending{}, err
	}
	threads, err := s.groupThreads(rows)
	if err != nil {
		return Pending{}, err
	}
	events, err := s.pendingEvents(tabID, filter, args...)
	if err != nil {
		return Pending{}, err
	}
	return Pending{Threads: threads, Events: events}, nil
}

func (s *Store) pendingEvents(tabID, filter string, args ...interface{}) ([]PendingEvent, error) {
	rows, err := s.db.Query(`
		SELECT n.id, n.source, n.ref FROM lg_notifications n
		WHERE n.target_tab_id = ? AND n.source != 'thread' `+filter+`
		ORDER BY n.id
	`, append([]interface{}{tabID}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PendingEvent
	for rows.Next() {
		var e PendingEvent
		if err := rows.Scan(&e.RowID, &e.Source, &e.Ref); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

type threadRow struct {
	id, messageID       int64
	threadID            string
	title, author, kind string
	state, sentAt       string
	attempts            int
}

// The thread comes through the message, since a thread row's ref is the message id and message ids are unique across the store.
func (s *Store) threadRows(tabID, filter string, args ...interface{}) ([]threadRow, error) {
	rows, err := s.db.Query(`
		SELECT n.id, m.thread_id, t.title, m.tab_id, n.kind, m.id, n.state, COALESCE(n.sent_at, ''), n.attempts
		FROM lg_notifications n
		JOIN lg_messages m ON m.id = n.ref
		JOIN lg_threads t ON t.id = m.thread_id
		WHERE n.target_tab_id = ? AND n.source = 'thread' `+filter+`
		ORDER BY n.id
	`, append([]interface{}{tabID}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found []threadRow
	for rows.Next() {
		var r threadRow
		if err := rows.Scan(&r.id, &r.threadID, &r.title, &r.author, &r.kind, &r.messageID, &r.state, &r.sentAt, &r.attempts); err != nil {
			return nil, err
		}
		found = append(found, r)
	}
	return found, rows.Err()
}

func (s *Store) groupThreads(found []threadRow) ([]PendingThread, error) {
	var out []PendingThread
	index := map[string]int{}
	for _, r := range found {
		i, ok := index[r.threadID]
		if !ok {
			i = len(out)
			index[r.threadID] = i
			out = append(out, PendingThread{ThreadID: r.threadID, Title: r.title})
		}
		out[i].RowIDs = append(out[i].RowIDs, r.id)
		switch r.kind {
		case KindYou:
			out[i].You.add(r.author)
		case KindOther:
			mentioned, err := s.messageMentions(r.messageID)
			if err != nil {
				return nil, err
			}
			out[i].Other.Count++
			for _, tab := range mentioned {
				if !containsString(out[i].Other.Tabs, tab) {
					out[i].Other.Tabs = append(out[i].Other.Tabs, tab)
				}
			}
		default:
			out[i].All.add(r.author)
		}
	}
	return out, nil
}

// The tab's pending other rows are marked sent when a nudge line already told it to read the thread.
func (s *Store) MarkOtherSent(tabID string) error {
	_, err := s.db.Exec(`UPDATE lg_notifications SET state = 'sent', sent_at = ? WHERE target_tab_id = ? AND kind = 'other' AND state = 'pending'`, now(), tabID)
	return err
}

// The newest message the tab has seen in the thread; false when it never read it.
func (s *Store) ThreadCursor(tabID string, threadID string) (int64, bool, error) {
	var last int64
	err := s.db.QueryRow(`SELECT last_message_id FROM lg_thread_reads WHERE tab_id = ? AND thread_id = ?`, tabID, threadID).Scan(&last)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	return last, err == nil, err
}

// Only moves forward.
func (s *Store) AdvanceThreadCursor(tabID, threadID string, messageID int64) error {
	_, err := s.db.Exec(`
		INSERT INTO lg_thread_reads (tab_id, thread_id, last_message_id) VALUES (?, ?, ?)
		ON CONFLICT (tab_id, thread_id) DO UPDATE SET last_message_id = MAX(last_message_id, excluded.last_message_id)
	`, tabID, threadID, messageID)
	return err
}

func containsString(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func idPlaceholders(ids []int64) (string, []interface{}) {
	marks := make([]string, len(ids))
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		marks[i] = "?"
		args[i] = id
	}
	return strings.Join(marks, ","), args
}

func (s *Store) MarkNotificationsSent(rowIDs []int64) error {
	if len(rowIDs) == 0 {
		return nil
	}
	marks, args := idPlaceholders(rowIDs)
	_, err := s.db.Exec(`UPDATE lg_notifications SET state = 'sent', sent_at = ?, attempts = attempts + 1, last_attempt_at = ? WHERE state = 'pending' AND id IN (`+marks+`)`, append([]interface{}{now(), now()}, args...)...)
	return err
}

// attempts counts typings only, so a tab with no process to type into loses none while it waits.
func (s *Store) MarkNotificationsTyped(rowIDs []int64) error {
	if len(rowIDs) == 0 {
		return nil
	}
	marks, args := idPlaceholders(rowIDs)
	_, err := s.db.Exec(`UPDATE lg_notifications SET state = 'typed', sent_at = ?, attempts = attempts + 1, last_attempt_at = ? WHERE state IN ('pending', 'typed') AND id IN (`+marks+`)`, append([]interface{}{now(), now()}, args...)...)
	return err
}

// Marks every row a thread line named typed at the line's typing count, sent rows of a rescue included, so the
// thread's rows share one count and MaxTypings bounds the rescues of the thread as a whole.
func (s *Store) markThreadTyped(rowIDs []int64, typings int) error {
	if len(rowIDs) == 0 {
		return nil
	}
	marks, args := idPlaceholders(rowIDs)
	ts := now()
	_, err := s.db.Exec(`UPDATE lg_notifications SET state = 'typed', sent_at = ?, attempts = ?, last_attempt_at = ? WHERE state != 'read' AND id IN (`+marks+`)`, append([]interface{}{ts, typings, ts}, args...)...)
	return err
}

// Settles the tab's rows for exactly the messages it read.
func (s *Store) MarkMessagesRead(tabID string, messageIDs []int64) error {
	if len(messageIDs) == 0 {
		return nil
	}
	marks := make([]string, len(messageIDs))
	args := []interface{}{now(), tabID}
	for i, id := range messageIDs {
		marks[i] = "?"
		args = append(args, strconv.FormatInt(id, 10))
	}
	_, err := s.db.Exec(`UPDATE lg_notifications SET state = 'read', read_at = ? WHERE target_tab_id = ? AND state != 'read' AND source = 'thread' AND ref IN (`+strings.Join(marks, ",")+`)`, args...)
	return err
}

// Tabs owed rows that may wake them, whatever their vendor. The query finds the candidates and PendingForTab drops a
// working tab or one whose rows wait behind a thread's live line.
func (s *Store) PendingTabs() ([]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT n.target_tab_id FROM lg_notifications n WHERE `+wakesTab+` AND `+tabDueCondition, tabDueArgs()...)
	if err != nil {
		return nil, err
	}
	var candidates []string
	for rows.Next() {
		var tab string
		if err := rows.Scan(&tab); err != nil {
			rows.Close()
			return nil, err
		}
		candidates = append(candidates, tab)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []string
	for _, tab := range candidates {
		pending, err := s.PendingForTab(tab)
		if err != nil {
			return nil, err
		}
		if !pending.Empty() {
			out = append(out, tab)
		}
	}
	return out, nil
}

func (s *Store) PruneNotifications(at time.Time) error {
	cutoff := at.Add(-NotificationRetention).UTC().Format(time.RFC3339Nano)
	_, err := s.db.Exec(`DELETE FROM lg_notifications WHERE created_at < ?`, cutoff)
	return err
}

// Empty string, no error, when neither a tab record nor a group membership names the tab.
func (s *Store) VendorForTab(tabID string) (string, error) {
	var vendor string
	err := s.db.QueryRow(`SELECT vendor FROM lg_tabs WHERE tab_id = ? LIMIT 1`, tabID).Scan(&vendor)
	if err == nil {
		return vendor, nil
	}
	if err != sql.ErrNoRows {
		return "", err
	}
	err = s.db.QueryRow(`SELECT vendor FROM lg_group_members WHERE tab_id = ? ORDER BY group_id DESC LIMIT 1`, tabID).Scan(&vendor)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return vendor, err
}

// The tab's nudge text for every row it is owed, thread rows marked typed and the rest sent; false when nothing is owed.
func (s *Store) ConsumePending(tab string) (string, bool) {
	pending, err := s.PendingForTab(tab)
	if err != nil || pending.Empty() {
		return "", false
	}
	var eventRows []int64
	for _, t := range pending.Threads {
		s.markThreadTyped(t.RowIDs, t.typings+1)
	}
	for _, e := range pending.Events {
		eventRows = append(eventRows, e.RowID)
	}
	s.MarkNotificationsSent(eventRows)
	s.MarkOtherSent(tab)
	return s.NotificationText(pending), true
}

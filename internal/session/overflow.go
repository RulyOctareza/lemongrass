// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package session

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/faizalv/lemongrass/internal/biblioinit"
	"github.com/faizalv/lemongrass/internal/project"
)

// A message or verdict text longer than MaxMessageRunes is saved whole to a file under biblio/threads/ instead of
// being refused, because a model cannot count characters while it writes and a refusal makes it write everything
// again. The row keeps the clipped first line, so every reader that knows nothing of the file still has a summary.

// How much of the first non-empty line an offloaded message keeps in the store.
const ClipRunes = 120

func overCap(text string) bool { return utf8.RuneCountInString(text) > MaxMessageRunes }

// The first non-empty line, trimmed and cut to ClipRunes with an ellipsis when it is longer.
func clipFirstLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if utf8.RuneCountInString(line) <= ClipRunes {
			return line
		}
		r := []rune(line)
		return strings.TrimSpace(string(r[:ClipRunes])) + "…"
	}
	return ""
}

// Paths relative to biblio/, slash-separated, so a stored path reads the same on every OS.
func messageFile(threadID string, messageID int64) string {
	return path.Join("threads", threadID, strconv.FormatInt(messageID, 10)+".md")
}

func verdictFile(threadID string, messageID int64, block int) string {
	return path.Join("threads", threadID, fmt.Sprintf("%d-block-%d.md", messageID, block))
}

// SetRoot names the project folder whose biblio/ holds this store's long messages, in place of looking the project up
// by its id.
func (s *Store) SetRoot(root string) { s.root = root }

// Threads belong to the store's project, which for a sibling-project tab is the launch project, not the folder the
// tab works in, so the root comes from the project id rather than the working directory.
func (s *Store) projectRoot() (string, error) {
	if s.root != "" {
		return s.root, nil
	}
	p, ok := project.ByID(s.projectID)
	if !ok || p.Path == "" {
		return "", fmt.Errorf("session: project %s is not registered, so a long message has nowhere to be saved", s.projectID)
	}
	return p.Path, nil
}

// Runs the biblio init routine first, so a project without biblio/ or without threads/ gets the whole layout and its
// .gitignore line before the file is written.
func (s *Store) writeBiblioFile(rel, content string) (string, error) {
	root, err := s.projectRoot()
	if err != nil {
		return "", err
	}
	if _, err := biblioinit.Init(root); err != nil {
		return "", err
	}
	abs := filepath.Join(root, "biblio", filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", fmt.Errorf("session: %w", err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		return "", fmt.Errorf("session: %w", err)
	}
	return abs, nil
}

// Saves an over-cap body of a message just inserted in tx and records where. On failure the file is removed and the
// caller's transaction rolls the message back.
func (s *Store) offloadBody(tx *sql.Tx, msg *Message, full string) error {
	rel := messageFile(msg.ThreadID, msg.ID)
	chars := utf8.RuneCountInString(full)
	abs, err := s.writeBiblioFile(rel, full)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE lg_messages SET body_file = ?, body_chars = ? WHERE id = ?`, rel, chars, msg.ID); err != nil {
		os.Remove(abs)
		return err
	}
	msg.BodyFile, msg.BodyChars = rel, chars
	return nil
}

// Saves every over-cap verdict text of a verdicts message just inserted in tx to its own file, keeps the clipped line
// in text, and rewrites the message's data with the file names.
func (s *Store) offloadVerdicts(tx *sql.Tx, msg *Message, batch Verdicts) error {
	var written []string
	changed := false
	for i, v := range batch.Verdicts {
		if !overCap(v.Text) {
			continue
		}
		rel := verdictFile(msg.ThreadID, msg.ID, v.Block)
		abs, err := s.writeBiblioFile(rel, v.Text)
		if err != nil {
			removeAll(written)
			return err
		}
		written = append(written, abs)
		batch.Verdicts[i].TextChars = utf8.RuneCountInString(v.Text)
		batch.Verdicts[i].TextFile = rel
		batch.Verdicts[i].Text = clipFirstLine(v.Text)
		changed = true
	}
	if !changed {
		return nil
	}
	data, err := json.Marshal(batch)
	if err == nil {
		_, err = tx.Exec(`UPDATE lg_messages SET data = ? WHERE id = ?`, string(data), msg.ID)
	}
	if err != nil {
		removeAll(written)
		return err
	}
	msg.Data = string(data)
	return nil
}

func removeAll(paths []string) {
	for _, p := range paths {
		os.Remove(p)
	}
}

func biblioDirOf(root string) string { return filepath.Join(root, "biblio") }

func absBiblioPath(biblioDir, rel string) string {
	if biblioDir == "" {
		return "biblio/" + rel
	}
	return filepath.Join(biblioDir, filepath.FromSlash(rel))
}

func fileMissing(abs string) bool {
	_, err := os.Stat(abs)
	return errors.Is(err, fs.ErrNotExist)
}

// ResolveOffloads fills BodyPath and BodyMissing on every offloaded message, in place, and lets the formatter resolve
// offloaded verdict texts the same way. root is the folder of the project the store belongs to.
func ResolveOffloads(root string, msgs []Message) {
	dir := biblioDirOf(root)
	for i := range msgs {
		msgs[i].biblioDir = dir
		if msgs[i].BodyFile == "" {
			continue
		}
		msgs[i].BodyPath = absBiblioPath(dir, msgs[i].BodyFile)
		msgs[i].BodyMissing = fileMissing(msgs[i].BodyPath)
	}
}

// HydrateOffloads returns copies of msgs whose offloaded body and verdict texts are replaced by their files' text, for
// readers that show the whole message, such as the app. A missing file leaves the clipped line and sets BodyMissing or
// the verdict's textMissing.
func HydrateOffloads(root string, msgs []Message) []Message {
	out := make([]Message, len(msgs))
	copy(out, msgs)
	ResolveOffloads(root, out)
	for i := range out {
		m := &out[i]
		if m.BodyFile != "" && !m.BodyMissing {
			if data, err := os.ReadFile(m.BodyPath); err == nil {
				m.Body = string(data)
			} else {
				m.BodyMissing = true
			}
		}
		if m.Kind == MessageVerdicts && strings.Contains(m.Data, `"textFile"`) {
			m.Data = hydrateVerdictData(m.biblioDir, m.Data)
		}
	}
	return out
}

func hydrateVerdictData(biblioDir, data string) string {
	var batch Verdicts
	if json.Unmarshal([]byte(data), &batch) != nil {
		return data
	}
	for i, v := range batch.Verdicts {
		if v.TextFile == "" {
			continue
		}
		text, err := os.ReadFile(absBiblioPath(biblioDir, v.TextFile))
		if err != nil {
			batch.Verdicts[i].TextMissing = true
			continue
		}
		batch.Verdicts[i].Text = string(text)
	}
	out, err := json.Marshal(batch)
	if err != nil {
		return data
	}
	return string(out)
}

// What `lgrass thread read` prints in place of an offloaded body: its size, the file to read, and the first line.
func offloadNotice(chars int, abs string, missing bool, clip string) string {
	where := "saved in " + abs
	if missing {
		where = "its file " + abs + " is missing"
	}
	return fmt.Sprintf("long message, %s characters, %s\nfirst line: %s", groupDigits(chars), where, clip)
}

// The body a model reads: the stored text, or the notice for an offloaded one.
func displayBody(m Message) string {
	if m.BodyFile == "" {
		return m.Body
	}
	abs := m.BodyPath
	if abs == "" {
		abs = absBiblioPath(m.biblioDir, m.BodyFile)
	}
	return offloadNotice(m.BodyChars, abs, m.BodyMissing, m.Body)
}

// A verdict's text as a model reads it: the text, or its first line with the size and the file to read.
func verdictText(v Verdict, biblioDir string) string {
	if v.TextFile == "" {
		return v.Text
	}
	abs := absBiblioPath(biblioDir, v.TextFile)
	if biblioDir != "" && fileMissing(abs) {
		return fmt.Sprintf("%s (%s characters, its file %s is missing)", v.Text, groupDigits(v.TextChars), abs)
	}
	return fmt.Sprintf("%s (%s characters, full text in %s)", v.Text, groupDigits(v.TextChars), abs)
}

func groupDigits(n int) string {
	s := strconv.Itoa(n)
	if n < 0 {
		return s
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

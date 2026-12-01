// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// Package behavior is the behavior log: an opt-in, local record of how agents meet the gates and what their model
// requests cost. Rows hold no command, path or prompt text; what must be matched across rows is stored as a keyed
// hash, and the key never leaves this machine.
package behavior

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/faizalv/lemongrass/internal/atomicfile"
)

const (
	asksFile = "asks.jsonl"
	keyFile  = "key"
	keyBytes = 32
	// hashChars keeps 64 bits of the HMAC, enough that two different commands of one install never collide in practice.
	hashChars = 16
)

// A session id becomes a file name.
var sessionIDPattern = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

func Dir(home string) string {
	return filepath.Join(home, ".lemongrass", "behavior")
}

// onPath sits outside Dir, so clearing the log never switches it off. Its mtime is when recording started.
func onPath(home string) string {
	return filepath.Join(home, ".lemongrass", "behavior-on")
}

func sessionPath(home, sessionID string) (string, bool) {
	if !sessionIDPattern.MatchString(sessionID) {
		return "", false
	}
	return filepath.Join(Dir(home), sessionID+".jsonl"), true
}

// Since reports whether the behavior log is on and since when. Every writer checks it per row, so switching off
// takes effect at the next call.
func Since(home string) (time.Time, bool) {
	info, err := os.Lstat(onPath(home))
	if err != nil {
		return time.Time{}, false
	}
	return info.ModTime(), true
}

func Enabled(home string) bool {
	_, on := Since(home)
	return on
}

// SetEnabled switches the log on or off. Switching on creates the key first, so no hook races to create it.
func SetEnabled(home string, on bool) error {
	if !on {
		if err := os.Remove(onPath(home)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("behavior: switching off: %w", err)
		}
		return nil
	}
	if Enabled(home) {
		return nil
	}
	if _, err := loadKey(home); err != nil {
		return err
	}
	if err := atomicfile.Write(onPath(home), nil, 0o600); err != nil {
		return fmt.Errorf("behavior: switching on: %w", err)
	}
	return nil
}

// Clear removes every recorded row and leaves the key and the switch as they were, so rows recorded after a clear
// still match rows the human copied out before it.
func Clear(home string) error {
	entries, err := os.ReadDir(Dir(home))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("behavior: clearing: %w", err)
	}
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".jsonl") {
			if err := os.Remove(filepath.Join(Dir(home), e.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("behavior: clearing: %w", err)
			}
		}
	}
	return nil
}

// loadKey reads the per-install hash key, creating it when missing. A new key is written to a temp file and linked
// into place, so two hooks creating it at once both end up reading the one that won.
func loadKey(home string) ([]byte, error) {
	path := filepath.Join(Dir(home), keyFile)
	if key, err := readKey(path); err == nil {
		return key, nil
	}
	if err := os.MkdirAll(Dir(home), 0o700); err != nil {
		return nil, fmt.Errorf("behavior: creating the log directory: %w", err)
	}
	key := make([]byte, keyBytes)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("behavior: making the key: %w", err)
	}
	tmp, err := os.CreateTemp(Dir(home), ".key-*")
	if err != nil {
		return nil, fmt.Errorf("behavior: making the key: %w", err)
	}
	defer os.Remove(tmp.Name())
	_, werr := tmp.Write([]byte(hex.EncodeToString(key)))
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		return nil, fmt.Errorf("behavior: writing the key: %w", errors.Join(werr, cerr))
	}
	if err := os.Chmod(tmp.Name(), 0o600); err != nil {
		return nil, fmt.Errorf("behavior: writing the key: %w", err)
	}
	if err := os.Link(tmp.Name(), path); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, fmt.Errorf("behavior: writing the key: %w", err)
	}
	return readKey(path)
}

func readKey(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	key, err := hex.DecodeString(strings.TrimSpace(string(data)))
	if err != nil || len(key) != keyBytes {
		return nil, fmt.Errorf("behavior: the key at %s is malformed", path)
	}
	return key, nil
}

// Hasher hashes text under the install's key. Equal text gives equal hashes, so a retried command or a reused target
// can be matched across rows without either being stored.
type Hasher struct{ key []byte }

func NewHasher(home string) (Hasher, error) {
	key, err := loadKey(home)
	if err != nil {
		return Hasher{}, err
	}
	return Hasher{key: key}, nil
}

func (h Hasher) Hash(text string) string {
	if text == "" {
		return ""
	}
	mac := hmac.New(sha256.New, h.key)
	mac.Write([]byte(text))
	return hex.EncodeToString(mac.Sum(nil))[:hashChars]
}

// appendRow writes row as one line with a single write to a file opened for appending, so rows from hooks running
// at once never interleave.
func appendRow(path string, row any) error {
	data, err := json.Marshal(row)
	if err != nil {
		return fmt.Errorf("behavior: encoding a row: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("behavior: creating the log directory: %w", err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return fmt.Errorf("behavior: opening %s: %w", path, err)
	}
	_, werr := f.Write(append(data, '\n'))
	cerr := f.Close()
	if werr != nil || cerr != nil {
		return fmt.Errorf("behavior: writing %s: %w", path, errors.Join(werr, cerr))
	}
	return nil
}

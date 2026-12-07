// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package android

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestClipWindowPadsAndClampsAtZero(t *testing.T) {
	rec := time.Unix(100, 0)
	from, length := ClipWindow(rec, rec.Add(5*time.Second), rec.Add(8*time.Second))
	if from != 4*time.Second || length != 5*time.Second {
		t.Fatalf("window = %s %s", from, length)
	}
	from, _ = ClipWindow(rec, rec.Add(200*time.Millisecond), rec.Add(time.Second))
	if from != 0 {
		t.Fatalf("from = %s", from)
	}
}

func TestClipName(t *testing.T) {
	if got := ClipName(3, "login: shows an error / on 401"); got != "03-login-shows-an-error-on-401.mp4" {
		t.Fatalf("ClipName = %s", got)
	}
}

func TestResumedRecorderNeverSignalsAProcessThatIsNotScrcpy(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "run.mp4")
	if err := os.WriteFile(path, []byte("mp4"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The test binary's own pid stands in for a pid the system gave to another program after scrcpy exited.
	r := Resume(Recording{PID: os.Getpid(), Path: path, Log: filepath.Join(dir, "none.log")})
	if r.Running() {
		t.Fatal("the test process was taken for scrcpy")
	}
	if err := r.Stop(); err != nil {
		t.Fatalf("Stop on a finished recording: %v", err)
	}
}

func TestStopReportsAnEmptyRecording(t *testing.T) {
	dir := t.TempDir()
	r := Resume(Recording{PID: -1, Path: filepath.Join(dir, "missing.mp4"), Log: filepath.Join(dir, "none.log")})
	if err := r.Stop(); err == nil {
		t.Fatal("Stop accepted a recording with no file")
	}
}

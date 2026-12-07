// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package android

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// A stand-in scrcpy: it writes the file's first bytes at once, as scrcpy writes the mp4 header on the first frame,
// and finishes the file only on SIGINT. Its file name makes ps report it as scrcpy.
const fakeScrcpy = `#!/bin/sh
for a in "$@"; do case $a in --record=*) out="${a#--record=}";; esac; done
trap 'printf done >> "$out"; exit 0' INT
printf head > "$out"
while :; do sleep 0.05; done
`

func TestRecordingStoppedFromItsSavedState(t *testing.T) {
	dir := t.TempDir()
	scrcpy := filepath.Join(dir, "scrcpy")
	if err := os.WriteFile(scrcpy, []byte(fakeScrcpy), 0o755); err != nil {
		t.Fatal(err)
	}
	video := filepath.Join(dir, "flow.mp4")
	r, err := StartRecording(context.Background(), scrcpy, "", "emu", video, filepath.Join(dir, "record.log"))
	if err != nil {
		t.Fatalf("StartRecording: %v", err)
	}
	if r.Started.IsZero() || r.PID <= 0 {
		t.Fatalf("recording = %+v", r.Recording)
	}
	// A later lgrass call holds only the saved Recording.
	later := Resume(r.Recording)
	if !later.Running() {
		t.Fatal("the resumed recording does not see scrcpy running")
	}
	if err := later.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if b, _ := os.ReadFile(video); string(b) != "headdone" {
		t.Errorf("file = %q, want scrcpy to have finished it on its interrupt", b)
	}
	if later.Running() {
		t.Error("scrcpy still runs after Stop")
	}
}

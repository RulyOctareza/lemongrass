// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/faizalv/lemongrass/internal/android"
)

// checkVideoTarget resolves --out for a recording, device or web: an .mp4 file in a directory that exists, never a
// directory, and an existing file only with --confirm.
func checkVideoTarget(out string, confirm bool) (string, error) {
	if out == "" {
		return "", errors.New("record start needs --out <file.mp4>")
	}
	if !strings.EqualFold(filepath.Ext(out), ".mp4") {
		return "", fmt.Errorf("--out %q must name an .mp4 file", out)
	}
	target, err := checkOutTarget(out, confirm)
	if err != nil {
		return "", err
	}
	if target.dir {
		return "", fmt.Errorf("%s is a directory, --out must name an .mp4 file", target.path)
	}
	return target.path, nil
}

var unsafeTabKey = regexp.MustCompile(`[^A-Za-z0-9-]+`)

// deviceStateDir holds the tab's running recording, so record stop and close, later lgrass calls, find the scrcpy
// that record start left running. The app runs lgrass device close with the tab's id when its shell exits.
func deviceStateDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	key := unsafeTabKey.ReplaceAllString(tabID, "")
	if key == "" {
		key = "notab"
	}
	return filepath.Join(base, "lemongrass", "device", key), nil
}

func recordingStatePath(dir string) string { return filepath.Join(dir, "recording.json") }

// loadRecording returns the tab's recording, nil when none was started or its scrcpy is gone and its file is empty.
func loadRecording(dir string) (*android.Recorder, error) {
	data, err := os.ReadFile(recordingStatePath(dir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rec android.Recording
	if err := json.Unmarshal(data, &rec); err != nil {
		_ = os.Remove(recordingStatePath(dir))
		return nil, nil
	}
	return android.Resume(rec), nil
}

func deviceRecordStart(ctx context.Context, client *android.Client, out string, confirm bool, stdout io.Writer) error {
	dir, err := deviceStateDir()
	if err != nil {
		return err
	}
	if r, err := loadRecording(dir); err != nil {
		return err
	} else if r != nil && r.Running() {
		return fmt.Errorf("a recording of %s to %s is already running in this tab, stop it with lgrass device record stop", r.Serial, r.Path)
	}
	path, err := checkVideoTarget(out, confirm)
	if err != nil {
		return err
	}
	scrcpy, err := android.FindTool("scrcpy")
	if err != nil {
		return err
	}
	// A missing adb was already reported by opening the device, so it only leaves scrcpy to find its own here.
	adb, _ := android.FindTool("adb")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if confirm {
		// scrcpy refuses nothing, but a stale file would read as a started recording before the first frame.
		_ = os.Remove(path)
	}
	rec, err := android.StartRecording(ctx, scrcpy, adb, client.Serial, path, filepath.Join(dir, "record.log"))
	if err != nil {
		return err
	}
	data, _ := json.Marshal(rec.Recording)
	if err := os.WriteFile(recordingStatePath(dir), data, 0o600); err != nil {
		_ = rec.Stop()
		return fmt.Errorf("saving the recording's state: %w", err)
	}
	return printLine(stdout, map[string]any{"recording": path, "device": client.Serial})
}

// stopTabRecording stops the tab's recording and prints where it went; found is false when none was running.
func stopTabRecording(stdout io.Writer) (found bool, err error) {
	dir, err := deviceStateDir()
	if err != nil {
		return false, err
	}
	r, err := loadRecording(dir)
	if err != nil || r == nil {
		return false, err
	}
	defer os.Remove(recordingStatePath(dir))
	stopErr := r.Stop()
	info, statErr := os.Stat(r.Path)
	if stopErr != nil && statErr != nil {
		return true, stopErr
	}
	result := map[string]any{"saved_to": r.Path, "seconds": int(time.Since(r.Started).Seconds())}
	if statErr == nil {
		result["size"] = info.Size()
	}
	if stopErr != nil {
		result["warning"] = stopErr.Error()
	}
	return true, printLine(stdout, result)
}

func deviceRecordStop(stdout io.Writer) error {
	found, err := stopTabRecording(stdout)
	if err == nil && !found {
		return errors.New("no recording is running in this tab, start one with lgrass device record start --out <file.mp4>")
	}
	return err
}

// deviceClose ends the tab's work with the phone: any recording is stopped and saved, its state removed, and the app
// told the tab no longer uses a device.
func deviceClose(stdout io.Writer) error {
	found, err := stopTabRecording(stdout)
	if dir, derr := deviceStateDir(); derr == nil {
		_ = os.RemoveAll(dir)
	}
	sendDeviceActivity(deviceClosed)
	if err != nil {
		return err
	}
	if !found {
		_, err = fmt.Fprintln(stdout, "device session closed")
	} else {
		_, err = fmt.Fprintln(stdout, "device session closed, the recording above was saved")
	}
	return err
}

func printLine(stdout io.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, string(b))
	return err
}

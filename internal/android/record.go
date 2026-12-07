// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package android

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// clipPadding widens each clip so the cut still holds its first and last frames, given keyframes a second apart and
// a host clock that only approximates the recording's start.
const clipPadding = time.Second

// stopTimeout is how long scrcpy gets to finish the mp4 after its interrupt before it is killed.
const stopTimeout = 15 * time.Second

// Recording describes a running scrcpy recording. It is plain data, so a recording started by one lgrass call can
// be stopped by another from its saved copy.
type Recording struct {
	PID     int       `json:"pid"`
	Serial  string    `json:"serial"`
	Path    string    `json:"path"`
	Log     string    `json:"log"`
	Started time.Time `json:"started"`
}

// Recorder records the phone's screen with a headless scrcpy.
type Recorder struct {
	Recording
	// exited is set only in the process that started scrcpy, which must reap it; a resumed recorder polls the pid.
	exited chan struct{}
}

// StartRecording begins recording to path and returns once the first frame is in the file. adb is the one the
// dependency check resolved, handed to scrcpy so it does not start its own bundled copy, whose server version would
// fight the running one; "" leaves scrcpy to find adb itself. scrcpy runs detached with its output in logPath, so it
// outlives the calling lgrass and Stop may come from a later call.
func StartRecording(ctx context.Context, scrcpy, adb, serial, path, logPath string) (*Recorder, error) {
	logFile, err := os.Create(logPath)
	if err != nil {
		return nil, fmt.Errorf("android: creating the recording log: %w", err)
	}
	defer logFile.Close()
	build := func() *exec.Cmd {
		cmd := exec.Command(scrcpy,
			"--serial="+serial,
			"--no-window",
			"--no-audio",
			"--no-control",
			"--max-size=1280",
			// One keyframe a second keeps clip cuts accurate without re-encoding.
			"--video-codec-options=i-frame-interval:int=1",
			"--record="+path,
		)
		cmd.Env = Env(os.Environ())
		if adb != "" {
			cmd.Env = append(cmd.Env, "ADB="+adb)
		}
		cmd.Stdout = logFile
		cmd.Stderr = logFile
		return cmd
	}
	cmd, err := startRecorder(build)
	if err != nil {
		return nil, fmt.Errorf("android: starting the recording: %w", err)
	}
	r := &Recorder{Recording: Recording{PID: cmd.Process.Pid, Serial: serial, Path: path, Log: logPath}, exited: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		close(r.exited)
	}()
	// The mp4 header is written when the first frame arrives, so the file growing is the start.
	deadline := time.After(15 * time.Second)
	for {
		if info, err := os.Stat(path); err == nil && info.Size() > 0 {
			r.Started = time.Now()
			return r, nil
		}
		select {
		case <-r.exited:
			return nil, fmt.Errorf("android: the recording stopped before it began: %s", logTail(logPath))
		case <-deadline:
			_ = cmd.Process.Kill()
			return nil, fmt.Errorf("android: the recording did not start: %s", logTail(logPath))
		case <-ctx.Done():
			_ = cmd.Process.Kill()
			return nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// Resume takes back a recording another lgrass call started.
func Resume(rec Recording) *Recorder {
	return &Recorder{Recording: rec}
}

// Running reports whether the recording's scrcpy still runs.
func (r *Recorder) Running() bool {
	if r.exited != nil {
		select {
		case <-r.exited:
			return false
		default:
			return true
		}
	}
	return isScrcpy(r.PID)
}

// Stop ends the recording; scrcpy finishes the mp4 on SIGINT, or Ctrl+C on Windows. Should that fail to reach it,
// the wait below ends in a kill. A resumed recorder whose pid is no longer scrcpy is never signalled.
func (r *Recorder) Stop() error {
	if r.Running() {
		_ = interrupt(r.PID)
		if !r.waitExit(stopTimeout) {
			killPID(r.PID)
			return errors.New("android: the recording did not stop in time, the file may be incomplete")
		}
	}
	if info, err := os.Stat(r.Path); err != nil || info.Size() == 0 {
		return fmt.Errorf("android: the recording at %s is empty: %s", r.Path, logTail(r.Log))
	}
	return nil
}

func (r *Recorder) waitExit(timeout time.Duration) bool {
	deadline := time.After(timeout)
	if r.exited != nil {
		select {
		case <-r.exited:
			return true
		case <-deadline:
			return false
		}
	}
	for isScrcpy(r.PID) {
		select {
		case <-deadline:
			return false
		case <-time.After(100 * time.Millisecond):
		}
	}
	return true
}

func logTail(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return "no scrcpy output"
	}
	text := strings.Join(strings.Fields(string(data)), " ")
	if len(text) > 600 {
		text = "..." + text[len(text)-600:]
	}
	if text == "" {
		return "no scrcpy output"
	}
	return text
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// ClipName is a file name for the clip at index, made safe from a free-form name such as a test's.
func ClipName(index int, name string) string {
	slug := strings.Trim(unsafeName.ReplaceAllString(name, "-"), "-")
	if len(slug) > 60 {
		slug = slug[:60]
	}
	return fmt.Sprintf("%02d-%s.mp4", index, slug)
}

// ClipWindow is where a span sits in a recording that began at recStart.
func ClipWindow(recStart, from, to time.Time) (time.Duration, time.Duration) {
	start := from.Sub(recStart) - clipPadding
	if start < 0 {
		start = 0
	}
	end := to.Sub(recStart) + clipPadding
	return start, end - start
}

// Clip is one span of a recording to cut into its own file, named File, next to the recording.
type Clip struct {
	File  string
	Start time.Time
	End   time.Time
}

// CutClips writes each clip next to recording without re-encoding and returns the path of each, "" for one that
// failed.
func CutClips(ffmpeg, recording string, recStart time.Time, clips []Clip) ([]string, []error) {
	paths := make([]string, len(clips))
	var errs []error
	for i, c := range clips {
		from, length := ClipWindow(recStart, c.Start, c.End)
		out := filepath.Join(filepath.Dir(recording), c.File)
		cmd := exec.Command(ffmpeg, "-y", "-loglevel", "error",
			"-ss", fmt.Sprintf("%.3f", from.Seconds()), "-i", recording,
			"-t", fmt.Sprintf("%.3f", length.Seconds()), "-c", "copy", out)
		if output, err := cmd.CombinedOutput(); err != nil {
			errs = append(errs, fmt.Errorf("android: cutting the clip %s: %s", c.File, strings.TrimSpace(string(output))))
			continue
		}
		paths[i] = out
	}
	return paths, errs
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/faizalv/lemongrass/internal/android"
	"github.com/faizalv/lemongrass/internal/ipc"
)

// fakeDeviceApp stands in for the app socket and the cache dir, returning the pings it receives.
func fakeDeviceApp(t *testing.T, tab string) chan map[string]string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	t.Setenv("HOME", dir)
	t.Setenv("LocalAppData", filepath.Join(dir, "cache"))
	prevTab, prevSock := tabID, deviceActivitySocket
	tabID = tab
	sock := filepath.Join(dir, "app.sock")
	deviceActivitySocket = func() string { return sock }
	t.Cleanup(func() { tabID, deviceActivitySocket = prevTab, prevSock })
	l, err := ipc.Listen(sock)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	got := make(chan map[string]string, 4)
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			var req map[string]string
			_ = json.NewDecoder(conn).Decode(&req)
			got <- req
			_ = json.NewEncoder(conn).Encode(map[string]any{"ok": true})
			conn.Close()
		}
	}()
	return got
}

func TestDeviceCloseWithoutRecordingSendsClosed(t *testing.T) {
	got := fakeDeviceApp(t, "tab-1")
	var out bytes.Buffer
	if err := deviceClose(&out); err != nil {
		t.Fatalf("deviceClose: %v", err)
	}
	if out.String() != "device session closed\n" {
		t.Errorf("printed %q", out.String())
	}
	if req := <-got; req["op"] != "device_activity" || req["tab_id"] != "tab-1" || req["state"] != "closed" {
		t.Errorf("app got %v, want a closed device_activity for the tab", req)
	}
}

func TestDeviceActivityNeedsATab(t *testing.T) {
	got := fakeDeviceApp(t, "")
	sendDeviceActivity(deviceActive)
	select {
	case req := <-got:
		t.Errorf("app got %v from a call outside a tab", req)
	default:
	}
}

func TestDeviceActivityWithoutAnAppIsSilent(t *testing.T) {
	prevTab, prevSock := tabID, deviceActivitySocket
	tabID = "tab-1"
	deviceActivitySocket = func() string { return filepath.Join(t.TempDir(), "absent.sock") }
	t.Cleanup(func() { tabID, deviceActivitySocket = prevTab, prevSock })
	sendDeviceActivity(deviceActive)
}

func TestRecordStopWithNoRecording(t *testing.T) {
	fakeDeviceApp(t, "tab-1")
	err := deviceRecordStop(&bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "no recording is running in this tab") {
		t.Fatalf("err = %v", err)
	}
}

// A recording whose scrcpy already finished, as when it crashed or the phone was unplugged, is still reported and
// its state cleared.
func TestDeviceCloseReportsAFinishedRecording(t *testing.T) {
	got := fakeDeviceApp(t, "tab-2")
	dir, err := deviceStateDir()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(dir, filepath.Join("device", "tab-2")) {
		t.Fatalf("state dir %s is not keyed by the tab", dir)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	video := filepath.Join(t.TempDir(), "flow.mp4")
	if err := os.WriteFile(video, []byte("mp4 bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(android.Recording{PID: -1, Serial: "emu", Path: video})
	if err := os.WriteFile(recordingStatePath(dir), data, 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := deviceClose(&out); err != nil {
		t.Fatalf("deviceClose: %v", err)
	}
	first, _, _ := strings.Cut(out.String(), "\n")
	var printed map[string]any
	if err := json.Unmarshal([]byte(first), &printed); err != nil || printed["saved_to"] != video || printed["size"] != float64(9) {
		t.Errorf("printed %q, want saved_to and size first", out.String())
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("the tab's device state is still there: %v", err)
	}
	if req := <-got; req["state"] != "closed" {
		t.Errorf("app got %v", req)
	}
}

func TestCheckVideoTarget(t *testing.T) {
	dir := t.TempDir()
	if p, err := checkVideoTarget(filepath.Join(dir, "a.MP4"), false); err != nil || p != filepath.Join(dir, "a.MP4") {
		t.Errorf("new mp4 = %q, %v", p, err)
	}
	for _, c := range []struct{ out, want string }{
		{"", "needs --out"},
		{filepath.Join(dir, "a.mov"), "must name an .mp4 file"},
		{filepath.Join(dir, "nope", "a.mp4"), "is not usable"},
	} {
		if _, err := checkVideoTarget(c.out, false); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("checkVideoTarget(%q) = %v, want %q", c.out, err, c.want)
		}
	}
	existing := filepath.Join(dir, "b.mp4")
	if err := os.WriteFile(existing, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := checkVideoTarget(existing, false); err == nil || !strings.Contains(err.Error(), "--confirm") {
		t.Errorf("existing without confirm = %v", err)
	}
	if _, err := checkVideoTarget(existing, true); err != nil {
		t.Errorf("existing with confirm = %v", err)
	}
	if err := os.Mkdir(filepath.Join(dir, "c.mp4"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := checkVideoTarget(filepath.Join(dir, "c.mp4"), false); err == nil || !strings.Contains(err.Error(), "is a directory") {
		t.Errorf("directory = %v", err)
	}
}

func TestDeviceRecordUsage(t *testing.T) {
	fakeDeviceApp(t, "")
	for _, args := range [][]string{{"record"}, {"record", "pause"}, {"record", "start", "x"}, {"close", "now"}} {
		if err := runDevice(t.Context(), args); err == nil || !strings.HasPrefix(err.Error(), "usage") {
			t.Errorf("runDevice(%v) = %v, want its usage", args, err)
		}
	}
}

func TestLangListsFlutterAndRefusesUnknown(t *testing.T) {
	var out bytes.Buffer
	if err := runLang(t.Context(), nil, &out); err != nil || !strings.Contains(out.String(), "flutter") {
		t.Errorf("lang list = %q, %v", out.String(), err)
	}
	if err := runLang(t.Context(), []string{"cobol"}, &out); err == nil || !strings.Contains(err.Error(), "flutter") {
		t.Errorf("unknown plugin err = %v, want the known ones named", err)
	}
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// Package sdk is the only surface an official plugin under plugins/ sees of lemongrass. lgrass lang wires each
// interface to the core; a plugin imports nothing from internal/ or cmd/, which plugins/boundary_test.go enforces, so
// the core can change behind these interfaces without touching a plugin.
package sdk

import (
	"context"
	"net"
	"time"
)

// Plugin is one language or framework runner, invoked as lgrass lang <Name> <args>.
type Plugin interface {
	// Name is the word after lgrass lang.
	Name() string
	// Summary is one line for the lgrass lang list.
	Summary() string
	// Run carries out one command. An error is printed by lgrass and ends it with a non-zero exit.
	Run(ctx context.Context, host Host, args []string) error
}

// Host is what lemongrass offers a plugin for one run.
type Host interface {
	Device() DeviceHost
	IPC() IPCHost
	Rester() ResterHost
	// Executable is the lgrass binary, for a plugin that starts a detached copy of itself as lgrass lang <name> ....
	Executable() (string, error)
}

// DeviceHost reaches the Android phones lgrass device drives.
type DeviceHost interface {
	// Open picks the connected device with serial, or the only one when serial is empty.
	Open(ctx context.Context, serial string) (Device, error)
	// FindTool resolves a dependency such as adb, scrcpy or ffmpeg the way the app's dependency check does.
	FindTool(name string) (string, error)
	// Env is base with what a process that may start the adb server needs.
	Env(base []string) []string
	// StartRecording records the device's screen to path until the recording is stopped.
	StartRecording(ctx context.Context, serial, path string) (Recording, error)
	// CutClips writes each clip of a stopped recording next to it, returning each clip's path, "" for one that failed.
	CutClips(ffmpeg string, rec Recording, clips []Clip) ([]string, []error)
	// ClipName is a safe clip file name for the clip at index, from a free-form name such as a test's.
	ClipName(index int, name string) string
}

// Device is one connected phone.
type Device interface {
	Serial() string
	// AllowPermissionDialog taps Allow on an Android permission dialog when one shows, reporting whether it did.
	AllowPermissionDialog(ctx context.Context) (bool, error)
}

// Recording is a running or stopped screen recording.
type Recording interface {
	Path() string
	Started() time.Time
	Stop() error
}

// Clip is one span of a recording to cut into its own file, named File.
type Clip struct {
	File  string
	Start time.Time
	End   time.Time
}

// IPCHost is local process communication: the tab the plugin runs in, the app it tells about device use, and
// sockets (named pipes on Windows) for a plugin's own supervisor.
type IPCHost interface {
	// TabID is the lemongrass tab the plugin runs in, empty outside one.
	TabID() string
	// DeviceActive tells the app this tab is using a phone. It is best-effort and never fails.
	DeviceActive()
	Listen(addr string) (net.Listener, error)
	Dial(addr string, timeout time.Duration) (net.Conn, error)
}

// ResterHost reaches the channels lgrass rester uses. A plugin holds only a channel's short id, never a credential.
type ResterHost interface {
	ChannelInfo(shortID string) (ChannelInfo, error)
}

// ChannelInfo is what a plugin may know about a rester channel.
type ChannelInfo struct {
	Rester      string
	Environment string
	// Type is api, web or app.
	Type    string
	Status  string
	BaseURL string
	Users   []string
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/faizalv/lemongrass/internal/agent"
	"github.com/faizalv/lemongrass/internal/android"
	"github.com/faizalv/lemongrass/internal/ipc"
	"github.com/faizalv/lemongrass/plugins/flutter"
	"github.com/faizalv/lemongrass/plugins/sdk"
)

// langPlugins are the official plugins lgrass lang runs, in the order lgrass lang lists them.
var langPlugins = []sdk.Plugin{flutter.Plugin}

func cmdLang(args []string) {
	if err := runLang(context.Background(), args, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runLang(ctx context.Context, args []string, stdout io.Writer) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		return printLangList(stdout)
	}
	for _, p := range langPlugins {
		if p.Name() == args[0] {
			return p.Run(ctx, langHost{}, args[1:])
		}
	}
	var names []string
	for _, p := range langPlugins {
		names = append(names, p.Name())
	}
	return fmt.Errorf("lgrass: no plugin named %q, lgrass lang has %s", args[0], strings.Join(names, ", "))
}

func printLangList(stdout io.Writer) error {
	fmt.Fprintln(stdout, "usage: lgrass lang <plugin> <command>   (lgrass lang <plugin> alone prints its commands)")
	fmt.Fprintln(stdout)
	for _, p := range langPlugins {
		if _, err := fmt.Fprintf(stdout, "  %-12s %s\n", p.Name(), p.Summary()); err != nil {
			return err
		}
	}
	return nil
}

// cmdFlutterMoved answers a tab whose orientation predates lgrass lang.
func cmdFlutterMoved() {
	fmt.Fprintln(os.Stderr, "lgrass flutter moved to lgrass lang flutter, run that with the same arguments")
	os.Exit(1)
}

// langHost wires plugins/sdk to the core.
type langHost struct{}

func (langHost) Device() sdk.DeviceHost { return langDevice{} }
func (langHost) IPC() sdk.IPCHost       { return langIPC{} }
func (langHost) Rester() sdk.ResterHost { return langRester{} }

func (langHost) Executable() (string, error) { return os.Executable() }

type langDevice struct{}

func (langDevice) Open(ctx context.Context, serial string) (sdk.Device, error) {
	c, err := android.Open(ctx, serial)
	if err != nil {
		return nil, err
	}
	return langPhone{c}, nil
}

func (langDevice) FindTool(name string) (string, error) { return android.FindTool(name) }
func (langDevice) Env(base []string) []string           { return android.Env(base) }
func (langDevice) ClipName(index int, name string) string {
	return android.ClipName(index, name)
}

func (langDevice) StartRecording(ctx context.Context, serial, path string) (sdk.Recording, error) {
	scrcpy, err := android.FindTool("scrcpy")
	if err != nil {
		return nil, err
	}
	// A missing adb was already reported by opening the device, so it only leaves scrcpy to find its own here.
	adb, _ := android.FindTool("adb")
	r, err := android.StartRecording(ctx, scrcpy, adb, serial, path, strings.TrimSuffix(path, filepath.Ext(path))+".scrcpy.log")
	if err != nil {
		return nil, err
	}
	return langRecording{r}, nil
}

func (langDevice) CutClips(ffmpeg string, rec sdk.Recording, clips []sdk.Clip) ([]string, []error) {
	spans := make([]android.Clip, len(clips))
	for i, c := range clips {
		spans[i] = android.Clip{File: c.File, Start: c.Start, End: c.End}
	}
	return android.CutClips(ffmpeg, rec.Path(), rec.Started(), spans)
}

type langPhone struct{ c *android.Client }

func (p langPhone) Serial() string { return p.c.Serial }
func (p langPhone) AllowPermissionDialog(ctx context.Context) (bool, error) {
	return p.c.AllowPermissionDialog(ctx)
}

type langRecording struct{ r *android.Recorder }

func (r langRecording) Path() string       { return r.r.Path }
func (r langRecording) Started() time.Time { return r.r.Started }
func (r langRecording) Stop() error        { return r.r.Stop() }

type langIPC struct{}

func (langIPC) TabID() string                            { return tabID }
func (langIPC) DeviceActive()                            { sendDeviceActivity(deviceActive) }
func (langIPC) Listen(addr string) (net.Listener, error) { return ipc.Listen(addr) }
func (langIPC) Dial(addr string, timeout time.Duration) (net.Conn, error) {
	return ipc.Dial(addr, timeout)
}

type langRester struct{}

func (langRester) ChannelInfo(shortID string) (sdk.ChannelInfo, error) {
	client := &agent.Client{SocketPath: agent.SocketPath()}
	info, err := client.HTTPChannelInfo(shortID)
	if err != nil {
		return sdk.ChannelInfo{}, err
	}
	out := sdk.ChannelInfo{Rester: info.Rester, Environment: info.Environment, Type: info.Type, Status: info.Status, BaseURL: info.BaseURL}
	for _, u := range info.Users {
		out.Users = append(out.Users, u.Name)
	}
	return out, nil
}

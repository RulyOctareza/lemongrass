// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package flutter

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/faizalv/lemongrass/plugins/sdk"
)

const flutterUsage = `usage: lgrass lang flutter <command>   (run inside a Flutter project)

  run [--device <serial>] [--flavor <name>] [--target <file>] [--wait 8m] [-- <flutter run args>]
                                     Builds and starts the app in debug mode on the phone and keeps it
                                     running in the background; with --flavor and no --target,
                                     lib/main_<flavor>.dart is used when it exists
  status                             The running app's state, VM service and log path
  reload | restart | stop            Hot reload, hot restart or stop the running app
  test [<path>...] [--name <regex>] [--device <serial>] [--flavor <name>] [--no-record] [--allow-permissions] [--all]
                                     Runs tests and prints a JSON summary of the failures (--all lists every
                                     test). Paths under integration_test/ run on the phone and record one
                                     clip per test; --allow-permissions taps Allow on Android permission
                                     dialogs during the run, since flutter test reinstalls the app each time
  report [--all]                     The last test run's summary again; --all lists passing tests too
  http [--failed] [--id <id>] [--limit 30]
                                     HTTP calls the running app made, newest first; --id shows one call
                                     with headers and bodies. Auth headers and cookies are redacted`

// host is what lemongrass offers this run. lgrass runs one plugin command per process, so Run sets it once before
// anything reads it.
var host sdk.Host

// Plugin is the Flutter plugin lgrass lang registers.
var Plugin sdk.Plugin = plugin{}

type plugin struct{}

func (plugin) Name() string { return "flutter" }

func (plugin) Summary() string {
	return "Runs a Flutter project's app on the phone and its tests, from inside the project"
}

func (plugin) Run(ctx context.Context, h sdk.Host, args []string) error {
	host = h
	return runFlutter(ctx, args)
}

// splitPassthrough separates lgrass flags from the arguments after --, which go to flutter as is.
func splitPassthrough(args []string) ([]string, []string) {
	for i, a := range args {
		if a == "--" {
			return args[:i], args[i+1:]
		}
	}
	return args, nil
}

func runFlutter(ctx context.Context, args []string) error {
	if len(args) > 0 && args[0] == "_serve" {
		return flutterServe(args[1:])
	}
	own, passthrough := splitPassthrough(args)
	f, err := parseCLIFlags(own, "device", "flavor", "target", "wait", "name", "id", "limit")
	if err != nil {
		return err
	}
	if len(f.positional) == 0 {
		return errors.New(flutterUsage)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	project, err := FindProject(cwd)
	if err != nil {
		return err
	}
	switch command := f.positional[0]; command {
	case "run":
		return flutterRun(ctx, project, f, passthrough)
	case "status":
		return flutterStatus(project)
	case "reload", "restart", "stop":
		message, err := Control(project, command)
		if err != nil {
			return err
		}
		fmt.Println(message)
		return nil
	case "test":
		return flutterTest(ctx, project, f, passthrough)
	case "report":
		return flutterReport(project, f.switches["all"])
	case "http":
		return flutterHTTP(project, f)
	default:
		return fmt.Errorf("unknown flutter command %q\n\n%s", command, flutterUsage)
	}
}

// flavorArgs turns --flavor and --target into flutter's own flags, defaulting the target to
// lib/main_<flavor>.dart, the layout most flavored projects use.
func flavorArgs(project string, f cliFlags) []string {
	var out []string
	flavor := f.values["flavor"]
	if flavor != "" {
		out = append(out, "--flavor", flavor)
	}
	target := f.values["target"]
	if target == "" && flavor != "" {
		candidate := filepath.Join("lib", "main_"+flavor+".dart")
		if _, err := os.Stat(filepath.Join(project, candidate)); err == nil {
			target = candidate
		}
	}
	if target != "" {
		out = append(out, "--target", target)
	}
	return out
}

func flutterRun(ctx context.Context, project string, f cliFlags, passthrough []string) error {
	client, err := host.Device().Open(ctx, f.values["device"])
	if err != nil {
		return err
	}
	host.IPC().DeviceActive()
	wait, err := f.duration("wait", 8*time.Minute)
	if err != nil {
		return err
	}
	self, err := host.Executable()
	if err != nil {
		return err
	}
	args := append(flavorArgs(project, f), passthrough...)
	if err := Spawn(self, project, client.Serial(), args); err != nil {
		return err
	}
	fmt.Printf("building and starting on %s: flutter run %s\n", client.Serial(), strings.Join(args, " "))
	s, err := Wait(project, wait)
	if err != nil {
		return err
	}
	return printRunState(project, s)
}

func flutterStatus(project string) error {
	dir, err := StateDir(project)
	if err != nil {
		return err
	}
	s, err := ReadState(dir)
	if errors.Is(err, os.ErrNotExist) {
		fmt.Println("lgrass: no app has been run from this project. Start one with lgrass lang flutter run")
		return nil
	}
	if err != nil {
		return err
	}
	if (s.Status == StatusBuilding || s.Status == StatusStarted) && !Alive(s) && s.PID > 0 {
		s.Status = StatusStopped
		s.Message = "the run supervisor is gone"
	}
	return printRunState(project, s)
}

func printRunState(project string, s RunState) error {
	dir, err := StateDir(project)
	if err != nil {
		return err
	}
	fmt.Printf("status: %s\n", s.Status)
	if s.Message != "" {
		fmt.Printf("message: %s\n", s.Message)
	}
	if s.Serial != "" {
		fmt.Printf("device: %s\n", s.Serial)
	}
	if s.VMService != "" {
		fmt.Printf("vm service: %s\n", s.VMService)
	}
	fmt.Printf("log: %s\n", LogPath(dir))
	switch s.Status {
	case StatusBuilding:
		fmt.Println("still building. Check again with lgrass lang flutter status")
	case StatusFailed:
		return errors.New("flutter: the run failed, the end of the log:\n" + tail(LogPath(dir), 25))
	}
	return nil
}

func tail(path string, lines int) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return err.Error()
	}
	all := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(all) > lines {
		all = all[len(all)-lines:]
	}
	return strings.Join(all, "\n")
}

// flutterServe is the detached supervisor Spawn starts; it is not meant to be run by hand.
func flutterServe(args []string) error {
	own, passthrough := splitPassthrough(args)
	if len(own) != 2 {
		return errors.New("usage: lgrass lang flutter _serve <project> <serial> -- <flutter run args>")
	}
	return Serve(own[0], own[1], passthrough, EnableHTTPProfiling)
}

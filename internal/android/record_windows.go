// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

//go:build windows

package android

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

var (
	kernel32              = windows.NewLazySystemDLL("kernel32.dll")
	procAttachConsole     = kernel32.NewProc("AttachConsole")
	procFreeConsole       = kernel32.NewProc("FreeConsole")
	procSetConsoleHandler = kernel32.NewProc("SetConsoleCtrlHandler")
)

// stillActive is the exit code Windows reports for a process that has not exited.
const stillActive = 259

// scrcpy finishes its mp4 only on Ctrl+C, and Windows delivers Ctrl+C only to every process on one console. So
// scrcpy gets a console of its own, hidden, and nothing else ever shares it; the caller's console holds the agent
// itself and must never receive one. It first tries to leave the caller's job object, since an agent shell that runs
// each command in a kill-on-close job would end the recording with the lgrass call that started it.
func startRecorder(build func() *exec.Cmd) (*exec.Cmd, error) {
	cmd := build()
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE | windows.CREATE_BREAKAWAY_FROM_JOB, HideWindow: true}
	err := cmd.Start()
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return cmd, err
	}
	cmd = build()
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE, HideWindow: true}
	return cmd, cmd.Start()
}

func imageName(pid int) (string, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return "", fmt.Errorf("android: opening process %d: %w", pid, err)
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil || code != stillActive {
		return "", fmt.Errorf("android: process %d has exited", pid)
	}
	buf := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return "", fmt.Errorf("android: reading process %d: %w", pid, err)
	}
	return filepath.Base(windows.UTF16ToString(buf[:size])), nil
}

// isScrcpy reports whether pid is a live scrcpy, so a saved pid the system has since given to another program is
// never signalled.
func isScrcpy(pid int) bool {
	if pid <= 0 {
		return false
	}
	name, err := imageName(pid)
	return err == nil && strings.EqualFold(name, "scrcpy.exe")
}

// interrupt runs lgrass device _interrupt in a process with no console, since attaching to scrcpy's console means
// leaving this one, which the calling lgrass still writes to.
func interrupt(pid int) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(self, "device", "_interrupt", strconv.Itoa(pid))
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("android: interrupting the recording: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func killPID(pid int) {
	if p, err := os.FindProcess(pid); err == nil {
		_ = p.Kill()
	}
}

// Interrupt sends Ctrl+C to the console of the scrcpy process pid. It refuses any other program, so the helper
// cannot be pointed at an arbitrary process.
func Interrupt(pid int) error {
	name, err := imageName(pid)
	if err != nil {
		return err
	}
	if !strings.EqualFold(name, "scrcpy.exe") {
		return fmt.Errorf("android: process %d is %s, not scrcpy", pid, name)
	}
	_, _, _ = procFreeConsole.Call()
	if ok, _, err := procAttachConsole.Call(uintptr(pid)); ok == 0 {
		return fmt.Errorf("android: attaching to the console of process %d: %w", pid, err)
	}
	// This helper is on the console too and would end on its own Ctrl+C before reporting back.
	_, _, _ = procSetConsoleHandler.Call(0, 1)
	if err := windows.GenerateConsoleCtrlEvent(windows.CTRL_C_EVENT, 0); err != nil {
		return fmt.Errorf("android: sending Ctrl+C to process %d: %w", pid, err)
	}
	_, _, _ = procFreeConsole.Call()
	return nil
}

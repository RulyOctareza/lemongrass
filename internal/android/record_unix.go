// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

//go:build !windows

package android

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// startRecorder starts scrcpy in a session of its own, so it keeps recording after the lgrass call that started it
// exits.
func startRecorder(build func() *exec.Cmd) (*exec.Cmd, error) {
	cmd := build()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd, cmd.Start()
}

// isScrcpy reports whether pid is a live scrcpy, so a saved pid the system has since given to another program is
// never signalled.
func isScrcpy(pid int) bool {
	if pid <= 0 || syscall.Kill(pid, 0) != nil {
		return false
	}
	out, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "comm=").Output()
	if err != nil {
		return false
	}
	return strings.HasPrefix(filepath.Base(strings.TrimSpace(string(out))), "scrcpy")
}

// interrupt asks scrcpy to finish its recording; it closes the mp4 on SIGINT.
func interrupt(pid int) error {
	return syscall.Kill(pid, syscall.SIGINT)
}

func killPID(pid int) {
	_ = syscall.Kill(pid, syscall.SIGKILL)
}

// Interrupt is the Windows console helper behind lgrass device _interrupt; Unix signals scrcpy directly.
func Interrupt(int) error {
	return errors.New("android: _interrupt is only used on Windows")
}

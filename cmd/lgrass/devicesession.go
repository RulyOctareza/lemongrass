// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

package main

import (
	"encoding/json"
	"time"

	"github.com/faizalv/lemongrass/internal/ipc"
)

const (
	deviceActive = "active"
	deviceClosed = "closed"
	// The ping sits inside a model's device call, so a slow or absent app never holds it up by more than this.
	deviceActivityTimeout = 300 * time.Millisecond
)

// deviceActivitySocket is the app socket; tests point it elsewhere.
var deviceActivitySocket = func() string { return ipc.Address("app") }

// sendDeviceActivity tells the app this tab is using a phone, or has closed its session, so the tab strip shows it.
// It is best-effort: without a tab id or a reachable app nothing is sent and nothing is reported.
func sendDeviceActivity(state string) {
	if tabID == "" {
		return
	}
	conn, err := ipc.Dial(deviceActivitySocket(), deviceActivityTimeout)
	if err != nil {
		return
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(deviceActivityTimeout))
	if json.NewEncoder(conn).Encode(map[string]string{"op": "device_activity", "tab_id": tabID, "state": state}) != nil {
		return
	}
	var reply struct{}
	_ = json.NewDecoder(conn).Decode(&reply)
}

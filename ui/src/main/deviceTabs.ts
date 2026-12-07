// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { BrowserWindow, ipcMain } from 'electron'
import { spawn } from 'child_process'
import type { DeviceTabActivity } from '../preload/types'
import { isHolder } from './web/instance'

// Shell tabs whose agent is using a phone through `lgrass device`, from the `device_activity` op every device
// action sends, until `lgrass device close` or the shell exits.
const active = new Set<string>()
let lgrassPath: string | null = null

function push(activity: DeviceTabActivity): void {
  for (const win of BrowserWindow.getAllWindows()) {
    if (!win.isDestroyed() && !isHolder(win)) win.webContents.send('device:tab-activity', activity)
  }
}

export function setDeviceTab(tabId: string, isActive: boolean): void {
  if (!tabId || active.has(tabId) === isActive) return
  if (isActive) active.add(tabId)
  else active.delete(tabId)
  push({ tabId, active: isActive })
}

export function activeDeviceTabs(): string[] {
  return [...active]
}

// A device recording is a process lgrass started outside the shell, keyed by the tab id, so a shell that exits
// mid recording would leave it running. `lgrass device close` with the tab's id stops it and saves the file.
export function releaseDeviceTab(tabId: string): void {
  if (!active.has(tabId)) return
  setDeviceTab(tabId, false)
  if (!lgrassPath) return
  try {
    const child = spawn(lgrassPath, ['device', 'close'], {
      env: { ...process.env, LGRASS_TAB_ID: tabId },
      detached: true,
      stdio: 'ignore',
      windowsHide: true
    })
    child.on('error', () => undefined)
    child.unref()
  } catch {
    // Best effort: the icon is already cleared.
  }
}

interface DeviceActivityRequest {
  tab_id?: string
  state?: string
}

// The app socket's `device_activity` op. A request without a tab id comes from outside a lemongrass tab.
export function handleDeviceActivity(request: DeviceActivityRequest): { ok: boolean } {
  const tabId = String(request.tab_id ?? '')
  if (tabId) setDeviceTab(tabId, request.state === 'active')
  return { ok: true }
}

export function registerDeviceTabHandlers(lgrass: string | null): void {
  lgrassPath = lgrass
  ipcMain.handle('device:active-tabs', () => activeDeviceTabs())
}

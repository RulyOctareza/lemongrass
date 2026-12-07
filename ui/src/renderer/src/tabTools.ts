// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { reactive } from 'vue'
import { watchShellBrowser } from './workspace'

// Which shell tabs have a browser open (`lgrass rester` on a web channel) or a phone in use (`lgrass device`),
// kept live by main's pushes. The read at start only covers a renderer reload under running tabs, and a push
// that arrives during it is newer, so the read never overwrites it.
const browsers = reactive<Record<string, true>>({})
const devices = reactive<Record<string, true>>({})
const pushedBrowsers = new Set<string>()
const pushedDevices = new Set<string>()

let started = false

export function tabHasBrowser(tabId: string): boolean {
  return browsers[tabId] === true
}

export function tabHasDevice(tabId: string): boolean {
  return devices[tabId] === true
}

function set(record: Record<string, true>, tabId: string, on: boolean): void {
  if (on) record[tabId] = true
  else delete record[tabId]
}

async function seed(): Promise<void> {
  const [open, active] = await Promise.all([
    window.api.web.openTabs().catch(() => []),
    window.api.device.activeTabs().catch(() => [])
  ])
  for (const state of open)
    if (!pushedBrowsers.has(state.tabId)) set(browsers, state.tabId, state.open)
  for (const tabId of active) if (!pushedDevices.has(tabId)) set(devices, tabId, true)
}

export function startTabTools(): void {
  if (started) return
  started = true
  window.api.web.onState((state) => {
    pushedBrowsers.add(state.tabId)
    set(browsers, state.tabId, state.open)
  })
  window.api.device.onTabActivity(({ tabId, active }) => {
    pushedDevices.add(tabId)
    set(devices, tabId, active)
  })
  // A web recording only gets frames while a Watch tab shows the page, so record start asks for one.
  window.api.web.onWatch((tabId) => watchShellBrowser(tabId))
  void seed()
}

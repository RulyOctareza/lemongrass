// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { BrowserWindow, ipcMain } from 'electron'
import { execFile } from 'child_process'
import type { TabBusy, TabHookState, TabStateChange } from '../preload/types'
import { pastePrompt, type PasteOutcome } from './tabNudge'
import { wrapUpLine } from './wrapUp'

const SLUG = /^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$/
const TAB_ID = /^[A-Za-z0-9-]{1,64}$/

const LGRASS_TIMEOUT_MS = 5_000

function runLgrassd(lgrassdPath: string, projectPath: string, args: string[]): Promise<string> {
  return new Promise((resolve, reject) => {
    execFile(
      lgrassdPath,
      ['tabs', ...args],
      { cwd: projectPath, encoding: 'utf8', timeout: LGRASS_TIMEOUT_MS, windowsHide: true },
      (failure, stdout) => (failure ? reject(failure) : resolve(stdout))
    )
  })
}

let registeredLgrassdPath: string | null = null

export async function registerTab(
  projectPath: string,
  tabId: string,
  vendor: string
): Promise<void> {
  if (!registeredLgrassdPath) return
  try {
    await runLgrassd(registeredLgrassdPath, projectPath, ['register', tabId, vendor])
  } catch (err) {
    console.error('lgrassd tabs register failed:', err)
  }
}

const BUSY_REASONS: Record<string, string> = {
  working: 'Mid-turn',
  prompting: 'Permission prompt open'
}
let statesFailureLogged = false

export function hookState(state: unknown): TabHookState {
  return state === 'working' || state === 'prompting' ? state : 'idle'
}

// Tabs with no recorded state are left out and count as not busy. An lgrassd built before
// `tabs states` existed fails here, which also reads as nobody busy.
export async function tabStates(projectPath: string): Promise<Record<string, TabBusy>> {
  if (!registeredLgrassdPath) return {}
  let states: Record<string, string>
  try {
    states = JSON.parse(await runLgrassd(registeredLgrassdPath, projectPath, ['states']))
  } catch (err) {
    // The picker polls this, so a lasting failure is logged once.
    if (!statesFailureLogged) console.error('lgrassd tabs states failed:', err)
    statesFailureLogged = true
    return {}
  }
  const out: Record<string, TabBusy> = {}
  for (const [tabId, state] of Object.entries(states ?? {})) {
    const reason = BUSY_REASONS[state] ?? null
    out[tabId] = { busy: reason !== null, reason, state: hookState(state) }
  }
  return out
}

// Tabs a hook last reported busy, kept from the tab_state pushes passing through main, so a
// keystroke is checked against it without asking lgrassd.
const busyTabs = new Set<string>()
let stateWindow: () => BrowserWindow | undefined = () => undefined

export function setTabStateWindow(getWindow: () => BrowserWindow | undefined): void {
  stateWindow = getWindow
}

export function publishTabState(change: TabStateChange): void {
  if (change.state === 'idle') busyTabs.delete(change.tabId)
  else busyTabs.add(change.tabId)
  const window = stateWindow()
  if (window && !window.isDestroyed()) window.webContents.send('tabSessions:state-changed', change)
}

// The keys that interrupt an agent's turn, typed alone. An arrow key or a paste also starts with
// ESC but arrives longer, so it never matches.
export function isInterruptKey(data: string): boolean {
  return data === '\x03' || data === '\x1b'
}

// Claude Code runs no hook when the human interrupts a turn, so its tab would stay busy until its
// idle notification a minute later. The human's own interrupt key into a busy tab ends the turn in
// the store, which also makes the next turn's first hook a change that is pushed again.
export async function interruptTab(projectPath: string, tabId: string): Promise<void> {
  if (!registeredLgrassdPath || !busyTabs.has(tabId)) return
  try {
    const out = await runLgrassd(registeredLgrassdPath, projectPath, ['interrupted', tabId])
    if ((JSON.parse(out) as { changed?: boolean }).changed)
      publishTabState({ tabId, state: 'idle' })
  } catch (err) {
    console.error('lgrassd tabs interrupted failed:', err)
  }
}

export function registerTabSessionHandlers(lgrassdPath: string | null): void {
  registeredLgrassdPath = lgrassdPath
  ipcMain.handle(
    'tabSessions:list',
    async (_event, projectPath: string): Promise<Record<string, string>> => {
      if (!lgrassdPath) return {}
      try {
        return JSON.parse(await runLgrassd(lgrassdPath, projectPath, ['list']))
      } catch (err) {
        console.error('lgrassd tabs list failed:', err)
        return {}
      }
    }
  )

  ipcMain.handle('tabSessions:states', (_event, projectPath: string) => tabStates(projectPath))

  // A failed read counts as no wrap-up, so a broken check never locks the button.
  async function wrappingUp(lgrassd: string, projectPath: string, tabId: string): Promise<boolean> {
    try {
      return (
        JSON.parse(await runLgrassd(lgrassd, projectPath, ['wrapping', tabId])).wrapping === true
      )
    } catch (err) {
      console.error('lgrassd tabs wrapping failed:', err)
      return false
    }
  }

  ipcMain.handle(
    'tabSessions:wrapUpActive',
    async (_event, projectPath: string, tabId: string): Promise<boolean> =>
      !!lgrassdPath && TAB_ID.test(tabId) && wrappingUp(lgrassdPath, projectPath, tabId)
  )

  // Main composes the line from a checked slug, so the renderer sends no text of its own. The mark is set only once
  // the line is typed: its refusals are what end a running turn, and they explain themselves to the agent. While the
  // mark stands the tab is already wrapping up, and a second line would only repeat the first.
  ipcMain.handle(
    'tabSessions:wrapUp',
    async (
      _event,
      projectPath: string,
      tabId: string,
      slug: string | null
    ): Promise<PasteOutcome | 'invalid' | 'pending'> => {
      if (!lgrassdPath || !TAB_ID.test(tabId) || (slug !== null && !SLUG.test(slug)))
        return 'invalid'
      if (await wrappingUp(lgrassdPath, projectPath, tabId)) return 'pending'
      const outcome = await pastePrompt(tabId, wrapUpLine(slug))
      if (outcome !== 'typed') return outcome
      try {
        await runLgrassd(lgrassdPath, projectPath, ['wrapup', tabId])
      } catch (err) {
        console.error('lgrassd tabs wrapup failed:', err)
      }
      return outcome
    }
  )

  ipcMain.handle(
    'tabSessions:owners',
    async (_event, projectPath: string): Promise<Record<string, string>> => {
      if (!lgrassdPath) return {}
      try {
        return JSON.parse(await runLgrassd(lgrassdPath, projectPath, ['owners']))
      } catch (err) {
        console.error('lgrassd tabs owners failed:', err)
        return {}
      }
    }
  )

  ipcMain.handle('tabSessions:clear', async (_event, projectPath: string) => {
    if (!lgrassdPath) return
    try {
      await runLgrassd(lgrassdPath, projectPath, ['clear'])
    } catch (err) {
      console.error('lgrassd tabs clear failed:', err)
    }
  })

  ipcMain.handle(
    'tabSessions:title',
    async (
      _event,
      { projectPath, tabId, title }: { projectPath: string; tabId: string; title: string }
    ) => {
      if (!lgrassdPath) return
      try {
        await runLgrassd(lgrassdPath, projectPath, ['title', tabId, title])
      } catch (err) {
        console.error('lgrassd tabs title failed:', err)
      }
    }
  )

  ipcMain.handle(
    'tabSessions:forget',
    async (_event, { projectPath, tabId }: { projectPath: string; tabId: string }) => {
      if (!lgrassdPath) return
      try {
        await runLgrassd(lgrassdPath, projectPath, ['forget', tabId])
      } catch (err) {
        console.error('lgrassd tabs forget failed:', err)
      }
    }
  )
}

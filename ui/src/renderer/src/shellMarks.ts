// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { reactive } from 'vue'
import type { Terminal } from '@xterm/xterm'
import { isSafeCommand } from './safeCommands.ts'
import { relativeTo } from './terminalPath.ts'

// A Shell tab's init reports on this private OSC; it must match MARK_OSC in main/shellTab.ts, which writes the
// reports and describes their format.
export const MARK_OSC = 7717

export type ShellMark = { kind: 'prompt'; folder: string } | { kind: 'start'; command: string }

export function parseMark(data: string): ShellMark | undefined {
  const at = data.indexOf(';')
  if (at < 0) return undefined
  const kind = data.slice(0, at)
  const value = data.slice(at + 1)
  if (kind === 'prompt') return { kind, folder: value }
  if (kind === 'start') return { kind, command: value.trim() }
  return undefined
}

// The command running in each Shell tab, empty when the shell could not say which; absent while it sits at a
// prompt or before it has reported.
export const shellRunning = reactive<Record<string, string>>({})

// The folder each Shell tab's shell reported at its last prompt.
export const shellFolders = reactive<Record<string, string>>({})

// Reads and writes the saved tab, which workspace.ts owns; the layout's save persists both fields.
export interface ShellPlaceAccess {
  pin: (tabId: string) => string | undefined
  cwd: (tabId: string) => string | undefined
  setCwd: (tabId: string, cwd: string) => void
  setPin: (tabId: string, pin: string | undefined) => void
}

let access: ShellPlaceAccess | undefined

export function setShellPlaceAccess(next: ShellPlaceAccess): void {
  access = next
}

// The pin survives a quit because the app kills the shell after its window is gone, so no end is ever reported
// for it; a command that ends while lemongrass runs, by exiting or Ctrl+C, drops its pin.
export function applyMark(tabId: string, mark: ShellMark): void {
  if (mark.kind === 'prompt') {
    if (mark.folder) {
      shellFolders[tabId] = mark.folder
      if (access?.cwd(tabId) !== mark.folder) access?.setCwd(tabId, mark.folder)
    }
    if (tabId in shellRunning) {
      delete shellRunning[tabId]
      access?.setPin(tabId, undefined)
    }
    return
  }
  shellRunning[tabId] = mark.command
  const pin = access?.pin(tabId)
  if (mark.command && isSafeCommand(mark.command)) {
    if (pin !== mark.command) access?.setPin(tabId, mark.command)
  } else if (pin && pin !== mark.command) {
    access?.setPin(tabId, undefined)
  }
}

// Pins the running command, or unpins; a command the shell could not name cannot be pinned.
export function togglePin(tabId: string): void {
  if (access?.pin(tabId)) {
    access.setPin(tabId, undefined)
    return
  }
  const running = shellRunning[tabId]
  if (running) access?.setPin(tabId, running)
}

// Reads a Shell tab's reports and, at its first prompt, types the command pinned when lemongrass last closed, so it
// lands in the shell's history and Ctrl+C returns to the prompt.
export function attachShellMarks(
  term: Terminal,
  tabId: string,
  resume: string | undefined,
  type: (text: string) => void
): void {
  let pending = resume
  term.parser.registerOscHandler(MARK_OSC, (data) => {
    const mark = parseMark(data)
    if (!mark) return true
    applyMark(tabId, mark)
    if (mark.kind === 'prompt' && pending) {
      type(`${pending}\r`)
      pending = undefined
    }
    return true
  })
}

export function forgetShellMarks(tabId: string): void {
  delete shellRunning[tabId]
  delete shellFolders[tabId]
}

// The project whose root holds a folder, the deepest root winning for a project nested in another.
export function projectAt<T extends { path: string; realPath?: string }>(
  folder: string,
  projects: T[],
  ignoreCase: boolean
): T | undefined {
  const target = folder.replace(/\\/g, '/').replace(/\/+$/, '')
  const same = (a: string, b: string): boolean =>
    ignoreCase ? a.toLowerCase() === b.toLowerCase() : a === b
  const roots = projects
    .flatMap((project) => [project.path, project.realPath].map((root) => ({ project, root })))
    .filter((entry): entry is { project: T; root: string } => !!entry.root)
    .map(({ project, root }) => ({ project, root: root.replace(/\\/g, '/').replace(/\/+$/, '') }))
    .sort((a, b) => b.root.length - a.root.length)
  return roots.find(
    ({ root }) => same(root, target) || relativeTo(root, target, ignoreCase) !== null
  )?.project
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { BrowserWindow, dialog, ipcMain } from 'electron'
import { existsSync, mkdirSync, readFileSync, realpathSync, writeFileSync } from 'fs'
import { homedir } from 'os'
import { basename, join, sep } from 'path'
import { randomUUID } from 'crypto'
import { writeTrust } from './projectTrust'
import { liveShellCwds } from './pty'
import type { ProjectDeleteResult } from '../preload/types'

export interface Project {
  id: string
  name: string
  path: string
  // Absent until the human answers the trust question for this project.
  trusted?: boolean
  // Set when the human deletes the project. The entry and lemongrass's data for it stay until projectPurge removes
  // them, so adding the folder again before then restores it under the same id.
  deletedAt?: string
  // The design-system hue the app assigned, kept so the project keeps its color. The renderer picks
  // it, since the palette lives there; main only checks it is a plain hue name.
  hue?: string
  // A sibling's anchor: the id of the project its group's tabs launch at. Written by lgrassd project link and
  // unlink; kept here so a rewrite from this side never drops it.
  anchor?: string
}

// Centralized under ~/.lemongrass/, not Electron's userData folder, so the CLI and UI share one registry.
const STORE_DIR = join(homedir(), '.lemongrass')
const STORE_FILE = join(STORE_DIR, 'projects.json')

export function loadProjects(): Project[] {
  if (!existsSync(STORE_FILE)) return []
  try {
    return JSON.parse(readFileSync(STORE_FILE, 'utf-8'))
  } catch {
    return []
  }
}

export function saveProjects(projects: Project[]): void {
  mkdirSync(STORE_DIR, { recursive: true })
  writeFileSync(STORE_FILE, JSON.stringify(projects, null, 2))
}

// The form two project paths are compared in. Mirrors project.samePath on the lgrass CLI side, so a symlinked path
// registered from either converges on the same entry.
// On Windows names are case-insensitive and Node's realpath keeps the case a path was given in, while Go's returns the
// on-disk case, so the comparison form is lowercased there.
function pathKey(path: string): string {
  const real = realpathOrSame(path)
  return process.platform === 'win32' ? real.toLowerCase() : real
}

function realpathOrSame(path: string): string {
  try {
    return realpathSync(path)
  } catch {
    return path
  }
}

function listedProjects(): Project[] {
  return loadProjects().filter((p) => !p.deletedAt)
}

export function listedProjectsWithRealPath(): Project[] {
  return listedProjects().map((p) => ({ ...p, realPath: realpathOrSame(p.path) }))
}

export function isTrustedProject(path: string): boolean {
  const target = pathKey(path)
  return listedProjects().some((p) => p.trusted === true && pathKey(p.path) === target)
}

// Counts the shells running at or under each project's folder, whatever their state, so a project is never deleted
// with an agent still running for it.
function liveShellsByProject(projects: Project[]): Record<string, number> {
  const cwds = liveShellCwds().map(pathKey)
  const counts: Record<string, number> = {}
  for (const p of projects) {
    const root = pathKey(p.path)
    const n = cwds.filter((cwd) => cwd === root || cwd.startsWith(root + sep)).length
    if (n > 0) counts[p.id] = n
  }
  return counts
}

export function registerProjectHandlers(getWindow: () => BrowserWindow | undefined): void {
  // The real path rides along for the renderer, which cannot resolve symlinks: an agent's cwd arrives in its
  // resolved spelling while a project may be registered through a symlinked one.
  ipcMain.handle('projects:list', () => listedProjectsWithRealPath())

  ipcMain.handle('projects:home', () => homedir())

  ipcMain.handle('projects:liveShells', () => liveShellsByProject(listedProjects()))

  ipcMain.handle('projects:delete', (_event, id: string): ProjectDeleteResult | null => {
    const projects = loadProjects()
    const project = projects.find((p) => p.id === id && !p.deletedAt)
    if (!project) return null
    const liveShells = liveShellsByProject([project])[id] ?? 0
    if (liveShells > 0) return { ok: false, liveShells }
    project.deletedAt = new Date().toISOString()
    saveProjects(projects)
    return { ok: true }
  })

  ipcMain.handle('projects:add', async () => {
    const win = getWindow()
    const result = win
      ? await dialog.showOpenDialog(win, { properties: ['openDirectory'] })
      : await dialog.showOpenDialog({ properties: ['openDirectory'] })
    if (result.canceled || result.filePaths.length === 0) return null

    const dirPath = realpathOrSame(result.filePaths[0])
    const projects = loadProjects()
    const existing = projects.find((p) => pathKey(p.path) === pathKey(dirPath))
    if (existing?.deletedAt) {
      delete existing.deletedAt
      saveProjects(projects)
    }
    if (existing) return existing

    const project: Project = { id: randomUUID(), name: basename(dirPath), path: dirPath }
    projects.push(project)
    saveProjects(projects)
    return project
  })

  ipcMain.handle('projects:setHues', (_event, hues: Record<string, string>) => {
    if (!hues || typeof hues !== 'object') return listedProjects()
    const projects = loadProjects()
    for (const project of projects) {
      const hue = hues[project.id]
      if (typeof hue === 'string' && /^[a-z]{1,16}$/.test(hue)) project.hue = hue
    }
    saveProjects(projects)
    return projects.filter((p) => !p.deletedAt)
  })

  ipcMain.handle('projects:setTrust', async (_event, id: string, trusted: boolean) => {
    const projects = loadProjects()
    const project = projects.find((p) => p.id === id && !p.deletedAt)
    if (!project || typeof trusted !== 'boolean') return null
    project.trusted = trusted
    saveProjects(projects)
    if (trusted) await writeTrust(project.path)
    return project
  })
}

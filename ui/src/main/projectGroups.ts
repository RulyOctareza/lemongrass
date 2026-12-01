// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { ipcMain } from 'electron'
import { execFile } from 'child_process'
import { homedir } from 'os'
import { listedProjectsWithRealPath } from './projects'
import type { ProjectGroupResult } from '../preload/types'

const LGRASSD_TIMEOUT_MS = 15_000
const ID = /^[A-Za-z0-9-]{1,64}$/

interface Outcome {
  ok: boolean
  stdout: string
  stderr: string
}

// Group commands take registry ids and find every store themselves, so they run from home rather than a project.
function runProject(lgrassdPath: string, args: string[]): Promise<Outcome> {
  return new Promise((resolve) => {
    execFile(
      lgrassdPath,
      ['project', ...args],
      { cwd: homedir(), encoding: 'utf8', timeout: LGRASSD_TIMEOUT_MS, windowsHide: true },
      (failure, stdout, stderr) => resolve({ ok: !failure, stdout, stderr })
    )
  })
}

function parseObject(text: string): Record<string, unknown> {
  try {
    const parsed = JSON.parse(text)
    return parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? parsed : {}
  } catch {
    return {}
  }
}

function stringMap(text: string): Record<string, string> {
  const out: Record<string, string> = {}
  for (const [key, value] of Object.entries(parseObject(text)))
    if (typeof value === 'string') out[key] = value
  return out
}

function refusal(outcome: Outcome): ProjectGroupResult {
  const error = outcome.stderr.trim().split('\n').pop() || 'lgrassd project failed'
  return { ok: false, error }
}

async function change(lgrassdPath: string | null, args: string[]): Promise<ProjectGroupResult> {
  if (!lgrassdPath) return { ok: false, error: 'lgrassd is not installed' }
  if (args.slice(1).some((id) => !ID.test(id))) return { ok: false, error: 'not a project id' }
  const outcome = await runProject(lgrassdPath, args)
  // lgrassd prints its result once the registry changed, even when a later step such as a notice failed, so only
  // a failure with nothing printed is a refusal.
  const printed = parseObject(outcome.stdout)
  if (!outcome.ok && Object.keys(printed).length === 0) return refusal(outcome)
  if (!outcome.ok) console.error('lgrassd project:', outcome.stderr.trim())
  const reset = printed.resetTabs
  return {
    ok: true,
    projects: listedProjectsWithRealPath(),
    resetTabs: Array.isArray(reset) ? reset.filter((id) => typeof id === 'string') : []
  }
}

export function registerProjectGroupHandlers(lgrassdPath: string | null): void {
  ipcMain.handle('projects:link', (_event, anchorId: string, siblingId: string) =>
    change(lgrassdPath, ['link', anchorId, siblingId])
  )
  ipcMain.handle('projects:unlink', (_event, siblingId: string) =>
    change(lgrassdPath, ['unlink', siblingId])
  )
  ipcMain.handle('projects:dissolve', (_event, anchorId: string) =>
    change(lgrassdPath, ['dissolve', anchorId])
  )

  ipcMain.handle('projects:focus', async (_event, projectId: string) => {
    if (!lgrassdPath || !ID.test(projectId)) return
    const outcome = await runProject(lgrassdPath, ['focus', projectId])
    if (!outcome.ok) console.error('lgrassd project focus failed:', outcome.stderr.trim())
  })

  // Tab id to working project id, only for tabs working away from their launch project.
  ipcMain.handle('projects:working', async (_event, tabIds: string[]) => {
    if (!lgrassdPath || !Array.isArray(tabIds)) return {}
    const ids = tabIds.filter((id) => typeof id === 'string' && ID.test(id))
    if (ids.length === 0) return {}
    const outcome = await runProject(lgrassdPath, ['working', ...ids])
    return outcome.ok ? stringMap(outcome.stdout) : {}
  })

  // Tab id to the slug of the task it owns in this project's scratchpad, over every store of its group.
  ipcMain.handle('projects:owners', async (_event, projectId: string) => {
    if (!lgrassdPath || !ID.test(projectId)) return {}
    const outcome = await runProject(lgrassdPath, ['owners', projectId])
    return outcome.ok ? stringMap(outcome.stdout) : {}
  })
}

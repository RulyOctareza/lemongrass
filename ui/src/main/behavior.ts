// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { ipcMain } from 'electron'
import type { BehaviorState, BehaviorSummary } from '../preload/types'
import { runJson } from './usage'

// A registered project id, checked before it reaches lgrassd's argv.
const PROJECT_ID = /^[A-Za-z0-9._-]{1,128}$/

// The behavior log lives in lgrassd; main only runs its command. A missing lgrassd reads as null,
// which the renderer shows as the log being unavailable.
export function registerBehaviorHandlers(lgrassdPath: string | null): void {
  ipcMain.handle('behavior:state', async (): Promise<BehaviorState | null> =>
    lgrassdPath ? runJson<BehaviorState>(lgrassdPath, ['behavior']) : null
  )

  ipcMain.handle('behavior:set', async (_event, enabled: unknown): Promise<BehaviorState | null> =>
    lgrassdPath && typeof enabled === 'boolean'
      ? runJson<BehaviorState>(lgrassdPath, ['behavior', enabled ? 'on' : 'off'])
      : null
  )

  ipcMain.handle('behavior:clear', async (): Promise<BehaviorState | null> =>
    lgrassdPath ? runJson<BehaviorState>(lgrassdPath, ['behavior', 'clear']) : null
  )

  ipcMain.handle(
    'behavior:summary',
    async (_event, projectId: unknown): Promise<BehaviorSummary | null> => {
      if (!lgrassdPath) return null
      const args = ['behavior', 'summary']
      if (typeof projectId === 'string' && PROJECT_ID.test(projectId))
        args.push('--project', projectId)
      return runJson<BehaviorSummary>(lgrassdPath, args)
    }
  )
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { ipcMain, shell } from 'electron'
import { TERMINAL_PROTOCOLS, WINDOW_OPEN_PROTOCOLS, externalUrl } from './externalUrl'

// The only ways a URL leaves lemongrass for the OS; a scheme outside the caller's set is dropped.
async function openExternal(raw: string, protocols: ReadonlySet<string>): Promise<void> {
  const url = externalUrl(raw, protocols)
  if (url) await shell.openExternal(url)
}

export function openWindowOpenUrl(raw: string): Promise<void> {
  return openExternal(raw, WINDOW_OPEN_PROTOCOLS)
}

export function registerExternalLinkHandlers(): void {
  ipcMain.handle('links:openExternal', (_event, raw: unknown) =>
    typeof raw === 'string' ? openExternal(raw, TERMINAL_PROTOCOLS) : undefined
  )
}

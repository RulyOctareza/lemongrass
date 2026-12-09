// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { rmSync } from 'fs'

// Electron's fs reads every app.asar on a path as a folder, so a recursive remove of an update folder that
// holds a staged Lemongrass.app ends in rmdir on that file and throws ENOTDIR. noAsar makes fs see the
// archive as the plain file it is. The remove is synchronous, so nothing else runs while the flag is set.
export function removeUpdateDir(path: string): void {
  const previous = process.noAsar
  process.noAsar = true
  try {
    rmSync(path, { recursive: true, force: true })
  } finally {
    process.noAsar = previous
  }
}

// For the startup cleanup, which runs before the window opens: a leftover folder only costs disk space,
// while a throw there keeps the window from ever opening. Returns the failure instead of throwing it.
export function tryRemoveUpdateDir(path: string): Error | null {
  try {
    removeUpdateDir(path)
    return null
  } catch (err) {
    return err instanceof Error ? err : new Error(String(err))
  }
}

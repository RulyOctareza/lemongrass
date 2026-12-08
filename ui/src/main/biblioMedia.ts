// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { readdirSync, realpathSync, statSync } from 'fs'
import { extname, join, relative, resolve, sep } from 'path'
import type { MediaItem } from '../preload/types'

// Kept free of electron and sibling value imports so node --test can load it straight from source.

const IMAGE_EXTS = new Set(['.png', '.jpg', '.jpeg', '.gif', '.webp'])
const VIDEO_EXTS = new Set(['.mp4', '.webm'])
const THREADS_DIR = 'threads'

function isInside(root: string, target: string): boolean {
  return target === root || target.startsWith(root + sep)
}

function resolveBiblioDir(root: string, relDir: string): string | null {
  if (typeof relDir !== 'string' || relDir.includes('\0')) return null
  if (sep === '\\' && relDir.includes('\\')) return null
  if (relDir.startsWith('/') || /^[a-zA-Z]:/.test(relDir)) return null
  const segments = relDir.split('/').filter(Boolean)
  const lexical = resolve(root, ...segments)
  if (!isInside(root, lexical)) return null
  try {
    const real = realpathSync(lexical)
    if (!isInside(root, real)) return null
    if (relative(root, real).split(sep)[0] === THREADS_DIR) return null
    return real
  } catch {
    return null
  }
}

// Lists images and videos directly inside a biblio folder, including hidden images/ folders.
// Images are allowed in any tier; videos follow anyFileTiers, matching biblio-image:// and biblio-media://.
export function listBiblioMedia(
  biblioRoot: string,
  relDir: string,
  anyFileTiers: ReadonlySet<string>
): MediaItem[] | null {
  const dir = resolveBiblioDir(biblioRoot, relDir)
  if (!dir) return null
  try {
    if (!statSync(dir).isDirectory()) return null
    const items: MediaItem[] = []
    for (const name of readdirSync(dir)) {
      const full = join(dir, name)
      let real: string
      let info: ReturnType<typeof statSync>
      try {
        real = realpathSync(full)
        if (!isInside(biblioRoot, real)) continue
        info = statSync(real)
      } catch {
        continue
      }
      if (!info.isFile()) continue
      const tier = relative(biblioRoot, real).split(sep)[0]
      if (tier === THREADS_DIR) continue
      const ext = extname(real).toLowerCase()
      const kind = IMAGE_EXTS.has(ext)
        ? 'image'
        : VIDEO_EXTS.has(ext) && anyFileTiers.has(tier)
          ? 'video'
          : null
      if (!kind) continue
      items.push({
        name,
        path: relative(biblioRoot, full).split(sep).join('/'),
        kind,
        modifiedMs: info.mtimeMs
      })
    }
    items.sort((a, b) =>
      a.name.localeCompare(b.name, undefined, { numeric: true, sensitivity: 'base' })
    )
    return items
  } catch {
    return null
  }
}

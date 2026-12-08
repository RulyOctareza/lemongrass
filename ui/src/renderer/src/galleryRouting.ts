// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// Pure helpers for the folder media gallery tab, kept free of Vue and Electron imports so
// node --test can run them straight from source.

export type GalleryRoot = 'biblio' | 'project'
export type MediaKind = 'image' | 'video'

export interface GalleryTabLike {
  id: string
  kind: 'gallery'
  root: GalleryRoot
  dir: string
  path: string
  createdSeq: number
  projectId?: string
}

const IMAGE_EXT = /\.(png|jpe?g|gif|webp)$/i
const VIDEO_EXT = /\.(mp4|webm)$/i
const BIBLIO_VIDEO_TIERS = new Set(['scratchpad', 'toolbox'])

export function mediaKindOf(path: string): MediaKind | null {
  if (IMAGE_EXT.test(path)) return 'image'
  if (VIDEO_EXT.test(path)) return 'video'
  return null
}

export function isMediaPath(path: string): boolean {
  return mediaKindOf(path) !== null
}

// Images load from any tier under biblio/ (except internal threads/); videos follow ANY_FILE_TIERS.
export function canOpenBiblioMedia(path: string): boolean {
  const kind = mediaKindOf(path)
  if (!kind) return false
  const tier = path.split('/')[0]
  if (tier === 'threads') return false
  return kind === 'image' || BIBLIO_VIDEO_TIERS.has(tier)
}

export function mediaDirOf(path: string): string {
  const slash = path.lastIndexOf('/')
  return slash === -1 ? '' : path.slice(0, slash)
}

export function mediaNameOf(path: string): string {
  const slash = path.lastIndexOf('/')
  return slash === -1 ? path : path.slice(slash + 1)
}

// The next monotonic sequence number above every gallery tab currently open in the layout.
export function nextGallerySeq(tabs: readonly { kind: string; createdSeq?: number }[]): number {
  let max = 0
  for (const tab of tabs) {
    if (tab.kind === 'gallery' && typeof tab.createdSeq === 'number' && tab.createdSeq > max) {
      max = tab.createdSeq
    }
  }
  return max + 1
}

// The gallery tab that receives sidebar clicks: always the newest (highest createdSeq) surviving tab.
export function newestGalleryTab<T extends { kind: string; createdSeq?: number }>(
  tabs: readonly T[]
): Extract<T, GalleryTabLike> | null {
  let newest: Extract<T, GalleryTabLike> | null = null
  for (const tab of tabs) {
    if (tab.kind !== 'gallery') continue
    const candidate = tab as Extract<T, GalleryTabLike>
    const seq = typeof candidate.createdSeq === 'number' ? candidate.createdSeq : 0
    const best = newest ? (typeof newest.createdSeq === 'number' ? newest.createdSeq : 0) : -1
    if (seq >= best) newest = candidate
  }
  return newest
}

export function stepMediaIndex(length: number, current: number, delta: -1 | 1): number {
  if (length <= 0) return -1
  if (current < 0 || current >= length) return delta > 0 ? 0 : length - 1
  return (current + delta + length) % length
}

// After a live directory refresh, keep the shown file if it still exists, else step to its neighbor.
export function resolveAfterRefresh(
  items: readonly { path: string }[],
  currentPath: string,
  previousIndex: number
): string | null {
  if (items.length === 0) return null
  if (items.some((item) => item.path === currentPath)) return currentPath
  const clamped = Math.min(Math.max(previousIndex, 0), items.length - 1)
  return items[clamped].path
}

export function mediaUrlFor(
  projectPath: string,
  root: GalleryRoot,
  path: string,
  kind: MediaKind,
  version: number
): string {
  const query = new URLSearchParams({ p: projectPath, f: path, v: String(version) })
  if (root === 'project') return `project-file://project/?${query}`
  const scheme = kind === 'video' ? 'biblio-media' : 'biblio-image'
  return `${scheme}://project/?${query}`
}

function retargetPath(path: string, from: string, to: string): string | null {
  if (path === from) return to
  if (path.startsWith(`${from}/`)) return to + path.slice(from.length)
  return null
}

// Updates a gallery tab when a file or folder in its root is renamed or moved.
export function retargetGalleryTab(
  tab: Pick<GalleryTabLike, 'root' | 'dir' | 'path'>,
  root: GalleryRoot,
  from: string,
  to: string
): { dir: string; path: string } | null {
  if (tab.root !== root) return null
  const nextPath = retargetPath(tab.path, from, to)
  const nextDir = nextPath !== null ? mediaDirOf(nextPath) : retargetPath(tab.dir, from, to)
  if (nextPath === null && nextDir === null) return null
  return {
    dir: nextDir ?? tab.dir,
    path: nextPath ?? tab.path
  }
}

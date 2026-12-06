// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { reactive } from 'vue'
import { isWindows } from './platform'
import { relativeTo } from './terminalPath'
import type { Project } from '../../preload/types'

// What a shell tab's path links resolve against and how they open. Only a local shell tab sets one,
// so a server terminal's remote paths and a card's terminal never link to local files.
export interface PathLinkContext {
  // The projects a relative path may live in, most likely first.
  projects: () => Project[]
  open: (target: PathTarget) => void
}

export interface PathTarget {
  project: Project
  path: string
  line?: number
}

const contexts = new Map<string, PathLinkContext>()

export function setPathLinkContext(tabId: string, context: PathLinkContext): void {
  contexts.set(tabId, context)
}

// Only the context the caller set is cleared, since a moved tab can mount its new view before the
// old one unmounts.
export function clearPathLinkContext(tabId: string, context: PathLinkContext): void {
  if (contexts.get(tabId) === context) contexts.delete(tabId)
}

export function pathLinkContext(tabId: string): PathLinkContext | undefined {
  return contexts.get(tabId)
}

// A path found in several projects asks which one, from a menu at the pointer in that tab.
export const pathChoice = reactive<{ tabId?: string; x: number; y: number; targets: PathTarget[] }>(
  { x: 0, y: 0, targets: [] }
)

export function choosePath(tabId: string, event: MouseEvent, targets: PathTarget[]): void {
  Object.assign(pathChoice, { tabId, x: event.clientX, y: event.clientY, targets })
}

export function closePathChoice(): void {
  Object.assign(pathChoice, { tabId: undefined, targets: [] })
}

// A row is asked for again on every hover, so answers are kept briefly; a file the agent creates
// a moment later still becomes a link soon after.
const CACHE_MS = 5_000
const known = new Map<string, { exists: boolean; at: number }>()

function cacheKey(project: Project, path: string): string {
  return `${project.path}\0${path}`
}

interface PathQuery {
  path: string
  absolute: boolean
  line?: number
}

function candidates(query: PathQuery, projects: Project[]): PathTarget[] {
  if (!query.absolute) {
    return projects.map((project) => ({ project, path: query.path, line: query.line }))
  }
  // The deepest root wins, for a project nested inside another.
  const roots = projects
    .flatMap((project) => [project.path, project.realPath].map((root) => ({ project, root })))
    .filter((entry): entry is { project: Project; root: string } => !!entry.root)
    .sort((a, b) => b.root.length - a.root.length)
  for (const { project, root } of roots) {
    const path = relativeTo(root, query.path, isWindows)
    if (path) return [{ project, path, line: query.line }]
  }
  return []
}

// For each query, the projects where it names a file, in the order given.
export async function resolvePaths(
  queries: PathQuery[],
  projects: Project[]
): Promise<PathTarget[][]> {
  const now = Date.now()
  const perQuery = queries.map((query) => candidates(query, projects))
  const asks = new Map<Project, Set<string>>()
  for (const target of perQuery.flat()) {
    const hit = known.get(cacheKey(target.project, target.path))
    if (hit && now - hit.at < CACHE_MS) continue
    if (!asks.has(target.project)) asks.set(target.project, new Set())
    asks.get(target.project)!.add(target.path)
  }
  await Promise.all(
    [...asks].map(async ([project, paths]) => {
      const asked = [...paths]
      const found = new Set(await window.api.projectFiles.existing(project.path, asked))
      for (const path of asked) {
        known.set(cacheKey(project, path), { exists: found.has(path), at: now })
      }
    })
  )
  return perQuery.map((targets) =>
    targets.filter((target) => known.get(cacheKey(target.project, target.path))?.exists)
  )
}

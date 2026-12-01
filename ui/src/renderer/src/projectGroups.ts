// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

export interface GroupMember {
  id: string
  anchor?: string
}

export interface ProjectGroup<T extends GroupMember> {
  anchor: T
  // The anchor first, then its siblings in registry order.
  members: T[]
}

// A sibling whose anchor is gone from the list counts as in no group, as lgrassd reads it.
function anchorOf<T extends GroupMember>(projects: T[], project: T): T | undefined {
  if (!project.anchor || project.anchor === project.id) return undefined
  return projects.find((p) => p.id === project.anchor)
}

export function siblingsOf<T extends GroupMember>(projects: T[], anchorId: string): T[] {
  return projects.filter((p) => p.anchor === anchorId && p.id !== anchorId)
}

// The group a project belongs to, from any member; undefined for a project in no group.
export function groupOf<T extends GroupMember>(
  projects: T[],
  projectId: string | null
): ProjectGroup<T> | undefined {
  const project = projects.find((p) => p.id === projectId)
  if (!project) return undefined
  const anchor = anchorOf(projects, project) ?? project
  const siblings = siblingsOf(projects, anchor.id)
  if (siblings.length === 0) return undefined
  return { anchor, members: [anchor, ...siblings] }
}

// The project whose layout and launch folder a project works with: its anchor while linked, else itself.
export function layoutProjectOf<T extends GroupMember>(
  projects: T[],
  projectId: string | null
): T | undefined {
  const project = projects.find((p) => p.id === projectId)
  if (!project) return undefined
  return anchorOf(projects, project) ?? project
}

// Where linking a project from the open one lands: the open project's group anchor, or the open project, which
// becomes the anchor. Undefined when the project cannot join: it is the open project or already in a group.
export function linkTarget<T extends GroupMember>(
  projects: T[],
  openId: string | null,
  projectId: string
): T | undefined {
  if (!openId || openId === projectId) return undefined
  if (groupOf(projects, projectId)) return undefined
  const anchor = layoutProjectOf(projects, openId)
  return anchor && anchor.id !== projectId ? anchor : undefined
}

// The switcher's rows: each group together, its anchor first, at the place of the anchor in the list.
export function groupedOrder<T extends GroupMember>(
  projects: T[]
): { project: T; role: 'anchor' | 'sibling' | 'single' }[] {
  const rows: { project: T; role: 'anchor' | 'sibling' | 'single' }[] = []
  for (const project of projects) {
    if (anchorOf(projects, project)) continue
    const siblings = siblingsOf(projects, project.id)
    rows.push({ project, role: siblings.length > 0 ? 'anchor' : 'single' })
    for (const sibling of siblings) rows.push({ project: sibling, role: 'sibling' })
  }
  return rows
}

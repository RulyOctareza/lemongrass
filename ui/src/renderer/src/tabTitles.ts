// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import type { WorkspaceTab } from '../../preload/types'

// Kinds whose content comes from one project. In a sibling group every tab sits in the anchor's layout whichever
// member it shows, so these name their project on hover. A shell names its project in the strip under its
// terminal; the others are global or follow a shell tab.
const OWNED_BY_PROJECT: Record<WorkspaceTab['kind'], boolean> = {
  doc: true,
  file: true,
  gallery: true,
  diff: true,
  conflict: true,
  history: true,
  behavior: true,
  workgroup: true,
  shell: false,
  connector: false,
  device: false,
  resterClient: false,
  sshServer: false,
  web: false
}

interface NamedProject {
  id: string
  name: string
}

// members is the owner's group, undefined when the owner is in no group, which keeps the title as it is.
export function projectTabTitle(
  kind: WorkspaceTab['kind'],
  title: string,
  projectId: string,
  members: NamedProject[] | undefined
): string {
  if (!OWNED_BY_PROJECT[kind] || !members) return title
  const owner = members.find((p) => p.id === projectId)
  return owner ? `${owner.name}: ${title}` : title
}

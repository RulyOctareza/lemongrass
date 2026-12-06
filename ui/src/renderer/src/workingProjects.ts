// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { reactive } from 'vue'
import { onTabState } from './tabStates'
import { groupOf } from './projectGroups'
import type { Project } from '../../preload/types'

const POLL_MS = 5_000

// Tab id to the project a group tab switched to, for tabs working away from where they launched. lgrassd holds it
// and only `lgrass project switch` changes it, so it is read, polled while a group is shown and after a turn.
const workingByTab = reactive<Record<string, string>>({})

let tabIdsOf: () => string[] = () => []
let timer: ReturnType<typeof setInterval> | undefined
let started = false

const projectsById = reactive<Record<string, Project>>({})

export function setWorkingProjects(projects: Project[]): void {
  for (const id of Object.keys(projectsById)) delete projectsById[id]
  for (const project of projects) projectsById[project.id] = project
}

// The members of the group a project belongs to, anchor first, or undefined outside a group.
export function groupMembersOf(projectId: string): Project[] | undefined {
  return groupOf(Object.values(projectsById), projectId)?.members
}

// The project a tab works on: the one it switched to, else the one it launched in, since lgrassd lists only switches.
export function workingProjectOf(
  tabId: string,
  launchId: string
): { project: Project; switched: boolean } | undefined {
  const switchedTo = workingByTab[tabId]
  const project = projectsById[switchedTo ?? launchId]
  return project && { project, switched: switchedTo !== undefined && switchedTo !== launchId }
}

// Where a path a tab prints is looked for: the project it works on, then the one it launched in, then
// the rest of its group.
export function linkProjectsOf(tabId: string, launchId: string): Project[] {
  const ordered = [
    workingProjectOf(tabId, launchId)?.project,
    projectsById[launchId],
    ...(groupMembersOf(launchId) ?? [])
  ]
  return [...new Set(ordered.filter((project): project is Project => !!project))]
}

export async function refreshWorking(): Promise<void> {
  const ids = tabIdsOf()
  const next = ids.length > 0 ? await window.api.projects.working(ids).catch(() => ({})) : {}
  for (const tabId of Object.keys(workingByTab)) if (!(tabId in next)) delete workingByTab[tabId]
  Object.assign(workingByTab, next)
}

// The shown group's shell tabs, or none outside a group; only those are polled.
export function watchWorking(shownTabIds: () => string[]): void {
  tabIdsOf = shownTabIds
  if (!started) {
    started = true
    onTabState((_tabId, state) => {
      if (state === 'idle') void refreshWorking()
    })
  }
  clearInterval(timer)
  timer = setInterval(() => {
    if (!document.hidden && tabIdsOf().length > 0) void refreshWorking()
  }, POLL_MS)
  void refreshWorking()
}

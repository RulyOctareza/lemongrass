// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { reactive } from 'vue'
import { onTabState } from './tabStates'
import type { Project } from '../../preload/types'

const POLL_MS = 5_000

// Tab id to the project a group tab is working on, for tabs working away from where they launched. lgrassd holds
// it and only `lgrass project switch` changes it, so it is read, polled while a group is shown and after a turn.
const workingByTab = reactive<Record<string, string>>({})

let tabIdsOf: () => string[] = () => []
let timer: ReturnType<typeof setInterval> | undefined
let started = false

const projectsById = reactive<Record<string, Project>>({})

export function setWorkingProjects(projects: Project[]): void {
  for (const id of Object.keys(projectsById)) delete projectsById[id]
  for (const project of projects) projectsById[project.id] = project
}

// The project a tab works on when it is not the one it launched in.
export function workingProjectOf(tabId: string): Project | undefined {
  const id = workingByTab[tabId]
  return id ? projectsById[id] : undefined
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

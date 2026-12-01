// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { reactive } from 'vue'
import type { BehaviorState } from '../../preload/types'

// The behavior log switch, app-wide, so the side toolbar shows its button the moment Settings turns
// it on. clears counts clears made anywhere, so an open Behavior log tab reloads after one.
export const behaviorLog = reactive({
  loaded: false,
  // False when lgrassd could not be run, so Settings says the log is unavailable.
  available: false,
  enabled: false,
  since: null as string | null,
  clears: 0
})

function apply(state: BehaviorState | null): boolean {
  behaviorLog.loaded = true
  behaviorLog.available = state !== null
  if (!state) return false
  behaviorLog.enabled = state.enabled
  behaviorLog.since = state.since ?? null
  return true
}

export async function loadBehaviorLog(): Promise<void> {
  apply(await window.api.behavior.state())
}

export async function setBehaviorLog(enabled: boolean): Promise<boolean> {
  return apply(await window.api.behavior.setEnabled(enabled))
}

export async function clearBehaviorLog(): Promise<boolean> {
  const ok = apply(await window.api.behavior.clear())
  if (ok) behaviorLog.clears++
  return ok
}

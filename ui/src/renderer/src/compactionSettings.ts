// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { reactive } from 'vue'

// Agents whose compaction point lemongrass can raise through a documented launch setting. Antigravity has none.
export type CompactionAgent = 'claude' | 'codex'

const PREF_KEY = 'lemongrass.managedCompaction'

function load(): Record<CompactionAgent, boolean> {
  const saved: Partial<Record<CompactionAgent, boolean>> = {}
  try {
    Object.assign(saved, JSON.parse(localStorage.getItem(PREF_KEY) ?? '{}'))
  } catch {
    // ignore
  }
  // On unless the human turned it off: a session that keeps its whole context is the better default.
  return { claude: saved.claude !== false, codex: saved.codex !== false }
}

export const compactionSettings = reactive(load())

export function setManagedCompaction(agent: CompactionAgent, on: boolean): void {
  compactionSettings[agent] = on
  try {
    localStorage.setItem(PREF_KEY, JSON.stringify(compactionSettings))
  } catch {
    // ignore
  }
}

// What a tab is launched with. The setting applies to tabs started after it changes.
export function managedCompactionFor(command: string): boolean {
  return command === 'claude' || command === 'codex' ? compactionSettings[command] : false
}

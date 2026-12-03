// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { reactive } from 'vue'
import type { ContextLevel } from './contextLevels'

const RANK: Record<ContextLevel, number> = { normal: 0, warn: 1, danger: 2 }

// The highest level whose balloon the human dismissed, per tab, kept while the app runs and shared by
// every pane showing the tab. A tab seen back at normal forgets it, so a session that grows again after
// a compaction or a new conversation is warned again.
const dismissed = reactive(new Map<string, ContextLevel>())

export function balloonDue(tabId: string, level: ContextLevel): boolean {
  return RANK[level] > RANK[dismissed.get(tabId) ?? 'normal']
}

export function dismissBalloon(tabId: string, level: ContextLevel): void {
  if (level === 'normal') dismissed.delete(tabId)
  else dismissed.set(tabId, level)
}

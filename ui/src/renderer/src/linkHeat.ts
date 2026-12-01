// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import {
  DEFAULT_CACHE_TTL_S,
  cacheLeftMs,
  hasCacheLifetime,
  idleSince,
  isColdAndLarge,
  largeIdleTokens
} from '../../preload/cacheState'
import type { ContextUsage } from '../../preload/types'

// How a tab reads in the link dialog, from the cold cache state lemongrass already reads: still cheap to pick up,
// idle, or idle over a large context that would cost its whole size to resume. A tab with no record is unknown.
export type LinkHeat = 'warm' | 'idle' | 'large' | 'unknown'

export function linkHeat(context: ContextUsage | undefined, nowMs: number): LinkHeat {
  if (!context) return 'unknown'
  if (hasCacheLifetime(context)) {
    if (cacheLeftMs(context, nowMs) > 0) return 'warm'
    return isColdAndLarge(context, nowMs) ? 'large' : 'idle'
  }
  // Codex and Antigravity expose no lifetime, so idle time stands in for it at Claude Code's default.
  const since = idleSince(context)
  if (since === null || nowMs - since * 1000 < DEFAULT_CACHE_TTL_S * 1000) return 'warm'
  return largeIdleTokens(context) !== null ? 'large' : 'idle'
}

// Idle time for the card's detail line, counted the way the reminders count it.
export function idleMs(context: ContextUsage | undefined, nowMs: number): number | null {
  const since = context ? idleSince(context) : null
  return since === null ? null : Math.max(0, nowMs - since * 1000)
}

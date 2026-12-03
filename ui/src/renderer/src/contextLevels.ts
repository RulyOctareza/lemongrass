// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// Kept free of imports so node's test runner can load it.

export type ContextLevel = 'normal' | 'warn' | 'danger'

interface ContextFigures {
  used_tokens: number
  window_tokens: number
  compact_at?: number
}

// With a compaction point, the meter warns as the session nears it, so the human can wrap up before the vendor's
// summary replaces the conversation.
const NEAR_COMPACTION = 85
const AT_COMPACTION = 95

// Without one, lemongrass manages compaction or none applies, and a long session is the risk: a model makes more
// mistakes in a large context.
const LONG_SESSION = 50
const VERY_LONG_SESSION = 60

export function contextLevel(ctx: ContextFigures): ContextLevel {
  if (ctx.compact_at && ctx.compact_at > 0) {
    const percent = (ctx.used_tokens / ctx.compact_at) * 100
    if (percent >= AT_COMPACTION) return 'danger'
    if (percent >= NEAR_COMPACTION) return 'warn'
    return 'normal'
  }
  const percent = ctx.window_tokens > 0 ? (ctx.used_tokens / ctx.window_tokens) * 100 : 0
  if (percent >= VERY_LONG_SESSION) return 'danger'
  if (percent >= LONG_SESSION) return 'warn'
  return 'normal'
}

const VENDOR_NAMES: Record<string, string> = {
  claude: 'Claude Code',
  codex: 'Codex',
  agy: 'Antigravity'
}

// The advice shown with a warn or danger level, null while the session is short.
export function contextHeadsUp(ctx: ContextFigures, command: string): string | null {
  if (contextLevel(ctx) === 'normal') return null
  if (ctx.compact_at && ctx.compact_at > 0) {
    const vendor = VENDOR_NAMES[command] ?? 'The agent'
    return `Auto compaction is near. At about ${Math.round(ctx.compact_at / 1000)}k tokens ${vendor} summarizes this session and drops what the summary leaves out. Wrap up now to keep what matters.`
  }
  return 'This session is getting long. A model makes more mistakes in a large context, so it may be time to wrap up.'
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

export function isMermaidPath(path: string): boolean {
  return /\.(mmd|mermaid)$/i.test(path)
}

// A standalone diagram file renders through the markdown reader as one fenced block. The fence is
// longer than any backtick run in the source, so the source cannot close it early.
export function mermaidFileMarkdown(source: string): string {
  const longest = Math.max(2, ...Array.from(source.matchAll(/`+/g), (run) => run[0].length))
  const fence = '`'.repeat(longest + 1)
  return `${fence}mermaid\n${source.replace(/\n$/, '')}\n${fence}\n`
}

// The one line shown under a block that failed: Mermaid's message without the parser dump that
// follows it, which repeats the source the block already shows.
export function mermaidErrorLine(error: unknown): string {
  const message = error instanceof Error ? error.message : String(error ?? '')
  const first = message.split('\n').find((line) => line.trim()) ?? ''
  return first.trim() || 'This diagram could not be drawn.'
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// Inherited by the statusline and hook processes of a tab whose compaction lemongrass raised to the top of the
// window; lgrassd then records no compaction point for it (agentusage.CompactionEnv).
export const COMPACTION_ENV = 'LGRASS_COMPACTION'
export const COMPACTION_MANAGED = 'managed'

// --autocompact is session-only and writes nothing to the user's settings. CLAUDE_CODE_AUTO_COMPACT_WINDOW outranks
// it, so a tab launched with that variable keeps the user's window and is not marked managed.
export function claudeCompactionLaunch(
  command: string,
  managed: boolean,
  env: NodeJS.ProcessEnv
): { args: string[]; env: Record<string, string> } {
  if (command !== 'claude' || !managed || env.CLAUDE_CODE_AUTO_COMPACT_WINDOW)
    return { args: [], env: {} }
  return { args: ['--autocompact', '1M'], env: { [COMPACTION_ENV]: COMPACTION_MANAGED } }
}

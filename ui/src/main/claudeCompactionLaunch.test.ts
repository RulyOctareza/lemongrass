// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// @ts-ignore
import assert from 'node:assert/strict'
import { test } from 'node:test'
// @ts-ignore
import { claudeCompactionLaunch } from './claudeCompactionLaunch.ts'

test('a managed Claude tab raises its compaction window and is marked managed', () => {
  assert.deepEqual(claudeCompactionLaunch('claude', true, {}), {
    args: ['--autocompact', '1M'],
    env: { LGRASS_COMPACTION: 'managed' }
  })
})

test('a Claude tab with the toggle off launches unchanged', () => {
  assert.deepEqual(claudeCompactionLaunch('claude', false, {}), { args: [], env: {} })
})

test("the user's compaction window variable outranks the flag, so the tab is left alone", () => {
  assert.deepEqual(
    claudeCompactionLaunch('claude', true, { CLAUDE_CODE_AUTO_COMPACT_WINDOW: '500k' }),
    { args: [], env: {} }
  )
})

test('other agents get nothing from the Claude launch', () => {
  assert.deepEqual(claudeCompactionLaunch('codex', true, {}), { args: [], env: {} })
  assert.deepEqual(claudeCompactionLaunch('agy', true, {}), { args: [], env: {} })
})

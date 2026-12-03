// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// @ts-ignore
import assert from 'node:assert/strict'
import { test } from 'node:test'
// @ts-ignore
import { contextHeadsUp, contextLevel } from './contextLevels.ts'

const window = 1_000_000

test('without a compaction point the meter is orange from 50% and red from 60%', () => {
  assert.equal(contextLevel({ used_tokens: 490_000, window_tokens: window }), 'normal')
  assert.equal(contextLevel({ used_tokens: 500_000, window_tokens: window }), 'warn')
  assert.equal(contextLevel({ used_tokens: 600_000, window_tokens: window }), 'danger')
})

test('with a compaction point the meter is orange from 75% of it and red from 85%', () => {
  const agy = { window_tokens: 1_048_576, compact_at: 512_000 }
  assert.equal(contextLevel({ ...agy, used_tokens: 380_000 }), 'normal')
  assert.equal(contextLevel({ ...agy, used_tokens: 384_000 }), 'warn')
  assert.equal(contextLevel({ ...agy, used_tokens: 435_200 }), 'danger')
})

test('a default Claude tab warns before its compaction at about 367K', () => {
  assert.equal(
    contextLevel({ used_tokens: 280_000, window_tokens: window, compact_at: 367_000 }),
    'warn'
  )
})

test('the heads-up speaks of the long session or of the coming compaction', () => {
  assert.equal(contextHeadsUp({ used_tokens: 100_000, window_tokens: window }, 'claude'), null)
  assert.match(
    contextHeadsUp({ used_tokens: 550_000, window_tokens: window }, 'claude') ?? '',
    /^This session is getting long\./
  )
  assert.equal(
    contextHeadsUp({ used_tokens: 450_000, window_tokens: 1_048_576, compact_at: 512_000 }, 'agy'),
    'Auto compaction is near. At about 512k tokens Antigravity summarizes this session and drops what the summary leaves out. Wrap up now to keep what matters.'
  )
})

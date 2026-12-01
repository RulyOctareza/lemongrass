// SPDX-License-Identifier: Apache-2.0
// Copyright (C) 2026 The Sankasten Authors

import { afterEach, beforeEach, mock, test } from 'node:test'
import assert from 'node:assert/strict'
import { TIP_DELAY_MS, TIP_WARM_MS, createTipController } from './tooltip.ts'

let seen: (string | null)[]

beforeEach(() => {
  seen = []
  mock.timers.enable({ apis: ['setTimeout'] })
})

afterEach(() => mock.timers.reset())

const make = () => createTipController<string>((a) => seen.push(a))

test('a first tip shows only after the delay', () => {
  const tips = make()
  tips.enter('a')
  mock.timers.tick(TIP_DELAY_MS - 1)
  assert.deepEqual(seen, [])
  mock.timers.tick(1)
  assert.deepEqual(seen, ['a'])
})

test('passing over an anchor without stopping shows nothing', () => {
  const tips = make()
  tips.enter('a')
  mock.timers.tick(TIP_DELAY_MS / 2)
  tips.enter(null)
  mock.timers.tick(TIP_DELAY_MS)
  assert.deepEqual(seen, [])
})

test('moving to the next anchor switches at once, also through a gap within the warm window', () => {
  const tips = make()
  tips.enter('a')
  mock.timers.tick(TIP_DELAY_MS)
  tips.enter('b')
  tips.enter(null)
  mock.timers.tick(TIP_WARM_MS - 1)
  tips.enter('c')
  assert.deepEqual(seen, ['a', 'b', null, 'c'])
})

test('after the warm window the delay applies again', () => {
  const tips = make()
  tips.enter('a')
  mock.timers.tick(TIP_DELAY_MS)
  tips.leave()
  mock.timers.tick(TIP_WARM_MS)
  tips.enter('b')
  assert.deepEqual(seen, ['a', null])
  mock.timers.tick(TIP_DELAY_MS)
  assert.deepEqual(seen, ['a', null, 'b'])
})

test('entering the shown anchor again changes nothing', () => {
  const tips = make()
  tips.enter('a')
  mock.timers.tick(TIP_DELAY_MS)
  tips.enter('a')
  assert.deepEqual(seen, ['a'])
  assert.equal(tips.shown(), 'a')
})

test('a dismissed anchor stays quiet until another one is reached, without the warm window', () => {
  const tips = make()
  tips.enter('a')
  mock.timers.tick(TIP_DELAY_MS)
  tips.dismiss()
  tips.enter('a')
  mock.timers.tick(TIP_DELAY_MS)
  assert.deepEqual(seen, ['a', null])
  tips.enter('b')
  assert.deepEqual(seen, ['a', null])
  mock.timers.tick(TIP_DELAY_MS)
  assert.deepEqual(seen, ['a', null, 'b'])
})

test('dismissing during the delay holds the pending anchor back', () => {
  const tips = make()
  tips.enter('a')
  tips.dismiss()
  mock.timers.tick(TIP_DELAY_MS)
  tips.enter('a')
  mock.timers.tick(TIP_DELAY_MS)
  assert.deepEqual(seen, [])
  tips.enter(null)
  tips.enter('a')
  mock.timers.tick(TIP_DELAY_MS)
  assert.deepEqual(seen, ['a'])
})

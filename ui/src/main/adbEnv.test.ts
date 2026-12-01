// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { test } from 'node:test'
import assert from 'node:assert/strict'
import { adbEnv } from './adbEnv.ts'

test('adbEnv turns adb mDNS off without touching the base', () => {
  const base = { PATH: '/usr/bin' }
  assert.deepEqual(adbEnv(base), { PATH: '/usr/bin', ADB_MDNS: '0' })
  assert.deepEqual(base, { PATH: '/usr/bin' })
})

test('adbEnv keeps an ADB_MDNS the user set', () => {
  assert.deepEqual(adbEnv({ ADB_MDNS: '1' }), { ADB_MDNS: '1' })
})

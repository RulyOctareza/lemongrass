// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { test } from 'node:test'
import assert from 'node:assert/strict'
import { TERMINAL_PROTOCOLS, WINDOW_OPEN_PROTOCOLS, externalUrl } from './externalUrl.ts'

test('web URLs pass, normalized', () => {
  assert.equal(externalUrl('https://example.com', TERMINAL_PROTOCOLS), 'https://example.com/')
  assert.equal(
    externalUrl(' http://localhost:3000/a?b=1 ', TERMINAL_PROTOCOLS),
    'http://localhost:3000/a?b=1'
  )
})

test('mailto passes window.open only', () => {
  assert.equal(externalUrl('mailto:a@b.c', WINDOW_OPEN_PROTOCOLS), 'mailto:a@b.c')
  assert.equal(externalUrl('mailto:a@b.c', TERMINAL_PROTOCOLS), null)
})

test('other schemes and garbage are refused', () => {
  for (const raw of [
    'file:///etc/passwd',
    'javascript:alert(1)',
    'vscode://x',
    'localhost:3000',
    'not a url',
    ''
  ]) {
    assert.equal(externalUrl(raw, TERMINAL_PROTOCOLS), null, raw)
    assert.equal(externalUrl(raw, WINDOW_OPEN_PROTOCOLS), null, raw)
  }
})

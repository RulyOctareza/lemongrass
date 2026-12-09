// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { test } from 'node:test'
import assert from 'node:assert/strict'
import { chmodSync, existsSync, mkdirSync, mkdtempSync, writeFileSync } from 'fs'
import { tmpdir } from 'os'
import { join } from 'path'
import { removeUpdateDir, tryRemoveUpdateDir } from './updateRemove.ts'

// Plain Node has no asar support, so these pin the removal and the flag handling. The ENOTDIR itself
// only reproduces under Electron.

test('removes a version folder that holds a staged app bundle', () => {
  const root = mkdtempSync(join(tmpdir(), 'lg-update-'))
  const resources = join(root, '0.6.2', 'app', 'Lemongrass.app', 'Contents', 'Resources')
  mkdirSync(resources, { recursive: true })
  writeFileSync(join(resources, 'app.asar'), 'archive')
  removeUpdateDir(join(root, '0.6.2'))
  assert.equal(existsSync(join(root, '0.6.2')), false)
  removeUpdateDir(root)
})

test('ignores a folder that does not exist', () => {
  assert.doesNotThrow(() => removeUpdateDir(join(tmpdir(), 'lg-update-missing', 'nothing')))
})

test('restores noAsar after the remove', () => {
  process.noAsar = false
  removeUpdateDir(join(tmpdir(), 'lg-update-missing', 'nothing'))
  assert.equal(process.noAsar, false)
})

test('tryRemoveUpdateDir returns a failed removal instead of throwing', (t) => {
  if (process.getuid?.() === 0) return t.skip('root ignores folder permissions')
  const root = mkdtempSync(join(tmpdir(), 'lg-update-'))
  mkdirSync(join(root, '0.7.6', 'app'), { recursive: true })
  chmodSync(join(root, '0.7.6'), 0o500)
  try {
    const failure = tryRemoveUpdateDir(join(root, '0.7.6'))
    assert.ok(failure instanceof Error)
    assert.equal(existsSync(join(root, '0.7.6', 'app')), true)
  } finally {
    chmodSync(join(root, '0.7.6'), 0o700)
    removeUpdateDir(root)
  }
})

test('tryRemoveUpdateDir returns null once the folder is gone', () => {
  const root = mkdtempSync(join(tmpdir(), 'lg-update-'))
  mkdirSync(join(root, '0.7.6', 'app'), { recursive: true })
  assert.equal(tryRemoveUpdateDir(join(root, '0.7.6')), null)
  assert.equal(existsSync(join(root, '0.7.6')), false)
  removeUpdateDir(root)
})

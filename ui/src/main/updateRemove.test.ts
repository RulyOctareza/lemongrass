// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { test } from 'node:test'
import assert from 'node:assert/strict'
import { existsSync, mkdirSync, mkdtempSync, writeFileSync } from 'fs'
import { tmpdir } from 'os'
import { join } from 'path'
import { removeUpdateDir } from './updateRemove.ts'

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

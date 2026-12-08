// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  applyMark,
  parseMark,
  projectAt,
  setShellPlaceAccess,
  shellFolders,
  shellRunning,
  togglePin
} from './shellMarks.ts'

const tabs: Record<string, { cwd?: string; pin?: string }> = {}

setShellPlaceAccess({
  pin: (tabId) => tabs[tabId]?.pin,
  cwd: (tabId) => tabs[tabId]?.cwd,
  setCwd: (tabId, cwd) => {
    tabs[tabId].cwd = cwd
  },
  setPin: (tabId, pin) => {
    tabs[tabId].pin = pin
  }
})

function fresh(id: string, tab: { cwd?: string; pin?: string } = {}): string {
  tabs[id] = { ...tab }
  delete shellRunning[id]
  delete shellFolders[id]
  return id
}

test('parseMark reads both kinds and keeps semicolons in the value', () => {
  assert.deepEqual(parseMark('prompt;/home/me/a;b'), { kind: 'prompt', folder: '/home/me/a;b' })
  assert.deepEqual(parseMark('start; echo "a;b" '), { kind: 'start', command: 'echo "a;b"' })
  assert.equal(parseMark('other;x'), undefined)
  assert.equal(parseMark('prompt'), undefined)
})

test('the folder follows each prompt onto the tab', () => {
  const id = fresh('folder', { cwd: '/p/anchor' })
  applyMark(id, { kind: 'prompt', folder: '/p/sibling/src' })
  assert.equal(tabs[id].cwd, '/p/sibling/src')
  assert.equal(shellFolders[id], '/p/sibling/src')
  applyMark(id, { kind: 'prompt', folder: '' })
  assert.equal(tabs[id].cwd, '/p/sibling/src')
})

test('a safe command pins itself and its end drops the pin', () => {
  const id = fresh('safe')
  applyMark(id, { kind: 'start', command: 'htop' })
  assert.equal(tabs[id].pin, 'htop')
  applyMark(id, { kind: 'prompt', folder: '/p' })
  assert.equal(tabs[id].pin, undefined)
  assert.equal(id in shellRunning, false)
})

test('another command shows unpinned until clicked, and the click toggles', () => {
  const id = fresh('click')
  applyMark(id, { kind: 'start', command: 'npm run dev' })
  assert.equal(tabs[id].pin, undefined)
  assert.equal(shellRunning[id], 'npm run dev')
  togglePin(id)
  assert.equal(tabs[id].pin, 'npm run dev')
  togglePin(id)
  assert.equal(tabs[id].pin, undefined)
})

test('a command the shell could not name cannot be pinned', () => {
  const id = fresh('unknown')
  applyMark(id, { kind: 'start', command: '' })
  togglePin(id)
  assert.equal(tabs[id].pin, undefined)
})

test('a restored pin survives the first prompt and its own start', () => {
  const id = fresh('restored', { pin: 'npm run dev' })
  applyMark(id, { kind: 'prompt', folder: '/p' })
  assert.equal(tabs[id].pin, 'npm run dev')
  applyMark(id, { kind: 'start', command: 'npm run dev' })
  assert.equal(tabs[id].pin, 'npm run dev')
})

test('a different command replaces a restored pin', () => {
  const id = fresh('replaced', { pin: 'npm run dev' })
  applyMark(id, { kind: 'start', command: 'ls' })
  assert.equal(tabs[id].pin, undefined)
})

test('projectAt picks the deepest root and nothing outside every root', () => {
  const projects = [
    { id: 'outer', path: '/p/outer' },
    { id: 'inner', path: '/p/outer/inner' },
    { id: 'linked', path: '/real/x', realPath: '/p/link' }
  ]
  assert.equal(projectAt('/p/outer/inner/src', projects, false)?.id, 'inner')
  assert.equal(projectAt('/p/outer', projects, false)?.id, 'outer')
  assert.equal(projectAt('/p/outer2', projects, false), undefined)
  assert.equal(projectAt('/p/link/a', projects, false)?.id, 'linked')
  assert.equal(projectAt('/tmp', projects, false), undefined)
  assert.equal(projectAt('c:\\Work\\App\\src', [{ id: 'w', path: 'C:\\work\\app' }], true)?.id, 'w')
})

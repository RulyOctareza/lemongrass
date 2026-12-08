// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { after, test } from 'node:test'
import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, realpathSync, rmSync, symlinkSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { listBiblioMedia } from './biblioMedia.ts'

const root = realpathSync(mkdtempSync(join(tmpdir(), 'lg-biblio-media-')))
const outside = realpathSync(mkdtempSync(join(tmpdir(), 'lg-biblio-outside-')))
after(() => {
  rmSync(root, { recursive: true, force: true })
  rmSync(outside, { recursive: true, force: true })
})

const ANY_FILE_TIERS = new Set(['scratchpad', 'toolbox'])

test('lists images and videos in scratchpad including hidden images folders', () => {
  const dir = join(root, 'scratchpad', 'task-a', 'images')
  mkdirSync(dir, { recursive: true })
  writeFileSync(join(dir, 'shot10.png'), 'x')
  writeFileSync(join(dir, 'shot2.jpg'), 'x')
  writeFileSync(join(dir, 'clip.mp4'), 'x')
  writeFileSync(join(dir, 'notes.md'), 'x')
  writeFileSync(join(dir, 'icon.svg'), '<svg/>')

  const items = listBiblioMedia(root, 'scratchpad/task-a/images', ANY_FILE_TIERS)
  assert.ok(items)
  assert.deepEqual(
    items.map((item) => ({ name: item.name, path: item.path, kind: item.kind })),
    [
      { name: 'clip.mp4', path: 'scratchpad/task-a/images/clip.mp4', kind: 'video' },
      { name: 'shot2.jpg', path: 'scratchpad/task-a/images/shot2.jpg', kind: 'image' },
      { name: 'shot10.png', path: 'scratchpad/task-a/images/shot10.png', kind: 'image' }
    ]
  )
  assert.ok(items.every((item) => item.modifiedMs > 0))
})

test('lists images but skips videos outside scratchpad and toolbox', () => {
  const booksDir = join(root, 'books', 'guide')
  mkdirSync(booksDir, { recursive: true })
  writeFileSync(join(booksDir, 'diagram.webp'), 'x')
  writeFileSync(join(booksDir, 'demo.webm'), 'x')

  const items = listBiblioMedia(root, 'books/guide', ANY_FILE_TIERS)
  assert.deepEqual(
    items?.map((item) => ({ name: item.name, kind: item.kind })),
    [{ name: 'diagram.webp', kind: 'image' }]
  )
})

test('rejects paths outside biblio, threads, and escaped symlinks', () => {
  const threadsDir = join(root, 'threads')
  mkdirSync(threadsDir, { recursive: true })
  writeFileSync(join(threadsDir, 'a.png'), 'x')
  writeFileSync(join(outside, 'secret.png'), 'x')
  const taskDir = join(root, 'scratchpad', 'task-b')
  mkdirSync(taskDir, { recursive: true })
  symlinkSync(join(outside, 'secret.png'), join(taskDir, 'escape.png'))
  writeFileSync(join(taskDir, 'ok.gif'), 'x')

  assert.equal(listBiblioMedia(root, '../', ANY_FILE_TIERS), null)
  assert.equal(listBiblioMedia(root, '/etc', ANY_FILE_TIERS), null)
  assert.equal(listBiblioMedia(root, 'threads', ANY_FILE_TIERS), null)
  assert.deepEqual(
    listBiblioMedia(root, 'scratchpad/task-b', ANY_FILE_TIERS)?.map((item) => item.name),
    ['ok.gif']
  )
})

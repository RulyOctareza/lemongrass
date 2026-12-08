// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  canOpenBiblioMedia,
  isMediaPath,
  mediaDirOf,
  mediaKindOf,
  mediaUrlFor,
  newestGalleryTab,
  nextGallerySeq,
  resolveAfterRefresh,
  retargetGalleryTab,
  stepMediaIndex,
  type GalleryTabLike
} from './galleryRouting.ts'

function gallery(id: string, createdSeq: number, path = 'a/1.png'): GalleryTabLike {
  return { id, kind: 'gallery', root: 'project', dir: mediaDirOf(path), path, createdSeq }
}

test('recognizes supported image and video extensions only', () => {
  assert.equal(mediaKindOf('shots/a.PNG'), 'image')
  assert.equal(mediaKindOf('shots/a.jpeg'), 'image')
  assert.equal(mediaKindOf('shots/a.webp'), 'image')
  assert.equal(mediaKindOf('shots/a.gif'), 'image')
  assert.equal(mediaKindOf('clips/demo.mp4'), 'video')
  assert.equal(mediaKindOf('clips/demo.WEBM'), 'video')
  assert.equal(mediaKindOf('icons/logo.svg'), null)
  assert.equal(mediaKindOf('clips/demo.mov'), null)
  assert.equal(isMediaPath('docs/readme.md'), false)
  assert.equal(isMediaPath('shots/a.jpg'), true)
})

test('canOpenBiblioMedia allows images across tiers and videos only in scratchpad or toolbox', () => {
  assert.equal(canOpenBiblioMedia('books/guide/diagram.png'), true)
  assert.equal(canOpenBiblioMedia('books/guide/demo.mp4'), false)
  assert.equal(canOpenBiblioMedia('scratchpad/task/images/shot.png'), true)
  assert.equal(canOpenBiblioMedia('scratchpad/task/demo.mp4'), true)
  assert.equal(canOpenBiblioMedia('toolbox/tool/demo.webm'), true)
  assert.equal(canOpenBiblioMedia('threads/msg/a.png'), false)
  assert.equal(canOpenBiblioMedia('scratchpad/task/prd.md'), false)
})

test('newestGalleryTab routes to newest copy and falls back on close', () => {
  const first = gallery('g1', 1, 'dir1/a.png')
  assert.equal(newestGalleryTab([first])?.id, 'g1')
  assert.equal(nextGallerySeq([first]), 2)

  // Duplicating creates g2 with createdSeq 2; sidebar clicks now go to g2.
  const second = gallery('g2', nextGallerySeq([first]), 'dir1/a.png')
  assert.equal(newestGalleryTab([first, second])?.id, 'g2')

  // Duplicating again creates g3; closing g3 falls back to g2, closing g2 falls back to g1.
  const third = gallery('g3', nextGallerySeq([first, second]), 'dir2/b.png')
  assert.equal(newestGalleryTab([first, second, third])?.id, 'g3')
  assert.equal(newestGalleryTab([first, second])?.id, 'g2')
  assert.equal(newestGalleryTab([first])?.id, 'g1')
  assert.equal(newestGalleryTab([]), null)
})

test('stepMediaIndex wraps cleanly in both directions', () => {
  assert.equal(stepMediaIndex(0, 0, 1), -1)
  assert.equal(stepMediaIndex(3, 0, 1), 1)
  assert.equal(stepMediaIndex(3, 2, 1), 0)
  assert.equal(stepMediaIndex(3, 0, -1), 2)
  assert.equal(stepMediaIndex(3, -1, 1), 0)
  assert.equal(stepMediaIndex(3, -1, -1), 2)
})

test('resolveAfterRefresh keeps current path or steps to neighbor', () => {
  const items = [{ path: 'd/1.png' }, { path: 'd/2.png' }, { path: 'd/3.png' }]
  assert.equal(resolveAfterRefresh(items, 'd/2.png', 1), 'd/2.png')
  assert.equal(
    resolveAfterRefresh([{ path: 'd/1.png' }, { path: 'd/3.png' }], 'd/2.png', 1),
    'd/3.png'
  )
  assert.equal(resolveAfterRefresh([{ path: 'd/1.png' }], 'd/3.png', 2), 'd/1.png')
  assert.equal(resolveAfterRefresh([], 'd/1.png', 0), null)
})

test('mediaUrlFor picks the right scheme per root and kind', () => {
  const imgBiblio = new URL(mediaUrlFor('/p', 'biblio', 'scratchpad/t/a.png', 'image', 42))
  assert.equal(imgBiblio.protocol, 'biblio-image:')
  assert.equal(imgBiblio.searchParams.get('f'), 'scratchpad/t/a.png')
  assert.equal(imgBiblio.searchParams.get('v'), '42')

  const vidBiblio = new URL(mediaUrlFor('/p', 'biblio', 'scratchpad/t/a.mp4', 'video', 7))
  assert.equal(vidBiblio.protocol, 'biblio-media:')

  const projVid = new URL(mediaUrlFor('/p', 'project', 'assets/a.webm', 'video', 9))
  assert.equal(projVid.protocol, 'project-file:')
})

test('retargetGalleryTab updates file and directory renames for matching root only', () => {
  const tab = gallery('g1', 1, 'shots/before/a.png')
  assert.deepEqual(retargetGalleryTab(tab, 'project', 'shots/before/a.png', 'shots/before/b.png'), {
    dir: 'shots/before',
    path: 'shots/before/b.png'
  })
  assert.deepEqual(retargetGalleryTab(tab, 'project', 'shots/before', 'shots/after'), {
    dir: 'shots/after',
    path: 'shots/after/a.png'
  })
  assert.equal(retargetGalleryTab(tab, 'biblio', 'shots/before', 'shots/after'), null)
  assert.equal(retargetGalleryTab(tab, 'project', 'other', 'moved'), null)
})

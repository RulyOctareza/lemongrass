// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { test } from 'node:test'
import assert from 'node:assert/strict'
import { fileUriPath, filePathsIn as matchPaths, relativeTo } from './terminalPath.ts'
import { urlSpans } from './terminalUrl.ts'

function filePathsIn(line: string): ReturnType<typeof matchPaths> {
  return matchPaths(line, urlSpans(line))
}

function paths(line: string): string[] {
  return filePathsIn(line).map((m) => m.text)
}

test('relative, biblio and absolute paths are found', () => {
  assert.deepEqual(paths('see `ui/src/main/index.ts` and biblio/scratchpad/t/prd.md.'), [
    'ui/src/main/index.ts',
    'biblio/scratchpad/t/prd.md'
  ])
  assert.deepEqual(paths('(/mnt/data/p/a.go)'), ['/mnt/data/p/a.go'])
  const [abs] = filePathsIn('/mnt/data/p/a.go')
  assert.equal(abs.absolute, true)
  const [win] = filePathsIn('at C:\\Users\\me\\p\\x.ts:4')
  assert.deepEqual([win.path, win.absolute, win.line], ['C:/Users/me/p/x.ts', true, 4])
  const [dot] = filePathsIn('./src/a.ts')
  assert.deepEqual([dot.path, dot.absolute], ['src/a.ts', false])
})

test('positions are read and kept in the link text', () => {
  const [m] = filePathsIn('ui/src/renderer/src/shellRegistry.ts:198:7, then')
  assert.deepEqual(
    [m.text, m.path, m.line, m.col],
    ['ui/src/renderer/src/shellRegistry.ts:198:7', 'ui/src/renderer/src/shellRegistry.ts', 198, 7]
  )
  assert.equal(filePathsIn('src/a.ts')[0].line, undefined)
})

test('bare names, URLs and dev server hosts are not paths', () => {
  assert.deepEqual(paths('edit index.ts and tabTitles.ts'), [])
  assert.deepEqual(paths('open https://example.com/a/b.html now'), [])
  assert.deepEqual(paths('Local: localhost:5173/api/v1'), [])
  assert.deepEqual(paths('https://x.io/docs and src/a.ts'), ['src/a.ts'])
})

test('absolute paths map into a project root', () => {
  assert.equal(relativeTo('/mnt/p', '/mnt/p/src/a.ts', false), 'src/a.ts')
  assert.equal(relativeTo('/mnt/p/', '/mnt/p/src/a.ts', false), 'src/a.ts')
  assert.equal(relativeTo('/mnt/p', '/mnt/px/a.ts', false), null)
  assert.equal(relativeTo('/mnt/p', '/mnt/p', false), null)
  assert.equal(relativeTo('C:\\Proj', 'c:/proj/a.ts', true), 'a.ts')
  assert.equal(relativeTo('C:\\Proj', 'c:/proj/a.ts', false), null)
})

test('file URIs give their local path', () => {
  assert.equal(fileUriPath('file:///mnt/p/a%20b.ts'), '/mnt/p/a b.ts')
  assert.equal(fileUriPath('file:///C:/p/a.ts'), 'C:/p/a.ts')
  assert.equal(fileUriPath('https://a.b/c'), null)
})

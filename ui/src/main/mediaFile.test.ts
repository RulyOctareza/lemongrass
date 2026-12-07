// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { after, test } from 'node:test'
import assert from 'node:assert/strict'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { mediaResponse, parseRange } from './mediaFile.ts'

const dir = mkdtempSync(join(tmpdir(), 'lg-media-'))
after(() => rmSync(dir, { recursive: true, force: true }))

test('parseRange reads one byte range', () => {
  assert.equal(parseRange(null, 100), null)
  assert.equal(parseRange('', 100), null)
  assert.deepEqual(parseRange('bytes=0-', 100), { start: 0, end: 99 })
  assert.deepEqual(parseRange('bytes=10-19', 100), { start: 10, end: 19 })
  assert.deepEqual(parseRange('bytes=90-500', 100), { start: 90, end: 99 })
  assert.deepEqual(parseRange('bytes=-30', 100), { start: 70, end: 99 })
  assert.deepEqual(parseRange('bytes=-500', 100), { start: 0, end: 99 })
  assert.deepEqual(parseRange('BYTES = 5 - 6', 100), { start: 5, end: 6 })
})

test('parseRange ignores what it does not understand', () => {
  assert.equal(parseRange('bytes=0-1,5-6', 100), null)
  assert.equal(parseRange('items=0-1', 100), null)
  assert.equal(parseRange('bytes=-', 100), null)
  assert.equal(parseRange('bytes=9-3', 100), null)
  assert.equal(parseRange('bytes=a-b', 100), null)
})

test('parseRange flags a range past the end', () => {
  assert.equal(parseRange('bytes=100-', 100), 'unsatisfiable')
  assert.equal(parseRange('bytes=150-200', 100), 'unsatisfiable')
  assert.equal(parseRange('bytes=-0', 100), 'unsatisfiable')
  assert.equal(parseRange('bytes=0-', 0), 'unsatisfiable')
})

const bytes = Buffer.from(Array.from({ length: 256 }, (_, i) => i))
const clip = join(dir, 'clip.mp4')
writeFileSync(clip, bytes)

test('mediaResponse serves the whole file without a range', async () => {
  const response = await mediaResponse(clip, 'video/mp4', null)
  assert.equal(response.status, 200)
  assert.equal(response.headers.get('accept-ranges'), 'bytes')
  assert.equal(response.headers.get('content-type'), 'video/mp4')
  assert.equal(response.headers.get('content-length'), '256')
  assert.equal(response.headers.get('content-range'), null)
  assert.deepEqual(Buffer.from(await response.arrayBuffer()), bytes)
})

test('mediaResponse serves a partial range', async () => {
  const response = await mediaResponse(clip, 'video/mp4', 'bytes=16-31')
  assert.equal(response.status, 206)
  assert.equal(response.headers.get('content-range'), 'bytes 16-31/256')
  assert.equal(response.headers.get('content-length'), '16')
  assert.deepEqual(Buffer.from(await response.arrayBuffer()), bytes.subarray(16, 32))

  const tail = await mediaResponse(clip, 'video/mp4', 'bytes=-4')
  assert.equal(tail.status, 206)
  assert.equal(tail.headers.get('content-range'), 'bytes 252-255/256')
  assert.deepEqual(Buffer.from(await tail.arrayBuffer()), bytes.subarray(252))
})

test('mediaResponse answers 416 for a range past the end', async () => {
  const response = await mediaResponse(clip, 'video/mp4', 'bytes=300-')
  assert.equal(response.status, 416)
  assert.equal(response.headers.get('content-range'), 'bytes */256')
})

test('mediaResponse serves an empty file', async () => {
  const empty = join(dir, 'empty.webm')
  writeFileSync(empty, '')
  const response = await mediaResponse(empty, 'video/webm', null)
  assert.equal(response.status, 200)
  assert.equal(response.headers.get('content-length'), '0')
  assert.equal((await response.arrayBuffer()).byteLength, 0)
})

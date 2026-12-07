// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import assert from 'node:assert/strict'
import { mkdtempSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import {
  Recorder,
  checkRecordTarget,
  ffmpegArgs,
  pickEncoder,
  summaryText,
  type Encoder,
  type FrameSource
} from './record.ts'

interface FakeEncoder extends Encoder {
  written: string[]
  aborted: boolean
  finished: boolean
}

function fakeEncoder(fail = ''): FakeEncoder {
  const enc: FakeEncoder = {
    written: [],
    aborted: false,
    finished: false,
    write: async (frame) => void enc.written.push(frame.toString()),
    finish: async () => {
      if (fail) throw new Error(fail)
      enc.finished = true
    },
    abort: () => void (enc.aborted = true)
  }
  return enc
}

// A clock that only moves when the recorder sleeps, so each tick is one frame interval.
function clock(): { now: () => number; sleep: (ms: number) => Promise<void> } {
  let t = 0
  return {
    now: () => t,
    sleep: async (ms) => {
      t += ms
      await new Promise((resolve) => setImmediate(resolve))
    }
  }
}

// Answers the password check from a script, one answer per call, then false.
function scripted(answers: boolean[], frames = { n: 0 }): FrameSource {
  return {
    passwordFieldVisible: async () => answers.shift() ?? false,
    frame: async () => Buffer.from(`f${++frames.n}`)
  }
}

async function ticks(n: number): Promise<void> {
  for (let i = 0; i < n * 3; i++) await new Promise((resolve) => setImmediate(resolve))
}

test('frames are written only when the check before and after both say no password field', async () => {
  const enc = fakeEncoder()
  const frames = { n: 0 }
  // tick 1: before true (skip). tick 2: before false, after true (drop f1). tick 3 onward: clean.
  const source = scripted([true, false, true], frames)
  const rec = new Recorder('/x/out.mp4', () => source, enc, { ...clock(), commit: () => 42 })
  await ticks(6)
  const summary = await rec.stop()
  assert.ok(!enc.written.includes('f1'), 'the frame checked after capture as unsafe is dropped')
  assert.ok(enc.written.length >= 1)
  assert.equal(enc.finished, true)
  assert.equal(summary.bytes, 42)
  assert.ok(summary.passwordSeconds > 0)
})

test('a failing password check counts as visible', async () => {
  const enc = fakeEncoder()
  let calls = 0
  const source: FrameSource = {
    passwordFieldVisible: async () => {
      if (calls++ < 2) throw new Error('navigating')
      return false
    },
    frame: async () => Buffer.from('ok')
  }
  const rec = new Recorder('/x/out.mp4', () => source, enc, { ...clock(), commit: () => 1 })
  await ticks(6)
  await rec.stop()
  assert.ok(enc.written.length >= 1)
})

test('no active page records nothing and stop refuses with no frames', async () => {
  const enc = fakeEncoder()
  const rec = new Recorder('/x/out.mp4', () => null, enc, { ...clock(), commit: () => 1 })
  await ticks(4)
  await assert.rejects(rec.stop(), /no frame was recorded/)
  assert.equal(enc.aborted, true)
})

test('a page no Watch tab shows is skipped and reported as hidden', async () => {
  const enc = fakeEncoder()
  let calls = 0
  const page = scripted([])
  const rec = new Recorder('/x/out.mp4', () => (calls++ < 4 ? 'hidden' : page), enc, {
    ...clock(),
    commit: () => 5
  })
  await ticks(10)
  const summary = await rec.stop()
  assert.ok(summary.hiddenSeconds >= 0.5)
  assert.ok(enc.written.length >= 1)
  assert.match(summaryText(summary), /no Watch tab showed the page/)
})

test('a frame that did not paint in time counts as hidden', async () => {
  const enc = fakeEncoder()
  let n = 0
  const source: FrameSource = {
    passwordFieldVisible: async () => false,
    frame: async () => (n++ < 4 ? null : Buffer.from('late'))
  }
  const rec = new Recorder('/x/out.mp4', () => source, enc, { ...clock(), commit: () => 1 })
  await ticks(12)
  const summary = await rec.stop()
  assert.ok(summary.hiddenSeconds >= 0.5)
})

test('stop twice returns the same summary', async () => {
  const enc = fakeEncoder()
  const rec = new Recorder('/x/out.mp4', () => scripted([]), enc, { ...clock(), commit: () => 7 })
  await ticks(3)
  const a = await rec.stop()
  const b = await rec.stop()
  assert.equal(a, b)
  assert.equal(rec.isRunning(), false)
})

test('the cap ends the recording by itself', async () => {
  const enc = fakeEncoder()
  const rec = new Recorder('/x/out.mp4', () => scripted([]), enc, {
    ...clock(),
    maxMs: 500,
    commit: () => 3
  })
  await ticks(20)
  assert.equal(rec.isRunning(), false)
  const summary = await rec.stop()
  assert.equal(summary.capped, true)
  assert.match(summaryText(summary), /cap/)
})

test('an encoder failure is reported', async () => {
  const enc = fakeEncoder('Unknown encoder')
  const rec = new Recorder('/x/out.mp4', () => scripted([]), enc, { ...clock(), commit: () => 1 })
  await ticks(3)
  await assert.rejects(rec.stop(), /ffmpeg failed: Unknown encoder/)
})

test('checkRecordTarget refuses relative, non mp4, missing folder and existing file', () => {
  const dir = mkdtempSync(join(tmpdir(), 'lgrec-'))
  assert.throws(() => checkRecordTarget('', false), /missing --out/)
  assert.throws(() => checkRecordTarget('clip.mp4', false), /not an absolute path/)
  assert.throws(() => checkRecordTarget(join(dir, 'clip.mov'), false), /must end in .mp4/)
  assert.throws(() => checkRecordTarget(join(dir, 'nope', 'clip.mp4'), false), /does not exist/)
  const existing = join(dir, 'clip.mp4')
  writeFileSync(existing, 'x')
  assert.throws(() => checkRecordTarget(existing, false), /already exists/)
  checkRecordTarget(existing, true)
  checkRecordTarget(join(dir, 'new.mp4'), false)
})

test('pickEncoder prefers x264, then openh264, then mpeg4', () => {
  const x264 = ' V....D libx264              libx264 H.264\n V....D libopenh264 OpenH264\n'
  const open = ' V....D libopenh264          OpenH264 H.264\n V.S... mpeg4 MPEG-4\n'
  assert.equal(pickEncoder(x264)[1], 'libx264')
  assert.equal(pickEncoder(open)[1], 'libopenh264')
  assert.equal(pickEncoder('')[1], 'mpeg4')
  assert.equal(pickEncoder(' V....D libx264rgb  rgb\n')[1], 'mpeg4')
})

test('ffmpegArgs writes the partial file from stdin', () => {
  const args = ffmpegArgs(['-c:v', 'mpeg4'], '/x/out.mp4.partial')
  assert.equal(args[args.length - 1], '/x/out.mp4.partial')
  assert.ok(args.includes('image2pipe'))
  assert.ok(args.includes('-'))
})

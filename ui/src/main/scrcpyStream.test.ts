// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// @ts-ignore
import assert from 'node:assert/strict'
import { test } from 'node:test'
// @ts-ignore
import { ScrcpyVideoParser, type ScrcpyVideoMeta, type ScrcpyVideoPacket } from './scrcpyStream.ts'

function header(flags: bigint, size: number): Buffer {
  const out = Buffer.alloc(12)
  out.writeBigUInt64BE(flags, 0)
  out.writeUInt32BE(size, 8)
  return out
}

function preamble(): Buffer {
  const name = Buffer.alloc(64)
  name.write('SM-S901N')
  const codec = Buffer.alloc(12)
  codec.write('h264', 0, 'latin1')
  codec.writeUInt32BE(472, 4)
  codec.writeUInt32BE(1024, 8)
  return Buffer.concat([Buffer.from([0]), name, codec])
}

function collect(): {
  parser: ScrcpyVideoParser
  metas: ScrcpyVideoMeta[]
  packets: ScrcpyVideoPacket[]
  errors: string[]
} {
  const metas: ScrcpyVideoMeta[] = []
  const packets: ScrcpyVideoPacket[] = []
  const errors: string[] = []
  const parser = new ScrcpyVideoParser({
    meta: (m) => metas.push(m),
    packet: (p) => packets.push(p),
    error: (e) => errors.push(e)
  })
  return { parser, metas, packets, errors }
}

test('reads the device name, codec and size, then config and key packets', () => {
  const { parser, metas, packets } = collect()
  const sps = Buffer.from([0, 0, 0, 1, 0x67, 0x64, 0, 0x20])
  const frame = Buffer.from([0, 0, 0, 1, 0x65, 1, 2, 3])
  parser.push(
    Buffer.concat([
      preamble(),
      header(1n << 63n, sps.length),
      sps,
      header((1n << 62n) | 12345n, frame.length),
      frame
    ])
  )
  assert.deepEqual(metas, [{ name: 'SM-S901N', codec: 'h264', width: 472, height: 1024 }])
  assert.equal(packets.length, 2)
  assert.deepEqual(
    { config: packets[0].config, key: packets[0].key, data: [...packets[0].data] },
    { config: true, key: false, data: [...sps] }
  )
  assert.deepEqual(
    { config: packets[1].config, key: packets[1].key, pts: packets[1].pts },
    { config: false, key: true, pts: 12345 }
  )
})

test('a stream split at every byte parses the same', () => {
  const { parser, metas, packets } = collect()
  const frame = Buffer.from([9, 8, 7, 6, 5])
  const whole = Buffer.concat([preamble(), header(77n, frame.length), frame])
  for (const byte of whole) parser.push(Buffer.from([byte]))
  assert.equal(metas.length, 1)
  assert.equal(packets.length, 1)
  assert.deepEqual([...packets[0].data], [...frame])
  assert.equal(packets[0].pts, 77)
})

// The 5.0 layout, as a 5.0.1 server sent it from an SM-A605G: a 4-byte codec id, then session packets.
function sessionPreamble(): Buffer {
  const name = Buffer.alloc(64)
  name.write('SM-A605G')
  return Buffer.concat([Buffer.from([0]), name, Buffer.from('h264', 'latin1')])
}

function session(width: number, height: number): Buffer {
  const out = Buffer.alloc(12)
  out.writeUInt32BE(0x80000000, 0)
  out.writeUInt32BE(width, 4)
  out.writeUInt32BE(height, 8)
  return out
}

test('reads the 5.0 layout: size from the session packet, flags one bit lower', () => {
  const { parser, metas, packets, errors } = collect()
  const sps = Buffer.from([0, 0, 0, 1, 0x67, 0x42])
  const frame = Buffer.from([0, 0, 0, 1, 0x65, 4, 5])
  const delta = Buffer.from([0, 0, 0, 1, 0x41, 6])
  parser.push(
    Buffer.concat([
      sessionPreamble(),
      session(778, 1600),
      header(1n << 62n, sps.length),
      sps,
      header((1n << 61n) | 142309222056n, frame.length),
      frame,
      header(142309322056n, delta.length),
      delta
    ])
  )
  assert.deepEqual(errors, [])
  assert.deepEqual(metas, [{ name: 'SM-A605G', codec: 'h264', width: 778, height: 1600 }])
  assert.deepEqual(
    packets.map((p) => ({ config: p.config, key: p.key, pts: p.pts, size: p.data.length })),
    [
      { config: true, key: false, pts: 0, size: sps.length },
      { config: false, key: true, pts: 142309222056, size: frame.length },
      { config: false, key: false, pts: 142309322056, size: delta.length }
    ]
  )
})

test('a later session packet, such as after a rotation, carries no payload', () => {
  const { parser, metas, packets, errors } = collect()
  const frame = Buffer.from([1, 2, 3])
  parser.push(
    Buffer.concat([
      sessionPreamble(),
      session(778, 1600),
      header(1n << 61n, frame.length),
      frame,
      session(1600, 778),
      header(1n << 61n, frame.length),
      frame
    ])
  )
  assert.deepEqual(errors, [])
  assert.equal(metas.length, 1)
  assert.equal(packets.length, 2)
  assert.deepEqual([...packets[1].data], [...frame])
})

test('a 5.0 stream split at every byte parses the same', () => {
  const { parser, metas, packets } = collect()
  const frame = Buffer.from([9, 8, 7, 6, 5])
  const whole = Buffer.concat([
    sessionPreamble(),
    session(720, 1280),
    header(77n, frame.length),
    frame
  ])
  for (const byte of whole) parser.push(Buffer.from([byte]))
  assert.deepEqual(metas, [{ name: 'SM-A605G', codec: 'h264', width: 720, height: 1280 }])
  assert.equal(packets.length, 1)
  assert.equal(packets[0].pts, 77)
})

test('an absurd packet size reports an unreadable stream once and stops parsing', () => {
  const { parser, packets, errors } = collect()
  parser.push(Buffer.concat([sessionPreamble(), session(778, 1600), header(0n, 0xfffffff0)]))
  parser.push(Buffer.alloc(64))
  assert.equal(errors.length, 1)
  assert.match(errors[0], /cannot read/)
  assert.equal(packets.length, 0)
})

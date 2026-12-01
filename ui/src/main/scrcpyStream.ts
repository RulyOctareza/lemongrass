// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// The video socket of a scrcpy-server started with tunnel_forward=true: a dummy byte, the 64-byte
// device name and the 4-byte codec id, then one of two layouts. The 3.3 server sends width and
// height once, then packets flagged config at bit 63 and key frame at bit 62. The 5.0 server sends a
// 12-byte session packet (bit 63 set, width and height, no payload) for each capture session, such
// as after a rotation, and media packets flagged config at bit 62 and key frame at bit 61. The byte
// after the codec id tells them apart, since a 3.3 width never has its top bit set, so the parser
// follows whichever scrcpy is installed. A layout newer than both shows up as an absurd packet size.
const DUMMY_BYTES = 1
const DEVICE_NAME_BYTES = 64
const CODEC_ID_BYTES = 4
const SIZE_BYTES = 8
const HEADER_BYTES = 12
// Far above any H.264 frame at the pane's size and bit rate.
const MAX_PACKET_BYTES = 32 * 1024 * 1024

const LEGACY_CONFIG = 1n << 63n
const LEGACY_KEY = 1n << 62n
const LEGACY_PTS = LEGACY_KEY - 1n
const SESSION = 1n << 63n
const MEDIA_CONFIG = 1n << 62n
const MEDIA_KEY = 1n << 61n
const MEDIA_PTS = MEDIA_KEY - 1n

export interface ScrcpyVideoMeta {
  name: string
  codec: string
  width: number
  height: number
}

export interface ScrcpyVideoPacket {
  config: boolean
  key: boolean
  pts: number
  data: Buffer
}

export interface ScrcpyVideoHandlers {
  meta: (meta: ScrcpyVideoMeta) => void
  packet: (packet: ScrcpyVideoPacket) => void
  // The stream cannot be read; nothing more is parsed after it.
  error: (message: string) => void
}

type Stage = 'dummy' | 'name' | 'codec' | 'layout' | 'size' | 'header' | 'payload' | 'failed'

export class ScrcpyVideoParser {
  private buffer: Buffer = Buffer.alloc(0)
  private stage: Stage = 'dummy'
  private name = ''
  private codec = ''
  private sessions = false
  private metaSent = false
  private pending: Omit<ScrcpyVideoPacket, 'data'> & { size: number } = {
    config: false,
    key: false,
    pts: 0,
    size: 0
  }

  private readonly handlers: ScrcpyVideoHandlers

  constructor(handlers: ScrcpyVideoHandlers) {
    this.handlers = handlers
  }

  push(chunk: Buffer): void {
    if (this.stage === 'failed') return
    this.buffer = this.buffer.length ? Buffer.concat([this.buffer, chunk]) : chunk
    while (this.step()) {
      // Each step consumes one complete unit and reports whether the next can be tried.
    }
  }

  private take(bytes: number): Buffer | null {
    if (this.buffer.length < bytes) return null
    const out = this.buffer.subarray(0, bytes)
    this.buffer = this.buffer.subarray(bytes)
    return out
  }

  private sendMeta(width: number, height: number): void {
    if (this.metaSent) return
    this.metaSent = true
    this.handlers.meta({ name: this.name, codec: this.codec, width, height })
  }

  private fail(message: string): false {
    this.stage = 'failed'
    this.buffer = Buffer.alloc(0)
    this.handlers.error(message)
    return false
  }

  private step(): boolean {
    switch (this.stage) {
      case 'dummy':
        if (!this.take(DUMMY_BYTES)) return false
        this.stage = 'name'
        return true
      case 'name': {
        const raw = this.take(DEVICE_NAME_BYTES)
        if (!raw) return false
        const end = raw.indexOf(0)
        this.name = raw.subarray(0, end === -1 ? raw.length : end).toString('utf8')
        this.stage = 'codec'
        return true
      }
      case 'codec': {
        const raw = this.take(CODEC_ID_BYTES)
        if (!raw) return false
        this.codec = raw.toString('latin1').replace(/^\0+/, '')
        this.stage = 'layout'
        return true
      }
      case 'layout':
        if (this.buffer.length < 1) return false
        this.sessions = (this.buffer[0] & 0x80) !== 0
        this.stage = this.sessions ? 'header' : 'size'
        return true
      case 'size': {
        const raw = this.take(SIZE_BYTES)
        if (!raw) return false
        this.sendMeta(raw.readUInt32BE(0), raw.readUInt32BE(4))
        this.stage = 'header'
        return true
      }
      case 'header': {
        const raw = this.take(HEADER_BYTES)
        if (!raw) return false
        const flags = raw.readBigUInt64BE(0)
        if (this.sessions && (flags & SESSION) !== 0n) {
          this.sendMeta(raw.readUInt32BE(4), raw.readUInt32BE(8))
          return true
        }
        const size = raw.readUInt32BE(8)
        if (size > MAX_PACKET_BYTES) {
          return this.fail(
            `The video stream has a layout lemongrass cannot read (a ${size}-byte packet).`
          )
        }
        this.pending = this.sessions
          ? {
              config: (flags & MEDIA_CONFIG) !== 0n,
              key: (flags & MEDIA_KEY) !== 0n,
              pts: Number(flags & MEDIA_PTS),
              size
            }
          : {
              config: (flags & LEGACY_CONFIG) !== 0n,
              key: (flags & LEGACY_KEY) !== 0n,
              pts: Number(flags & LEGACY_PTS),
              size
            }
        this.stage = 'payload'
        return true
      }
      case 'payload': {
        const raw = this.take(this.pending.size)
        if (!raw) return false
        const { config, key, pts } = this.pending
        // Copied so the packet does not pin the whole receive buffer it was sliced from.
        this.handlers.packet({ config, key, pts, data: Buffer.from(raw) })
        this.stage = 'header'
        return true
      }
      case 'failed':
        return false
    }
  }
}

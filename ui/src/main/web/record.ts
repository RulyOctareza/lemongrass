// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { spawn } from 'child_process'
import { existsSync, renameSync, rmSync, statSync } from 'fs'
import { dirname, extname, isAbsolute } from 'path'
import { WebError } from './types'

export const RECORD_FPS = 8
export const RECORD_MAX_MS = 30 * 60_000
const FINISH_TIMEOUT_MS = 30_000

// What a recording reads from the tab's active page. A recording follows whichever page is active, so the
// source is looked up again on every frame: null while no user is active, 'hidden' while no Watch tab shows
// the page, since a page parked in the hidden holder window stops painting after one frame.
export interface FrameSource {
  passwordFieldVisible(): Promise<boolean>
  // One JPEG frame of the page, or null when the page did not render in time.
  frame(): Promise<Buffer | null>
}

export interface Encoder {
  write(frame: Buffer): Promise<void>
  // Resolves once the file is complete, rejects with the encoder's error text.
  finish(): Promise<void>
  abort(): void
}

export interface RecordSummary {
  path: string
  seconds: number
  bytes: number
  frames: number
  // Time with no frame written because a password field was visible, or the check could not tell.
  passwordSeconds: number
  // Time with no frame written because no page was active.
  idleSeconds: number
  // Time with no frame written because no Watch tab showed the page, or it did not paint in time.
  hiddenSeconds: number
  capped: boolean
}

export interface RecorderOptions {
  fps?: number
  maxMs?: number
  now?: () => number
  sleep?: (ms: number) => Promise<void>
  // The partial file's final rename, apart so tests need no disk.
  commit?: (partial: string, out: string) => number
}

export function partialPath(out: string): string {
  return `${out}.partial`
}

// The CLI checked the target already; the app checks again, since it is the one that writes the file.
export function checkRecordTarget(out: string, confirm: boolean): void {
  if (!out) throw new WebError('record start: missing --out <file.mp4>')
  if (!isAbsolute(out)) throw new WebError(`record start: ${out} is not an absolute path`)
  if (extname(out).toLowerCase() !== '.mp4')
    throw new WebError(`record start: ${out} must end in .mp4`)
  let dirOk = false
  try {
    dirOk = statSync(dirname(out)).isDirectory()
  } catch {
    dirOk = false
  }
  if (!dirOk) throw new WebError(`record start: the folder ${dirname(out)} does not exist`)
  if (existsSync(out) && !confirm)
    throw new WebError(`record start: ${out} already exists, add --confirm to replace it`)
}

function defaultCommit(partial: string, out: string): number {
  renameSync(partial, out)
  return statSync(out).size
}

// The page's frames, encoded as they come. Before each frame and again after it the page is asked whether
// a password field shows, and the frame is dropped unless both answers are no, so a password field never
// reaches the file. A dropped stretch holds the last frame written, which showed none.
export class Recorder {
  readonly startedAt: number
  private running = true
  private frames = 0
  private passwordMs = 0
  private idleMs = 0
  private hiddenMs = 0
  private capped = false
  private loop: Promise<void>
  private ended: Promise<RecordSummary> | undefined
  private readonly fps: number
  private readonly maxMs: number
  private readonly now: () => number
  private readonly sleep: (ms: number) => Promise<void>
  private readonly commit: (partial: string, out: string) => number

  constructor(
    readonly out: string,
    private readonly source: () => FrameSource | 'hidden' | null,
    private readonly encoder: Encoder,
    options: RecorderOptions = {}
  ) {
    this.fps = options.fps ?? RECORD_FPS
    this.maxMs = options.maxMs ?? RECORD_MAX_MS
    this.now = options.now ?? Date.now
    this.sleep = options.sleep ?? ((ms) => new Promise((resolve) => setTimeout(resolve, ms)))
    this.commit = options.commit ?? defaultCommit
    this.startedAt = this.now()
    this.loop = this.run()
  }

  isRunning(): boolean {
    return this.running
  }

  private async safe(source: FrameSource): Promise<boolean> {
    try {
      return !(await source.passwordFieldVisible())
    } catch {
      return false
    }
  }

  private async tick(): Promise<void> {
    const step = 1000 / this.fps
    const source = this.source()
    if (!source) return void (this.idleMs += step)
    if (source === 'hidden') return void (this.hiddenMs += step)
    if (!(await this.safe(source))) return void (this.passwordMs += step)
    const frame = await source.frame().catch(() => null)
    if (!frame) return void (this.hiddenMs += step)
    if (!(await this.safe(source))) return void (this.passwordMs += step)
    await this.encoder.write(frame)
    this.frames++
  }

  private async run(): Promise<void> {
    const interval = 1000 / this.fps
    while (this.running) {
      const began = this.now()
      if (began - this.startedAt >= this.maxMs) {
        this.capped = true
        // A caller's later stop gets this same promise, failure included.
        void this.stop().catch(() => undefined)
        return
      }
      await this.tick()
      const left = interval - (this.now() - began)
      if (left > 0 && this.running) await this.sleep(left)
    }
  }

  // Ends the recording and completes the file under its real name. Safe to call more than once; the cap
  // calls it itself, and a later stop gets the same summary.
  stop(): Promise<RecordSummary> {
    this.ended ??= (async () => {
      this.running = false
      const seconds = (this.now() - this.startedAt) / 1000
      await this.loop
      const partial = partialPath(this.out)
      if (this.frames === 0) {
        this.encoder.abort()
        rmSync(partial, { force: true })
        throw new WebError(
          'record stop: no frame was recorded, the page showed a password field, no Watch tab showed it or no user was active the whole time'
        )
      }
      try {
        await this.encoder.finish()
      } catch (err) {
        rmSync(partial, { force: true })
        throw new WebError(
          `record stop: ffmpeg failed: ${err instanceof Error ? err.message : String(err)}`
        )
      }
      const bytes = this.commit(partial, this.out)
      return {
        path: this.out,
        seconds,
        bytes,
        frames: this.frames,
        passwordSeconds: this.passwordMs / 1000,
        idleSeconds: this.idleMs / 1000,
        hiddenSeconds: this.hiddenMs / 1000,
        capped: this.capped
      }
    })()
    return this.ended
  }
}

export function summaryText(summary: RecordSummary): string {
  const parts = [
    `recording saved to ${summary.path} (${summary.seconds.toFixed(1)}s, ${summary.bytes} bytes)`
  ]
  if (summary.capped)
    parts.push(`it stopped at the ${RECORD_MAX_MS / 60_000} minute cap before record stop`)
  if (summary.passwordSeconds >= 0.5)
    parts.push(
      `paused ${summary.passwordSeconds.toFixed(1)}s while a password field was visible, the video holds the last frame there`
    )
  if (summary.idleSeconds >= 0.5)
    parts.push(`paused ${summary.idleSeconds.toFixed(1)}s while no user was active`)
  if (summary.hiddenSeconds >= 0.5)
    parts.push(
      `paused ${summary.hiddenSeconds.toFixed(1)}s while no Watch tab showed the page, the human closed or left it`
    )
  return parts.join('\n')
}

// The first H.264 encoder this ffmpeg has, else MPEG-4 part 2. Fedora's ffmpeg-free ships openh264, not x264.
export function pickEncoder(encoders: string): string[] {
  const has = (name: string): boolean => new RegExp(`^\\s*V\\S*\\s+${name}\\s`, 'm').test(encoders)
  if (has('libx264')) return ['-c:v', 'libx264', '-preset', 'veryfast', '-crf', '28']
  if (has('libopenh264')) return ['-c:v', 'libopenh264', '-b:v', '2M']
  return ['-c:v', 'mpeg4', '-q:v', '5']
}

export function ffmpegArgs(encoder: string[], partial: string): string[] {
  return [
    '-hide_banner',
    '-loglevel',
    'error',
    '-y',
    '-f',
    'image2pipe',
    '-c:v',
    'mjpeg',
    // Frames are timed as they arrive, so a paused stretch keeps its length in the video.
    '-use_wallclock_as_timestamps',
    '1',
    '-i',
    '-',
    // The pane can resize mid recording; every frame is fitted into one even-sized canvas.
    '-vf',
    'scale=1280:800:force_original_aspect_ratio=decrease,pad=1280:800:(ow-iw)/2:(oh-ih)/2,format=yuv420p',
    '-fps_mode',
    'vfr',
    ...encoder,
    '-movflags',
    '+faststart',
    '-f',
    'mp4',
    partial
  ]
}

function listEncoders(ffmpeg: string): Promise<string> {
  return new Promise((resolve) => {
    const child = spawn(ffmpeg, ['-hide_banner', '-encoders'], { windowsHide: true })
    let out = ''
    child.stdout.setEncoding('utf8')
    child.stdout.on('data', (chunk: string) => (out += chunk))
    child.on('error', () => resolve(''))
    child.on('close', () => resolve(out))
  })
}

// ffmpeg reading JPEG frames on stdin and writing the partial file.
export async function ffmpegEncoder(ffmpeg: string, out: string): Promise<Encoder> {
  const encoder = pickEncoder(await listEncoders(ffmpeg))
  const child = spawn(ffmpeg, ffmpegArgs(encoder, partialPath(out)), {
    stdio: ['pipe', 'ignore', 'pipe'],
    windowsHide: true
  })
  let stderr = ''
  child.stderr.setEncoding('utf8')
  child.stderr.on('data', (chunk: string) => (stderr = (stderr + chunk).slice(-2000)))
  const exited = new Promise<number | null>((resolve) => {
    child.on('error', (err) => {
      stderr ||= err.message
      resolve(-1)
    })
    child.on('close', (code) => resolve(code))
  })
  // A write after ffmpeg died would throw EPIPE out of the stream; the exit code reports it instead.
  child.stdin.on('error', () => undefined)
  return {
    write: (frame) =>
      new Promise((resolve) => {
        if (child.stdin.destroyed || child.exitCode !== null) return resolve()
        if (child.stdin.write(frame)) return resolve()
        child.stdin.once('drain', () => resolve())
        child.stdin.once('close', () => resolve())
      }),
    finish: async () => {
      child.stdin.end()
      const timer = setTimeout(() => child.kill(), FINISH_TIMEOUT_MS)
      const code = await exited
      clearTimeout(timer)
      if (code !== 0) throw new Error(stderr.trim() || `exit code ${code}`)
    },
    abort: () => {
      child.stdin.destroy()
      child.kill()
    }
  }
}

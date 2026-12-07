// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { createReadStream } from 'fs'
import { stat } from 'fs/promises'
import { Readable } from 'stream'

// Kept free of electron and sibling value imports so node --test can load it straight from
// source. A <video> element seeks with Range requests, and net.fetch of a file:// URL does not
// answer them, so the media schemes serve a video through here instead.

export interface ByteRange {
  start: number
  end: number
}

// The single byte range a Range header asks of a file of `size` bytes. null means serve the
// whole file: no header, a multi-range request or one this does not understand, which RFC 9110
// lets a server ignore. 'unsatisfiable' means the range starts past the end of the file.
export function parseRange(
  header: string | null | undefined,
  size: number
): ByteRange | null | 'unsatisfiable' {
  if (!header) return null
  const match = /^\s*bytes\s*=\s*(\d*)\s*-\s*(\d*)\s*$/i.exec(header)
  if (!match) return null
  const [, first, last] = match
  if (first === '' && last === '') return null
  if (first === '') {
    const suffix = Number(last)
    if (suffix === 0 || size === 0) return 'unsatisfiable'
    return { start: Math.max(0, size - suffix), end: size - 1 }
  }
  const start = Number(first)
  if (start >= size) return 'unsatisfiable'
  const end = last === '' ? size - 1 : Number(last)
  if (end < start) return null
  return { start, end: Math.min(end, size - 1) }
}

// Serves the file at `target` as `mime`, honouring one byte range so the player can seek.
export async function mediaResponse(
  target: string,
  mime: string,
  rangeHeader: string | null
): Promise<Response> {
  const info = await stat(target)
  if (!info.isFile()) return new Response(null, { status: 404 })
  const size = info.size
  const range = parseRange(rangeHeader, size)
  const headers: Record<string, string> = {
    'Accept-Ranges': 'bytes',
    'Content-Type': mime,
    'Cache-Control': 'no-cache'
  }
  if (range === 'unsatisfiable') {
    headers['Content-Range'] = `bytes */${size}`
    return new Response(null, { status: 416, headers })
  }
  const { start, end } = range ?? { start: 0, end: size - 1 }
  const length = size === 0 ? 0 : end - start + 1
  headers['Content-Length'] = String(length)
  if (range) headers['Content-Range'] = `bytes ${start}-${end}/${size}`
  const body =
    length === 0
      ? null
      : (Readable.toWeb(createReadStream(target, { start, end })) as ReadableStream<Uint8Array>)
  return new Response(body, { status: range ? 206 : 200, headers })
}

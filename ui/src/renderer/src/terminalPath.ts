// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// A file path as models print it: at least one separator, so a bare name such as index.ts is never
// a candidate, since which file it means lives in the conversation, not in anything lemongrass
// reads. The last character is not a dot, so a path ending a sentence leaves the period out. An
// optional :line or :line:col follows, as compilers and models write positions.
const SEP = '[\\\\/]'
const SEGMENT = '[\\w.@+~-]+'
const PATH = new RegExp(
  `(?<![\\w.@+~\\-/\\\\:])((?:[A-Za-z]:${SEP}|\\.{1,2}${SEP}|${SEP})?(?:${SEGMENT}${SEP})+[\\w.@+~-]*[\\w@+~-])(?::(\\d+)(?::(\\d+))?)?`,
  'g'
)

export interface PathMatch {
  index: number
  // The matched text, position included, which is what the link underlines.
  text: string
  // '/' separated, with a leading ./ dropped.
  path: string
  absolute: boolean
  line?: number
  col?: number
}

// Candidate paths in one terminal row, skipping any that overlap a URL span (urlSpans in
// terminalUrl.ts); whether each names a file is for the caller to check.
export function filePathsIn(line: string, urls: [number, number][]): PathMatch[] {
  const found: PathMatch[] = []
  for (const m of line.matchAll(PATH)) {
    if (urls.some(([start, end]) => m.index < end && m.index + m[0].length > start)) continue
    const path = m[1].replace(/\\/g, '/').replace(/^\.\//, '')
    found.push({
      index: m.index,
      text: m[0],
      path,
      absolute: path.startsWith('/') || /^[A-Za-z]:\//.test(path),
      line: m[2] ? Number(m[2]) : undefined,
      col: m[3] ? Number(m[3]) : undefined
    })
  }
  return found
}

// The project-relative path for an absolute one under root, or null. Roots compare without case on
// Windows, where the file system ignores it.
export function relativeTo(root: string, absolute: string, ignoreCase: boolean): string | null {
  const base = root.replace(/\\/g, '/').replace(/\/+$/, '')
  const same = (a: string, b: string): boolean =>
    ignoreCase ? a.toLowerCase() === b.toLowerCase() : a === b
  if (!same(absolute.slice(0, base.length), base) || absolute[base.length] !== '/') return null
  return absolute.slice(base.length + 1) || null
}

// The local path of a file: URI, or null for any other URI.
export function fileUriPath(uri: string): string | null {
  let url: URL
  try {
    url = new URL(uri)
  } catch {
    return null
  }
  if (url.protocol !== 'file:') return null
  const path = decodeURIComponent(url.pathname)
  return /^\/[A-Za-z]:\//.test(path) ? path.slice(1) : path
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// The last character of a URL excludes closing punctuation, so a URL ending a sentence or sitting in
// parentheses or backticks does not take the mark with it.
const PATH_CHARS = '[^\\s"\'!*(){}|\\\\^<>`]*'
const LAST_CHAR = '[^\\s"\':,.!?{}|\\\\^~\\[\\]`()<>]'

// A URL with a web scheme. Matched by the web links addon, which follows it across wrapped rows.
export const SCHEMED_URL = new RegExp(`https?://${PATH_CHARS}${LAST_CHAR}`, 'i')

// A bare localhost or IPv4 address with a port, as dev servers print them. The addon refuses these,
// since they do not parse as URLs, so they have their own provider. Bare domains such as
// example.com are left out: they cannot be told apart from file names such as main.go.
const BARE_HOST_URL = new RegExp(
  `(?<![\\w./:@-])(?:localhost|(?:\\d{1,3}\\.){3}\\d{1,3}):\\d{1,5}(?![\\w.:])(?:/${PATH_CHARS}${LAST_CHAR})?`,
  'gi'
)

export interface UrlMatch {
  index: number
  text: string
}

export function bareHostUrls(line: string): UrlMatch[] {
  return [...line.matchAll(BARE_HOST_URL)].map((m) => ({ index: m.index, text: m[0] }))
}

// Where URLs of either kind sit in a row, as [start, end) offsets, so a path inside one is not
// linked as a file.
export function urlSpans(line: string): [number, number][] {
  const spans: [number, number][] = []
  for (const m of line.matchAll(new RegExp(SCHEMED_URL.source, 'gi'))) {
    spans.push([m.index, m.index + m[0].length])
  }
  for (const m of bareHostUrls(line)) spans.push([m.index, m.index + m.text.length])
  return spans
}

// What to open for a matched text: a bare host:port is a plain http dev server.
export function webUrlOf(text: string): string {
  return /^https?:\/\//i.test(text) ? text : `http://${text}`
}

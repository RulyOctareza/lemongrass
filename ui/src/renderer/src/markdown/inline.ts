// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import type { Inline } from './ast.ts'

// Link reference definitions of one document, keyed by normalized label.
export type Refs = Map<string, { href: string; title: string }>

type Item =
  | { kind: 'inline'; node: Inline }
  | {
      kind: 'delim'
      ch: string
      count: number
      orig: number
      canOpen: boolean
      canClose: boolean
    }
  | { kind: 'open'; image: boolean; active: boolean; textStart: number }

const ASCII_PUNCT = /[!-/:-@[-`{-~]/
const PUNCT = /[\p{P}\p{S}]/u
const WHITESPACE = /\s/
const ENTITY = /^&(?:#[xX][0-9a-fA-F]{1,6}|#[0-9]{1,7}|[A-Za-z][A-Za-z0-9]{1,31});/
const URI_AUTOLINK = /^<([A-Za-z][A-Za-z0-9+.-]{1,31}:[^\s<>]*)>/
const EMAIL_AUTOLINK =
  /^<([a-zA-Z0-9.!#$%&'*+/=?^_`{|}~-]+@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*)>/
const HTML_INLINE =
  /^(?:<!--[\s\S]*?-->|<[A-Za-z][A-Za-z0-9-]*(?:\s+[A-Za-z_:][\w.:-]*(?:\s*=\s*(?:[^\s"'=<>`]+|'[^']*'|"[^"]*"))?)*\s*\/?>|<\/[A-Za-z][A-Za-z0-9-]*\s*>)/
const URL_LITERAL = /^(?:https?:\/\/|www\.)[A-Za-z0-9][^\s<]*/i
const EMAIL_LITERAL = /^[A-Za-z0-9._+-]+@[A-Za-z0-9_-]+(?:\.[A-Za-z0-9_-]+)+/
const SPECIAL = /[\\`*_~!\]<&\n[hHwW@]/g

export function unescapeMarkdown(text: string): string {
  return text.replace(/\\([!-/:-@[-`{-~])/g, '$1')
}

export function normalizeLabel(label: string): string {
  return label.trim().replace(/\s+/g, ' ').toLowerCase()
}

// Parses the inline content of one block: escapes, code spans, autolinks (`<...>` and bare
// URLs), raw HTML kept as written, links and images (inline and by reference), and the
// CommonMark delimiter algorithm for emphasis, strong and GFM strikethrough.
export function parseInline(src: string, refs: Refs): Inline[] {
  const items: Item[] = []
  const brackets: Extract<Item, { kind: 'open' }>[] = []
  let pos = 0

  const text = (value: string): void => {
    const last = items[items.length - 1]
    if (last?.kind === 'inline' && last.node.type === 'text') last.node.value += value
    else items.push({ kind: 'inline', node: { type: 'text', value } })
  }
  const push = (node: Inline): void => {
    items.push({ kind: 'inline', node })
  }

  while (pos < src.length) {
    const c = src[pos]
    if (c === '\\') {
      const next = src[pos + 1]
      if (next === '\n') {
        push({ type: 'br' })
        pos = skipSpaces(src, pos + 2)
      } else if (next !== undefined && ASCII_PUNCT.test(next)) {
        text(next)
        pos += 2
      } else {
        text('\\')
        pos++
      }
    } else if (c === '`') {
      const run = runLength(src, pos, '`')
      const close = findBacktickRun(src, pos + run, run)
      if (close === -1) {
        text('`'.repeat(run))
        pos += run
      } else {
        push({ type: 'code', value: codeSpanContent(src.slice(pos + run, close)) })
        pos = close + run
      }
    } else if (c === '*' || c === '_' || c === '~') {
      const run = runLength(src, pos, c)
      if (c === '~' && run > 2) {
        text(c.repeat(run))
      } else {
        const before = pos === 0 ? '\n' : src[pos - 1]
        const after = pos + run >= src.length ? '\n' : src[pos + run]
        const left = flanks(after, before)
        const right = flanks(before, after)
        let canOpen = left
        let canClose = right
        if (c === '_') {
          canOpen = left && (!right || PUNCT.test(before))
          canClose = right && (!left || PUNCT.test(after))
        }
        items.push({ kind: 'delim', ch: c, count: run, orig: run, canOpen, canClose })
      }
      pos += run
    } else if (c === '!' && src[pos + 1] === '[') {
      const open = { kind: 'open' as const, image: true, active: true, textStart: pos + 2 }
      items.push(open)
      brackets.push(open)
      pos += 2
    } else if (c === '[') {
      const open = { kind: 'open' as const, image: false, active: true, textStart: pos + 1 }
      items.push(open)
      brackets.push(open)
      pos++
    } else if (c === ']') {
      pos = closeBracket(pos)
    } else if (c === '<') {
      const rest = src.slice(pos)
      const uri = URI_AUTOLINK.exec(rest)
      const email = uri ? null : EMAIL_AUTOLINK.exec(rest)
      const html = uri || email ? null : HTML_INLINE.exec(rest)
      if (uri) {
        push({ type: 'link', href: uri[1], title: '', children: [{ type: 'text', value: uri[1] }] })
        pos += uri[0].length
      } else if (email) {
        push({
          type: 'link',
          href: `mailto:${email[1]}`,
          title: '',
          children: [{ type: 'text', value: email[1] }]
        })
        pos += email[0].length
      } else if (html) {
        push({ type: 'html', value: html[0] })
        pos += html[0].length
      } else {
        text('<')
        pos++
      }
    } else if (c === '&') {
      const entity = ENTITY.exec(src.slice(pos))
      if (entity) {
        push({ type: 'entity', value: entity[0] })
        pos += entity[0].length
      } else {
        text('&')
        pos++
      }
    } else if (c === '\n') {
      lineBreak()
      pos = skipSpaces(src, pos + 1)
    } else if ('hHwW'.includes(c) && urlBoundary(pos)) {
      const url = urlLiteral(src.slice(pos))
      if (url) {
        const href = /^www\./i.test(url) ? `http://${url}` : url
        push({ type: 'link', href, title: '', children: [{ type: 'text', value: url }] })
        pos += url.length
      } else {
        text(c)
        pos++
      }
    } else if (c === '@') {
      if (!emailLiteral()) {
        text('@')
        pos++
      }
    } else {
      SPECIAL.lastIndex = pos + 1
      const next = SPECIAL.exec(src)
      const end = next ? next.index : src.length
      text(src.slice(pos, end))
      pos = end
    }
  }

  // A line's trailing spaces never reach the output; two or more make a hard break.
  function lineBreak(): void {
    const last = items[items.length - 1]
    let spaces = 0
    if (last?.kind === 'inline' && last.node.type === 'text') {
      const trimmed = last.node.value.replace(/ +$/, '')
      spaces = last.node.value.length - trimmed.length
      last.node.value = trimmed
    }
    push({ type: spaces >= 2 ? 'br' : 'softbreak' })
  }

  // A bare email address as GFM finds it: the local part is already in the text before `@`, so it
  // is taken back off that text when the whole address matches.
  function emailLiteral(): boolean {
    const last = items[items.length - 1]
    if (last?.kind !== 'inline' || last.node.type !== 'text') return false
    const local = /[A-Za-z0-9._+-]+$/.exec(last.node.value)
    if (!local) return false
    const match = EMAIL_LITERAL.exec(local[0] + src.slice(pos))
    if (!match) return false
    let address = match[0]
    while (/[._-]$/.test(address)) address = address.slice(0, -1)
    if (!/@[^.]+\.[^.]+/.test(address) || /[-_]$/.test(address)) return false
    last.node.value = last.node.value.slice(0, -local[0].length)
    if (!last.node.value) items.pop()
    push({
      type: 'link',
      href: `mailto:${address}`,
      title: '',
      children: [{ type: 'text', value: address }]
    })
    pos += address.length - local[0].length
    return true
  }

  function urlBoundary(at: number): boolean {
    if (at === 0) return true
    const before = src[at - 1]
    return WHITESPACE.test(before) || '*_~('.includes(before)
  }

  function closeBracket(at: number): number {
    const opener = brackets.pop()
    if (!opener) {
      text(']')
      return at + 1
    }
    const index = items.indexOf(opener)
    const fail = (): number => {
      items[index] = { kind: 'inline', node: { type: 'text', value: opener.image ? '![' : '[' } }
      text(']')
      return at + 1
    }
    if (!opener.active) return fail()
    let target = linkTail(src, at + 1)
    if (!target) {
      let label = src.slice(opener.textStart, at)
      let end = at + 1
      const full = /^\[((?:[^\]\\[]|\\.){0,999})\]/.exec(src.slice(at + 1))
      if (full) {
        end = at + 1 + full[0].length
        if (full[1].trim()) label = full[1]
      }
      const ref = refs.get(normalizeLabel(label))
      if (ref) target = { ...ref, end }
    }
    if (!target) return fail()
    const children = items.splice(index + 1)
    items.splice(index, 1)
    processEmphasis(children)
    const inner = toInlines(children)
    if (opener.image) {
      push({ type: 'image', src: target.href, title: target.title, alt: plainText(inner) })
    } else {
      push({ type: 'link', href: target.href, title: target.title, children: unlink(inner) })
      for (const b of brackets) if (!b.image) b.active = false
    }
    return target.end
  }

  for (const b of brackets) {
    const index = items.indexOf(b)
    items[index] = { kind: 'inline', node: { type: 'text', value: b.image ? '![' : '[' } }
  }
  processEmphasis(items)
  const result = toInlines(items)
  const last = result[result.length - 1]
  if (last?.type === 'text') last.value = last.value.replace(/[ \t]+$/, '')
  return result
}

function skipSpaces(src: string, pos: number): number {
  while (src[pos] === ' ' || src[pos] === '\t') pos++
  return pos
}

function runLength(src: string, pos: number, ch: string): number {
  let end = pos
  while (src[end] === ch) end++
  return end - pos
}

function findBacktickRun(src: string, from: number, length: number): number {
  let pos = src.indexOf('`', from)
  while (pos !== -1) {
    const run = runLength(src, pos, '`')
    if (run === length) return pos
    pos = src.indexOf('`', pos + run)
  }
  return -1
}

function codeSpanContent(raw: string): string {
  const value = raw.replace(/\n/g, ' ')
  if (value.length > 2 && value.startsWith(' ') && value.endsWith(' ') && value.trim()) {
    return value.slice(1, -1)
  }
  return value
}

// Whether a delimiter run with `inside` next to it on one side and `outside` on the other
// flanks the text on the `inside` side.
function flanks(inside: string, outside: string): boolean {
  if (WHITESPACE.test(inside)) return false
  if (!PUNCT.test(inside)) return true
  return WHITESPACE.test(outside) || PUNCT.test(outside)
}

// A bare URL as GFM finds it, with trailing punctuation and unbalanced closing parens left out.
function urlLiteral(rest: string): string | null {
  const match = URL_LITERAL.exec(rest)
  if (!match) return null
  let url = match[0]
  for (;;) {
    const last = url[url.length - 1]
    if ('?!.,:*_~\'"'.includes(last)) url = url.slice(0, -1)
    else if (last === ')' && count(url, '(') < count(url, ')')) url = url.slice(0, -1)
    else if (last === ';') url = url.replace(/(?:&[A-Za-z0-9]+)?;$/, '')
    else break
  }
  const host = url.replace(/^https?:\/\//i, '')
  return /^[A-Za-z0-9]/.test(host) && /[A-Za-z0-9]/.test(host.split(/[/?#]/)[0]) ? url : null
}

function count(text: string, ch: string): number {
  return text.split(ch).length - 1
}

// An inline link's `(destination "title")` starting at `pos`, or null when there is none.
function linkTail(src: string, pos: number): { href: string; title: string; end: number } | null {
  if (src[pos] !== '(') return null
  let p = skipWhitespace(src, pos + 1)
  let href = ''
  if (src[p] === '<') {
    let q = p + 1
    while (q < src.length && src[q] !== '>' && src[q] !== '\n' && src[q] !== '<') {
      q += src[q] === '\\' ? 2 : 1
    }
    if (src[q] !== '>') return null
    href = src.slice(p + 1, q)
    p = q + 1
  } else {
    let depth = 0
    let q = p
    while (q < src.length) {
      const ch = src[q]
      if (ch === '\\' && ASCII_PUNCT.test(src[q + 1] ?? '')) {
        q += 2
        continue
      }
      if (ch <= ' ' || WHITESPACE.test(ch)) break
      if (ch === '(') depth++
      if (ch === ')') {
        if (depth === 0) break
        depth--
      }
      q++
    }
    if (depth !== 0) return null
    href = src.slice(p, q)
    p = q
  }
  const afterDest = p
  p = skipWhitespace(src, p)
  let title = ''
  const quote = src[p]
  if (p > afterDest && (quote === '"' || quote === "'" || quote === '(')) {
    const close = quote === '(' ? ')' : quote
    let q = p + 1
    while (q < src.length && src[q] !== close) q += src[q] === '\\' ? 2 : 1
    if (q >= src.length) return null
    title = src.slice(p + 1, q)
    p = skipWhitespace(src, q + 1)
  }
  if (src[p] !== ')') return null
  return { href: unescapeMarkdown(href), title: unescapeMarkdown(title), end: p + 1 }
}

function skipWhitespace(src: string, pos: number): number {
  let newlines = 0
  while (pos < src.length && /[ \t\n]/.test(src[pos])) {
    if (src[pos] === '\n' && ++newlines > 1) break
    pos++
  }
  return pos
}

// CommonMark's emphasis pass over one run of items, wrapping matched delimiters in place.
function processEmphasis(items: Item[]): void {
  let ci = 0
  while (ci < items.length) {
    const closer = items[ci]
    if (closer.kind !== 'delim' || !closer.canClose || closer.count === 0) {
      ci++
      continue
    }
    let found = -1
    for (let oi = ci - 1; oi >= 0; oi--) {
      const o = items[oi]
      if (o.kind !== 'delim' || o.ch !== closer.ch || !o.canOpen || o.count === 0) continue
      if (closer.ch === '~') {
        if (o.count !== closer.count) continue
      } else if (
        (o.canClose || closer.canOpen) &&
        (o.orig + closer.orig) % 3 === 0 &&
        !(o.orig % 3 === 0 && closer.orig % 3 === 0)
      ) {
        continue
      }
      found = oi
      break
    }
    if (found === -1) {
      ci++
      continue
    }
    const opener = items[found] as Extract<Item, { kind: 'delim' }>
    const use = closer.ch === '~' ? closer.count : opener.count >= 2 && closer.count >= 2 ? 2 : 1
    const inner = toInlines(items.splice(found + 1, ci - found - 1))
    const type = closer.ch === '~' ? 'del' : use === 2 ? 'strong' : 'em'
    items.splice(found + 1, 0, { kind: 'inline', node: { type, children: inner } })
    opener.count -= use
    closer.count -= use
    ci = found + 2
    if (opener.count === 0) {
      items.splice(found, 1)
      ci--
    }
    if (closer.count === 0) items.splice(ci, 1)
  }
}

function toInlines(items: Item[]): Inline[] {
  const out: Inline[] = []
  for (const item of items) {
    let node: Inline
    if (item.kind === 'inline') node = item.node
    else if (item.kind === 'delim') node = { type: 'text', value: item.ch.repeat(item.count) }
    else node = { type: 'text', value: item.image ? '![' : '[' }
    const last = out[out.length - 1]
    if (node.type === 'text' && last?.type === 'text') last.value += node.value
    else if (node.type !== 'text' || node.value) out.push(node.type === 'text' ? { ...node } : node)
  }
  return out
}

// A link inside a link's text, such as a bare URL, keeps only its text.
function unlink(nodes: Inline[]): Inline[] {
  return nodes.flatMap((n): Inline[] => {
    if (n.type === 'link') return unlink(n.children)
    if (n.type === 'strong' || n.type === 'em' || n.type === 'del') {
      return [{ ...n, children: unlink(n.children) }]
    }
    return [n]
  })
}

const NAMED: Record<string, string> = {
  amp: '&',
  lt: '<',
  gt: '>',
  quot: '"',
  apos: "'",
  nbsp: ' '
}

export function decodeEntity(entity: string): string {
  const body = entity.slice(1, -1)
  if (body[0] === '#') {
    const code =
      body[1] === 'x' || body[1] === 'X' ? parseInt(body.slice(2), 16) : Number(body.slice(1))
    return code > 0 && code <= 0x10ffff ? String.fromCodePoint(code) : '�'
  }
  return NAMED[body] ?? entity
}

// The text a reader sees, for image alt text and heading anchors.
export function plainText(nodes: Inline[]): string {
  return nodes
    .map((n) => {
      switch (n.type) {
        case 'text':
        case 'code':
          return n.value
        case 'entity':
          return decodeEntity(n.value)
        case 'image':
          return n.alt
        case 'html':
          return ''
        case 'br':
        case 'softbreak':
          return ' '
        default:
          return plainText(n.children)
      }
    })
    .join('')
}

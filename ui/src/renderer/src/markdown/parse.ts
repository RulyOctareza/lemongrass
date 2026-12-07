// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import type { Align, Block, ListItem } from './ast.ts'
import { normalizeLabel, parseInline, unescapeMarkdown, type Refs } from './inline.ts'

// One source line inside a container, with the container's prefix already taken off. `col` is the
// absolute column of `text[0]`, so a tab keeps its width after a prefix is removed.
interface Line {
  text: string
  col: number
  n: number
}

const FENCE = /^(`{3,}|~{3,})[ \t]*(.*?)[ \t]*$/
const ATX = /^(#{1,6})(?:[ \t]+|$)/
const HR = /^(?:(?:\*[ \t]*){3,}|(?:-[ \t]*){3,}|(?:_[ \t]*){3,})$/
const BULLET = /^([-+*])(?=[ \t]|$)/
const ORDERED = /^(\d{1,9})([.)])(?=[ \t]|$)/
const SETEXT = /^(=+|-+)[ \t]*$/
const TABLE_DELIMITER = /^\|?[ \t]*:?-+:?[ \t]*(?:\|[ \t]*:?-+:?[ \t]*)*\|?[ \t]*$/
const REF_DEFINITION =
  /^\[((?:[^\]\\[]|\\.){1,999})\]:[ \t]*(?:<([^>\n]*)>|(\S+))(?:[ \t]+(?:"((?:[^"\\]|\\.)*)"|'((?:[^'\\]|\\.)*)'|\(((?:[^)\\]|\\.)*)\)))?[ \t]*$/

// Parses a markdown document into blocks (CommonMark with the GFM table, task list,
// strikethrough and bare URL extensions). Raw HTML is not recognized as HTML blocks: an HTML
// comment becomes a `comment` block and any other markup stays text, so no renderer mode can
// emit it live.
export function parseMarkdown(source: string): Block[] {
  const lines = source
    .replace(/\r\n?/g, '\n')
    .split('\n')
    .map((text, n) => ({ text: text.replace(/\0/g, '�'), col: 0, n }))
  const refs: Refs = new Map()
  const pending: (() => void)[] = []
  const blocks = parseBlocks(lines, refs, pending).blocks
  // Inline content is parsed after every block, so a reference defined late still resolves.
  for (const fill of pending) fill()
  return blocks
}

function parseBlocks(
  lines: Line[],
  refs: Refs,
  pending: (() => void)[]
): { blocks: Block[]; blankBetween: boolean } {
  const blocks: Block[] = []
  let blankBetween = false
  let sawBlank = false
  let i = 0
  const inline = (raw: string, assign: (b: ReturnType<typeof parseInline>) => void): void => {
    pending.push(() => assign(parseInline(raw, refs)))
  }

  while (i < lines.length) {
    const line = lines[i]
    if (isBlank(line)) {
      sawBlank = true
      i++
      continue
    }
    if (sawBlank && blocks.length) blankBetween = true
    sawBlank = false
    const indent = indentOf(line)

    if (indent >= 4) {
      let end = i
      const body: string[] = []
      for (let j = i; j < lines.length && (isBlank(lines[j]) || indentOf(lines[j]) >= 4); j++) {
        body.push(stripColumns(lines[j], 4).text)
        if (!isBlank(lines[j])) end = j + 1
      }
      blocks.push({ type: 'code', lang: '', text: body.slice(0, end - i).join('\n'), line: line.n })
      i = end
      continue
    }

    const text = stripColumns(line, indent).text
    const fence = openFence(text)
    if (fence) {
      const body: string[] = []
      let j = i + 1
      for (; j < lines.length; j++) {
        const inner = lines[j]
        const innerIndent = indentOf(inner)
        if (innerIndent <= 3 && closesFence(stripColumns(inner, innerIndent).text, fence.marker)) {
          j++
          break
        }
        body.push(stripColumns(inner, indent).text)
      }
      blocks.push({ type: 'code', lang: fence.lang, text: body.join('\n'), line: line.n })
      i = j
      continue
    }

    const atx = ATX.exec(text)
    if (atx) {
      const content = text
        .slice(atx[0].length)
        .replace(/(?:^|[ \t]+)#+[ \t]*$/, '')
        .trim()
      const heading: Block = { type: 'heading', level: atx[1].length, children: [], line: line.n }
      inline(content, (c) => (heading.children = c))
      blocks.push(heading)
      i++
      continue
    }

    if (HR.test(text)) {
      blocks.push({ type: 'hr', line: line.n })
      i++
      continue
    }

    if (text.startsWith('>')) {
      const inner: Line[] = []
      let fenceOpen: string | null = null
      let j = i
      for (; j < lines.length && !isBlank(lines[j]); j++) {
        const l = lines[j]
        const lIndent = indentOf(l)
        const stripped = stripColumns(l, Math.min(lIndent, 3))
        if (lIndent <= 3 && stripped.text.startsWith('>')) {
          const afterMarker = { text: stripped.text.slice(1), col: stripped.col + 1, n: l.n }
          const content = /^[ \t]/.test(afterMarker.text)
            ? stripColumns(afterMarker, 1)
            : afterMarker
          inner.push(content)
          fenceOpen = trackFence(fenceOpen, content)
        } else if (lazyContinues(inner, fenceOpen, l)) {
          inner.push(stripColumns(l, lIndent))
        } else break
      }
      const parsed = parseBlocks(inner, refs, pending)
      blocks.push({ type: 'blockquote', children: parsed.blocks, line: line.n })
      i = j
      continue
    }

    if (text.startsWith('<!--')) {
      let j = i
      while (
        j < lines.length &&
        !lines[j].text.includes('-->', j === i ? lines[j].text.indexOf('<!--') + 4 : 0)
      ) {
        j++
      }
      const end = Math.min(j, lines.length - 1)
      const body = lines.slice(i, end + 1).map((l, k) => (k === 0 ? text : l.text))
      blocks.push({ type: 'comment', text: body.join('\n'), line: line.n })
      i = end + 1
      continue
    }

    const marker = listMarker(text)
    if (marker) {
      const list = parseList(lines, i, refs, pending)
      blocks.push(list.block)
      i = list.next
      continue
    }

    if (tableStarts(lines, i)) {
      const table = parseTable(lines, i, inline)
      blocks.push(table.block)
      i = table.next
      continue
    }

    // A paragraph, which may turn out to be a setext heading or be cut short by a table.
    const para: string[] = [text]
    let j = i + 1
    let setext = 0
    for (; j < lines.length; j++) {
      const l = lines[j]
      if (isBlank(l)) break
      const lIndent = indentOf(l)
      const lText = stripColumns(l, lIndent).text
      if (lIndent <= 3) {
        const underline = SETEXT.exec(lText)
        if (underline) {
          setext = underline[1][0] === '=' ? 1 : 2
          j++
          break
        }
        if (tableStarts(lines, j) || interruptsParagraph(lText)) break
      }
      para.push(lText)
    }
    let start = 0
    while (start < para.length) {
      const def = REF_DEFINITION.exec(para[start])
      if (!def) break
      const label = normalizeLabel(def[1])
      if (!refs.has(label)) {
        refs.set(label, {
          href: unescapeMarkdown(def[2] ?? def[3]),
          title: unescapeMarkdown(def[4] ?? def[5] ?? def[6] ?? '')
        })
      }
      start++
    }
    const content = para
      .slice(start)
      .join('\n')
      .replace(/[ \t]+$/, '')
    if (content) {
      const firstLine = lines[i + start].n
      const block: Block = setext
        ? { type: 'heading', level: setext, children: [], line: firstLine }
        : { type: 'paragraph', children: [], line: firstLine }
      inline(content, (c) => (block.children = c))
      blocks.push(block)
    }
    i = j
  }
  return { blocks, blankBetween }
}

function parseList(
  lines: Line[],
  start: number,
  refs: Refs,
  pending: (() => void)[]
): { block: Block; next: number } {
  const first = listMarker(stripColumns(lines[start], indentOf(lines[start])).text)!
  const items: ListItem[] = []
  let tight = true
  let i = start
  let next = lines.length
  for (;;) {
    const line = lines[i]
    const indent = indentOf(line)
    const stripped = stripColumns(line, indent)
    const marker = listMarker(stripped.text)!
    const after: Line = {
      text: stripped.text.slice(marker.width),
      col: stripped.col + marker.width,
      n: line.n
    }
    let contentCol: number
    let firstContent: Line
    if (isBlank(after)) {
      contentCol = indent + marker.width + 1
      firstContent = { text: '', col: after.col, n: line.n }
    } else {
      const spaces = indentOf(after)
      const take = spaces >= 5 ? 1 : spaces
      contentCol = indent + marker.width + take
      firstContent = stripColumns(after, take)
    }
    const itemLines: Line[] = [firstContent]
    const startsBlank = isBlank(firstContent)
    let fenceOpen = trackFence(null, firstContent)
    let j = i + 1
    for (; j < lines.length; j++) {
      const l = lines[j]
      if (isBlank(l)) {
        if (startsBlank && itemLines.length === 1) break
        itemLines.push(stripColumns(l, contentCol))
        continue
      }
      const lIndent = indentOf(l)
      if (lIndent >= contentCol) {
        const content = stripColumns(l, contentCol)
        itemLines.push(content)
        fenceOpen = trackFence(fenceOpen, content)
        continue
      }
      if (startsBlank && itemLines.length === 1) break
      if (lazyContinues(itemLines, fenceOpen, l)) {
        itemLines.push(stripColumns(l, lIndent))
        continue
      }
      break
    }
    let trailing = 0
    while (itemLines.length > 1 && isBlank(itemLines[itemLines.length - 1])) {
      itemLines.pop()
      trailing++
    }
    // A task marker is taken off the item's first line before its blocks are parsed, and kept
    // only when that line still starts a paragraph.
    const task = /^\[([ xX])\][ \t]+(?=\S)/.exec(firstContent.text)
    let parsed: ReturnType<typeof parseBlocks> | null = null
    let taskState: ListItem['task'] = null
    if (task) {
      const marked = [
        {
          text: firstContent.text.slice(task[0].length),
          col: firstContent.col + task[0].length,
          n: firstContent.n
        },
        ...itemLines.slice(1)
      ]
      const attempt = parseBlocks(marked, refs, pending)
      const head = attempt.blocks[0]
      if (head?.type === 'paragraph' && head.line === firstContent.n) {
        parsed = attempt
        taskState = { checked: task[1] !== ' ', line: line.n }
      }
    }
    parsed ??= parseBlocks(itemLines, refs, pending)
    if (parsed.blankBetween) tight = false
    const item: ListItem = { children: parsed.blocks, task: taskState, line: line.n }
    items.push(item)
    const nextLine = lines[j]
    const nextIndent = nextLine ? indentOf(nextLine) : 0
    const nextText = nextLine ? stripColumns(nextLine, nextIndent).text : ''
    const nextMarker =
      nextLine && nextIndent <= 3 && !HR.test(nextText) ? listMarker(nextText) : null
    if (nextMarker && nextMarker.kind === first.kind) {
      if (trailing > 0) tight = false
      i = j
      continue
    }
    next = j - trailing
    break
  }
  return {
    block: {
      type: 'list',
      ordered: first.ordered,
      start: first.start,
      tight,
      items,
      line: lines[start].n
    },
    next
  }
}

function parseTable(
  lines: Line[],
  start: number,
  inline: (raw: string, assign: (c: ReturnType<typeof parseInline>) => void) => void
): { block: Block; next: number } {
  const cellsOf = (l: Line): string[] => splitRow(stripColumns(l, indentOf(l)).text)
  const head = cellsOf(lines[start])
  const align: Align[] = cellsOf(lines[start + 1]).map((cell) => {
    const left = cell.startsWith(':')
    const right = cell.endsWith(':')
    return left && right ? 'center' : right ? 'right' : left ? 'left' : null
  })
  const table: Extract<Block, { type: 'table' }> = {
    type: 'table',
    align,
    head: [],
    rows: [],
    line: lines[start].n
  }
  const fill = (cells: string[], target: ReturnType<typeof parseInline>[]): void => {
    for (let c = 0; c < head.length; c++) {
      target.push([])
      inline(cells[c] ?? '', (parsed) => (target[c] = parsed))
    }
  }
  fill(head, table.head)
  let j = start + 2
  for (; j < lines.length; j++) {
    const l = lines[j]
    if (isBlank(l)) break
    const lIndent = indentOf(l)
    const text = stripColumns(l, Math.min(lIndent, 3)).text
    if (lIndent <= 3 && (interruptsParagraph(text) || HR.test(text))) break
    const row: ReturnType<typeof parseInline>[] = []
    fill(cellsOf(l), row)
    table.rows.push(row)
  }
  return { block: table, next: j }
}

function tableStarts(lines: Line[], i: number): boolean {
  const head = lines[i]
  const delimiter = lines[i + 1]
  if (!head || !delimiter || indentOf(head) > 3 || indentOf(delimiter) > 3) return false
  const headText = stripColumns(head, indentOf(head)).text
  const delimiterText = stripColumns(delimiter, indentOf(delimiter)).text
  if (!/(^|[^\\])\|/.test(headText) || !delimiterText.includes('|')) return false
  if (!TABLE_DELIMITER.test(delimiterText)) return false
  return splitRow(headText).length === splitRow(delimiterText).length
}

// Cells of a table row. `\|` is a literal pipe, also inside a code span, as GFM has it.
function splitRow(text: string): string[] {
  let row = text.trim()
  if (row.startsWith('|')) row = row.slice(1)
  if (row.endsWith('|') && !row.endsWith('\\|')) row = row.slice(0, -1)
  const cells: string[] = []
  let cell = ''
  for (let k = 0; k < row.length; k++) {
    if (row[k] === '\\' && row[k + 1] === '|') {
      cell += '|'
      k++
    } else if (row[k] === '|') {
      cells.push(cell.trim())
      cell = ''
    } else cell += row[k]
  }
  cells.push(cell.trim())
  return cells
}

interface Marker {
  kind: string
  ordered: boolean
  start: number
  width: number
}

function listMarker(text: string): Marker | null {
  const bullet = BULLET.exec(text)
  if (bullet) return { kind: bullet[1], ordered: false, start: 1, width: 1 }
  const ordered = ORDERED.exec(text)
  if (ordered) {
    return {
      kind: ordered[2],
      ordered: true,
      start: Number(ordered[1]),
      width: ordered[0].length
    }
  }
  return null
}

function openFence(text: string): { marker: string; lang: string } | null {
  const match = FENCE.exec(text)
  if (!match) return null
  if (match[1][0] === '`' && match[2].includes('`')) return null
  return { marker: match[1], lang: unescapeMarkdown(match[2].split(/[ \t]/)[0] ?? '') }
}

function closesFence(text: string, marker: string): boolean {
  const match = /^(`{3,}|~{3,})[ \t]*$/.exec(text)
  return !!match && match[1][0] === marker[0] && match[1].length >= marker.length
}

// Follows whether a run of container lines is inside a fenced code block, which no lazy
// continuation line may join.
function trackFence(open: string | null, line: Line): string | null {
  const indent = indentOf(line)
  if (indent > 3) return open
  const text = stripColumns(line, indent).text
  if (open) return closesFence(text, open) ? null : open
  return openFence(text)?.marker ?? null
}

// Whether a line too shallow for its container still joins it as the continuation of an open
// paragraph, CommonMark's laziness rule.
function lazyContinues(inner: Line[], fenceOpen: string | null, line: Line): boolean {
  const last = inner[inner.length - 1]
  if (!last || isBlank(last) || fenceOpen) return false
  const lastIndent = indentOf(last)
  if (lastIndent >= 4) return false
  const lastText = stripColumns(last, lastIndent).text
  if (ATX.test(lastText) || HR.test(lastText) || openFence(lastText) || SETEXT.test(lastText)) {
    return false
  }
  const indent = indentOf(line)
  const text = stripColumns(line, indent).text
  return !(indent <= 3 && (interruptsParagraph(text) || listMarker(text) || HR.test(text)))
}

function interruptsParagraph(text: string): boolean {
  if (openFence(text) || ATX.test(text) || HR.test(text)) return true
  if (text.startsWith('>') || text.startsWith('<!--')) return true
  const marker = listMarker(text)
  if (!marker) return false
  const rest = text.slice(marker.width)
  return /[^ \t]/.test(rest) && (!marker.ordered || marker.start === 1)
}

function isBlank(line: Line): boolean {
  return /^[ \t]*$/.test(line.text)
}

function indentOf(line: Line): number {
  let col = line.col
  for (const ch of line.text) {
    if (ch === ' ') col++
    else if (ch === '\t') col += 4 - (col % 4)
    else break
  }
  return col - line.col
}

// Removes up to `columns` of leading whitespace, splitting a tab that straddles the edge.
function stripColumns(line: Line, columns: number): Line {
  let col = line.col
  let k = 0
  while (k < line.text.length && col - line.col < columns) {
    const ch = line.text[k]
    if (ch === ' ') {
      col++
      k++
    } else if (ch === '\t') {
      const width = 4 - (col % 4)
      if (col - line.col + width > columns) {
        const over = col - line.col + width - columns
        return {
          text: ' '.repeat(over) + line.text.slice(k + 1),
          col: line.col + columns,
          n: line.n
        }
      }
      col += width
      k++
    } else break
  }
  return { text: line.text.slice(k), col, n: line.n }
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// Editing commands of the scratchpad's source editor. Each one rewrites only the lines or the
// range it acts on and returns the text with its new selection, so markdown the human did not
// touch is never rewritten. No DOM here, so node --test runs it as is.

export interface EditState {
  text: string
  start: number
  end: number
}

export interface Range {
  start: number
  end: number
}

// Optional quote prefixes, indent, marker, the spacing after it, and an optional task box. The
// spacing may be empty at the end of a line, so a bare `-` still reads as an empty item.
const LIST_LINE =
  /^((?:[ \t]*>[ \t]?)*)([ \t]*)([-*+]|(\d{1,9})([.)]))([ \t]+|$)(\[[ xX]\](?:[ \t]+|$))?/
const TASK_BOX = /^((?:[ \t]*>[ \t]?)*[ \t]*(?:[-*+]|\d{1,9}[.)])[ \t]+\[)([ xX])\]/
const HEADING = /^(#{1,6})(?:[ \t]+|$)/
const QUOTE = /^>[ \t]?/
const QUOTE_PREFIX = /^(?:[ \t]*>[ \t]?)+/
const FENCE = /^[ \t]{0,3}(`{3,}|~{3,})/

export type ListKind = 'bullet' | 'numbered' | 'task'

interface ListMatch {
  quote: string
  indent: string
  marker: string
  number: number | null
  delimiter: string
  task: boolean
  // Columns from the indent to where the item's text starts, the box not counted.
  markerWidth: number
  // Everything before the item's content.
  prefixLength: number
}

function matchList(line: string): ListMatch | null {
  const match = LIST_LINE.exec(line)
  if (!match) return null
  return {
    quote: match[1],
    indent: match[2],
    marker: match[3],
    number: match[4] === undefined ? null : Number(match[4]),
    delimiter: match[5] ?? '',
    task: match[7] !== undefined,
    markerWidth: match[3].length + Math.max(1, match[6].length),
    prefixLength: match[0].length
  }
}

function listKind(match: ListMatch): ListKind {
  if (match.task) return 'task'
  return match.number === null ? 'bullet' : 'numbered'
}

function lineStartOf(text: string, pos: number): number {
  return text.lastIndexOf('\n', pos - 1) + 1
}

function lineEndOf(text: string, pos: number): number {
  const end = text.indexOf('\n', pos)
  return end === -1 ? text.length : end
}

interface Line {
  start: number
  text: string
}

// The whole lines a selection touches. A selection ending at the very start of a line leaves that
// line out, as a triple-click or a drag down to the next line selects it.
function selectedLines(state: EditState): Line[] {
  const from = lineStartOf(state.text, state.start)
  let to = state.end
  if (to > state.start && to === lineStartOf(state.text, to)) to -= 1
  const lines: Line[] = []
  let start = from
  for (;;) {
    const end = lineEndOf(state.text, start)
    lines.push({ start, text: state.text.slice(start, end) })
    if (end >= Math.max(to, from) || end >= state.text.length) break
    start = end + 1
  }
  return lines
}

// One line's edit: its first `cut` characters become `prefix`.
interface LineEdit {
  cut: number
  prefix: string
}

// Rewrites the start of each line and carries the selection along: a position past the replaced
// prefix moves with its text, one inside it lands right after the new prefix. A selection that
// starts at a line start keeps starting there, so whole selected lines stay selected.
function editLines(state: EditState, lines: Line[], edits: (LineEdit | null)[]): EditState {
  let text = state.text
  let start = state.start
  let end = state.end
  const anchored = state.start !== state.end && state.start === lineStartOf(text, state.start)
  for (let index = lines.length - 1; index >= 0; index--) {
    const edit = edits[index]
    if (!edit) continue
    const lineStart = lines[index].start
    const delta = edit.prefix.length - edit.cut
    text = text.slice(0, lineStart) + edit.prefix + text.slice(lineStart + edit.cut)
    const move = (pos: number): number => {
      if (pos < lineStart) return pos
      if (pos >= lineStart + edit.cut) return pos + delta
      return lineStart + edit.prefix.length
    }
    start = anchored && start === lineStart ? start : move(start)
    end = move(end)
  }
  return { text, start, end }
}

function isBlank(line: string): boolean {
  return line.trim() === ''
}

// Blank lines are skipped in a selection of several lines, so a list toggled over paragraphs does
// not leave stray markers between them.
function targetLines(lines: Line[]): number[] {
  const indexes = lines.map((_, index) => index)
  if (lines.length === 1) return indexes
  return indexes.filter((index) => !isBlank(lines[index].text))
}

function countRun(text: string, from: number, step: 1 | -1, char: string): number {
  let count = 0
  for (let at = step === 1 ? from : from - 1; text[at] === char; at += step) count++
  return count
}

// Wraps or unwraps the selection with an inline mark. `**` and `*` share a character, so whether
// a mark is present is read from the runs of `*` on both sides: two or more is bold, an odd count
// is italic, which keeps `***both***` toggling one mark at a time.
function toggleStars(state: EditState, width: 1 | 2): EditState {
  let { start, end } = state
  const { text } = state
  while (start < end && text[start] === '*' && text[end - 1] === '*' && end - start > 2) {
    start++
    end--
  }
  const left = countRun(text, start, -1, '*')
  const right = countRun(text, end, 1, '*')
  const present = width === 2 ? left >= 2 && right >= 2 : left % 2 === 1 && right % 2 === 1
  if (present) {
    return {
      text: text.slice(0, start - width) + text.slice(start, end) + text.slice(end + width),
      start: start - width,
      end: end - width
    }
  }
  const mark = '*'.repeat(width)
  const inner = text.slice(state.start, state.end)
  return {
    text: text.slice(0, state.start) + mark + inner + mark + text.slice(state.end),
    start: state.start + width,
    end: state.end + width
  }
}

export function toggleBold(state: EditState): EditState {
  return toggleStars(state, 2)
}

export function toggleItalic(state: EditState): EditState {
  return toggleStars(state, 1)
}

// Sets every selected line to a heading of `level`, or removes it when all already are one.
export function toggleHeading(state: EditState, level: number): EditState {
  const lines = selectedLines(state)
  const targets = targetLines(lines)
  const all = targets.every((index) => HEADING.exec(lines[index].text)?.[1].length === level)
  const edits = lines.map((line, index): LineEdit | null => {
    if (!targets.includes(index)) return null
    const cut = HEADING.exec(line.text)?.[0].length ?? 0
    return { cut, prefix: all ? '' : `${'#'.repeat(level)} ` }
  })
  return editLines(state, lines, edits)
}

// Turns the selected lines into a list of `kind`, replacing any other list marker, or removes the
// marker when every line already is that kind. Numbers count from 1 per indent.
export function toggleList(state: EditState, kind: ListKind): EditState {
  const lines = selectedLines(state)
  const targets = targetLines(lines)
  const matches = lines.map((line) => matchList(line.text))
  const all = targets.every((index) => {
    const match = matches[index]
    return match !== null && listKind(match) === kind
  })
  const counters = new Map<string, number>()
  const edits = lines.map((line, index): LineEdit | null => {
    if (!targets.includes(index)) return null
    const match = matches[index]
    const quote = match?.quote ?? QUOTE_PREFIX.exec(line.text)?.[0] ?? ''
    const indent = match?.indent ?? /^[ \t]*/.exec(line.text.slice(quote.length))?.[0] ?? ''
    const cut = match ? match.prefixLength : quote.length + indent.length
    if (all) return { cut, prefix: quote + indent }
    let marker = '- '
    if (kind === 'task') marker = '- [ ] '
    if (kind === 'numbered') {
      const number = (counters.get(indent) ?? 0) + 1
      counters.set(indent, number)
      marker = `${number}. `
    }
    return { cut, prefix: quote + indent + marker }
  })
  return editLines(state, lines, edits)
}

// Quotes the selected lines, or unquotes them one level when all already are quoted.
export function toggleQuote(state: EditState): EditState {
  const lines = selectedLines(state)
  const targets = targetLines(lines)
  const all = targets.every((index) => QUOTE.test(lines[index].text))
  const edits = lines.map((line, index): LineEdit | null => {
    if (!targets.includes(index)) return null
    if (all) return { cut: QUOTE.exec(line.text)?.[0].length ?? 0, prefix: '' }
    return { cut: 0, prefix: '> ' }
  })
  return editLines(state, lines, edits)
}

// Fences the selected lines as a code block, or removes the fences when the lines are already
// fenced, by fence lines just outside them or as their own first and last line.
export function toggleCodeBlock(state: EditState): EditState {
  const { text } = state
  const lines = selectedLines(state)
  const first = lines[0]
  const last = lines[lines.length - 1]
  const blockEnd = last.start + last.text.length
  const removeLines = (above: Line, below: Line): EditState => {
    const aboveEnd = above.start + above.text.length + 1
    const belowStart = below.start - 1
    const belowEnd = below.start + below.text.length
    const next =
      text.slice(0, above.start) + text.slice(aboveEnd, belowStart) + text.slice(belowEnd)
    const removed = aboveEnd - above.start
    const clamp = (pos: number): number =>
      Math.min(Math.max(pos - removed, above.start), belowStart - removed)
    return { text: next, start: clamp(state.start), end: clamp(state.end) }
  }
  if (lines.length >= 2 && FENCE.test(first.text) && FENCE.test(last.text)) {
    return removeLines(first, last)
  }
  if (first.start > 0 && blockEnd < text.length) {
    const aboveStart = lineStartOf(text, first.start - 1)
    const above = { start: aboveStart, text: text.slice(aboveStart, first.start - 1) }
    const below = {
      start: blockEnd + 1,
      text: text.slice(blockEnd + 1, lineEndOf(text, blockEnd + 1))
    }
    if (FENCE.test(above.text) && FENCE.test(below.text)) return removeLines(above, below)
  }
  const next = `${text.slice(0, first.start)}\`\`\`\n${text.slice(first.start, blockEnd)}\n\`\`\`${text.slice(blockEnd)}`
  return { text: next, start: state.start + 4, end: state.end + 4 }
}

// Inserts `block` as its own paragraph after the line holding the selection's end, with a blank
// line on each side where text touches it, and selects `select` inside the block.
function insertBlock(state: EditState, block: string, select: Range): EditState {
  const { text } = state
  const at = lineEndOf(text, state.end)
  const lineStart = lineStartOf(text, at)
  let before = ''
  if (!isBlank(text.slice(lineStart, at))) before = '\n\n'
  else if (lineStart > 0 && !isBlank(text.slice(lineStartOf(text, lineStart - 1), lineStart - 1)))
    before = '\n'
  let after = ''
  if (at < text.length) {
    const nextLine = text.slice(at + 1, lineEndOf(text, at + 1))
    if (!isBlank(nextLine)) after = '\n'
  }
  const offset = at + before.length
  return {
    text: text.slice(0, at) + before + block + after + text.slice(at),
    start: offset + select.start,
    end: offset + select.end
  }
}

const TABLE_TEMPLATE =
  '| Column 1 | Column 2 | Column 3 |\n| --- | --- | --- |\n|  |  |  |\n|  |  |  |'

export function insertTable(state: EditState): EditState {
  return insertBlock(state, TABLE_TEMPLATE, { start: 2, end: 10 })
}

// Enter on a list line: continues the list with the same indent and marker, the next number for a
// numbered item and an open box for a task. Enter on an empty item removes its marker, which ends
// the list. Null when the caret is not after a list marker, so the textarea inserts its own newline.
export function enterInList(state: EditState): EditState | null {
  if (state.start !== state.end) return null
  const { text, start } = state
  const lineStart = lineStartOf(text, start)
  const line = text.slice(lineStart, lineEndOf(text, start))
  const match = matchList(line)
  if (!match || start - lineStart < match.prefixLength) return null
  if (isBlank(line.slice(match.prefixLength))) {
    const lineEnd = lineStart + line.length
    const keep = match.quote
    return {
      text: text.slice(0, lineStart) + keep + text.slice(lineEnd),
      start: lineStart + keep.length,
      end: lineStart + keep.length
    }
  }
  const marker = match.number === null ? match.marker : `${match.number + 1}${match.delimiter}`
  const continuation = `\n${match.quote}${match.indent}${marker} ${match.task ? '[ ] ' : ''}`
  const caret = start + continuation.length
  return {
    text: text.slice(0, start) + continuation + text.slice(start).replace(/^[ \t]+/, ''),
    start: caret,
    end: caret
  }
}

function leadingSpace(line: string): number {
  return /^[ \t]*/.exec(line)?.[0].length ?? 0
}

// The nearest list line above `lineStart` that `accept` takes, skipping blank lines and stopping
// at a line that is neither a list item nor indented under one.
function listLineAbove(
  text: string,
  lineStart: number,
  accept: (match: ListMatch) => boolean
): ListMatch | null {
  let end = lineStart - 1
  while (end >= 0) {
    const start = lineStartOf(text, end)
    const line = text.slice(start, end)
    end = start - 1
    if (isBlank(line)) continue
    const match = matchList(line)
    if (match && accept(match)) return match
    if (!match && leadingSpace(line) === 0) return null
  }
  return null
}

// Tab and Shift+Tab. A list line indents to the content column of the item above at its level,
// so it nests under a `1. ` as well as under a `- `, and outdents to its parent's indent; any
// other line moves by two spaces. Every selected line shifts by the same amount, which keeps
// nested items where they are relative to the first. Null on a single line that is no list
// item, so Tab there still moves focus out of the editor.
export function indentLines(state: EditState, direction: 1 | -1): EditState | null {
  const lines = selectedLines(state)
  const first = lines.find((line) => !isBlank(line.text)) ?? lines[0]
  const match = matchList(first.text)
  if (lines.length === 1 && !match) return null
  const current = match ? match.indent.length : leadingSpace(first.text)
  let shift = 2
  if (match && direction === 1) {
    const sibling = listLineAbove(
      state.text,
      first.start,
      (above) => above.indent.length <= current
    )
    if (sibling && sibling.indent.length === current) {
      shift = sibling.markerWidth
    }
  } else if (match) {
    const parent = listLineAbove(state.text, first.start, (above) => above.indent.length < current)
    shift = current - (parent ? parent.indent.length : 0)
  }
  if (direction === -1) shift = Math.min(shift, current)
  if (shift <= 0) return state
  const edits = lines.map((line): LineEdit | null => {
    if (isBlank(line.text)) return null
    const quote = matchList(line.text)?.quote ?? ''
    const indent = leadingSpace(line.text.slice(quote.length))
    if (direction === 1) return { cut: quote.length, prefix: quote + ' '.repeat(shift) }
    const keep = line.text.slice(quote.length, quote.length + Math.max(0, indent - shift))
    return { cut: quote.length + indent, prefix: quote + keep }
  })
  return editLines(state, lines, edits)
}

// Case-insensitive plain-text matches, not overlapping, in order.
export function findMatches(text: string, query: string): Range[] {
  if (!query) return []
  const haystack = text.toLowerCase()
  const needle = query.toLowerCase()
  const matches: Range[] = []
  for (
    let at = haystack.indexOf(needle);
    at !== -1;
    at = haystack.indexOf(needle, at + needle.length)
  ) {
    matches.push({ start: at, end: at + needle.length })
  }
  return matches
}

// The first match at or after `pos`, wrapping to the first one; -1 when there is none.
export function matchFrom(matches: Range[], pos: number): number {
  if (!matches.length) return -1
  const index = matches.findIndex((match) => match.start >= pos)
  return index === -1 ? 0 : index
}

// Inserts an image's markdown at `pos`, on a line of its own when `pos` is inside a line, and puts
// the caret after it, so several images inserted in a row each get their own line.
export function insertImageAt(text: string, pos: number, src: string): EditState {
  const at = Math.max(0, Math.min(pos, text.length))
  const before = at > 0 && text[at - 1] !== '\n' ? '\n' : ''
  const after = at < text.length && text[at] !== '\n' ? '\n' : ''
  const image = `${before}![](${src})`
  const caret = at + image.length
  return { text: text.slice(0, at) + image + after + text.slice(at), start: caret, end: caret }
}

// Flips the task box on one 0-based line between `[ ]` and `[x]`, leaving every other byte as it
// is. The text comes back unchanged when that line holds no task box.
export function toggleTaskAtLine(text: string, line: number): string {
  if (line < 0) return text
  let start = 0
  for (let index = 0; index < line; index++) {
    const next = text.indexOf('\n', start)
    if (next === -1) return text
    start = next + 1
  }
  const lineText = text.slice(start, lineEndOf(text, start))
  const match = TASK_BOX.exec(lineText)
  if (!match) return text
  const at = start + match[1].length
  const mark = match[2] === ' ' ? 'x' : ' '
  return text.slice(0, at) + mark + text.slice(at + 1)
}

export interface LineFormat {
  heading: number
  list: ListKind | null
  quote: boolean
}

// What the line holding `pos` is, for the toolbar's pressed states.
export function lineFormat(text: string, pos: number): LineFormat {
  const line = text.slice(lineStartOf(text, pos), lineEndOf(text, pos))
  const list = matchList(line)
  return {
    heading: HEADING.exec(line)?.[1].length ?? 0,
    list: list ? listKind(list) : null,
    quote: QUOTE.test(line)
  }
}

export type EditKind = 'typing' | 'command'

// Undo and redo for the source editor. The textarea's own undo stack does not survive a value set
// from script, so every change records the state before it here instead. Typing within
// `coalesceMs` of the last typing joins one step; any other edit is a step of its own.
export class EditHistory {
  private undoStack: EditState[] = []
  private redoStack: EditState[] = []
  private lastKind: EditKind | null = null
  private lastAt = 0

  private readonly limit: number
  private readonly coalesceMs: number

  constructor(limit = 200, coalesceMs = 500) {
    this.limit = limit
    this.coalesceMs = coalesceMs
  }

  record(before: EditState, kind: EditKind, now = Date.now()): void {
    this.redoStack = []
    const joins =
      kind === 'typing' && this.lastKind === 'typing' && now - this.lastAt < this.coalesceMs
    this.lastKind = kind
    this.lastAt = now
    if (joins) return
    this.undoStack.push({ ...before })
    if (this.undoStack.length > this.limit) this.undoStack.shift()
  }

  undo(current: EditState): EditState | null {
    const previous = this.undoStack.pop()
    if (!previous) return null
    this.redoStack.push({ ...current })
    this.lastKind = null
    return previous
  }

  redo(current: EditState): EditState | null {
    const next = this.redoStack.pop()
    if (!next) return null
    this.undoStack.push({ ...current })
    this.lastKind = null
    return next
  }

  reset(): void {
    this.undoStack = []
    this.redoStack = []
    this.lastKind = null
  }

  get canUndo(): boolean {
    return this.undoStack.length > 0
  }

  get canRedo(): boolean {
    return this.redoStack.length > 0
  }
}

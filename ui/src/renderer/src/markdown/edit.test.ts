// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  EditHistory,
  enterInList,
  findMatches,
  indentLines,
  insertImageAt,
  insertTable,
  lineFormat,
  matchFrom,
  toggleBold,
  toggleCodeBlock,
  toggleHeading,
  toggleItalic,
  toggleList,
  toggleQuote,
  toggleTaskAtLine,
  type EditState
} from './edit.ts'

// `|` marks the caret, `[` and `]` a selection, so a test reads as the text it edits.
function state(marked: string): EditState {
  const caret = marked.indexOf('|')
  if (caret !== -1) {
    const text = marked.slice(0, caret) + marked.slice(caret + 1)
    return { text, start: caret, end: caret }
  }
  const start = marked.indexOf('[')
  const end = marked.indexOf(']', start) - 1
  const text = marked.slice(0, start) + marked.slice(start + 1, end + 1) + marked.slice(end + 2)
  return { text, start, end }
}

function show(result: EditState | null): string | null {
  if (!result) return null
  const { text, start, end } = result
  if (start === end) return text.slice(0, start) + '|' + text.slice(start)
  return `${text.slice(0, start)}[${text.slice(start, end)}]${text.slice(end)}`
}

test('bold wraps a selection and unwraps it again', () => {
  assert.equal(show(toggleBold(state('say [hello] now'))), 'say **[hello]** now')
  assert.equal(show(toggleBold(state('say **[hello]** now'))), 'say [hello] now')
  assert.equal(show(toggleBold(state('say [**hello**] now'))), 'say [hello] now')
})

test('bold on a caret inserts an empty pair, and a second press removes it', () => {
  const once = toggleBold(state('a |b'))
  assert.equal(show(once), 'a **|**b')
  assert.equal(show(toggleBold(once)), 'a |b')
})

test('italic and bold toggle one at a time on shared stars', () => {
  assert.equal(show(toggleItalic(state('[x]'))), '*[x]*')
  assert.equal(show(toggleItalic(state('**[x]**'))), '***[x]***')
  assert.equal(show(toggleItalic(state('***[x]***'))), '**[x]**')
  assert.equal(show(toggleBold(state('***[x]***'))), '*[x]*')
  assert.equal(show(toggleBold(state('*[x]*'))), '***[x]***')
})

test('heading sets, switches and removes the level', () => {
  assert.equal(show(toggleHeading(state('Ti|tle'), 1)), '# Ti|tle')
  assert.equal(show(toggleHeading(state('## Ti|tle'), 1)), '# Ti|tle')
  assert.equal(show(toggleHeading(state('# Ti|tle'), 1)), 'Ti|tle')
  assert.equal(show(toggleHeading(state('|'), 2)), '## |')
})

test('lists prefix every selected line, skipping blank lines, and toggle off', () => {
  assert.equal(show(toggleList(state('[a\n\nb]'), 'bullet')), '[- a\n\n- b]')
  assert.equal(show(toggleList(state('[- a\n- b]'), 'bullet')), '[a\nb]')
  assert.equal(show(toggleList(state('[a\nb\nc]'), 'numbered')), '[1. a\n2. b\n3. c]')
  assert.equal(show(toggleList(state('- a|'), 'task')), '- [ ] a|')
  assert.equal(show(toggleList(state('- [x] a|'), 'task')), 'a|')
  assert.equal(show(toggleList(state('1. a|'), 'bullet')), '- a|')
})

test('a list toggle keeps indent and quote prefixes', () => {
  assert.equal(show(toggleList(state('  a|'), 'bullet')), '  - a|')
  assert.equal(show(toggleList(state('> a|'), 'task')), '> - [ ] a|')
  assert.equal(show(toggleList(state('|'), 'bullet')), '- |')
})

test('quote toggles one level on the selected lines', () => {
  assert.equal(show(toggleQuote(state('[a\nb]'))), '[> a\n> b]')
  assert.equal(show(toggleQuote(state('[> a\n> b]'))), '[a\nb]')
})

test('code block fences the selected lines and unfences them again', () => {
  const fenced = toggleCodeBlock(state('x\n[a\nb]\ny'))
  assert.equal(show(fenced), 'x\n```\n[a\nb]\n```\ny')
  assert.equal(show(toggleCodeBlock(fenced)), 'x\n[a\nb]\ny')
  assert.equal(show(toggleCodeBlock(state('[```\na\n```]'))), '[a]')
  assert.equal(show(toggleCodeBlock(state('|'))), '```\n|\n```')
})

test('a table goes in as its own paragraph with the first header selected', () => {
  assert.equal(
    show(insertTable(state('intro|'))),
    'intro\n\n| [Column 1] | Column 2 | Column 3 |\n| --- | --- | --- |\n|  |  |  |\n|  |  |  |'
  )
  assert.equal(
    show(insertTable(state('|\nafter')))
      .split('\n')
      .slice(-2)
      .join('\n'),
    '\nafter'
  )
})

test('Enter continues a list with the next marker', () => {
  assert.equal(show(enterInList(state('- a|'))), '- a\n- |')
  assert.equal(show(enterInList(state('  * a|'))), '  * a\n  * |')
  assert.equal(show(enterInList(state('9. a|'))), '9. a\n10. |')
  assert.equal(show(enterInList(state('1) a|'))), '1) a\n2) |')
  assert.equal(show(enterInList(state('- [x] done|'))), '- [x] done\n- [ ] |')
  assert.equal(show(enterInList(state('> - a|'))), '> - a\n> - |')
})

test('Enter in the middle of an item moves the rest into the new item', () => {
  assert.equal(show(enterInList(state('- one| two'))), '- one\n- |two')
})

test('Enter on an empty item ends the list', () => {
  assert.equal(show(enterInList(state('- a\n- |'))), '- a\n|')
  assert.equal(show(enterInList(state('- a\n- [ ] |'))), '- a\n|')
  assert.equal(show(enterInList(state('> - |'))), '> |')
})

test('Enter outside a list item is left to the textarea', () => {
  assert.equal(enterInList(state('plain|')), null)
  assert.equal(enterInList(state('|- a')), null)
  assert.equal(enterInList(state('---|')), null)
  assert.equal(enterInList(state('**bold**|')), null)
  assert.equal(enterInList(state('[- a]')), null)
})

test('Tab nests a list item under the content column of the item above', () => {
  assert.equal(show(indentLines(state('- a\n- b|'), 1)), '- a\n  - b|')
  assert.equal(show(indentLines(state('1. a\n- b|'), 1)), '1. a\n   - b|')
  assert.equal(show(indentLines(state('- [ ] a\n- [ ] b|'), 1)), '- [ ] a\n  - [ ] b|')
})

test('Shift+Tab outdents a list item to its parent', () => {
  assert.equal(show(indentLines(state('1. a\n   - b|'), -1)), '1. a\n- b|')
  assert.equal(show(indentLines(state('- a\n  - b\n    - c|'), -1)), '- a\n  - b\n  - c|')
  assert.equal(show(indentLines(state('- a|'), -1)), '- a|')
})

test('Tab moves a whole selection by the same amount', () => {
  assert.equal(show(indentLines(state('- a\n[- b\n  - c]'), 1)), '- a\n[  - b\n    - c]')
  assert.equal(show(indentLines(state('[x\ny]'), 1)), '[  x\n  y]')
  assert.equal(show(indentLines(state('[  x\n y]'), -1)), '[x\ny]')
})

test('Tab on a single plain line is left to the browser', () => {
  assert.equal(indentLines(state('plain|'), 1), null)
})

test('find matches case-insensitively without overlap', () => {
  assert.deepEqual(findMatches('Aaa aA', 'aa'), [
    { start: 0, end: 2 },
    { start: 4, end: 6 }
  ])
  assert.deepEqual(findMatches('abc', ''), [])
  const matches = findMatches('x . x . x', 'x')
  assert.equal(matchFrom(matches, 3), 1)
  assert.equal(matchFrom(matches, 9), 0)
  assert.equal(matchFrom([], 0), -1)
})

test('an image goes on its own line with the caret after it', () => {
  assert.equal(show(insertImageAt('', 0, 'images/a.png')), '![](images/a.png)|')
  assert.equal(show(insertImageAt('ab', 1, 'x.png')), 'a\n![](x.png)|\nb')
  assert.equal(show(insertImageAt('a\n', 2, 'x.png')), 'a\n![](x.png)|')
  const twice = insertImageAt('a', 1, 'x.png')
  assert.equal(show(insertImageAt(twice.text, twice.start, 'y.png')), 'a\n![](x.png)\n![](y.png)|')
})

test('toggleTaskAtLine flips one box and nothing else', () => {
  const source = 'intro *keep*  \n- [ ] one\n  1. [x] two\r\n> - [X] three\n- [ ]no space\n'
  assert.equal(
    toggleTaskAtLine(source, 1),
    'intro *keep*  \n- [x] one\n  1. [x] two\r\n> - [X] three\n- [ ]no space\n'
  )
  assert.equal(
    toggleTaskAtLine(source, 2),
    'intro *keep*  \n- [ ] one\n  1. [ ] two\r\n> - [X] three\n- [ ]no space\n'
  )
  assert.equal(
    toggleTaskAtLine(source, 3),
    'intro *keep*  \n- [ ] one\n  1. [x] two\r\n> - [ ] three\n- [ ]no space\n'
  )
  assert.equal(toggleTaskAtLine(source, 0), source)
  assert.equal(toggleTaskAtLine(source, 99), source)
  assert.equal(toggleTaskAtLine(source, -1), source)
})

test('lineFormat reads the line under the caret', () => {
  assert.deepEqual(lineFormat('## a\n- [ ] b', 2), { heading: 2, list: null, quote: false })
  assert.deepEqual(lineFormat('## a\n- [ ] b', 8), { heading: 0, list: 'task', quote: false })
  assert.deepEqual(lineFormat('> 1. a', 0), { heading: 0, list: 'numbered', quote: true })
})

test('history joins quick typing into one step and keeps commands apart', () => {
  const history = new EditHistory(200, 500)
  const at = (text: string): EditState => ({ text, start: text.length, end: text.length })
  history.record(at(''), 'typing', 0)
  history.record(at('a'), 'typing', 100)
  history.record(at('ab'), 'typing', 200)
  history.record(at('abc'), 'command', 300)
  assert.equal(history.undo(at('**abc**'))?.text, 'abc')
  assert.equal(history.undo(at('abc'))?.text, '')
  assert.equal(history.undo(at('')), null)
  assert.equal(history.redo(at(''))?.text, 'abc')
  assert.equal(history.redo(at('abc'))?.text, '**abc**')
  assert.equal(history.redo(at('**abc**')), null)
})

test('history splits typing after a pause, drops redo on a new edit and is capped', () => {
  const history = new EditHistory(2, 500)
  const at = (text: string): EditState => ({ text, start: 0, end: 0 })
  history.record(at('1'), 'typing', 0)
  history.record(at('2'), 'typing', 1000)
  history.record(at('3'), 'typing', 2000)
  assert.equal(history.undo(at('4'))?.text, '3')
  history.record(at('3'), 'command', 3000)
  assert.equal(history.canRedo, false)
  assert.equal(history.undo(at('x'))?.text, '3')
  assert.equal(history.undo(at('3'))?.text, '2')
  assert.equal(history.undo(at('2')), null)
  history.reset()
  assert.equal(history.canUndo, false)
})

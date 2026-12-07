// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { test } from 'node:test'
import assert from 'node:assert/strict'
import { isMermaidPath, mermaidErrorLine, mermaidFileMarkdown } from './mermaidSource.ts'
import { biblioImageUrl, renderReaderMarkdown } from './readerMarkdown.ts'

test('diagram files are named by their extension', () => {
  assert.equal(isMermaidPath('docs/infra.mmd'), true)
  assert.equal(isMermaidPath('docs/Infra.MERMAID'), true)
  assert.equal(isMermaidPath('docs/infra.md'), false)
  assert.equal(isMermaidPath('docs/mmd'), false)
})

test('a diagram file renders as one mermaid block, whatever backticks it holds', () => {
  const source = 'flowchart LR\n  a["````"] --> b\n'
  const markdown = mermaidFileMarkdown(source)
  assert.ok(markdown.startsWith('`````mermaid\n'))
  const html = renderReaderMarkdown(markdown, 'docs/infra.mmd', biblioImageUrl('/p'))
  assert.equal(html.match(/class="md-mermaid"/g)?.length, 1)
  assert.match(html, /data-source="flowchart LR\n {2}a\[&quot;````&quot;\] --&gt; b"/)
})

test('a render error shows its first line only', () => {
  assert.equal(
    mermaidErrorLine(new Error('Parse error on line 2:\n...a -->\n-----^\nExpecting NODE')),
    'Parse error on line 2:'
  )
  assert.equal(mermaidErrorLine('\n  Lexical error  \n'), 'Lexical error')
  assert.equal(mermaidErrorLine(undefined), 'This diagram could not be drawn.')
})

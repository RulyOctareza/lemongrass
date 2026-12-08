// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  biblioImageUrl,
  classifyReaderLink,
  headingAnchor,
  projectImageUrl,
  renderReaderMarkdown,
  resolveDocRelative
} from './readerMarkdown.ts'

const DOC = 'scratchpad/archive/some-task/prd.md'

function render(source: string): string {
  return renderReaderMarkdown(source, DOC, biblioImageUrl('/home/someone/project'))
}

test('tables render with their alignment', () => {
  const html = render('| a | b |\n|:-|-:|\n| 1 | 2 |')
  assert.match(html, /<table>/)
  assert.match(html, /<th align="left">a<\/th>/)
  assert.match(html, /<td align="right">2<\/td>/)
})

test('task items draw a checkbox and never a native input', () => {
  const html = render('- [ ] open\n- [x] done\n\n1. [ ] loose\n\n   second paragraph')
  assert.doesNotMatch(html, /<input/)
  assert.equal(html.match(/class="md-check"/g)?.length, 2)
  assert.equal(html.match(/class="md-check checked"/g)?.length, 1)
})

test('relative images load through biblio-image against the doc folder', () => {
  const html = render('![shot](images/a%20b.png "t")')
  const src = /src="([^"]+)"/.exec(html)?.[1] ?? ''
  const url = new URL(src.replace(/&amp;/g, '&'))
  assert.equal(url.protocol, 'biblio-image:')
  assert.equal(url.searchParams.get('f'), 'scratchpad/archive/some-task/images/a b.png')
  assert.equal(url.searchParams.get('p'), '/home/someone/project')
  assert.match(html, /data-image-path="scratchpad\/archive\/some-task\/images\/a b\.png"/)
  assert.match(html, /alt="shot"/)
  assert.match(html, /title="t"/)
})

test('an image climbing above biblio renders as text', () => {
  const html = render('![gone](../../../../outside.png)')
  assert.doesNotMatch(html, /<img/)
  assert.match(html, /md-image-missing">gone</)
})

test('an image with a scheme keeps its src', () => {
  const html = render('![x](https://example.invalid/x.png)')
  assert.match(html, /src="https:\/\/example.invalid\/x.png"/)
  assert.doesNotMatch(html, /data-image-path=/)
})

test('headings carry unique GitHub-style anchors', () => {
  const html = render('## Plans & phases\n\n## Plans & phases\n\n#### `code` Title')
  assert.match(html, /<h2 data-anchor="plans--phases">/)
  assert.match(html, /<h2 data-anchor="plans--phases-1">/)
  assert.match(html, /<h4 data-anchor="code-title">/)
  assert.equal(headingAnchor('Design decisions'), 'design-decisions')
})

test('resolveDocRelative walks up and refuses to leave biblio', () => {
  assert.equal(resolveDocRelative('books/a/b.md', '../c/d.md'), 'books/c/d.md')
  assert.equal(resolveDocRelative('books/a/b.md', './e.md'), 'books/a/e.md')
  assert.equal(resolveDocRelative('books/a/b.md', '../../../x.md'), null)
})

test('reader links never navigate the app', () => {
  assert.deepEqual(classifyReaderLink(DOC, 'https://example.invalid/a'), {
    kind: 'external',
    url: 'https://example.invalid/a'
  })
  assert.deepEqual(classifyReaderLink(DOC, 'mailto:a@example.invalid'), {
    kind: 'external',
    url: 'mailto:a@example.invalid'
  })
  assert.deepEqual(classifyReaderLink(DOC, '#plans'), { kind: 'anchor', anchor: 'plans' })
  assert.deepEqual(classifyReaderLink(DOC, 'notes.md#idea'), {
    kind: 'doc',
    path: 'scratchpad/archive/some-task/notes.md',
    anchor: 'idea'
  })
  assert.deepEqual(classifyReaderLink(DOC, 'javascript:alert(1)'), { kind: 'none' })
  assert.deepEqual(classifyReaderLink(DOC, 'file:///etc/passwd'), { kind: 'none' })
  assert.deepEqual(classifyReaderLink(DOC, '/abs/path.md'), { kind: 'none' })
  assert.deepEqual(classifyReaderLink(DOC, '../../../../../x.md'), { kind: 'none' })
})

test('a project file resolves images through project-file against its own folder', () => {
  const html = renderReaderMarkdown(
    '![logo](../assets/logo.png)',
    'docs/guide/README.md',
    projectImageUrl('/home/someone/project')
  )
  const src = /src="([^"]+)"/.exec(html)?.[1] ?? ''
  const url = new URL(src.replace(/&amp;/g, '&'))
  assert.equal(url.protocol, 'project-file:')
  assert.equal(url.searchParams.get('f'), 'docs/assets/logo.png')
  assert.deepEqual(classifyReaderLink('docs/guide/README.md', '../../CONTRIBUTING.md'), {
    kind: 'doc',
    path: 'CONTRIBUTING.md',
    anchor: ''
  })
})

test('a mermaid fence becomes a placeholder holding its source as code', () => {
  const html = render('```mermaid\nflowchart LR\n  a["x < y"] --> b\n```\n\n```js\nlet a\n```')
  assert.match(
    html,
    /<div class="md-mermaid" data-source="flowchart LR\n {2}a\[&quot;x &lt; y&quot;\] --&gt; b">/
  )
  assert.match(
    html,
    /<pre><code>flowchart LR\n {2}a\[&quot;x &lt; y&quot;\] --&gt; b<\/code><\/pre><\/div>/
  )
  assert.equal(html.match(/md-mermaid/g)?.length, 1)
  assert.match(html, /<code class="language-js">let a\n<\/code>/)
})

test('interactive task boxes carry their 0-based source line', () => {
  const source = '# Plans\n\n- [ ] one\n- [x] two'
  assert.doesNotMatch(render(source), /data-task-line/)
  const html = renderReaderMarkdown(source, DOC, biblioImageUrl('/p'), { interactiveTasks: true })
  assert.match(html, /<span class="md-check" data-task-line="2" role="img" aria-label="not done">/)
  assert.match(
    html,
    /<span class="md-check checked" data-task-line="3" role="img" aria-label="done">/
  )
})

test('raw HTML shows as text and comments are dropped', () => {
  const html = render('<!-- claude -->\nkept\n<!-- end -->\n\n<details><summary>x</summary>')
  assert.doesNotMatch(html, /claude|end|<details|<summary/)
  assert.match(html, /<p>kept<\/p>/)
  assert.match(html, /&lt;details&gt;&lt;summary&gt;x&lt;\/summary&gt;/)
})

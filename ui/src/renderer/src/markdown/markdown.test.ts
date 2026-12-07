// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { test } from 'node:test'
import assert from 'node:assert/strict'
import { parseMarkdown } from './parse.ts'
import { renderMarkdown, type RenderOptions } from './render.ts'

function html(source: string, options: RenderOptions = {}): string {
  return renderMarkdown(parseMarkdown(source), options)
}

// Whitespace between tags is not meaningful in these assertions.
function flat(source: string, options: RenderOptions = {}): string {
  return html(source, options).replace(/>\n+</g, '><').trim()
}

test('ATX headings, closing hashes and setext headings', () => {
  assert.equal(flat('# One\n## Two ##\n###### Six'), '<h1>One</h1><h2>Two</h2><h6>Six</h6>')
  assert.equal(flat('#NoSpace'), '<p>#NoSpace</p>')
  assert.equal(flat('# a#b'), '<h1>a#b</h1>')
  assert.equal(flat('Title\n=====\n\nSub\n---'), '<h1>Title</h1><h2>Sub</h2>')
})

test('headings get deduplicated GitHub anchors from their visible text', () => {
  const out = flat('## Plans & phases\n## Plans & phases\n### [Link](x.md) `code`', {
    anchors: true
  })
  assert.match(out, /<h2 data-anchor="plans--phases">/)
  assert.match(out, /<h2 data-anchor="plans--phases-1">/)
  assert.match(out, /<h3 data-anchor="link-code">/)
})

test('thematic breaks', () => {
  assert.equal(flat('***\n- - -\n___'), '<hr><hr><hr>')
  assert.equal(flat('a\n\n---'), '<p>a</p><hr>')
})

test('fenced code with backticks and tildes, longer closers and unclosed fences', () => {
  assert.equal(
    flat('```go\nfunc a() {}\n```'),
    '<pre><code class="language-go">func a() {}\n</code></pre>'
  )
  assert.equal(flat('~~~\n```\nstill code\n~~~~'), '<pre><code>```\nstill code\n</code></pre>')
  assert.equal(flat('````\na\n```\n````'), '<pre><code>a\n```\n</code></pre>')
  assert.equal(
    flat('```\nnever closed\n\nstill'),
    '<pre><code>never closed\n\nstill\n</code></pre>'
  )
  assert.equal(
    flat('  ```\n  indented\n    more\n  ```'),
    '<pre><code>indented\n  more\n</code></pre>'
  )
  assert.equal(
    flat('```\n<b>&amp;</b>\n```'),
    '<pre><code>&lt;b&gt;&amp;amp;&lt;/b&gt;\n</code></pre>'
  )
})

test('a code hook can replace a fence, such as the mermaid placeholder', () => {
  const out = flat('```mermaid\ngraph LR\n```\n\n```js\nx\n```', {
    code: (b) => (b.lang === 'mermaid' ? `<div class="md-mermaid">${b.text}</div>` : null)
  })
  assert.equal(
    out,
    '<div class="md-mermaid">graph LR</div><pre><code class="language-js">x\n</code></pre>'
  )
})

test('indented code keeps tabs and does not interrupt a paragraph', () => {
  assert.equal(flat('    a\n\tb\n\n    c'), '<pre><code>a\nb\n\nc\n</code></pre>')
  assert.equal(flat('para\n    still para'), '<p>para\nstill para</p>')
})

test('nested blockquotes with lazy continuation', () => {
  assert.equal(
    flat('> a\n> > b\nlazy\n\n> c'),
    '<blockquote><p>a</p><blockquote><p>b\nlazy</p></blockquote></blockquote><blockquote><p>c</p></blockquote>'
  )
})

test('GFM tables with alignment, escaped pipes and ragged rows', () => {
  const out = flat('| a | b | c |\n|:-|:-:|-:|\n| 1 | `x\\|y` | 3 | 4 |\n| only |')
  assert.match(out, /<th align="left">a<\/th><th align="center">b<\/th><th align="right">c<\/th>/)
  assert.match(out, /<td align="center"><code>x\|y<\/code><\/td>/)
  assert.doesNotMatch(out, />4</)
  assert.match(
    out,
    /<tr><td align="left">only<\/td><td align="center"><\/td><td align="right"><\/td><\/tr>/
  )
  assert.equal(
    flat('a | b\n--- | ---\nc | d\n\nafter'),
    '<table><thead><tr><th>a</th><th>b</th></tr></thead><tbody><tr><td>c</td><td>d</td></tr></tbody></table><p>after</p>'
  )
  assert.equal(flat('| a | b |\n| - |'), '<p>| a | b |\n| - |</p>')
  assert.match(flat('text\n| a |\n| - |'), /^<p>text<\/p><table>/)
})

test('nested bullet and ordered lists', () => {
  assert.equal(
    flat('- a\n  - b\n    - c\n- d'),
    '<ul><li>a<ul><li>b<ul><li>c</li></ul></li></ul></li><li>d</li></ul>'
  )
  assert.equal(flat('1. a\n   - b\n2. c'), '<ol><li>a<ul><li>b</li></ul></li><li>c</li></ol>')
  assert.equal(flat('- a\n+ b'), '<ul><li>a</li></ul><ul><li>b</li></ul>')
})

test('ordered lists keep their start, zero included', () => {
  assert.equal(flat('0. zero\n1. one'), '<ol start="0"><li>zero</li><li>one</li></ol>')
  assert.equal(flat('7) seven'), '<ol start="7"><li>seven</li></ol>')
  assert.equal(flat('1. one'), '<ol><li>one</li></ol>')
  assert.equal(flat('text\n2. not a list'), '<p>text\n2. not a list</p>')
})

test('tight and loose lists', () => {
  assert.equal(flat('- a\n- b'), '<ul><li>a</li><li>b</li></ul>')
  assert.equal(flat('- a\n\n- b'), '<ul><li><p>a</p></li><li><p>b</p></li></ul>')
  assert.equal(flat('- a\n\n  more\n- b'), '<ul><li><p>a</p><p>more</p></li><li><p>b</p></li></ul>')
  assert.equal(
    flat('- a\n  - b\n\n  - c'),
    '<ul><li>a<ul><li><p>b</p></li><li><p>c</p></li></ul></li></ul>'
  )
  assert.equal(flat('- a\n\n\nafter'), '<ul><li>a</li></ul><p>after</p>')
})

test('list items continue lazily and hold code', () => {
  assert.equal(flat('- a\nlazy'), '<ul><li>a\nlazy</li></ul>')
  assert.equal(flat('- ```\n  code\n  ```'), '<ul><li><pre><code>code\n</code></pre></li></ul>')
})

test('task items carry the 0-based source line of their marker', () => {
  const source = 'intro\n\n- [ ] open\n- [x] done\n  - [X] nested\n\n1. [ ] loose\n\n   second'
  const blocks = parseMarkdown(source)
  const list = blocks[1]
  assert.equal(list.type, 'list')
  if (list.type !== 'list') return
  assert.deepEqual(list.items[0].task, { checked: false, line: 2 })
  assert.deepEqual(list.items[1].task, { checked: true, line: 3 })
  const nested = list.items[1].children[1]
  assert.equal(nested.type === 'list' && nested.items[0].task?.line, 4)
  const loose = blocks[2]
  assert.equal(loose.type === 'list' && loose.items[0].task?.line, 6)
  const out = flat(source, {
    task: (t) => `<span class="md-check" data-task-line="${t.line}"></span> `
  })
  assert.match(out, /<li><span class="md-check" data-task-line="2"><\/span> open<\/li>/)
  assert.match(out, /<li><p><span class="md-check" data-task-line="6"><\/span> loose<\/p>/)
})

test('a bracket that is not a task marker stays text', () => {
  assert.equal(flat('- [ ]'), '<ul><li>[ ]</li></ul>')
  assert.equal(flat('- [y] no'), '<ul><li>[y] no</li></ul>')
  assert.equal(flat('[ ] not in a list'), '<p>[ ] not in a list</p>')
})

test('task lines count CRLF sources and blockquote prefixes correctly', () => {
  const blocks = parseMarkdown('# h\r\n\r\n> - [ ] quoted')
  const quote = blocks[1]
  const list = quote.type === 'blockquote' ? quote.children[0] : null
  assert.equal(list?.type === 'list' && list.items[0].task?.line, 2)
})

test('backslash escapes', () => {
  assert.equal(flat('\\*not em\\* \\# \\[x\\] \\\\ \\a'), '<p>*not em* # [x] \\ \\a</p>')
})

test('code spans with multiple backticks', () => {
  assert.equal(
    flat('``a ` b`` and ` `` ` and `x'),
    '<p><code>a ` b</code> and <code>``</code> and `x</p>'
  )
  assert.equal(flat('`<b>` `a\nb`'), '<p><code>&lt;b&gt;</code> <code>a b</code></p>')
  assert.equal(flat('`*no em*`'), '<p><code>*no em*</code></p>')
})

test('links and images, inline and by reference', () => {
  assert.equal(flat('[a *b*](x.md "T")'), '<p><a href="x.md" title="T">a <em>b</em></a></p>')
  assert.equal(flat('[a](<my file.md>)'), '<p><a href="my file.md">a</a></p>')
  assert.equal(flat('[a](f(1).md)'), '<p><a href="f(1).md">a</a></p>')
  assert.equal(flat('![alt *x*](i.png)'), '<p><img src="i.png" alt="alt x"></p>')
  assert.equal(
    flat('[a][r] [r][] [r]\n\n[r]: /u "t"'),
    '<p><a href="/u" title="t">a</a> <a href="/u" title="t">r</a> <a href="/u" title="t">r</a></p>'
  )
  assert.equal(flat('[not a link] [x](y'), '<p>[not a link] [x](y</p>')
  assert.equal(flat('[[nested](a)](b)'), '<p>[<a href="a">nested</a>](b)</p>')
})

test('autolinks, bare URLs and bare emails', () => {
  assert.equal(
    flat('<https://a.example/x?y=1>'),
    '<p><a href="https://a.example/x?y=1">https://a.example/x?y=1</a></p>'
  )
  assert.equal(flat('<me@a.example>'), '<p><a href="mailto:me@a.example">me@a.example</a></p>')
  assert.equal(
    flat('see https://a.example/p_(x). and (www.b.example);'),
    '<p>see <a href="https://a.example/p_(x)">https://a.example/p_(x)</a>. and (<a href="http://www.b.example">www.b.example</a>);</p>'
  )
  assert.equal(
    flat('mail me.too@a.example.'),
    '<p>mail <a href="mailto:me.too@a.example">me.too@a.example</a>.</p>'
  )
  assert.equal(
    flat('[https://a.example](https://b.example)'),
    '<p><a href="https://b.example">https://a.example</a></p>'
  )
  assert.equal(flat('nothttps://a.example'), '<p>nothttps://a.example</p>')
})

test('strong, emphasis and strikethrough', () => {
  assert.equal(
    flat('**b** *i* __b__ _i_ ~~s~~ ~s~'),
    '<p><strong>b</strong> <em>i</em> <strong>b</strong> <em>i</em> <del>s</del> <del>s</del></p>'
  )
  assert.equal(flat('***both***'), '<p><em><strong>both</strong></em></p>')
  assert.equal(flat('snake_case_name and 2*3*4'), '<p>snake_case_name and 2<em>3</em>4</p>')
  assert.equal(flat('**a *b* c**'), '<p><strong>a <em>b</em> c</strong></p>')
  assert.equal(flat('* not em *'), '<ul><li>not em *</li></ul>')
  assert.equal(flat('a * b * c'), '<p>a * b * c</p>')
  assert.equal(flat('a ~~~three~~~ b'), '<p>a ~~~three~~~ b</p>')
})

test('hard and soft line breaks', () => {
  assert.equal(html('a  \nb\\\nc\nd'), '<p>a<br>\nb<br>\nc\nd</p>\n')
  assert.equal(html('a\nb', { breaks: true }), '<p>a<br>b</p>\n')
  assert.equal(html('trailing  '), '<p>trailing</p>\n')
})

test('entities pass through and stray ampersands are escaped', () => {
  assert.equal(
    flat('&copy; &#169; &#xA9; & AT&T &bogus'),
    '<p>&copy; &#169; &#xA9; &amp; AT&amp;T &amp;bogus</p>'
  )
})

test('raw HTML is text, and comments are dropped unless safe', () => {
  const source =
    '<div onclick="x()">hi</div>\n\n<script>alert(1)</script>\n\n<!-- block\ncomment -->\n\ntext <!-- inline --> <b>bold</b>'
  const reader = flat(source)
  assert.doesNotMatch(reader, /<(div|script|b)\b/)
  assert.match(reader, /&lt;div onclick=&quot;x\(\)&quot;&gt;hi&lt;\/div&gt;/)
  assert.doesNotMatch(reader, /comment|inline/)
  assert.match(reader, /<p>text {2}&lt;b&gt;bold&lt;\/b&gt;<\/p>/)
  const safe = flat(source, { safe: true })
  assert.match(safe, /&lt;!-- block\ncomment --&gt;/)
  assert.match(safe, /&lt;!-- inline --&gt;/)
})

test('safe mode turns links and images into text', () => {
  assert.equal(
    flat('[a](javascript:x) ![p](https://t.example/p.png) <https://u.example>', { safe: true }),
    '<p><span class="md-link">a <span class="md-address">(javascript:x)</span></span> <span class="md-image">p</span> <span class="md-link">https://u.example <span class="md-address">(https://u.example)</span></span></p>'
  )
})

test('attribute values are escaped', () => {
  assert.equal(
    flat('[x]("><script> "t\\"")'),
    '<p><a href="&quot;&gt;&lt;script&gt;" title="t&quot;">x</a></p>'
  )
  assert.equal(flat('[x](a"b "c\\"d")'), '<p><a href="a&quot;b" title="c&quot;d">x</a></p>')
})

test('tabs keep their width inside list items', () => {
  assert.equal(flat('-\tone\n\t- two'), '<ul><li>one<ul><li>two</li></ul></li></ul>')
})

test('pathological input stays fast', () => {
  const inputs = [
    '*a '.repeat(20000),
    '['.repeat(20000) + 'x' + ']'.repeat(20000),
    '`'.repeat(5000) + 'a',
    '> '.repeat(500) + 'deep',
    '- '.repeat(500) + 'deep',
    '_a'.repeat(20000),
    'a\\'.repeat(20000),
    '| a '.repeat(500) + '|\n' + '| - '.repeat(500) + '|\n' + '| b '.repeat(500) + '|\n'
  ]
  for (const input of inputs) {
    const started = performance.now()
    html(input)
    const ms = performance.now() - started
    assert.ok(ms < 1000, `${JSON.stringify(input.slice(0, 20))} took ${ms.toFixed(0)} ms`)
  }
})

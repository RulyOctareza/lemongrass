// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import type { Block, Inline, ListItem } from './ast.ts'
import { plainText } from './inline.ts'

export interface RenderOptions {
  // Links and images become visible text, and every raw HTML piece, comments included, shows as
  // text. Without it comments are dropped and other raw HTML still shows as text.
  safe?: boolean
  // A single newline inside a paragraph becomes a line break.
  breaks?: boolean
  // Headings carry a unique GitHub-style `data-anchor`.
  anchors?: boolean
  // Replaces a fenced or indented code block's HTML; null keeps the default.
  code?: (block: Extract<Block, { type: 'code' }>) => string | null
  // Replaces an image's HTML.
  image?: (node: Extract<Inline, { type: 'image' }>) => string
  // Draws a task item's box, placed before the item's first line of text.
  task?: (task: NonNullable<ListItem['task']>) => string
}

export function escapeHtml(text: string): string {
  return text
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')
}

// GitHub's heading anchor form, so a `#some-heading` link written for GitHub lands here too.
export function headingAnchor(text: string): string {
  return text
    .trim()
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s_-]/gu, '')
    .replace(/\s/g, '-')
}

export function renderMarkdown(doc: Block[], options: RenderOptions = {}): string {
  const anchorsSeen = new Map<string, number>()

  const inlines = (nodes: Inline[]): string => nodes.map(inline).join('')

  function inline(node: Inline): string {
    switch (node.type) {
      case 'text':
        return escapeHtml(node.value)
      case 'entity':
        return node.value
      case 'code':
        return `<code>${escapeHtml(node.value)}</code>`
      case 'strong':
        return `<strong>${inlines(node.children)}</strong>`
      case 'em':
        return `<em>${inlines(node.children)}</em>`
      case 'del':
        return `<del>${inlines(node.children)}</del>`
      case 'link': {
        const label = inlines(node.children)
        if (options.safe) {
          return `<span class="md-link">${label} <span class="md-address">(${escapeHtml(node.href)})</span></span>`
        }
        const title = node.title ? ` title="${escapeHtml(node.title)}"` : ''
        return `<a href="${escapeHtml(node.href)}"${title}>${label}</a>`
      }
      case 'image':
        if (options.safe) return `<span class="md-image">${escapeHtml(node.alt || node.src)}</span>`
        if (options.image) return options.image(node)
        return `<img src="${escapeHtml(node.src)}" alt="${escapeHtml(node.alt)}"${node.title ? ` title="${escapeHtml(node.title)}"` : ''}>`
      case 'html':
        return !options.safe && node.value.startsWith('<!--') ? '' : escapeHtml(node.value)
      case 'br':
        return '<br>\n'
      case 'softbreak':
        return options.breaks ? '<br>' : '\n'
    }
  }

  function block(b: Block, tight = false): string {
    switch (b.type) {
      case 'paragraph':
        return tight ? inlines(b.children) : `<p>${inlines(b.children)}</p>\n`
      case 'heading': {
        let anchor = ''
        if (options.anchors) {
          const base = headingAnchor(plainText(b.children))
          const seen = anchorsSeen.get(base) ?? 0
          anchorsSeen.set(base, seen + 1)
          anchor = ` data-anchor="${escapeHtml(seen ? `${base}-${seen}` : base)}"`
        }
        return `<h${b.level}${anchor}>${inlines(b.children)}</h${b.level}>\n`
      }
      case 'code': {
        const custom = options.code?.(b)
        if (custom != null) return custom
        const lang = b.lang ? ` class="language-${escapeHtml(b.lang)}"` : ''
        const body = b.text ? `${escapeHtml(b.text)}\n` : ''
        return `<pre><code${lang}>${body}</code></pre>\n`
      }
      case 'blockquote':
        return `<blockquote>\n${blocks(b.children)}</blockquote>\n`
      case 'list': {
        const tag = b.ordered ? 'ol' : 'ul'
        const start = b.ordered && b.start !== 1 ? ` start="${b.start}"` : ''
        const items = b.items.map((item) => listItem(item, b.tight)).join('')
        return `<${tag}${start}>\n${items}</${tag}>\n`
      }
      case 'table': {
        const cell = (tag: string, content: Inline[], c: number): string => {
          const align = b.align[c] ? ` align="${b.align[c]}"` : ''
          return `<${tag}${align}>${inlines(content)}</${tag}>\n`
        }
        const head = `<thead>\n<tr>\n${b.head.map((c, k) => cell('th', c, k)).join('')}</tr>\n</thead>\n`
        const rows = b.rows.map((r) => `<tr>\n${r.map((c, k) => cell('td', c, k)).join('')}</tr>\n`)
        const body = rows.length ? `<tbody>\n${rows.join('')}</tbody>\n` : ''
        return `<table>\n${head}${body}</table>\n`
      }
      case 'hr':
        return '<hr>\n'
      case 'comment':
        if (!options.safe) return ''
        return `<p>${escapeHtml(b.text).replace(/\n/g, options.breaks ? '<br>' : '\n')}</p>\n`
    }
  }

  function listItem(item: ListItem, tight: boolean): string {
    let body = item.children.map((child) => block(child, tight)).join('')
    if (item.task) {
      const box = options.task?.(item.task) ?? escapeHtml(item.task.checked ? '[x] ' : '[ ] ')
      body = tight ? box + body : body.replace(/^<p>/, `<p>${box}`)
    }
    return `<li>${body}</li>\n`
  }

  function blocks(list: Block[]): string {
    return list.map((b) => block(b)).join('')
  }

  return blocks(doc)
}

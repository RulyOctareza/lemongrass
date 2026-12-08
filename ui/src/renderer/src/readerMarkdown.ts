// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import type { Block, Inline, ListItem } from './markdown/ast.ts'
import { parseMarkdown } from './markdown/parse.ts'
import { escapeHtml, headingAnchor, renderMarkdown } from './markdown/render.ts'

export { headingAnchor }

const SCHEME = /^[a-z][a-z0-9+.-]*:/i

// The class of the element a mermaid fence becomes. It holds the source as code, so a diagram
// that never renders still reads as its source.
export const MERMAID_BLOCK = 'md-mermaid'

const CHECK_MARK =
  '<svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3.5" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12" /></svg>'

// Resolves a relative link or image path against the doc it appears in, both relative to biblio/.
// Null when it climbs above biblio/, which no reader request is allowed to reach.
export function resolveDocRelative(docPath: string, target: string): string | null {
  let decoded: string
  try {
    decoded = decodeURIComponent(target)
  } catch {
    decoded = target
  }
  const segments = docPath.split('/').slice(0, -1)
  for (const part of decoded.split('/')) {
    if (part === '' || part === '.') continue
    if (part === '..') {
      if (!segments.length) return null
      segments.pop()
    } else segments.push(part)
  }
  return segments.length ? segments.join('/') : null
}

export type ReaderLink =
  | { kind: 'external'; url: string }
  | { kind: 'anchor'; anchor: string }
  | { kind: 'doc'; path: string; anchor: string }
  | { kind: 'none' }

// Decides what a click on a reader link does. Nothing here may navigate the app window itself.
export function classifyReaderLink(docPath: string, href: string): ReaderLink {
  if (/^(https?|mailto):/i.test(href)) return { kind: 'external', url: href }
  if (SCHEME.test(href) || href.startsWith('/')) return { kind: 'none' }
  const hashAt = href.indexOf('#')
  const pathPart = (hashAt === -1 ? href : href.slice(0, hashAt)).split('?')[0]
  const anchor = hashAt === -1 ? '' : decodeAnchor(href.slice(hashAt + 1))
  if (!pathPart) return anchor ? { kind: 'anchor', anchor } : { kind: 'none' }
  const path = resolveDocRelative(docPath, pathPart)
  if (!path) return { kind: 'none' }
  return { kind: 'doc', path, anchor }
}

function decodeAnchor(anchor: string): string {
  try {
    return decodeURIComponent(anchor)
  } catch {
    return anchor
  }
}

// Builds the address of an image at a root-relative path. Each root has its own scheme, and each
// scheme's handler refuses anything outside that root.
export type ImageUrl = (path: string) => string

export function biblioImageUrl(projectPath: string): ImageUrl {
  return (path) => `biblio-image://project/?${new URLSearchParams({ p: projectPath, f: path })}`
}

export function projectImageUrl(projectPath: string): ImageUrl {
  return (path) => `project-file://project/?${new URLSearchParams({ p: projectPath, f: path })}`
}

export interface ReaderOptions {
  // Task boxes carry `data-task-line`, the 0-based source line of their `[ ]` marker, so an
  // editable preview can toggle that line.
  interactiveTasks?: boolean
}

// Renders a read-only markdown file whose `docPath` is relative to a root (biblio/ or the project).
// Relative images resolve against the file's own folder and load through `imageUrl`, task
// checkboxes are drawn rather than native inputs, and headings carry a data-anchor so in-doc links
// scroll without putting ids into the shared window document. Raw HTML shows as text and HTML
// comments are dropped, so the output needs no sanitizer.
export function renderReaderMarkdown(
  source: string,
  docPath: string,
  imageUrl: ImageUrl,
  options: ReaderOptions = {}
): string {
  return renderMarkdown(parseMarkdown(source), {
    anchors: true,
    code: mermaidBlock,
    image: (node) => readerImage(node, docPath, imageUrl),
    task: (task) => taskBox(task, options.interactiveTasks ?? false)
  })
}

// A mermaid fence becomes a placeholder that MarkdownReader draws once it is on the page; until
// then, and when drawing fails, it shows as the code it is.
function mermaidBlock(block: Extract<Block, { type: 'code' }>): string | null {
  if (block.lang.toLowerCase() !== 'mermaid') return null
  const source = escapeHtml(block.text)
  return `<div class="${MERMAID_BLOCK}" data-source="${source}"><pre><code>${source}</code></pre></div>\n`
}

function taskBox(task: NonNullable<ListItem['task']>, interactive: boolean): string {
  const line = interactive ? ` data-task-line="${task.line}"` : ''
  const label = task.checked ? 'done' : 'not done'
  return `<span class="md-check${task.checked ? ' checked' : ''}"${line} role="img" aria-label="${label}">${CHECK_MARK}</span> `
}

function readerImage(
  node: Extract<Inline, { type: 'image' }>,
  docPath: string,
  imageUrl: ImageUrl
): string {
  let src = node.src
  let resolvedPath: string | null = null
  if (!SCHEME.test(src) && !src.startsWith('/')) {
    const path = resolveDocRelative(docPath, src.split(/[?#]/)[0])
    if (!path) return `<span class="md-image-missing">${escapeHtml(node.alt || node.src)}</span>`
    resolvedPath = path
    src = imageUrl(path)
  }
  const title = node.title ? ` title="${escapeHtml(node.title)}"` : ''
  const dataPath = resolvedPath ? ` data-image-path="${escapeHtml(resolvedPath)}"` : ''
  return `<img src="${escapeHtml(src)}" alt="${escapeHtml(node.alt)}"${title}${dataPath}>`
}

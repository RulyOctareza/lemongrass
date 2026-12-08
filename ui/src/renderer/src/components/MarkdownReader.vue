<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { classifyReaderLink, headingAnchor, MERMAID_BLOCK } from '../readerMarkdown'
import { appearance } from '../appearance'

// Rendered markdown shown read-only, shared by biblio docs and project files. `docPath` is relative
// to the root that `open` resolves paths against: biblio/ for a doc, the project for a file.
const props = defineProps<{
  html: string
  docPath: string
  open: (path: string) => void
  openImage?: (path: string) => void
}>()

// Only an editable preview listens: its HTML is rendered with interactive tasks, so a box carries
// the source line it stands on and a click asks the editor to flip that line.
const emit = defineEmits<{
  'toggle-task': [line: number]
}>()

const reader = ref<HTMLElement | null>(null)

type MermaidModule = typeof import('../mermaidDiagrams')
let mermaidModule: MermaidModule | null = null

// Mermaid loads only when a shown document has a diagram, and redraws them when the theme changes.
// Once loaded it is called in the same tick, so a live preview that swaps its HTML gets cached
// diagrams back before the next paint instead of flashing their source.
function drawDiagrams(): void {
  const body = reader.value
  if (!body?.querySelector(`.${MERMAID_BLOCK}`)) return
  if (mermaidModule) {
    void mermaidModule.renderMermaidBlocks(body)
    return
  }
  void import('../mermaidDiagrams').then((module) => {
    mermaidModule = module
    return module.renderMermaidBlocks(body)
  })
}

onMounted(drawDiagrams)
watch(() => props.html, drawDiagrams, { flush: 'post' })
watch(() => appearance.scheme, drawDiagrams, { flush: 'post' })

function scrollToAnchor(anchor: string): void {
  const body = reader.value
  if (!body || !anchor) return
  const find = (name: string): Element | null =>
    body.querySelector(`[data-anchor="${CSS.escape(name)}"]`)
  const heading = find(anchor) ?? find(headingAnchor(anchor))
  heading?.scrollIntoView({ block: 'start' })
}

// An anchor rendered with v-html would otherwise navigate the whole app window away.
function onClick(event: MouseEvent): void {
  const box = (event.target as HTMLElement).closest<HTMLElement>('.md-check[data-task-line]')
  if (box && event.type === 'click') {
    event.preventDefault()
    emit('toggle-task', Number(box.dataset.taskLine))
    return
  }
  const anchor = (event.target as HTMLElement).closest('a')
  if (anchor) {
    event.preventDefault()
    if (event.type === 'auxclick' && event.button !== 1) return
    const link = classifyReaderLink(props.docPath, anchor.getAttribute('href') ?? '')
    if (link.kind === 'external') window.open(link.url)
    else if (link.kind === 'anchor') scrollToAnchor(link.anchor)
    else if (link.kind === 'doc') {
      if (link.path === props.docPath) scrollToAnchor(link.anchor)
      else props.open(link.path)
    }
    return
  }
  if (event.type === 'click' && props.openImage) {
    const img = (event.target as HTMLElement).closest<HTMLElement>('img[data-image-path]')
    const path = img?.dataset.imagePath
    if (path) props.openImage(path)
  }
}
</script>

<template>
  <div ref="reader" class="reader sk-selectable" @click="onClick" @auxclick="onClick">
    <!-- eslint-disable-next-line vue/no-v-html -->
    <div class="markdown-body" v-html="html" />
  </div>
</template>

<style scoped>
/* Every markdown surface, read-only or a scratchpad preview, sits one step above the page on
   --layer-card, so the content has a clear edge; its inset parts step back down to surface-0. */
.reader {
  flex: 1;
  min-height: 0;
  background: var(--layer-card);
  overflow-y: auto;
  will-change: scroll-position;
  padding: var(--space-4) var(--space-6);
}

.markdown-body {
  width: 100%;
  color: var(--color-fg-primary);
  font-family: var(--font-body);
  font-size: var(--text-sm);
  line-height: var(--leading-relaxed);
}

.markdown-body :deep(h1),
.markdown-body :deep(h2),
.markdown-body :deep(h3),
.markdown-body :deep(h4),
.markdown-body :deep(h5),
.markdown-body :deep(h6) {
  font-family: var(--font-display);
  font-weight: var(--weight-bold);
  line-height: var(--leading-tight);
  margin-top: var(--space-6);
  margin-bottom: var(--space-3);
}

.markdown-body :deep(h1:first-child),
.markdown-body :deep(h2:first-child),
.markdown-body :deep(h3:first-child),
.markdown-body :deep(h4:first-child),
.markdown-body :deep(h5:first-child),
.markdown-body :deep(h6:first-child) {
  margin-top: 0;
}

.markdown-body :deep(h1) {
  font-size: var(--text-xl);
}
.markdown-body :deep(h2) {
  font-size: var(--text-lg);
}
.markdown-body :deep(h3) {
  font-size: var(--text-md);
}
.markdown-body :deep(h4) {
  font-size: var(--text-base);
}
.markdown-body :deep(h5),
.markdown-body :deep(h6) {
  font-size: var(--text-sm);
}
.markdown-body :deep(h6) {
  color: var(--color-fg-secondary);
}

.markdown-body :deep(p) {
  margin-bottom: var(--space-4);
}

.markdown-body :deep(ul),
.markdown-body :deep(ol) {
  margin-bottom: var(--space-4);
  padding-left: var(--space-6);
}

.markdown-body :deep(li) {
  margin-bottom: var(--space-1);
}

.markdown-body :deep(li > ul),
.markdown-body :deep(li > ol) {
  margin-top: var(--space-1);
  margin-bottom: 0;
}

.markdown-body :deep(li:has(> .md-check)),
.markdown-body :deep(li:has(> p:first-child > .md-check)) {
  list-style: none;
}

.markdown-body :deep(.md-check) {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 14px;
  height: 14px;
  margin-left: calc(-1 * var(--space-5));
  margin-right: var(--space-1);
  vertical-align: -2px;
  background: var(--layer-input);
  border: 1px solid var(--color-border-strong);
  border-radius: var(--radius-sm);
  color: var(--color-on-fill);
}

.markdown-body :deep(.md-check svg) {
  opacity: 0;
}

.markdown-body :deep(.md-check[data-task-line]) {
  cursor: pointer;
  transition: border-color var(--duration-fast) var(--ease-default);
}

.markdown-body :deep(.md-check[data-task-line]:hover) {
  border-color: var(--color-amber);
}

.markdown-body :deep(.md-check.checked) {
  background: var(--color-amber);
  border-color: var(--color-amber);
}

.markdown-body :deep(.md-check.checked svg) {
  opacity: 1;
}

.markdown-body :deep(.md-mermaid) {
  margin-bottom: var(--space-4);
}

.markdown-body :deep(.md-mermaid-diagram) {
  overflow-x: auto;
  padding: var(--space-3);
  background: var(--color-surface-0);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
}

.markdown-body :deep(.md-mermaid-diagram svg) {
  display: block;
  max-width: 100%;
  height: auto;
  margin: 0 auto;
}

.markdown-body :deep(.md-mermaid pre) {
  margin-bottom: 0;
}

.markdown-body :deep(.md-mermaid-error) {
  margin-top: var(--space-1);
  color: var(--color-error);
  font-size: var(--text-xs);
}

.markdown-body :deep(table) {
  display: block;
  max-width: 100%;
  width: max-content;
  overflow-x: auto;
  border-collapse: collapse;
  margin-bottom: var(--space-4);
}

.markdown-body :deep(th),
.markdown-body :deep(td) {
  padding: var(--space-1) var(--space-3);
  border: 1px solid var(--color-border-subtle);
  text-align: left;
  vertical-align: top;
}

.markdown-body :deep(th) {
  background: var(--layer-raised);
  font-weight: var(--weight-semibold);
}

.markdown-body :deep(th[align='center']),
.markdown-body :deep(td[align='center']) {
  text-align: center;
}

.markdown-body :deep(th[align='right']),
.markdown-body :deep(td[align='right']) {
  text-align: right;
}

.markdown-body :deep(tbody tr:nth-child(even)) {
  background: var(--color-surface-0);
}

.markdown-body :deep(img) {
  max-width: 100%;
  border-radius: var(--radius-md);
}

.markdown-body :deep(img[data-image-path]) {
  cursor: pointer;
}

.markdown-body :deep(.md-image-missing) {
  color: var(--color-fg-muted);
  font-style: italic;
}

.markdown-body :deep(del) {
  color: var(--color-fg-secondary);
}

.markdown-body :deep(a) {
  color: var(--color-fg-accent);
}

.markdown-body :deep(strong) {
  font-weight: var(--weight-semibold);
}

.markdown-body :deep(code) {
  font-family: var(--font-mono);
  font-size: 0.9em;
  background: var(--color-surface-2);
  padding: 0.15em 0.4em;
  border-radius: var(--radius-sm);
}

.markdown-body :deep(pre) {
  background: var(--color-surface-2);
  border-radius: var(--radius-lg);
  padding: var(--space-4);
  overflow-x: auto;
  margin-bottom: var(--space-4);
}

.markdown-body :deep(pre code) {
  background: none;
  padding: 0;
}

.markdown-body :deep(blockquote) {
  border-left: 2px solid var(--color-border-default);
  padding-left: var(--space-4);
  color: var(--color-fg-secondary);
  margin-bottom: var(--space-4);
}

.markdown-body :deep(hr) {
  border: none;
  border-top: 1px solid var(--color-border-subtle);
  margin: var(--space-6) 0;
}
</style>

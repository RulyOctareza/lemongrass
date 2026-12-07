// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { appearance } from './appearance'
import { mermaidErrorLine } from './mermaidSource'
import { MERMAID_BLOCK } from './readerMarkdown'

type MermaidApi = (typeof import('mermaid'))['default']

let loading: Promise<MermaidApi> | undefined
let configuredScheme = ''
let renderCount = 0

// Mermaid is large, so it loads only when a shown document holds a diagram. A failed import is
// dropped, so the next diagram retries.
function loadMermaid(): Promise<MermaidApi> {
  loading ??= import('mermaid').then(
    (module) => module.default,
    (error: unknown) => {
      loading = undefined
      throw error
    }
  )
  return loading
}

let probe: CanvasRenderingContext2D | null = null

// Mermaid derives shades from its theme colors with a parser that knows hex and rgb but not the
// oklch the light theme uses, so every token is resolved to a hex value through a canvas pixel.
function tokenHex(name: string): string {
  const value = getComputedStyle(document.documentElement).getPropertyValue(name).trim()
  probe ??= document.createElement('canvas').getContext('2d', { willReadFrequently: true })
  if (!probe || !value) return value
  const background = getComputedStyle(document.documentElement)
    .getPropertyValue('--color-surface-0')
    .trim()
  probe.clearRect(0, 0, 1, 1)
  // A translucent token, such as a border, is flattened over the diagram's own background.
  // The reader sits on --layer-card, so a diagram is inset one step down on --color-surface-0,
  // and nodes on --color-surface-2 stand out from it in both schemes.
  probe.fillStyle = background || '#000'
  probe.fillRect(0, 0, 1, 1)
  probe.fillStyle = value
  probe.fillRect(0, 0, 1, 1)
  const [r, g, b] = probe.getImageData(0, 0, 1, 1).data
  return `#${[r, g, b].map((part) => part.toString(16).padStart(2, '0')).join('')}`
}

function themeVariables(): Record<string, string | boolean> {
  const fg = tokenHex('--color-fg-primary')
  const secondary = tokenHex('--color-fg-secondary')
  const card = tokenHex('--color-surface-0')
  const raised = tokenHex('--color-surface-2')
  const border = tokenHex('--color-border-strong')
  const accent = tokenHex('--color-amber')
  return {
    darkMode: appearance.scheme === 'dark',
    background: card,
    fontFamily: getComputedStyle(document.documentElement).getPropertyValue('--font-body').trim(),
    fontSize: '13px',
    primaryColor: raised,
    primaryTextColor: fg,
    primaryBorderColor: border,
    secondaryColor: card,
    secondaryTextColor: fg,
    secondaryBorderColor: border,
    tertiaryColor: card,
    tertiaryTextColor: fg,
    tertiaryBorderColor: border,
    lineColor: secondary,
    textColor: fg,
    mainBkg: raised,
    nodeBorder: border,
    clusterBkg: card,
    clusterBorder: border,
    titleColor: fg,
    edgeLabelBackground: card,
    actorBkg: raised,
    actorBorder: border,
    actorTextColor: fg,
    actorLineColor: secondary,
    signalColor: secondary,
    signalTextColor: fg,
    labelBoxBkgColor: raised,
    labelBoxBorderColor: border,
    labelTextColor: fg,
    loopTextColor: fg,
    noteBkgColor: raised,
    noteBorderColor: accent,
    noteTextColor: fg,
    activationBkgColor: raised,
    activationBorderColor: accent,
    sequenceNumberColor: card
  }
}

async function mermaidFor(scheme: string): Promise<MermaidApi> {
  const mermaid = await loadMermaid()
  if (configuredScheme !== scheme) {
    // strict, because the reader shows its HTML unsanitized: no HTML in labels and no click handlers.
    mermaid.initialize({
      startOnLoad: false,
      securityLevel: 'strict',
      theme: 'base',
      themeVariables: themeVariables()
    })
    configuredScheme = scheme
  }
  return mermaid
}

export type MermaidResult = { svg: string } | { error: string }

export async function renderMermaid(source: string): Promise<MermaidResult> {
  const scheme = appearance.scheme
  const id = `lg-mermaid-${++renderCount}`
  try {
    const mermaid = await mermaidFor(scheme)
    await mermaid.parse(source)
    const { svg } = await mermaid.render(id, source)
    return { svg }
  } catch (error) {
    return { error: mermaidErrorLine(error) }
  } finally {
    // Mermaid can leave its scratch element in the body when a render throws.
    document.getElementById(`d${id}`)?.remove()
    document.getElementById(id)?.remove()
  }
}

function showResult(block: HTMLElement, result: MermaidResult): void {
  block.querySelector(':scope > .md-mermaid-diagram, :scope > .md-mermaid-error')?.remove()
  const code = block.querySelector<HTMLElement>(':scope > pre')
  if ('svg' in result) {
    const diagram = document.createElement('div')
    diagram.className = 'md-mermaid-diagram'
    diagram.innerHTML = result.svg
    block.prepend(diagram)
    if (code) code.hidden = true
  } else {
    const line = document.createElement('div')
    line.className = 'md-mermaid-error'
    line.textContent = result.error
    block.append(line)
    if (code) code.hidden = false
  }
}

// Recent results by scheme and source. A live preview replaces its whole HTML on every edit, so
// without this every diagram on the page would flash its source and be drawn again.
const RESULT_CACHE_SIZE = 50
const resultCache = new Map<string, MermaidResult>()

function cacheResult(key: string, result: MermaidResult): void {
  resultCache.delete(key)
  resultCache.set(key, result)
  if (resultCache.size > RESULT_CACHE_SIZE) {
    resultCache.delete(resultCache.keys().next().value as string)
  }
}

// Draws every mermaid block under `root` that is not yet drawn in the current scheme. A block's
// source stays in its data attribute, so a theme change redraws it from there. Cached results are
// shown before the first await, so they land in the same frame as the HTML that holds them.
export async function renderMermaidBlocks(root: HTMLElement): Promise<void> {
  const scheme = appearance.scheme
  const blocks = Array.from(root.querySelectorAll<HTMLElement>(`.${MERMAID_BLOCK}`))
  const pending: HTMLElement[] = []
  for (const block of blocks) {
    // A block drawn, or being drawn, in this scheme is left alone, so overlapping calls draw it once.
    if (block.dataset.scheme === scheme) continue
    block.dataset.scheme = scheme
    const cached = resultCache.get(`${scheme}\n${block.dataset.source ?? ''}`)
    if (cached) showResult(block, cached)
    else pending.push(block)
  }
  for (const block of pending) {
    const source = block.dataset.source ?? ''
    const key = `${scheme}\n${source}`
    const result = resultCache.get(key) ?? (await renderMermaid(source))
    cacheResult(key, result)
    // The block may have left the page, or the scheme changed, while Mermaid was drawing.
    if (!block.isConnected || block.dataset.scheme !== scheme) continue
    showResult(block, result)
  }
}

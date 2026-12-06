// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import type { IBufferLine, IBufferRange, ILink, Terminal } from '@xterm/xterm'
import { WebLinksAddon } from '@xterm/addon-web-links'
import { isMac } from './windowControls'
import { SCHEMED_URL, bareHostUrls, urlSpans, webUrlOf } from './terminalUrl'
import { fileUriPath, filePathsIn } from './terminalPath'
import { choosePath, pathLinkContext, resolvePaths, type PathTarget } from './terminalPathLinks'

// Opening takes the platform's modifier, since a plain click in a terminal is for focus and
// selection, and a link under the pointer must not fire on every click.
const MODIFIER = isMac ? 'Cmd' : 'Ctrl'
const WEB_TIP = `${MODIFIER}+click to open in your browser`
const FILE_TIP = `${MODIFIER}+click to open in a tab`

function wantsOpen(event: MouseEvent): boolean {
  return isMac ? event.metaKey : event.ctrlKey
}

function openWeb(event: MouseEvent, url: string): void {
  if (!wantsOpen(event)) return
  hideTip()
  void window.api.links.openExternal(url)
}

function openFile(event: MouseEvent, tabId: string, targets: PathTarget[]): void {
  if (!wantsOpen(event) || targets.length === 0) return
  hideTip()
  if (targets.length === 1) pathLinkContext(tabId)?.open(targets[0])
  else choosePath(tabId, event, targets)
}

// The tooltip host shows a tip only for an element under the pointer, and the terminal is one
// canvas, so a transparent element is laid over the link's first row and told it is hovered. It
// takes no pointer events, so the terminal keeps the mouse; removing it hides the tip.
let tip: HTMLElement | undefined

function showTip(term: Terminal, range: IBufferRange, text: string): void {
  hideTip()
  const screen = term.element?.querySelector('.xterm-screen')
  if (!screen) return
  const rect = screen.getBoundingClientRect()
  const cellWidth = rect.width / term.cols
  const cellHeight = rect.height / term.rows
  const row = Math.max(0, range.start.y - 1 - term.buffer.active.viewportY)
  const startX = range.start.y - 1 < term.buffer.active.viewportY ? 1 : range.start.x
  const endX = range.end.y === range.start.y ? range.end.x : term.cols
  const el = document.createElement('div')
  Object.assign(el.style, {
    position: 'fixed',
    left: `${rect.left + (startX - 1) * cellWidth}px`,
    top: `${rect.top + row * cellHeight}px`,
    width: `${(endX - startX + 1) * cellWidth}px`,
    height: `${cellHeight}px`,
    pointerEvents: 'none'
  })
  el.dataset.tip = text
  document.body.append(el)
  tip = el
  el.dispatchEvent(new PointerEvent('pointerover', { bubbles: true, pointerType: 'mouse' }))
}

function hideTip(): void {
  tip?.remove()
  tip = undefined
}

// The row's text with the cell each UTF-16 unit sits in, since a wide character takes two cells.
function rowText(term: Terminal, line: IBufferLine): { text: string; cellOf: number[] } {
  const cell = term.buffer.active.getNullCell()
  let text = ''
  const cellOf: number[] = []
  for (let x = 0; x < line.length; x++) {
    if (!line.getCell(x, cell) || cell.getWidth() === 0) continue
    const chars = cell.getChars() || ' '
    for (let i = 0; i < chars.length; i++) cellOf.push(x)
    text += chars
  }
  return { text, cellOf }
}

function rangeOf(cellOf: number[], y: number, index: number, length: number): IBufferRange {
  return {
    start: { x: cellOf[index] + 1, y },
    end: { x: cellOf[index + length - 1] + 1, y }
  }
}

// At the start of a soft-wrapped row a match may be the tail of a longer one from the row above.
function startsMidWord(line: IBufferLine, index: number): boolean {
  return line.isWrapped && index === 0
}

function bareHostLinks(term: Terminal, y: number): ILink[] {
  const line = term.buffer.active.getLine(y - 1)
  if (!line) return []
  const { text, cellOf } = rowText(term, line)
  return bareHostUrls(text)
    .filter((m) => !startsMidWord(line, m.index))
    .map((m) => {
      const range = rangeOf(cellOf, y, m.index, m.text.length)
      return {
        range,
        text: m.text,
        activate: (event: MouseEvent) => openWeb(event, webUrlOf(m.text)),
        hover: () => showTip(term, range, WEB_TIP),
        leave: hideTip
      }
    })
}

// A path becomes a link only once it names a file in one of the tab's projects, checked when the
// pointer reaches its row.
async function filePathLinks(term: Terminal, tabId: string, y: number): Promise<ILink[]> {
  const context = pathLinkContext(tabId)
  const line = term.buffer.active.getLine(y - 1)
  if (!context || !line) return []
  const { text, cellOf } = rowText(term, line)
  const matches = filePathsIn(text, urlSpans(text)).filter((m) => !startsMidWord(line, m.index))
  if (matches.length === 0) return []
  const resolved = await resolvePaths(matches, context.projects())
  return matches.flatMap((m, i) => {
    const targets = resolved[i]
    if (targets.length === 0) return []
    const range = rangeOf(cellOf, y, m.index, m.text.length)
    return [
      {
        range,
        text: m.text,
        activate: (event: MouseEvent) => openFile(event, tabId, targets),
        hover: () => showTip(term, range, FILE_TIP),
        leave: hideTip
      }
    ]
  })
}

// An OSC 8 file: link opens as a tab when it lies inside one of the tab's projects; any other
// non-web URI is dropped by main.
async function activateHyperlink(
  event: MouseEvent,
  tabId: string | undefined,
  uri: string
): Promise<void> {
  const path = fileUriPath(uri)
  if (path === null) return openWeb(event, uri)
  const context = tabId ? pathLinkContext(tabId) : undefined
  if (!context || !wantsOpen(event)) return
  const [targets] = await resolvePaths([{ path, absolute: true }], context.projects())
  openFile(event, tabId!, targets)
}

// Plain URLs, bare dev server hosts and OSC 8 hyperlinks open in the OS browser through main, which
// hands on only http(s). A shell tab passes its id, so file paths in it also open as tabs.
export function attachTerminalLinks(term: Terminal, tabId?: string): void {
  term.loadAddon(
    new WebLinksAddon(openWeb, {
      urlRegex: SCHEMED_URL,
      hover: (_event, _text, range) => showTip(term, range, WEB_TIP),
      leave: hideTip
    })
  )
  term.registerLinkProvider({
    provideLinks: (y, callback) => callback(bareHostLinks(term, y))
  })
  if (tabId) {
    term.registerLinkProvider({
      provideLinks: (y, callback) => {
        filePathLinks(term, tabId, y).then(
          (links) => callback(links.length > 0 ? links : undefined),
          () => callback(undefined)
        )
      }
    })
  }
  term.options.linkHandler = {
    // file: links are let through to be routed above; main still refuses anything but http(s).
    allowNonHttpProtocols: true,
    activate: (event, uri) => void activateHyperlink(event, tabId, uri),
    hover: (_event, uri, range) =>
      showTip(term, range, fileUriPath(uri) === null ? WEB_TIP : FILE_TIP),
    leave: hideTip
  }
}

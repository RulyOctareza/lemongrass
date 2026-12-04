// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import type { IBufferLine, IBufferRange, ILink, Terminal } from '@xterm/xterm'
import { WebLinksAddon } from '@xterm/addon-web-links'
import { isMac } from './windowControls'
import { SCHEMED_URL, bareHostUrls, webUrlOf } from './terminalUrl'

// Opening takes the platform's modifier, since a plain click in a terminal is for focus and
// selection, and a link under the pointer must not fire on every click.
const TIP = isMac ? 'Cmd+click to open in your browser' : 'Ctrl+click to open in your browser'

function wantsOpen(event: MouseEvent): boolean {
  return isMac ? event.metaKey : event.ctrlKey
}

function open(event: MouseEvent, url: string): void {
  if (!wantsOpen(event)) return
  hideTip()
  void window.api.links.openExternal(url)
}

// The tooltip host shows a tip only for an element under the pointer, and the terminal is one
// canvas, so a transparent element is laid over the link's first row and told it is hovered. It
// takes no pointer events, so the terminal keeps the mouse; removing it hides the tip.
let tip: HTMLElement | undefined

function showTip(term: Terminal, range: IBufferRange): void {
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
  el.dataset.tip = TIP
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

function bareHostLinks(term: Terminal, y: number): ILink[] {
  const line = term.buffer.active.getLine(y - 1)
  if (!line) return []
  const { text, cellOf } = rowText(term, line)
  return (
    bareHostUrls(text)
      // At the start of a wrapped row the match may be the tail of a schemed URL from the row
      // above, which the addon already links.
      .filter((m) => !(line.isWrapped && m.index === 0))
      .map((m) => {
        const range = {
          start: { x: cellOf[m.index] + 1, y },
          end: { x: cellOf[m.index + m.text.length - 1] + 1, y }
        }
        return {
          range,
          text: m.text,
          activate: (event: MouseEvent) => open(event, webUrlOf(m.text)),
          hover: () => showTip(term, range),
          leave: hideTip
        }
      })
  )
}

// Plain URLs, bare dev server hosts and OSC 8 hyperlinks all open the same way, through main,
// which hands only http(s) URLs to the OS browser.
export function attachTerminalLinks(term: Terminal): void {
  term.loadAddon(
    new WebLinksAddon(open, {
      urlRegex: SCHEMED_URL,
      hover: (_event, _text, range) => showTip(term, range),
      leave: hideTip
    })
  )
  term.registerLinkProvider({
    provideLinks: (y, callback) => callback(bareHostLinks(term, y))
  })
  term.options.linkHandler = {
    activate: open,
    hover: (_event, _text, range) => showTip(term, range),
    leave: hideTip
  }
}

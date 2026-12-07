// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// The tree parse.ts builds and render.ts turns into HTML. Every `line` is a 0-based index into
// `source.split('\n')`, so an editor can map a block or a task box back to the text it came from.

export type Align = 'left' | 'center' | 'right' | null

export type Block =
  | { type: 'heading'; level: number; children: Inline[]; line: number }
  | { type: 'paragraph'; children: Inline[]; line: number }
  | { type: 'code'; lang: string; text: string; line: number }
  | { type: 'blockquote'; children: Block[]; line: number }
  | {
      type: 'list'
      ordered: boolean
      start: number
      tight: boolean
      items: ListItem[]
      line: number
    }
  | { type: 'table'; align: Align[]; head: Inline[][]; rows: Inline[][][]; line: number }
  | { type: 'hr'; line: number }
  // An HTML comment standing as its own block, kept as written.
  | { type: 'comment'; text: string; line: number }

export interface ListItem {
  children: Block[]
  // Set for a GFM task item; `line` is the source line holding its `[ ]` marker.
  task: { checked: boolean; line: number } | null
  line: number
}

export type Inline =
  | { type: 'text'; value: string }
  // A character reference such as `&amp;` or `&#169;`, kept as written for the browser to decode.
  | { type: 'entity'; value: string }
  | { type: 'code'; value: string }
  | { type: 'strong'; children: Inline[] }
  | { type: 'em'; children: Inline[] }
  | { type: 'del'; children: Inline[] }
  | { type: 'link'; href: string; title: string; children: Inline[] }
  | { type: 'image'; src: string; title: string; alt: string }
  // A raw HTML tag or comment found inline, kept as written; the renderer never emits it live.
  | { type: 'html'; value: string }
  | { type: 'br' }
  | { type: 'softbreak' }

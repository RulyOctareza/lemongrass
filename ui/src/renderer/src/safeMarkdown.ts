// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { parseMarkdown } from './markdown/parse.ts'
import { renderMarkdown } from './markdown/render.ts'

// Renders model-written markdown without producing live HTML: raw HTML, comments included, is
// shown as text, images are not loaded and links are not clickable.
export function renderSafeMarkdown(source: string): string {
  return renderMarkdown(parseMarkdown(source), { safe: true, breaks: true })
}

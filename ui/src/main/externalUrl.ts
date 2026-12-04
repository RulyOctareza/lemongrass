// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// Text from a terminal can come from a model or any program, so only web URLs pass there: a file:,
// mailto: or custom scheme would launch a local handler instead.
export const TERMINAL_PROTOCOLS: ReadonlySet<string> = new Set(['http:', 'https:'])

// window.open is reached only by a link the human clicks in rendered markdown, whose mailto links
// open the mail client.
export const WINDOW_OPEN_PROTOCOLS: ReadonlySet<string> = new Set(['http:', 'https:', 'mailto:'])

// The URL to hand to the OS, normalized, or null when it does not parse or its scheme is not allowed.
export function externalUrl(raw: string, protocols: ReadonlySet<string>): string | null {
  let url: URL
  try {
    url = new URL(raw.trim())
  } catch {
    return null
  }
  return protocols.has(url.protocol) ? url.href : null
}

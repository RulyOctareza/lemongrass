// SPDX-License-Identifier: Apache-2.0
// Copyright (C) 2026 The Sankasten Authors

// When the app tooltip shows and hides, apart from the DOM. The host reports where the pointer or
// focus is, and this decides: a first tip waits, so passing over a toolbar shows nothing, and once
// one has shown the next shows at once, so reading along a row of icons is not a wait per icon.

export const TIP_DELAY_MS = 500
// How long after a tip hides the next one still shows at once.
export const TIP_WARM_MS = 300

export interface TipController<A> {
  // The pointer or focus is on this anchor now, or on nothing with a tip.
  enter(anchor: A | null): void
  // Hide now, keeping the warm window, as when the pointer moves off or the page scrolls.
  leave(): void
  // Hide and keep the current anchor's tip back until the pointer or focus reaches another one,
  // as after a press or Escape, which say the user is done reading it.
  dismiss(): void
  shown(): A | null
}

export function createTipController<A>(
  onChange: (anchor: A | null) => void,
  delay = TIP_DELAY_MS,
  warmFor = TIP_WARM_MS
): TipController<A> {
  let shown: A | null = null
  let pending: A | null = null
  let held: A | null = null
  let warm = false
  let showTimer: ReturnType<typeof setTimeout> | undefined
  let warmTimer: ReturnType<typeof setTimeout> | undefined

  function show(anchor: A): void {
    clearTimeout(showTimer)
    clearTimeout(warmTimer)
    pending = null
    warm = false
    shown = anchor
    onChange(anchor)
  }

  function leave(): void {
    clearTimeout(showTimer)
    pending = null
    if (shown === null) return
    shown = null
    onChange(null)
    warm = true
    clearTimeout(warmTimer)
    warmTimer = setTimeout(() => (warm = false), warmFor)
  }

  function enter(anchor: A | null): void {
    if (anchor !== null && anchor === held) return
    held = null
    if (anchor === null) return leave()
    if (anchor === shown || anchor === pending) return
    if (shown !== null || warm) return show(anchor)
    clearTimeout(showTimer)
    pending = anchor
    showTimer = setTimeout(() => show(anchor), delay)
  }

  function dismiss(): void {
    held = shown ?? pending
    leave()
    clearTimeout(warmTimer)
    warm = false
  }

  return { enter, leave, dismiss, shown: () => shown }
}

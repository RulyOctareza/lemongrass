// SPDX-License-Identifier: Apache-2.0
// Copyright (C) 2026 The Sankasten Authors

import type { Directive } from 'vue'

// v-tip="text" gives a plain element the app tooltip in place of a native title. It only writes
// data-tip, which AppTooltipHost reads; an empty or missing value removes it, so no tip shows.
function setTip(el: HTMLElement, value: string | null | undefined): void {
  if (value) el.dataset.tip = value
  else delete el.dataset.tip
}

export const vTip: Directive<HTMLElement, string | null | undefined> = {
  mounted: (el, { value }) => setTip(el, value),
  updated: (el, { value }) => setTip(el, value)
}

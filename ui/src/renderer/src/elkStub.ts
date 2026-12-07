// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// Stands in for `elkjs`, which electron.vite.config.ts aliases here: ELK is a 3.4 MB EPL-2.0 or
// GPL-3.0 layout engine that Mermaid loads only for `layout: elk`, and lemongrass does not ship
// it. Such a diagram fails with this message and shows its source.
export default class ELK {
  layout(): Promise<never> {
    return Promise.reject(
      new Error(
        'The ELK layout is not included in lemongrass. Remove `layout: elk` to draw this diagram.'
      )
    )
  }
}

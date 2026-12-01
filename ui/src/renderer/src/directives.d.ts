// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import type { vTip } from '@sankasten'

// Types v-tip in every template; main.ts registers it on the app.
declare module 'vue' {
  interface GlobalDirectives {
    vTip: typeof vTip
  }
}

export {}

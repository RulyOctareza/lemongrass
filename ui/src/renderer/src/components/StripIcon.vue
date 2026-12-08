<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script setup lang="ts">
import { IconFrame } from '@sankasten'
// The workgroup glyph matches the workgroup tab's icon in tabKinds.ts, so the two read as the same thing.
const SHAPES = {
  account: [
    'M7 1.8a2.2 2.2 0 1 1 0 4.4a2.2 2.2 0 1 1 0-4.4',
    'M2.5 12.5c0-2.5 2-4 4.5-4s4.5 1.5 4.5 4'
  ],
  workgroup: [
    'M7 1.8a1.7 1.7 0 1 1 0 3.4a1.7 1.7 0 1 1 0-3.4',
    'M3 8.8a1.7 1.7 0 1 1 0 3.4a1.7 1.7 0 1 1 0-3.4',
    'M11 8.8a1.7 1.7 0 1 1 0 3.4a1.7 1.7 0 1 1 0-3.4',
    'M6 5l-2 4M8 5l2 4M4.7 10.5h4.6'
  ],
  home: ['M1.8 6.6L7 2.2l5.2 4.4', 'M3.2 5.6v6.4h7.6V5.6', 'M5.8 12V8.8h2.4V12'],
  pin: ['M5 1.8h4', 'M5.8 1.8v3.6L4 7.6h6L8.2 5.4V1.8', 'M7 7.6v4.6'],
  usage: ['M1.5 10.5a5.5 5.5 0 0 1 11 0', 'M7 10.5l2.6-3.2'],
  context: ['M2.5 2.5h9v9h-9z', 'M4.5 5h5', 'M4.5 7h5', 'M4.5 9h2.5'],
  cache: [
    'M2.5 3.6c0-1 2-1.8 4.5-1.8s4.5.8 4.5 1.8s-2 1.8-4.5 1.8s-4.5-.8-4.5-1.8z',
    'M2.5 3.6v6.8c0 1 2 1.8 4.5 1.8s4.5-.8 4.5-1.8V3.6',
    'M2.5 7c0 1 2 1.8 4.5 1.8s4.5-.8 4.5-1.8'
  ]
} as const

export type StripIconName = keyof typeof SHAPES

// inherit takes the color of the control around it, so a glyph inside a button follows the button's own states.
withDefaults(defineProps<{ name: StripIconName; size?: number; inherit?: boolean }>(), {
  size: 13,
  inherit: false
})
</script>

<template>
  <IconFrame class="strip-icon" :class="{ inherit }" :size="size">
    <path v-for="d in SHAPES[name]" :key="d" :d="d" />
  </IconFrame>
</template>

<style scoped>
.strip-icon {
  color: var(--color-fg-muted);
}

.strip-icon.inherit {
  color: inherit;
}
</style>

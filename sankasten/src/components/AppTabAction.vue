<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright (C) 2026 The Sankasten Authors -->

<script setup lang="ts">
// A glyph button inside a tab, such as a shortcut to a view the tab's work owns. Its glyph takes the tab's
// text color, as the tab's own icon does, and it takes only the glyph's room in the row: the hover fill
// reaches past the glyph without widening the tab. The click never reaches the tab, so it does not also
// select it.
defineProps<{
  // What a click does, such as "Browser open. Click to watch it."; tooltip and aria-label.
  label: string
}>()

const emit = defineEmits<{ click: [event: MouseEvent] }>()
</script>

<template>
  <button
    type="button"
    class="app-tab-action"
    :data-tip="label"
    :aria-label="label"
    @click.stop="emit('click', $event)"
  >
    <slot />
  </button>
</template>

<style scoped>
.app-tab-action {
  position: relative;
  box-sizing: border-box;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 13px;
  height: 13px;
  padding: 0;
  border: none;
  background: none;
  color: inherit;
  cursor: pointer;
}

/* The fill is a layer outside the box, so hovering shows a target without the glyph taking more room. It is
   tinted from the text color, so it reads on an active tab's amber as on a plain one. */
.app-tab-action::before {
  content: '';
  position: absolute;
  inset: -3px;
  border-radius: var(--radius-sm);
  background: transparent;
  transition: background var(--duration-fast) var(--ease-out);
}

.app-tab-action:hover::before {
  background: color-mix(in srgb, currentColor 16%, transparent);
}

.app-tab-action:focus-visible {
  outline: none;
}

.app-tab-action:focus-visible::before {
  outline: 1px solid var(--color-amber);
}

.app-tab-action :deep(svg) {
  position: relative;
  width: 13px;
  height: 13px;
}
</style>

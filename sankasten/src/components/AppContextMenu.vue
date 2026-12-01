<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright (C) 2026 The Sankasten Authors -->

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { pointAnchor, type MenuAnchor } from '../lib/menuPlacement'
import { useMenuPlacement } from '../lib/useMenuPlacement'
import AppConfirmButton from './AppConfirmButton.vue'

export interface MenuItem {
  key: string
  label: string
  disabled?: boolean
  title?: string
  // A destructive item is an AppConfirmButton, selected only on its armed click.
  confirm?: boolean
  // The armed prompt of a confirm item, starting with "Click again"; jade for a go action such as linking.
  confirmLabel?: string
  confirmTone?: 'error' | 'jade'
  // Stroke path data in a 14 by 14 box, drawn before the label.
  icon?: readonly string[]
}

// A right-click menu opens at the pointer, x and y; a menu opened from a control passes the
// control's edges as anchor, so a flipped menu still lines up with it.
const props = defineProps<{
  x?: number
  y?: number
  anchor?: MenuAnchor
  items: MenuItem[]
}>()

const emit = defineEmits<{
  select: [key: string]
  close: []
}>()

const root = ref<HTMLElement | null>(null)
const placement = useMenuPlacement(
  root,
  () => props.anchor ?? pointAnchor(props.x ?? 0, props.y ?? 0)
)

function onPointerDown(event: PointerEvent): void {
  if (!(event.target as HTMLElement).closest('.context-menu')) emit('close')
}

function onKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape') emit('close')
}

onMounted(() => {
  window.addEventListener('pointerdown', onPointerDown, true)
  window.addEventListener('keydown', onKeydown)
})

onBeforeUnmount(() => {
  window.removeEventListener('pointerdown', onPointerDown, true)
  window.removeEventListener('keydown', onKeydown)
})
</script>

<template>
  <div ref="root" class="context-menu" role="menu" :style="placement">
    <div v-if="$slots.note" class="menu-note"><slot name="note" /></div>
    <template v-for="item in items" :key="item.key">
      <AppConfirmButton
        v-if="item.confirm"
        class="menu-item"
        role="menuitem"
        :disabled="item.disabled"
        :title="item.title"
        :confirm-label="item.confirmLabel"
        :tone="item.confirmTone"
        @confirm="emit('select', item.key)"
      >
        <svg
          v-if="item.icon"
          class="menu-icon"
          width="13"
          height="13"
          viewBox="0 0 14 14"
          fill="none"
          stroke="currentColor"
          stroke-width="1.3"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path v-for="d in item.icon" :key="d" :d="d" />
        </svg>
        {{ item.label }}
      </AppConfirmButton>
      <button
        v-else
        class="menu-item"
        role="menuitem"
        :disabled="item.disabled"
        :data-tip="item.title"
        @click="emit('select', item.key)"
      >
        <svg
          v-if="item.icon"
          class="menu-icon"
          width="13"
          height="13"
          viewBox="0 0 14 14"
          fill="none"
          stroke="currentColor"
          stroke-width="1.3"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path v-for="d in item.icon" :key="d" :d="d" />
        </svg>
        {{ item.label }}
      </button>
    </template>
  </div>
</template>

<style scoped>
.context-menu {
  position: fixed;
  /* Its natural width, so a menu near the window's edge moves instead of squeezing. */
  width: max-content;
  z-index: 50;
  min-width: 180px;
  padding: var(--space-2);
  background: var(--layer-float);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-lg);
}

/* What the caller says about the items below, such as what a confirm will cost; it wraps rather
   than widening the menu. */
.menu-note {
  max-width: 280px;
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  margin-bottom: var(--space-1);
  padding: var(--space-1) var(--space-3) var(--space-2);
  border-bottom: 1px solid var(--color-border-default);
  color: var(--color-fg-secondary);
  font-size: var(--text-xs);
  line-height: var(--leading-normal);
}

.menu-item {
  display: flex;
  align-items: center;
  white-space: nowrap;
  gap: var(--space-2);
  width: 100%;
  padding: var(--space-1) var(--space-3);
  background: transparent;
  border: none;
  border-radius: var(--radius-sm);
  color: var(--color-fg-primary);
  font-family: var(--font-body);
  font-size: var(--text-sm);
  text-align: left;
  cursor: pointer;
}

/* Rows hover one level above the floating panel they sit in. */
.menu-item:hover:not(:disabled),
.menu-item:focus-visible:not(:disabled) {
  background: var(--layer-float-hover);
}

.menu-icon {
  flex-shrink: 0;
  color: var(--color-fg-secondary);
}

.menu-item:disabled .menu-icon {
  color: inherit;
}

.menu-item:disabled {
  color: var(--color-fg-muted);
  cursor: default;
}
</style>

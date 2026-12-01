<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright (C) 2026 The Sankasten Authors -->

<script setup lang="ts">
import { computed, ref } from 'vue'
import AppConfirmButton from './AppConfirmButton.vue'
import AppIcon from './AppIcon.vue'
import AppSpinner from './AppSpinner.vue'
import type { AppIconName } from '../icons/appIcons'

// A square button holding only a glyph, for navigation, toggles and row actions. The label is
// required because it is the button's only name: it becomes the tooltip and the aria-label. A
// caller's own title still wins as the tooltip, for a disabled reason.
const props = withDefaults(
  defineProps<{
    // An app-wide glyph; without it the default slot draws the glyph (any icon component or a
    // short text such as B or H1).
    icon?: AppIconName
    label: string
    // xs only for an action inside a list, tree or menu row.
    size?: 'xs' | 'sm' | 'md'
    // bare is the default for toolbars and rows; ghost adds a border; tinted fills in the tone.
    variant?: 'bare' | 'ghost' | 'tinted'
    // On bare it colors the glyph on hover only, on ghost and tinted it colors it always.
    tone?: 'neutral' | 'accent' | 'info' | 'success' | 'danger'
    // A toggle that is on, set as aria-pressed. Leave undefined for a plain action.
    pressed?: boolean
    // Work started by this button is running: the glyph becomes a spinner and clicks are ignored.
    busy?: boolean
    // A destructive action: the first click arms it and the second emits confirm instead of click.
    confirm?: boolean
    confirmLabel?: string
    // A small status dot on the glyph's top right corner, for a status on a small glyph where a
    // count badge would cover it.
    dot?: 'accent' | 'info' | 'success' | 'danger'
    // The tooltip when it should say more than the label, such as why the button is disabled.
    title?: string
  }>(),
  {
    icon: undefined,
    size: 'md',
    variant: 'bare',
    tone: 'neutral',
    pressed: undefined,
    busy: false,
    confirm: false,
    confirmLabel: 'Click again to confirm',
    dot: undefined,
    title: undefined
  }
)

const emit = defineEmits<{ click: [event: MouseEvent]; confirm: [] }>()

const tip = computed(() => props.title ?? props.label)

const el = ref<HTMLButtonElement | { $el: HTMLButtonElement } | null>(null)

// click is declared, so a caller's @click arrives here and busy can hold it back.
function onClick(event: MouseEvent): void {
  if (props.busy || props.confirm) return
  emit('click', event)
}

function onConfirm(): void {
  if (!props.busy) emit('confirm')
}

defineExpose({
  focus: () => {
    const target = el.value && '$el' in el.value ? el.value.$el : el.value
    target?.focus()
  }
})
</script>

<!-- disabled and other attributes fall through to the native button. -->
<template>
  <component
    :is="confirm ? AppConfirmButton : 'button'"
    ref="el"
    type="button"
    class="app-icon-button"
    :class="[
      `variant-${variant}`,
      `size-${size}`,
      `tone-${tone}`,
      { 'is-pressed': pressed, 'is-busy': busy }
    ]"
    :aria-label="label"
    :aria-pressed="pressed"
    :aria-busy="busy || undefined"
    v-bind="confirm ? { confirmLabel, title: tip } : { 'data-tip': tip }"
    @click="onClick"
    @confirm="onConfirm"
  >
    <span class="glyph">
      <AppSpinner v-if="busy" class="busy-glyph" />
      <AppIcon v-else-if="icon" :name="icon" />
      <slot v-else />
      <span v-if="dot" class="dot" :class="`dot-${dot}`" aria-hidden="true" />
    </span>
    <span v-if="$slots.trailing" class="trailing"><slot name="trailing" /></span>
    <span v-if="$slots.badge" class="badge"><slot name="badge" /></span>
  </component>
</template>

<style scoped>
/* Square at the control height. A transparent border on every variant keeps bare, ghost and
   tinted the same size, and min-width lets a short text glyph widen it instead of clipping. */
.app-icon-button {
  --h: var(--control-h-md);
  --glyph: var(--control-icon-md);
  --tone: var(--color-fg-primary);
  --tone-fill: var(--color-surface-3);
  position: relative;
  box-sizing: border-box;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  height: var(--h);
  min-width: var(--h);
  padding: 0 var(--space-1);
  border: 1px solid transparent;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--color-fg-muted);
  font-family: var(--font-body);
  font-size: var(--text-sm);
  font-weight: var(--weight-semibold);
  line-height: 1;
  white-space: nowrap;
  cursor: pointer;
  transition:
    background var(--duration-fast) var(--ease-out),
    color var(--duration-fast) var(--ease-out),
    border-color var(--duration-fast) var(--ease-out);
}

.size-sm {
  --h: var(--control-h-sm);
  --glyph: var(--control-icon-sm);
  font-size: var(--text-xs);
}

.size-xs {
  --h: var(--control-h-xs);
  --glyph: var(--control-icon-xs);
  padding: 0 2px;
  border-radius: var(--radius-sm);
  font-size: var(--text-xs);
}

/* Any glyph, from the icon prop or the slot, is drawn at the size's glyph height; the width
   follows the glyph's own viewBox. */
.app-icon-button :deep(svg) {
  height: var(--glyph);
  width: auto;
}

.tone-accent {
  --tone: var(--color-amber);
  --tone-fill: var(--color-amber-muted);
}

.tone-info {
  --tone: var(--color-info);
  --tone-fill: color-mix(in oklab, var(--color-info) 14%, transparent);
}

.tone-success {
  --tone: var(--color-success);
  --tone-fill: var(--color-success-muted);
}

.tone-danger {
  --tone: var(--color-error);
  --tone-fill: var(--color-error-muted);
}

/* --ghost-hover comes from a tinted surface such as a banner, so the hover keeps its hue. */
.app-icon-button:hover:not(:disabled) {
  background: var(--ghost-hover, var(--color-surface-2));
  color: var(--tone);
}

.variant-ghost {
  border-color: var(--color-border-default);
  color: var(--color-fg-secondary);
}

.variant-ghost:not(.tone-neutral) {
  color: var(--tone);
}

.variant-tinted {
  background: var(--tone-fill);
  color: var(--tone);
}

.variant-tinted.tone-neutral {
  color: var(--color-fg-secondary);
}

.variant-tinted:hover:not(:disabled) {
  background: var(--tone-fill);
  border-color: var(--tone);
}

.variant-tinted.tone-neutral:hover:not(:disabled) {
  border-color: var(--color-border-strong);
  color: var(--color-fg-primary);
}

/* Pressed has no hover look of its own: it stays amber, since the grey hover reads as off. The
   hover selector matches the hover rules' specificity so it wins over them. */
.app-icon-button.is-pressed,
.app-icon-button.is-pressed:hover:not(:disabled) {
  background: var(--color-amber-muted);
  color: var(--color-amber);
}

.app-icon-button:focus-visible {
  outline: 1px solid var(--color-amber);
  outline-offset: 1px;
}

.app-icon-button:disabled {
  color: var(--color-fg-disabled);
  cursor: default;
}

.variant-tinted:disabled {
  background: var(--color-surface-2);
}

.is-busy {
  cursor: progress;
}

/* Full opacity on purpose, so a running action reads as alive, not as disabled. */
.busy-glyph {
  color: var(--tone);
}

.tone-neutral .busy-glyph {
  color: var(--color-fg-primary);
}

/* The glyph's own box, so the dot sits on the glyph's corner whatever the button's width. */
.glyph {
  position: relative;
  display: inline-flex;
  align-items: center;
}

.dot {
  position: absolute;
  top: -2px;
  right: -3px;
  width: 5px;
  height: 5px;
  border-radius: 50%;
  pointer-events: none;
}

/* A small mark after the glyph, such as a direction arrow, centered on it and smaller. */
.trailing {
  display: inline-flex;
  align-items: center;
  margin-left: 3px;
}

.app-icon-button .trailing :deep(svg) {
  height: calc(var(--glyph) - 4px);
}

.dot-accent {
  background: var(--color-amber);
}

.dot-info {
  background: var(--color-info);
}

.dot-success {
  background: var(--color-success);
}

.dot-danger {
  background: var(--color-error);
}

/* Pinned to the top right corner and left unclipped, so a count can sit over the edge. */
.badge {
  position: absolute;
  top: -3px;
  right: -3px;
  pointer-events: none;
}
</style>

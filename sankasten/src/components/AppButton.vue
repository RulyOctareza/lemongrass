<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright (C) 2026 The Sankasten Authors -->

<script setup lang="ts">
import { ref } from 'vue'
import AppSpinner from './AppSpinner.vue'

const props = withDefaults(
  defineProps<{
    // text is frameless, for a secondary action in a toolbar or a row. inline has no box at all and
    // takes the surrounding text's font and color, for a value in a readout that opens its details,
    // so it lines up with the plain values beside it. tone colors text and ghost; the other
    // variants carry their own color. pressed marks a toggle that is on.
    variant?: 'primary' | 'ghost' | 'danger' | 'text' | 'inline'
    // xs only for an action inside a list, tree or menu row.
    size?: 'xs' | 'sm' | 'md'
    tone?: 'neutral' | 'accent' | 'info' | 'success' | 'danger'
    pressed?: boolean
    // Work started by this button is running: a spinner takes the label's place and clicks are
    // ignored. The button stays enabled, so leave disabled off while busy or it fades.
    busy?: boolean
    // The tooltip, shown by AppTooltipHost instead of a native title.
    title?: string
  }>(),
  {
    variant: 'ghost',
    size: 'md',
    tone: 'neutral',
    pressed: undefined,
    busy: false,
    title: undefined
  }
)

const el = ref<HTMLButtonElement | null>(null)

// A caller's @click falls through onto the native button after this handler, and Vue skips the
// handlers after one that stops immediate propagation, which is how busy holds the click back.
function holdWhileBusy(event: MouseEvent): void {
  if (props.busy) event.stopImmediatePropagation()
}

defineExpose({ focus: () => el.value?.focus() })
</script>

<!-- Attributes such as type, disabled and click handlers fall through to the native button, and
     with no type set it keeps the browser default, so a button inside a form still submits it. -->
<template>
  <button
    ref="el"
    class="app-button"
    :class="[
      variant,
      `app-button--${size}`,
      `tone-${tone}`,
      { 'is-pressed': pressed, 'is-busy': busy }
    ]"
    :aria-pressed="pressed"
    :aria-busy="busy || undefined"
    :data-tip="title"
    @click="holdWhileBusy"
  >
    <span class="content"><slot /></span>
    <AppSpinner v-if="busy" class="busy-spinner" />
  </button>
</template>

<style scoped>
/* The height comes from the size token and every variant has a 1px border, transparent where it
   is not drawn, so primary, ghost, danger and text buttons of one size are the same height. */
.app-button {
  position: relative;
  box-sizing: border-box;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-1);
  height: var(--control-h-md);
  padding: 0 var(--space-4);
  border: 1px solid transparent;
  border-radius: var(--radius-pill);
  font-family: var(--font-body);
  font-size: var(--text-xs);
  font-weight: var(--weight-medium);
  white-space: nowrap;
  cursor: pointer;
  transition:
    background var(--duration-fast) var(--ease-out),
    color var(--duration-fast) var(--ease-out);
}

.app-button--sm {
  height: var(--control-h-sm);
  padding: 0 var(--space-3);
}

.app-button--xs {
  height: var(--control-h-xs);
  padding: 0 var(--space-2);
}

.app-button:focus-visible {
  outline: 2px solid var(--color-fg-accent);
  outline-offset: 2px;
}

.app-button:disabled {
  opacity: 0.5;
  cursor: default;
}

/* Full opacity on purpose, so a running action reads as alive, not as disabled. */
.is-busy {
  cursor: progress;
}

/* The label's wrapper adds no box, so slot children keep the button's own gap. */
.content {
  display: contents;
}

/* The hidden label still sets the width, so the button keeps its size while the spinner shows. */
.is-busy .content {
  visibility: hidden;
}

/* Centered by auto margins at its own size; a translate would fight the spinner's turn, which is a
   transform too. */
.busy-spinner {
  position: absolute;
  inset: 0;
  width: fit-content;
  height: fit-content;
  margin: auto;
}

.primary {
  background: var(--color-amber);
  color: var(--color-on-fill);
}

.primary:hover:not(:disabled) {
  background: var(--color-amber-dim);
}

/* A faded amber reads as olive next to live amber, so a disabled primary is neutral instead. */
.primary:disabled {
  opacity: 1;
  background: var(--color-surface-3);
  color: var(--color-fg-muted);
}

.ghost {
  background: transparent;
  border-color: var(--color-border-default);
  color: var(--tone, var(--color-fg-secondary));
}

/* A surface with its own tint, such as a banner, sets --ghost-hover so the hover stays in its hue. */
.ghost:hover:not(:disabled),
.text:hover:not(:disabled) {
  color: var(--tone, var(--color-fg-primary));
  background: var(--ghost-hover, var(--color-surface-2));
}

.danger {
  background: transparent;
  border-color: var(--color-error);
  color: var(--color-error);
}

.danger:hover:not(:disabled) {
  /* Muted text drops below its contrast floor on a tint, so muted reads as secondary here. */
  --color-fg-muted: var(--color-fg-secondary);
  background: var(--color-error-muted);
}

.text {
  background: transparent;
  color: var(--tone, var(--color-fg-secondary));
}

/* Declared after the sizes, so no size gives it a control's height or padding. */
.inline {
  height: auto;
  padding: 0;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: inherit;
  font: inherit;
  text-decoration: underline dotted transparent;
  text-underline-offset: 3px;
}

.inline:hover:not(:disabled) {
  color: var(--color-fg-primary);
  text-decoration-color: currentColor;
}

/* A tone colors the label of a ghost or text button and keeps it on hover. */
.tone-accent {
  --tone: var(--color-amber);
}

.tone-info {
  --tone: var(--color-info);
}

.tone-success {
  --tone: var(--color-success);
}

.tone-danger {
  --tone: var(--color-error);
}

/* Pressed has no hover look of its own: it stays amber, since the grey hover reads as off. */
.ghost.is-pressed,
.text.is-pressed,
.ghost.is-pressed:hover:not(:disabled),
.text.is-pressed:hover:not(:disabled) {
  /* Muted text drops below its contrast floor on a tint, so muted reads as secondary here. */
  --color-fg-muted: var(--color-fg-secondary);
  background: var(--color-amber-muted);
  color: var(--color-amber);
}
</style>

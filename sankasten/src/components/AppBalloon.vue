<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright (C) 2026 The Sankasten Authors -->

<script setup lang="ts">
// A short notice that pops up beside its anchor to catch the eye without being asked for, and stays
// until a press on it dismisses it. It renders in body, fixed under the anchor or above it when there
// is no room, with a tail pointing at the anchor. A press never moves focus, so a terminal or editor
// under it keeps its keyboard. While the anchor is hidden, such as on a pane that is not shown, the
// balloon hides with it.
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import AppIcon from './AppIcon.vue'
import { placeFloat } from '../lib/floatPlace'

const props = withDefaults(
  defineProps<{
    anchor: HTMLElement | null
    tone?: 'warning' | 'danger'
  }>(),
  { tone: 'warning' }
)

const emit = defineEmits<{ dismiss: [] }>()

const GAP = 8
const TAIL_INSET = 14

const balloonRef = ref<HTMLElement | null>(null)
const left = ref(0)
const top = ref<number | null>(null)
const bottom = ref<number | null>(null)
const tailX = ref(TAIL_INSET)
const visible = ref(false)

const style = computed(() => ({
  left: `${left.value}px`,
  top: top.value !== null ? `${top.value}px` : 'auto',
  bottom: bottom.value !== null ? `${bottom.value}px` : 'auto',
  '--tail-x': `${tailX.value}px`
}))

function place(): void {
  const anchor = props.anchor
  const balloon = balloonRef.value
  if (!anchor || !balloon) return
  const rect = anchor.getBoundingClientRect()
  if (rect.width === 0 && rect.height === 0) {
    visible.value = false
    return
  }
  const p = placeFloat(rect, balloon.offsetWidth, balloon.offsetHeight, GAP)
  left.value = p.left
  top.value = p.top ?? null
  bottom.value = p.bottom ?? null
  const centre = rect.left + rect.width / 2 - p.left
  tailX.value = Math.max(TAIL_INSET, Math.min(centre, balloon.offsetWidth - TAIL_INSET))
  visible.value = true
}

let resizes: ResizeObserver | null = null
let sightings: IntersectionObserver | null = null

function watchAnchor(anchor: HTMLElement | null): void {
  resizes?.disconnect()
  sightings?.disconnect()
  resizes = sightings = null
  const method = anchor ? 'addEventListener' : 'removeEventListener'
  window[method]('resize', place)
  document[method]('scroll', place, true)
  if (!anchor) return
  // A pane resized by a split moves its anchor without a window resize, and a pane hidden or shown
  // changes the anchor's visibility without any event.
  resizes = new ResizeObserver(place)
  resizes.observe(anchor.parentElement ?? anchor)
  sightings = new IntersectionObserver(place)
  sightings.observe(anchor)
}

watch(
  () => props.anchor,
  async (anchor) => {
    visible.value = false
    watchAnchor(anchor)
    if (!anchor) return
    await nextTick()
    place()
  },
  { immediate: true }
)

onBeforeUnmount(() => watchAnchor(null))
</script>

<template>
  <Teleport to="body">
    <button
      v-if="anchor"
      ref="balloonRef"
      type="button"
      class="app-balloon"
      :class="[`tone-${tone}`, { visible, above: bottom !== null }]"
      :style="style"
      role="status"
      aria-live="polite"
      @mousedown.prevent
      @click="emit('dismiss')"
    >
      <AppIcon name="warning" :size="14" class="balloon-icon" />
      <span class="balloon-text"><slot /></span>
    </button>
  </Teleport>
</template>

<style scoped>
/* Above the app modal and the info popover, below the confirm callout and the tooltip. The tinted
   fill sits on a solid surface, since the balloon often floats over terminal text. */
.app-balloon {
  --balloon-tint: var(--color-amber-muted);
  --balloon-edge: var(--color-amber-dim);
  --balloon-fill: linear-gradient(var(--balloon-tint), var(--balloon-tint)), var(--color-surface-1);
  position: fixed;
  z-index: 960;
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
  max-width: 260px;
  padding: var(--space-2) var(--space-3);
  background: var(--balloon-fill);
  border: 1px solid var(--balloon-edge);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-md);
  color: var(--color-fg-primary);
  font-family: var(--font-body);
  font-size: var(--text-xs);
  line-height: 1.4;
  text-align: left;
  cursor: pointer;
  visibility: hidden;
}

.app-balloon.visible {
  visibility: visible;
  animation: balloon-pop 180ms ease-out;
}

.tone-danger {
  --balloon-tint: var(--color-error-muted);
  --balloon-edge: color-mix(in srgb, var(--color-error) 60%, transparent);
}

/* The tail is a square turned on its corner, filled like the balloon and edged on the two sides
   facing out, so it reads as part of the outline. */
.app-balloon::before {
  content: '';
  position: absolute;
  top: -5px;
  left: calc(var(--tail-x) - 5px);
  width: 9px;
  height: 9px;
  background: var(--balloon-fill);
  border-top: 1px solid var(--balloon-edge);
  border-left: 1px solid var(--balloon-edge);
  transform: rotate(45deg);
}

.app-balloon.above::before {
  top: auto;
  bottom: -5px;
  transform: rotate(225deg);
}

.balloon-icon {
  flex-shrink: 0;
  margin-top: 1px;
  color: var(--color-warning);
}

.tone-danger .balloon-icon {
  color: var(--color-error);
}

@keyframes balloon-pop {
  from {
    opacity: 0;
    transform: translateY(-4px);
  }
}

.app-balloon.above.visible {
  animation-name: balloon-pop-up;
}

@keyframes balloon-pop-up {
  from {
    opacity: 0;
    transform: translateY(4px);
  }
}

@media (prefers-reduced-motion: reduce) {
  .app-balloon.visible {
    animation: none;
  }
}
</style>

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright (C) 2026 The Sankasten Authors -->

<script setup lang="ts">
// The app's one tooltip, mounted once at the app's root. Any element with data-tip, written by a
// shared component's title or label or by v-tip, shows its text here instead of a native title,
// which the browser draws in its own look and over the app's own floats. The listeners are
// delegated on the document, so an anchor needs no listener of its own.
import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { placeFloat, placementStyle } from '../lib/floatPlace'
import { createTipController } from '../lib/tooltip'

const ID = 'app-tooltip'
const GAP = 6
// An empty data-tip counts as none, so it never hides an outer anchor's tip.
const ANCHOR = '[data-tip]:not([data-tip=""])'

const text = ref('')
const cardRef = ref<HTMLElement | null>(null)
const style = ref<Record<string, string>>({})
const placed = ref(false)

let anchor: HTMLElement | null = null
// Whether the current tip came from keyboard focus, so only a focus move hides it.
let viaFocus = false
let observer: MutationObserver | null = null

const tips = createTipController<HTMLElement>((el) => void show(el))

function tipAnchor(target: EventTarget | null): HTMLElement | null {
  return target instanceof Element ? target.closest<HTMLElement>(ANCHOR) : null
}

// Centered under the anchor, then kept inside the window by placeFloat.
function place(): void {
  const card = cardRef.value
  if (!anchor || !card) return
  const r = anchor.getBoundingClientRect()
  const left = r.left + r.width / 2 - card.offsetWidth / 2
  const centered = new DOMRect(left, r.top, card.offsetWidth, r.height)
  style.value = placementStyle(placeFloat(centered, card.offsetWidth, card.offsetHeight, GAP))
  placed.value = true
}

function describe(el: HTMLElement, on: boolean): void {
  const ids = (el.getAttribute('aria-describedby') ?? '').split(' ').filter((id) => id && id !== ID)
  // A tip that repeats the accessible name would be read twice.
  if (on && el.dataset.tip !== el.getAttribute('aria-label')) ids.push(ID)
  if (ids.length) el.setAttribute('aria-describedby', ids.join(' '))
  else el.removeAttribute('aria-describedby')
}

// A shown tip follows its anchor: new text replaces it, and a removed tip or anchor hides it, as
// when a confirm arms or a row is deleted under the pointer.
function watchAnchor(el: HTMLElement): void {
  observer = new MutationObserver(() => {
    if (!el.isConnected || !el.matches(ANCHOR)) return tips.leave()
    if (el.dataset.tip === text.value) return
    text.value = el.dataset.tip ?? ''
    describe(el, true)
    void nextTick(place)
  })
  observer.observe(el, { attributes: true, attributeFilter: ['data-tip'] })
  observer.observe(document.body, { childList: true, subtree: true })
}

async function show(el: HTMLElement | null): Promise<void> {
  // The anchor or its tip can go during the delay, before anything watched it.
  if (el && (!el.isConnected || !el.matches(ANCHOR))) return tips.leave()
  observer?.disconnect()
  observer = null
  if (anchor) describe(anchor, false)
  anchor = el
  placed.value = false
  style.value = {}
  if (!el) {
    text.value = ''
    return
  }
  text.value = el.dataset.tip ?? ''
  describe(el, true)
  watchAnchor(el)
  await nextTick()
  place()
}

function onPointerOver(event: PointerEvent): void {
  if (event.pointerType === 'touch') return
  viaFocus = false
  tips.enter(tipAnchor(event.target))
}

// Leaving the window, or into a webview or iframe, has no element to land on.
function onPointerOut(event: PointerEvent): void {
  if (!event.relatedTarget && !viaFocus) tips.enter(null)
}

function onFocusIn(event: FocusEvent): void {
  const target = event.target
  if (!(target instanceof Element) || !target.matches(':focus-visible')) return
  viaFocus = true
  tips.enter(tipAnchor(target))
}

function onFocusOut(): void {
  if (viaFocus) tips.leave()
}

// Any key but a focus move or a bare modifier dismisses, so typing into a field with a tip, or
// Escape, clears it out of the way; Tab moves focus, and the next field shows its own tip.
const QUIET_KEYS = new Set(['Tab', 'Shift', 'Control', 'Alt', 'Meta'])

function onKeyDown(event: KeyboardEvent): void {
  if (!QUIET_KEYS.has(event.key)) tips.dismiss()
}

const dismiss = (): void => tips.dismiss()
const leave = (): void => tips.leave()

// Only a scroll that moves the anchor hides the tip: a terminal following its output scrolls all
// the time, and that must not clear a tip elsewhere in the window.
function onScroll(event: Event): void {
  const target = event.target
  if (anchor && (target === document || (target instanceof Node && target.contains(anchor)))) {
    tips.leave()
  }
}

const CAPTURE = { capture: true, passive: true }

onMounted(() => {
  document.addEventListener('pointerover', onPointerOver)
  document.addEventListener('pointerout', onPointerOut)
  document.addEventListener('focusin', onFocusIn)
  document.addEventListener('focusout', onFocusOut)
  document.addEventListener('pointerdown', dismiss, CAPTURE)
  document.addEventListener('keydown', onKeyDown, CAPTURE)
  document.addEventListener('scroll', onScroll, CAPTURE)
  document.addEventListener('wheel', leave, CAPTURE)
  window.addEventListener('blur', leave)
  window.addEventListener('resize', leave)
})

onBeforeUnmount(() => {
  document.removeEventListener('pointerover', onPointerOver)
  document.removeEventListener('pointerout', onPointerOut)
  document.removeEventListener('focusin', onFocusIn)
  document.removeEventListener('focusout', onFocusOut)
  document.removeEventListener('pointerdown', dismiss, CAPTURE)
  document.removeEventListener('keydown', onKeyDown, CAPTURE)
  document.removeEventListener('scroll', onScroll, CAPTURE)
  document.removeEventListener('wheel', leave, CAPTURE)
  window.removeEventListener('blur', leave)
  window.removeEventListener('resize', leave)
  tips.leave()
  observer?.disconnect()
})
</script>

<template>
  <Teleport to="body">
    <div
      v-if="text"
      :id="ID"
      ref="cardRef"
      class="app-tooltip"
      :class="{ placed }"
      role="tooltip"
      :style="style"
    >
      {{ text }}
    </div>
  </Teleport>
</template>

<style scoped>
/* Above every modal, popover and confirm callout, since it belongs to whatever is under the
   pointer. A solid fill, since it lies over content. Hidden until placed, so it never flashes at
   the window's corner. pre-line keeps a caller's line break, such as a value and its action. */
.app-tooltip {
  position: fixed;
  top: 0;
  left: 0;
  z-index: 1100;
  box-sizing: border-box;
  max-width: 320px;
  padding: var(--space-1) var(--space-2);
  background: var(--layer-float);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-sm);
  box-shadow: var(--shadow-md);
  color: var(--color-fg-primary);
  font-family: var(--font-body);
  font-size: var(--text-xs);
  font-weight: var(--weight-regular);
  line-height: 1.4;
  white-space: pre-line;
  overflow-wrap: anywhere;
  pointer-events: none;
  visibility: hidden;
  opacity: 0;
}

.app-tooltip.placed {
  visibility: visible;
  opacity: 1;
  transition: opacity var(--duration-fast) var(--ease-out);
}

@media (prefers-reduced-motion: reduce) {
  .app-tooltip.placed {
    transition: none;
  }
}
</style>

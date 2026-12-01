<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import type { WebBounds, WebState } from '../../../preload/types'
import { AppEmptyState } from '@sankasten'

const props = defineProps<{
  shellTabId: string
}>()

const SYNC_MS = 250
// Inset of the sample points from the host's edge, so a rounded or bordered edge does not count as covered.
const SAMPLE_INSET = 4
// Spacing of the sample points along the host's edges, under the width of the narrowest menu.
const EDGE_STEP = 48

const host = ref<HTMLDivElement>()
const state = ref<WebState | null>(null)
let attached = false
let lastBounds = ''
let pendingFrame = 0
let dragging = false

const shown = computed(() => (state.value?.open ? state.value : null))
// After a flush of the active user or a failed login the browser stays open with no page to show, so the host
// would be an empty dark area without its own empty state.
const noUser = computed(() => shown.value !== null && shown.value.user === '')
// The view is detached while something is drawn over the host or a tab is dragged, which would
// otherwise leave the host an empty dark area that reads as broken.
const hiddenForCover = ref(false)

// The view is a native surface above the DOM, so it only stays attached while nothing in the page is drawn over the host.
function covered(rect: DOMRect): boolean {
  const el = host.value
  if (!el) return true
  const left = rect.left + SAMPLE_INSET
  const top = rect.top + SAMPLE_INSET
  const right = rect.right - SAMPLE_INSET
  const bottom = rect.bottom - SAMPLE_INSET
  // Anything drawn over the host from outside it, such as a header dropdown, crosses one of its
  // edges, so the edges are sampled densely enough to catch a narrow menu; the center catches a
  // centered modal.
  const points: [number, number][] = [[(left + right) / 2, (top + bottom) / 2]]
  const across = Math.max(1, Math.ceil((right - left) / EDGE_STEP))
  const down = Math.max(1, Math.ceil((bottom - top) / EDGE_STEP))
  for (let i = 0; i <= across; i++) {
    const x = left + ((right - left) * i) / across
    points.push([x, top], [x, bottom])
  }
  for (let i = 1; i < down; i++) {
    const y = top + ((bottom - top) * i) / down
    points.push([left, y], [right, y])
  }
  return points.some(([x, y]) => {
    const hit = document.elementFromPoint(x, y)
    return hit !== null && !el.contains(hit)
  })
}

// The page may be zoomed (webFrame zoom), while the view's bounds are in window DIPs. The window is frameless, so its outer width over the page's inner width is the zoom factor.
function toBounds(rect: DOMRect): WebBounds {
  const factor = window.innerWidth > 0 ? window.outerWidth / window.innerWidth : 1
  return {
    x: Math.round(rect.left * factor),
    y: Math.round(rect.top * factor),
    width: Math.round(rect.width * factor),
    height: Math.round(rect.height * factor)
  }
}

function detach(): void {
  if (!attached) return
  attached = false
  lastBounds = ''
  void window.api.web.detach(props.shellTabId)
}

function sync(): void {
  const el = host.value
  if (!el) return
  const rect = el.getBoundingClientRect()
  const sized = rect.width > 0 && rect.height > 0 && !document.hidden
  hiddenForCover.value = sized && (dragging || covered(rect))
  const visible = sized && !hiddenForCover.value
  if (!visible) {
    detach()
    return
  }
  const bounds = toBounds(rect)
  const key = `${bounds.x},${bounds.y},${bounds.width},${bounds.height}`
  if (attached && key === lastBounds) return
  lastBounds = key
  if (attached) {
    void window.api.web.setBounds(props.shellTabId, bounds)
  } else {
    attached = true
    void window.api.web.attach(props.shellTabId, bounds)
  }
}

function scheduleSync(): void {
  if (pendingFrame) return
  pendingFrame = requestAnimationFrame(() => {
    pendingFrame = 0
    sync()
  })
}

function onDragStart(): void {
  dragging = true
  sync()
}

function onDragEnd(): void {
  dragging = false
  scheduleSync()
}

let resizeObserver: ResizeObserver | undefined
let mutationObserver: MutationObserver | undefined
let unsubscribe: (() => void) | undefined
let timer: ReturnType<typeof setInterval> | undefined

onMounted(() => {
  unsubscribe = window.api.web.onState((next) => {
    if (next.tabId === props.shellTabId) state.value = next
  })
  void window.api.web.getState(props.shellTabId).then((current) => {
    if (!state.value) state.value = current
  })
  resizeObserver = new ResizeObserver(scheduleSync)
  if (host.value) resizeObserver.observe(host.value)
  mutationObserver = new MutationObserver(scheduleSync)
  mutationObserver.observe(document.body, {
    subtree: true,
    childList: true,
    attributes: true,
    attributeFilter: ['class', 'style']
  })
  window.addEventListener('resize', scheduleSync)
  window.addEventListener('dragstart', onDragStart, true)
  window.addEventListener('dragend', onDragEnd, true)
  window.addEventListener('drop', onDragEnd, true)
  document.addEventListener('visibilitychange', scheduleSync)
  // Moves that change neither size nor DOM, such as a sibling pane resizing, are only caught here.
  timer = setInterval(sync, SYNC_MS)
  sync()
})

onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  mutationObserver?.disconnect()
  unsubscribe?.()
  clearInterval(timer)
  cancelAnimationFrame(pendingFrame)
  window.removeEventListener('resize', scheduleSync)
  window.removeEventListener('dragstart', onDragStart, true)
  window.removeEventListener('dragend', onDragEnd, true)
  window.removeEventListener('drop', onDragEnd, true)
  document.removeEventListener('visibilitychange', scheduleSync)
  detach()
})
</script>

<template>
  <div class="web-pane">
    <div class="web-bar">
      <span v-tip="shown?.url" class="web-url">{{ shown?.url || 'No page open' }}</span>
      <span v-if="shown?.title" v-tip="shown.title" class="web-title">{{ shown.title }}</span>
      <span v-if="shown?.user" class="web-user">as {{ shown.user }}</span>
      <span class="web-watch">Watch only</span>
    </div>
    <div ref="host" class="web-host">
      <AppEmptyState
        v-if="!shown"
        layout="fill"
        title="No page open yet."
        detail="The browser appears here when an agent in that shell tab opens a page."
      />
      <AppEmptyState
        v-else-if="noUser"
        layout="fill"
        title="No user is active."
        detail="The page appears again when the agent opens it as a user."
      />
      <AppEmptyState
        v-else-if="hiddenForCover"
        layout="fill"
        title="Page hidden while something is open over it."
      />
    </div>
  </div>
</template>

<style scoped>
.web-pane {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
}

.web-bar {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-2) var(--space-4);
  border-bottom: 1px solid var(--color-border-subtle);
  background: var(--color-surface-1);
  font-size: var(--text-xs);
  white-space: nowrap;
}

.web-url {
  flex: 0 1 50%;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  color: var(--color-fg-primary);
  font-family: var(--font-mono);
}

.web-title {
  flex: 1 1 0;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  color: var(--color-fg-secondary);
}

.web-user {
  flex-shrink: 0;
  padding: 0 var(--space-2);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-pill);
  color: var(--color-fg-accent);
}

.web-watch {
  flex-shrink: 0;
  margin-left: auto;
  color: var(--color-fg-muted);
}

.web-host {
  display: flex;
  flex: 1;
  align-items: center;
  justify-content: center;
  min-height: 0;
  background: var(--color-surface-0);
}
</style>

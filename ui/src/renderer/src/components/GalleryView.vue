<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { AppEmptyState, AppIconButton, vTip, vWheelScrollX } from '@sankasten'
import { mediaUrlFor, resolveAfterRefresh, stepMediaIndex } from '../galleryRouting'
import { galleryFocus, setGalleryPath, type ProjectRef } from '../workspace'
import type { MediaItem, WorkspaceTab } from '../../../preload/types'

type GalleryTab = Extract<WorkspaceTab, { kind: 'gallery' }>

const props = defineProps<{
  project: ProjectRef
  tab: GalleryTab
}>()

const rootEl = ref<HTMLElement | null>(null)
const stripEl = ref<HTMLElement | null>(null)
const items = ref<MediaItem[]>([])
const loading = ref(true)
// Video decode failure is tracked per URL so a rewritten file with a fresh mtime retries cleanly.
const failedSrc = ref('')

let requestSeq = 0

const currentIndex = computed(() => items.value.findIndex((item) => item.path === props.tab.path))
const currentItem = computed<MediaItem | null>(() =>
  currentIndex.value >= 0 ? items.value[currentIndex.value] : null
)
const canStep = computed(() => items.value.length > 1)

const dirLabel = computed(() => {
  if (props.tab.root === 'biblio') return props.tab.dir ? `biblio/${props.tab.dir}` : 'biblio'
  return props.tab.dir || '.'
})

const currentSrc = computed(() => {
  const item = currentItem.value
  if (!item) return ''
  return mediaUrlFor(props.project.path, props.tab.root, item.path, item.kind, item.modifiedMs)
})

function thumbSrc(item: MediaItem): string {
  return mediaUrlFor(props.project.path, props.tab.root, item.path, item.kind, item.modifiedMs)
}

watch(currentSrc, () => {
  failedSrc.value = ''
})

async function loadDirectory(showLoading = false): Promise<void> {
  const seq = ++requestSeq
  if (showLoading) loading.value = true
  const previousIndex = items.value.findIndex((item) => item.path === props.tab.path)
  const list =
    props.tab.root === 'biblio'
      ? await window.api.biblio.listMedia(props.project.path, props.tab.dir)
      : await window.api.projectFiles.listMedia(props.project.path, props.tab.dir)
  if (seq !== requestSeq) return
  items.value = list ?? []
  loading.value = false
  const resolved = resolveAfterRefresh(items.value, props.tab.path, previousIndex)
  if (resolved && resolved !== props.tab.path) {
    setGalleryPath(props.project, props.tab.id, resolved)
  }
}

watch(
  () => [props.project.path, props.tab.root, props.tab.dir] as const,
  () => void loadDirectory(true),
  { immediate: true }
)

watch(
  () => galleryFocus.seq,
  () => {
    if (galleryFocus.tabId === props.tab.id) {
      void nextTick(() => rootEl.value?.focus({ preventScroll: true }))
    }
  }
)

watch(currentIndex, () => {
  void nextTick(() => {
    stripEl.value
      ?.querySelector<HTMLElement>('.thumb.active')
      ?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  })
})

function step(delta: -1 | 1): void {
  const next = stepMediaIndex(items.value.length, currentIndex.value, delta)
  if (next === -1) return
  setGalleryPath(props.project, props.tab.id, items.value[next].path)
}

function select(item: MediaItem): void {
  setGalleryPath(props.project, props.tab.id, item.path)
  rootEl.value?.focus({ preventScroll: true })
}

function onKeydown(event: KeyboardEvent): void {
  if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return
  // Let a focused video keep native Left and Right timeline seeking.
  if (
    event.target instanceof HTMLVideoElement ||
    event.target instanceof HTMLInputElement ||
    event.target instanceof HTMLTextAreaElement
  ) {
    return
  }
  if (event.key === 'ArrowLeft') {
    event.preventDefault()
    step(-1)
  } else if (event.key === 'ArrowRight') {
    event.preventDefault()
    step(1)
  }
}

function onStagePointerDown(event: PointerEvent): void {
  if (event.target instanceof HTMLVideoElement) return
  rootEl.value?.focus({ preventScroll: true })
}

let stopBiblioWatch: (() => void) | null = null
let stopProjectWatch: (() => void) | null = null

onMounted(() => {
  if (galleryFocus.tabId === props.tab.id) {
    void nextTick(() => rootEl.value?.focus({ preventScroll: true }))
  }
  stopBiblioWatch = window.api.biblio.onChanged((projectPath) => {
    if (props.tab.root === 'biblio' && projectPath === props.project.path) {
      void loadDirectory(false)
    }
  })
  stopProjectWatch = window.api.projectFiles.onChanged((change) => {
    if (
      props.tab.root === 'project' &&
      change.projectPath === props.project.path &&
      change.dir === props.tab.dir
    ) {
      void loadDirectory(false)
    }
  })
})

onBeforeUnmount(() => {
  stopBiblioWatch?.()
  stopProjectWatch?.()
})
</script>

<template>
  <div
    ref="rootEl"
    class="gallery-view"
    tabindex="-1"
    @keydown="onKeydown"
    @pointerdown="onStagePointerDown"
  >
    <div v-if="!loading && currentItem" class="gallery-bar">
      <div class="gallery-meta">
        <span class="gallery-dir">{{ dirLabel }}</span>
        <span class="gallery-sep" aria-hidden="true">/</span>
        <span class="gallery-name">{{ currentItem.name }}</span>
      </div>
      <div class="gallery-nav">
        <span class="gallery-count">{{ currentIndex + 1 }} / {{ items.length }}</span>
        <AppIconButton
          icon="chevronLeft"
          label="Previous image"
          size="sm"
          variant="ghost"
          :disabled="!canStep"
          @click="step(-1)"
        />
        <AppIconButton
          icon="chevronRight"
          label="Next image"
          size="sm"
          variant="ghost"
          :disabled="!canStep"
          @click="step(1)"
        />
      </div>
    </div>

    <div class="gallery-stage">
      <AppEmptyState v-if="loading" layout="fill" loading title="Loading..." />
      <AppEmptyState
        v-else-if="!currentItem"
        layout="fill"
        title="No images or videos in this folder."
        detail="Close the tab or pick another file from the sidebar."
      />
      <img
        v-else-if="currentItem.kind === 'image'"
        :key="currentSrc"
        :src="currentSrc"
        :alt="currentItem.name"
      />
      <AppEmptyState
        v-else-if="failedSrc === currentSrc"
        layout="fill"
        title="This video could not be played."
      />
      <video
        v-else
        :key="currentSrc"
        :src="currentSrc"
        :aria-label="currentItem.name"
        controls
        preload="metadata"
        @error="failedSrc = currentSrc"
      />
    </div>

    <div v-if="!loading && items.length > 1" ref="stripEl" v-wheel-scroll-x class="gallery-strip">
      <button
        v-for="item in items"
        :key="item.path"
        v-tip="item.name"
        type="button"
        class="thumb"
        :class="{ active: item.path === currentItem?.path, video: item.kind === 'video' }"
        :aria-label="item.name"
        :aria-current="item.path === currentItem?.path ? 'true' : undefined"
        @click="select(item)"
      >
        <img
          v-if="item.kind === 'image'"
          :src="thumbSrc(item)"
          :alt="item.name"
          loading="lazy"
          decoding="async"
        />
        <span v-else class="thumb-video">
          <svg
            width="16"
            height="16"
            viewBox="0 0 14 14"
            fill="none"
            stroke="currentColor"
            stroke-width="1.2"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <rect x="1.5" y="2.5" width="11" height="9" rx="1.2" />
            <path d="M5.75 5.25v3.5L8.75 7z" fill="currentColor" stroke="none" />
          </svg>
          <span class="thumb-video-name">{{ item.name }}</span>
        </span>
      </button>
    </div>
  </div>
</template>

<style scoped>
.gallery-view {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  outline: none;
  background: var(--color-surface-0);
}

.gallery-bar {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-1) var(--space-3);
  background: var(--layer-card);
  border-bottom: 1px solid var(--color-border-subtle);
}

.gallery-meta {
  min-width: 0;
  display: flex;
  align-items: baseline;
  gap: var(--space-1);
  overflow: hidden;
  white-space: nowrap;
}

.gallery-dir {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--color-fg-muted);
  overflow: hidden;
  text-overflow: ellipsis;
}

.gallery-sep {
  color: var(--color-fg-muted);
  font-size: var(--text-xs);
}

.gallery-name {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-weight: var(--weight-medium);
  color: var(--color-fg-primary);
  overflow: hidden;
  text-overflow: ellipsis;
}

.gallery-nav {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: var(--space-1);
}

.gallery-count {
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--color-fg-secondary);
  margin-right: var(--space-1);
  font-variant-numeric: tabular-nums;
}

.gallery-stage {
  flex: 1;
  min-height: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: var(--space-4);
  overflow: hidden;
}

.gallery-stage img,
.gallery-stage video {
  max-width: 100%;
  max-height: 100%;
  object-fit: contain;
  border-radius: var(--radius-sm);
}

.gallery-strip {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-3);
  background: var(--layer-card);
  border-top: 1px solid var(--color-border-subtle);
  overflow-x: auto;
  overflow-y: hidden;
}

.thumb {
  flex-shrink: 0;
  width: 64px;
  height: 46px;
  padding: 0;
  border: 2px solid transparent;
  border-radius: var(--radius-md);
  background: var(--color-surface-0);
  overflow: hidden;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
}

.thumb:hover {
  border-color: var(--color-border-strong);
}

.thumb.active {
  border-color: var(--color-amber);
}

.thumb img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}

.thumb-video {
  width: 100%;
  height: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 2px;
  padding: 2px 4px;
  background: var(--color-surface-2);
  color: var(--color-icon-video);
}

.thumb-video-name {
  max-width: 100%;
  font-family: var(--font-mono);
  font-size: 9px;
  line-height: 1.1;
  color: var(--color-fg-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>

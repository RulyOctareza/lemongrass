<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script lang="ts">
import { reactive } from 'vue'

type MarkdownMode = 'formatted' | 'source'

// Kept outside the component because the body unmounts while its tab is in the background.
const markdownModes = reactive(new Map<string, MarkdownMode>())
</script>

<script setup lang="ts">
import { computed, onMounted, watch } from 'vue'
import { AppEmptyState, AppSegmented } from '@sankasten'
import MarkdownReader from './MarkdownReader.vue'
import ReadOnlyFile from './ReadOnlyFile.vue'
import {
  isMarkdownPath,
  loadProjectFile,
  openGallery,
  openProjectFile,
  documentsOf,
  type ProjectRef
} from '../workspace'
import { isMediaPath } from '../galleryRouting'
import { projectImageUrl, renderReaderMarkdown } from '../readerMarkdown'
import { isMermaidPath, mermaidFileMarkdown } from '../mermaidSource'
import { clearLineReveal, lineRevealOf } from '../lineReveal'
import type { WorkspaceTab } from '../../../preload/types'

type FileTab = Extract<WorkspaceTab, { kind: 'file' }>

const props = defineProps<{
  project: ProjectRef
  tab: FileTab
}>()

const entry = computed(() => documentsOf(props.project.id)?.files[props.tab.path])

const mediaSrc = computed(() => {
  const query = new URLSearchParams({
    p: props.project.path,
    f: props.tab.path,
    v: String(entry.value?.mediaVersion ?? 0)
  })
  return `project-file://project/?${query}`
})

const isDiagram = computed(() => isMermaidPath(props.tab.path) && entry.value?.kind === 'text')

// A standalone diagram file gets the same Formatted and Source switch as markdown, drawn through
// the markdown reader as one mermaid block.
const isMarkdown = computed(
  () =>
    (isMarkdownPath(props.tab.path) || isMermaidPath(props.tab.path)) &&
    entry.value?.kind === 'text'
)

const mode = computed<MarkdownMode>({
  get: () => markdownModes.get(props.tab.id) ?? 'formatted',
  set: (value) => markdownModes.set(props.tab.id, value)
})

const modeOptions = computed<{ value: MarkdownMode; label: string }[]>(() => [
  { value: 'formatted', label: isDiagram.value ? 'Diagram' : 'Formatted' },
  { value: 'source', label: 'Source' }
])

const html = computed(() =>
  isMarkdown.value && mode.value === 'formatted'
    ? renderReaderMarkdown(
        isDiagram.value
          ? mermaidFileMarkdown(entry.value?.content ?? '')
          : (entry.value?.content ?? ''),
        props.tab.path,
        projectImageUrl(props.project.path)
      )
    : ''
)

const reveal = computed(() => lineRevealOf(props.tab.id))

// Formatted markdown has no lines, so a request to show a line switches to the source.
watch(
  () => reveal.value?.seq,
  () => {
    if (reveal.value && isMarkdown.value) mode.value = 'source'
  },
  { immediate: true }
)

function onRevealed(seq: number): void {
  clearLineReveal(props.tab.id, seq)
}

function openLinked(path: string): void {
  openProjectFile(props.project, path)
}

function openLinkedImage(path: string): void {
  if (isMediaPath(path)) openGallery(props.project, 'project', path)
}

// The body unmounts in the background, so every show rereads the file: a file whose folder the
// explorer does not watch is still current when looked at.
onMounted(() => void loadProjectFile(props.project, props.tab.path, true))
</script>

<template>
  <div class="file-view">
    <AppEmptyState
      v-if="!entry || entry.status === 'loading'"
      layout="fill"
      loading
      title="Loading..."
    />
    <AppEmptyState
      v-else-if="entry.status === 'missing'"
      layout="fill"
      title="This file no longer exists."
      detail="Close the tab to remove it."
    />
    <template v-else-if="isMarkdown">
      <div class="mode-bar">
        <AppSegmented v-model="mode" :options="modeOptions" aria-label="File view" />
      </div>
      <MarkdownReader
        v-if="mode === 'formatted'"
        :html="html"
        :doc-path="tab.path"
        :open="openLinked"
        :open-image="openLinkedImage"
      />
      <ReadOnlyFile
        v-else
        :entry="entry"
        :path="tab.path"
        :media-src="mediaSrc"
        :alt="tab.path"
        :reveal="reveal"
        @revealed="onRevealed"
      />
    </template>
    <ReadOnlyFile
      v-else
      :entry="entry"
      :path="tab.path"
      :media-src="mediaSrc"
      :alt="tab.path"
      :reveal="reveal"
      @revealed="onRevealed"
    />
  </div>
</template>

<style scoped>
.file-view {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.mode-bar {
  flex-shrink: 0;
  display: flex;
  justify-content: flex-end;
  padding: var(--space-2) var(--space-3);
  border-bottom: 1px solid var(--color-border-subtle);
}
</style>

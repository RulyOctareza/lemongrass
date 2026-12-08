<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script setup lang="ts">
import { computed } from 'vue'
import MarkdownEditor from './MarkdownEditor.vue'
import TocViewer from './TocViewer.vue'
import ReadOnlyFile from './ReadOnlyFile.vue'
import MarkdownReader from './MarkdownReader.vue'
import {
  editDoc,
  isMarkdownPath,
  openFile,
  openGallery,
  documentsOf,
  type ProjectRef
} from '../workspace'
import { canOpenBiblioMedia } from '../galleryRouting'
import type { WorkspaceTab } from '../../../preload/types'
import { AppEmptyState } from '@sankasten'

type DocTab = Extract<WorkspaceTab, { kind: 'doc' }>

const props = defineProps<{
  project: ProjectRef
  tab: DocTab
}>()

const doc = computed(() => documentsOf(props.project.id)?.docs[props.tab.path])

// Images and videos come from separate schemes, since only the video one streams byte ranges.
const mediaSrc = computed(() => {
  const query = new URLSearchParams({
    p: props.project.path,
    f: props.tab.path,
    v: String(doc.value?.mediaVersion ?? 0)
  })
  const scheme = doc.value?.kind === 'video' ? 'biblio-media' : 'biblio-image'
  return `${scheme}://project/?${query}`
})

function edit(value: string): void {
  editDoc(props.project, props.tab.path, value)
}

// Only markdown, scratchpad, toolbox files and biblio images have a reader; any other biblio path would show as missing.
function openLinked(path: string): void {
  if (
    isMarkdownPath(path) ||
    path.startsWith('scratchpad/') ||
    path.startsWith('toolbox/') ||
    canOpenBiblioMedia(path)
  ) {
    openFile(props.project, path)
  }
}

function openLinkedImage(path: string): void {
  if (canOpenBiblioMedia(path)) openGallery(props.project, 'biblio', path)
}
</script>

<template>
  <div class="doc-view">
    <AppEmptyState
      v-if="!doc || doc.status === 'loading'"
      layout="fill"
      loading
      title="Loading..."
    />
    <AppEmptyState
      v-else-if="doc.status === 'missing'"
      layout="fill"
      title="This file no longer exists."
      detail="Close the tab to remove it."
    />
    <div v-else-if="doc.editable" class="editor-wrap">
      <MarkdownEditor
        :key="tab.id"
        :model-value="doc.content"
        :project-path="project.path"
        :note-path="tab.path"
        :open="openLinked"
        :open-image="openLinkedImage"
        @update:model-value="edit"
      />
    </div>
    <TocViewer v-else-if="tab.path === 'books/toc.md'" :project="project" />
    <ReadOnlyFile
      v-else-if="doc.kind !== 'markdown'"
      :entry="doc"
      :path="tab.path"
      :media-src="mediaSrc"
      :alt="tab.path"
    />
    <MarkdownReader
      v-else
      :html="doc.html"
      :doc-path="tab.path"
      :open="openLinked"
      :open-image="openLinkedImage"
    />
  </div>
</template>

<style scoped>
.doc-view {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.editor-wrap {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.editor-wrap :deep(.markdown-editor) {
  flex: 1;
}
</style>

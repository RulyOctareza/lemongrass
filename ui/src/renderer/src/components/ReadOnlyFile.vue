<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script setup lang="ts">
import { ref, watch } from 'vue'
import { AppEmptyState } from '@sankasten'
import CodeReader from './CodeReader.vue'
import type { DocEntry } from '../workspace'
import type { LineReveal } from '../lineReveal'

// A file shown read-only by its kind: syntax-colored text with a line-number gutter, an image, a
// video player, or a one-line message for binary and too-large files. A biblio doc and a project
// file tab both render this; `path` picks the grammar and `mediaSrc` serves an image or video.
const props = defineProps<{
  entry: DocEntry
  path: string
  mediaSrc: string
  alt: string
  reveal?: LineReveal
}>()

// A video whose codec Chromium lacks fails only once it loads, so the failure is kept per URL and
// a rewritten file, which gets a new URL, is tried again.
const failedSrc = ref('')
watch(
  () => props.mediaSrc,
  () => (failedSrc.value = '')
)

const emit = defineEmits<{
  revealed: [seq: number]
}>()
</script>

<template>
  <CodeReader
    v-if="entry.kind === 'text'"
    :content="entry.content"
    :path="path"
    :reveal="reveal"
    @revealed="emit('revealed', $event)"
  />
  <div v-else-if="entry.kind === 'image'" class="file-media">
    <img :src="mediaSrc" :alt="alt" />
  </div>
  <AppEmptyState
    v-else-if="entry.kind === 'video' && failedSrc === mediaSrc"
    layout="fill"
    title="This video could not be played."
  />
  <div v-else-if="entry.kind === 'video'" class="file-media">
    <video
      :key="mediaSrc"
      :src="mediaSrc"
      :aria-label="alt"
      controls
      preload="metadata"
      @error="failedSrc = mediaSrc"
    />
  </div>
  <AppEmptyState
    v-else-if="entry.kind === 'binary'"
    layout="fill"
    title="This file is binary and has no preview."
  />
  <AppEmptyState
    v-else-if="entry.kind === 'tooLarge'"
    layout="fill"
    title="This file is over 2 MB and is not shown here."
  />
</template>

<style scoped>
.file-media {
  flex: 1;
  min-height: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: var(--space-4);
}

.file-media img,
.file-media video {
  max-width: 100%;
  max-height: 100%;
  object-fit: contain;
}
</style>

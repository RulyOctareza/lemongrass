<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script lang="ts">
type Mode = 'edit' | 'split' | 'preview'

// The view an open scratchpad tab starts in: the last one picked in any tab this session.
let docMode: Mode = 'split'
</script>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import {
  AppButton,
  AppIconButton,
  AppInput,
  AppSegmented,
  AppTextarea,
  type AppInputHandle
} from '@sankasten'
import MarkdownReader from './MarkdownReader.vue'
import { biblioImageUrl, renderReaderMarkdown, type ImageUrl } from '../readerMarkdown'
import {
  EditHistory,
  enterInList,
  findMatches,
  indentLines,
  insertImageAt,
  insertTable,
  lineFormat,
  matchFrom,
  toggleBold,
  toggleCodeBlock,
  toggleHeading,
  toggleItalic,
  toggleList,
  toggleQuote,
  toggleTaskAtLine,
  type EditState
} from '../markdown/edit'
import { isAbsolutePath, lastSegment } from '../pathForm'
import { isWindows } from '../platform'

// The scratchpad editor edits the markdown source itself and shows it rendered beside or instead
// of it. Nothing ever regenerates the source, so text the human did not touch is saved as it was.
const props = defineProps<{
  modelValue: string
  projectPath?: string
  notePath?: string
  // Opens a relative link clicked in the preview, given its path relative to biblio/.
  open?: (path: string) => void
  openImage?: (path: string) => void
}>()

const emit = defineEmits<{
  'update:modelValue': [value: string]
  'image-pending': [url: string, file: File]
}>()

const PREVIEW_DELAY_MS = 150

const modeOptions = computed<{ value: Mode; label: string }[]>(() =>
  props.notePath
    ? [
        { value: 'edit', label: 'Edit' },
        { value: 'split', label: 'Split' },
        { value: 'preview', label: 'Preview' }
      ]
    : [
        { value: 'edit', label: 'Edit' },
        { value: 'preview', label: 'Preview' }
      ]
)
const mode = ref<Mode>(props.notePath ? docMode : 'edit')
watch(mode, (value) => {
  if (props.notePath) docMode = value
  if (value !== 'edit') flushPreview()
})

const text = ref(props.modelValue)
// The last markdown this editor emitted or was given, so it emits only its own edits and never
// echoes a value back to the store that sent it.
let lastSynced = props.modelValue
const history = new EditHistory()
const caret = ref(0)

const source = ref<InstanceType<typeof AppTextarea> | null>(null)
const backdrop = ref<HTMLElement | null>(null)

function textarea(): HTMLTextAreaElement | null {
  return source.value?.element ?? null
}

function current(): EditState {
  const element = textarea()
  const length = text.value.length
  return {
    text: text.value,
    start: Math.min(element?.selectionStart ?? length, length),
    end: Math.min(element?.selectionEnd ?? length, length)
  }
}

function trackCaret(): void {
  caret.value = textarea()?.selectionStart ?? 0
}

function publish(): void {
  if (text.value === lastSynced) return
  lastSynced = text.value
  emit('update:modelValue', text.value)
}

// Sets text and selection together. The textarea takes the new value on the next render, which
// moves its caret to the end, so the selection is set after it.
function setState(next: EditState, focus: boolean): void {
  text.value = next.text
  publish()
  void nextTick(() => {
    const element = textarea()
    if (!element) return
    if (focus) element.focus()
    element.setSelectionRange(next.start, next.end)
    trackCaret()
  })
}

function apply(next: EditState | null, focus = true): void {
  if (!next) return
  const before = current()
  if (next.text !== before.text) history.record(before, 'command')
  setState(next, focus)
}

function run(command: (state: EditState) => EditState): void {
  if (mode.value === 'preview') return
  apply(command(current()))
}

function step(direction: 1 | -1): void {
  const now = current()
  const next = direction === -1 ? history.undo(now) : history.redo(now)
  if (next) setState(next, true)
}

const format = computed(() => lineFormat(text.value, caret.value))

function onBeforeInput(event: InputEvent): void {
  if (event.inputType === 'historyUndo' || event.inputType === 'historyRedo') {
    event.preventDefault()
    step(event.inputType === 'historyUndo' ? -1 : 1)
    return
  }
  const typing = /^(insertText|insertCompositionText|deleteContent)/.test(event.inputType)
  history.record(current(), typing ? 'typing' : 'command')
}

function onInput(value: string): void {
  text.value = value
  publish()
  trackCaret()
}

function onSourceKeydown(event: KeyboardEvent): void {
  if (event.isComposing) return
  const mod = (event.ctrlKey || event.metaKey) && !event.altKey
  const key = event.key.toLowerCase()
  let handled = true
  if (mod && key === 'z') step(event.shiftKey ? 1 : -1)
  else if (mod && key === 'y' && !event.shiftKey) step(1)
  else if (mod && key === 'b' && !event.shiftKey) run(toggleBold)
  else if (mod && key === 'i' && !event.shiftKey) run(toggleItalic)
  else if (event.key === 'Enter' && !mod && !event.shiftKey) {
    const next = enterInList(current())
    if (next) apply(next)
    else handled = false
  } else if (event.key === 'Tab' && !mod) {
    // Tab outside a list leaves the editor, so the keyboard is never trapped in it.
    const next = indentLines(current(), event.shiftKey ? -1 : 1)
    if (next) apply(next)
    else handled = false
  } else handled = false
  if (handled) event.preventDefault()
}

function onKeydown(event: KeyboardEvent): void {
  if ((event.ctrlKey || event.metaKey) && !event.altKey && event.key.toLowerCase() === 'f') {
    event.preventDefault()
    void openFind()
  }
}

const previewSource = ref(text.value)
let previewTimer: ReturnType<typeof setTimeout> | undefined

function flushPreview(): void {
  clearTimeout(previewTimer)
  previewSource.value = text.value
}

watch(text, () => {
  clearTimeout(previewTimer)
  if (mode.value !== 'edit') previewTimer = setTimeout(flushPreview, PREVIEW_DELAY_MS)
})

// The create form has no note on disk, so its only images are blob: URLs, which carry a scheme and
// are left as they are.
const imageUrl = computed<ImageUrl>(() =>
  props.projectPath ? biblioImageUrl(props.projectPath) : (path) => path
)

const previewHtml = computed(() =>
  mode.value === 'edit'
    ? ''
    : renderReaderMarkdown(previewSource.value, props.notePath ?? '', imageUrl.value, {
        interactiveTasks: true
      })
)

function openLinked(path: string): void {
  props.open?.(path)
}

function onToggleTask(line: number): void {
  const before = current()
  const next = toggleTaskAtLine(text.value, line)
  if (next === text.value) return
  apply({ text: next, start: before.start, end: before.end }, false)
  flushPreview()
}

const findOpen = ref(false)
const findQuery = ref('')
const findIndex = ref(-1)
const findInput = ref<AppInputHandle>()

const matches = computed(() => (findOpen.value ? findMatches(text.value, findQuery.value) : []))

watch(matches, (list) => {
  if (!list.length) findIndex.value = -1
  else if (findIndex.value < 0 || findIndex.value >= list.length) {
    findIndex.value = matchFrom(list, current().start)
  }
})

type Segment = { text: string; mark: '' | 'match' | 'current' }

// The text behind the textarea, with the matches marked. A final space keeps a trailing newline's
// empty line in the layout, as the textarea draws it.
const segments = computed<Segment[]>(() => {
  const list = matches.value
  const out: Segment[] = []
  let at = 0
  list.forEach((match, index) => {
    out.push({ text: text.value.slice(at, match.start), mark: '' })
    out.push({
      text: text.value.slice(match.start, match.end),
      mark: index === findIndex.value ? 'current' : 'match'
    })
    at = match.end
  })
  out.push({ text: `${text.value.slice(at)} `, mark: '' })
  return out
})

// The backdrop has to lay text out exactly as the textarea does, so it takes the textarea's own
// font and box, and gives up the width its scrollbar takes.
function syncBackdrop(): void {
  const element = textarea()
  const behind = backdrop.value
  if (!element || !behind) return
  const style = getComputedStyle(element)
  const scrollbar =
    element.offsetWidth - element.clientWidth - 2 * parseFloat(style.borderLeftWidth)
  Object.assign(behind.style, {
    font: style.font,
    letterSpacing: style.letterSpacing,
    wordSpacing: style.wordSpacing,
    tabSize: style.tabSize,
    padding: style.padding,
    paddingRight: `${parseFloat(style.paddingRight) + Math.max(0, scrollbar)}px`,
    borderWidth: style.borderWidth
  })
  behind.scrollTop = element.scrollTop
}

watch(segments, syncBackdrop, { flush: 'post' })

function onSourceScroll(): void {
  if (backdrop.value) backdrop.value.scrollTop = textarea()?.scrollTop ?? 0
}

// Selects the current match without taking focus from the find field, and scrolls it to a third
// of the way down the textarea.
async function revealMatch(): Promise<void> {
  const match = matches.value[findIndex.value]
  const element = textarea()
  if (!match || !element) return
  element.setSelectionRange(match.start, match.end)
  await nextTick()
  const mark = backdrop.value?.querySelector<HTMLElement>('mark.current')
  if (!mark) return
  const top = mark.offsetTop
  if (
    top < element.scrollTop ||
    top + mark.offsetHeight > element.scrollTop + element.clientHeight
  ) {
    element.scrollTop = Math.max(0, top - element.clientHeight / 3)
  }
  onSourceScroll()
}

function stepFind(direction: 1 | -1): void {
  const count = matches.value.length
  if (!count) return
  findIndex.value = (findIndex.value + direction + count) % count
  void revealMatch()
}

async function openFind(): Promise<void> {
  if (mode.value === 'preview') mode.value = props.notePath ? 'split' : 'edit'
  const { start, end } = current()
  const selected = text.value.slice(start, end)
  if (selected && !selected.includes('\n')) findQuery.value = selected
  findOpen.value = true
  await nextTick()
  syncBackdrop()
  findInput.value?.select()
  onFindInput()
}

function closeFind(): void {
  findOpen.value = false
  textarea()?.focus()
}

function onFindInput(): void {
  findIndex.value = matchFrom(matches.value, current().start)
  void revealMatch()
}

function onFindKeydown(event: KeyboardEvent): void {
  if (event.key === 'Enter') {
    event.preventDefault()
    stepFind(event.shiftKey ? -1 : 1)
  } else if (event.key === 'Escape') {
    event.preventDefault()
    closeFind()
  }
}

const imageNotice = ref('')
let noticeTimer: ReturnType<typeof setTimeout> | undefined

function showImageNotice(message: string): void {
  imageNotice.value = message
  clearTimeout(noticeTimer)
  noticeTimer = setTimeout(() => (imageNotice.value = ''), 4000)
}

const MAX_IMAGE_BYTES = 10 * 1024 * 1024
const IMAGE_MIMES = ['image/png', 'image/jpeg', 'image/gif', 'image/webp']
const IMAGE_PATH = /\.(png|jpe?g|gif|webp)$/i

const errorMessages = {
  'too-large': 'Image is larger than 10 MB.',
  unsupported: 'Only PNG, JPEG, GIF and WebP images are supported.',
  failed: 'Could not save the image.'
}

async function pathToFile(path: string): Promise<File | null> {
  const result = await window.api.biblio.readImageFile(path)
  if ('error' in result) {
    showImageNotice(errorMessages[result.error])
    return null
  }
  const name = lastSegment(path.startsWith('file:') ? decodeURIComponent(path) : path, isWindows)
  return new File([new Uint8Array(result.bytes)], name, { type: result.mime })
}

async function insertImages(sources: (File | string)[], position: number): Promise<void> {
  const { projectPath, notePath } = props
  let at = position
  for (const item of sources) {
    const file = typeof item === 'string' ? await pathToFile(item) : item
    if (!file) continue
    if (!IMAGE_MIMES.includes(file.type)) {
      showImageNotice(errorMessages.unsupported)
      continue
    }
    if (file.size > MAX_IMAGE_BYTES) {
      showImageNotice(errorMessages['too-large'])
      continue
    }
    let src: string
    if (projectPath && notePath) {
      const bytes = new Uint8Array(await file.arrayBuffer())
      const result = await window.api.biblio.saveScratchpadImage(
        projectPath,
        notePath,
        bytes,
        file.type
      )
      if ('error' in result) {
        showImageNotice(errorMessages[result.error])
        continue
      }
      src = result.path
    } else {
      src = URL.createObjectURL(file)
      emit('image-pending', src, file)
    }
    const next = insertImageAt(text.value, at, src)
    apply(next)
    at = next.start
  }
}

function imageFiles(list: FileList | null | undefined): File[] {
  return Array.from(list ?? []).filter((file) => file.type.startsWith('image/'))
}

function pastedImagePaths(data: DataTransfer | null): string[] {
  const value = data?.getData('text/uri-list') || data?.getData('text/plain') || ''
  const lines = value
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line && !line.startsWith('#'))
  // A file URL goes to main as is, which turns it into a path the host's own way (file:///C:/x.png on Windows).
  const paths = lines.map((line) => {
    if (line.startsWith('file://')) return line
    return isAbsolutePath(line, isWindows) ? line : ''
  })
  return paths.length && paths.every((path) => IMAGE_PATH.test(path)) ? paths : []
}

function onPaste(event: ClipboardEvent): void {
  const files = imageFiles(event.clipboardData?.files)
  const sources = files.length ? files : pastedImagePaths(event.clipboardData ?? null)
  if (!sources.length) return
  event.preventDefault()
  void insertImages(sources, current().start)
}

function onDragOver(event: DragEvent): void {
  if (event.dataTransfer?.types.includes('Files')) event.preventDefault()
}

// The text offset under the pointer, where the textarea reports one, else the caret.
function dropOffset(event: DragEvent): number {
  const element = textarea()
  const point = document.caretPositionFromPoint?.(event.clientX, event.clientY)
  if (element && point && (point.offsetNode === element || element.contains(point.offsetNode))) {
    return point.offset
  }
  return current().start
}

function onDrop(event: DragEvent): void {
  const files = imageFiles(event.dataTransfer?.files)
  if (!files.length) return
  event.preventDefault()
  void insertImages(files, dropOffset(event))
}

// A new value from outside, such as the file changing on disk, replaces the text without being
// emitted back. Undo stops there, so it never restores text the disk no longer holds.
watch(
  () => props.modelValue,
  (value) => {
    if (value === text.value || value === lastSynced) return
    const { start, end } = current()
    text.value = value
    lastSynced = value
    history.reset()
    flushPreview()
    void nextTick(() => {
      const element = textarea()
      if (!element) return
      element.setSelectionRange(Math.min(start, value.length), Math.min(end, value.length))
      trackCaret()
    })
  }
)

onBeforeUnmount(() => {
  clearTimeout(noticeTimer)
  clearTimeout(previewTimer)
})
</script>

<template>
  <div class="markdown-editor" :class="[`mode-${mode}`, { flush: notePath }]" @keydown="onKeydown">
    <div class="toolbar">
      <AppIconButton
        size="sm"
        label="Bold (Ctrl+B)"
        :disabled="mode === 'preview'"
        @click="run(toggleBold)"
      >
        B
      </AppIconButton>
      <AppIconButton
        size="sm"
        label="Italic (Ctrl+I)"
        :disabled="mode === 'preview'"
        @click="run(toggleItalic)"
      >
        <span class="glyph-italic">I</span>
      </AppIconButton>
      <span class="divider" />
      <AppIconButton
        size="sm"
        label="Heading 1"
        :pressed="format.heading === 1"
        :disabled="mode === 'preview'"
        @click="run((state) => toggleHeading(state, 1))"
      >
        H1
      </AppIconButton>
      <AppIconButton
        size="sm"
        label="Heading 2"
        :pressed="format.heading === 2"
        :disabled="mode === 'preview'"
        @click="run((state) => toggleHeading(state, 2))"
      >
        H2
      </AppIconButton>
      <span class="divider" />
      <AppButton
        variant="text"
        size="sm"
        title="Bullet list"
        :pressed="format.list === 'bullet'"
        :disabled="mode === 'preview'"
        @click="run((state) => toggleList(state, 'bullet'))"
      >
        &bull; List
      </AppButton>
      <AppButton
        variant="text"
        size="sm"
        title="Numbered list"
        :pressed="format.list === 'numbered'"
        :disabled="mode === 'preview'"
        @click="run((state) => toggleList(state, 'numbered'))"
      >
        1. List
      </AppButton>
      <span class="divider" />
      <AppIconButton
        size="sm"
        label="Code block"
        :disabled="mode === 'preview'"
        @click="run(toggleCodeBlock)"
      >
        <span class="glyph-mono">&lt;/&gt;</span>
      </AppIconButton>
      <AppIconButton
        size="sm"
        label="Quote"
        :pressed="format.quote"
        :disabled="mode === 'preview'"
        @click="run(toggleQuote)"
      >
        &ldquo;
      </AppIconButton>
      <AppButton
        variant="text"
        size="sm"
        title="Task list"
        :pressed="format.list === 'task'"
        :disabled="mode === 'preview'"
        @click="run((state) => toggleList(state, 'task'))"
      >
        &check; Tasks
      </AppButton>
      <AppButton
        variant="text"
        size="sm"
        title="Insert table"
        :disabled="mode === 'preview'"
        @click="run(insertTable)"
      >
        Table
      </AppButton>
      <AppSegmented
        v-model="mode"
        class="mode"
        size="sm"
        :options="modeOptions"
        aria-label="Editor view"
      />
    </div>
    <div v-if="findOpen" class="find">
      <AppInput
        ref="findInput"
        v-model="findQuery"
        size="sm"
        class="find-input"
        placeholder="Find"
        spellcheck="false"
        @input="onFindInput"
        @keydown="onFindKeydown"
      />
      <span class="find-count">
        {{
          matches.length ? `${findIndex + 1} of ${matches.length}` : findQuery ? 'No matches' : ''
        }}
      </span>
      <AppIconButton
        size="sm"
        label="Previous (Shift+Enter)"
        :disabled="!matches.length"
        @click="stepFind(-1)"
      >
        &uarr;
      </AppIconButton>
      <AppIconButton
        size="sm"
        label="Next (Enter)"
        :disabled="!matches.length"
        @click="stepFind(1)"
      >
        &darr;
      </AppIconButton>
      <AppIconButton size="sm" icon="close" label="Close (Esc)" @click="closeFind" />
    </div>
    <p v-if="imageNotice" class="notice">{{ imageNotice }}</p>
    <div class="panes">
      <div v-show="mode !== 'preview'" class="source">
        <div v-if="findOpen" ref="backdrop" class="backdrop" aria-hidden="true">
          <template v-for="(segment, index) in segments" :key="index">
            <mark v-if="segment.mark" :class="segment.mark">{{ segment.text }}</mark>
            <template v-else>{{ segment.text }}</template>
          </template>
        </div>
        <AppTextarea
          ref="source"
          class="source-text"
          :model-value="text"
          bare
          mono
          resize="none"
          spellcheck="false"
          aria-label="Markdown source"
          @update:model-value="onInput"
          @beforeinput="onBeforeInput"
          @keydown="onSourceKeydown"
          @keyup="trackCaret"
          @mouseup="trackCaret"
          @select="trackCaret"
          @focus="trackCaret"
          @scroll="onSourceScroll"
          @paste="onPaste"
          @dragover="onDragOver"
          @drop="onDrop"
        />
      </div>
      <MarkdownReader
        v-if="mode !== 'edit'"
        class="preview"
        :html="previewHtml"
        :doc-path="notePath ?? ''"
        :open="openLinked"
        :open-image="props.openImage"
        @toggle-task="onToggleTask"
      />
    </div>
  </div>
</template>

<style scoped>
.markdown-editor {
  width: 100%;
  max-width: 720px;
  min-height: 0;
  display: flex;
  flex-direction: column;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  overflow: hidden;
  background: var(--layer-card);
  transition: border-color var(--duration-fast) var(--ease-out);
}

.markdown-editor:focus-within {
  border-color: var(--color-amber);
}

/* An open note fills its pane edge to edge like the read-only reader; only the create form keeps
   the bordered field look. */
.markdown-editor.flush {
  max-width: none;
  border: none;
  border-radius: 0;
}

.toolbar {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: 2px;
  flex-wrap: wrap;
  padding: var(--space-2);
  background: var(--color-surface-0);
  border-bottom: 1px solid var(--color-border-default);
}

.mode {
  margin-left: auto;
}

.glyph-italic {
  font-style: italic;
}

.glyph-mono {
  font-family: var(--font-mono);
}

.divider {
  width: 1px;
  height: 16px;
  background: var(--color-border-default);
  margin: 0 var(--space-1);
}

.notice {
  flex-shrink: 0;
  padding: var(--space-2) var(--space-4);
  background: var(--color-surface-0);
  border-bottom: 1px solid var(--color-border-default);
  color: var(--color-fg-secondary);
  font-size: var(--text-xs);
}

.find {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-2);
  background: var(--color-surface-0);
  border-bottom: 1px solid var(--color-border-default);
}

.find-input {
  flex: 1;
  min-width: 0;
}

.find-count {
  flex-shrink: 0;
  color: var(--color-fg-secondary);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
}

/* In a pane the editor fills the height it is given; the create form has none, so it gets a fixed
   one and the textarea and preview scroll inside it. */
.panes {
  flex: 1;
  min-height: 320px;
  display: flex;
}

.source {
  position: relative;
  flex: 1 1 0;
  min-width: 0;
}

.mode-split .source {
  border-right: 1px solid var(--color-border-default);
}

.source-text {
  position: absolute;
  inset: 0;
  height: 100%;
}

.backdrop {
  position: absolute;
  inset: 0;
  box-sizing: border-box;
  overflow: hidden;
  border-style: solid;
  border-color: transparent;
  color: transparent;
  white-space: pre-wrap;
  overflow-wrap: break-word;
  pointer-events: none;
}

.backdrop mark {
  color: transparent;
  background: var(--color-amber-muted);
  border-radius: 2px;
}

.backdrop mark.current {
  box-shadow: 0 0 0 1px var(--color-amber);
}

.preview {
  flex: 1 1 0;
  min-width: 0;
}
</style>

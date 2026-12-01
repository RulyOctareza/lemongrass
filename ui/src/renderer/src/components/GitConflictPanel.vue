<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script lang="ts">
import { reactive } from 'vue'

// Project ids whose Conflicted files drawer is open. It starts folded and stays as the human left
// it while the panel folds and unfolds, which remounts this component.
const openDrawers = reactive(new Set<string>())
</script>

<script setup lang="ts">
import {
  AppButton,
  AppConfirmButton,
  AppDisclosure,
  AppEmptyState,
  AppSplitButton
} from '@sankasten'
import { computed, ref } from 'vue'
import { finishOperation, gitStateOf } from '../git'
import { openConflict, type ProjectRef } from '../workspace'
import { handConflictTo, useConflictThread } from '../conflictThread'
import { fileStatusText } from '../conflictDecisions'
import { useFileDecisions } from '../conflictFiles'
import { agentBusyOf, useAgentBusy } from '../conflictAgentBusy'
import { modelHolds, setConflictMode, writtenBeforeHandOver } from '../conflictVerdicts'
import { agentVendorOf } from '../reviewTargets'
import { shellTitles } from '../shellRegistry'
import type { GitFile } from '../../../preload/types'
import AgentIcon from './AgentIcon.vue'
import AgentWorking from './conflict/AgentWorking.vue'
import ResolveWithMenu from './ResolveWithMenu.vue'

const props = defineProps<{
  project: ProjectRef
}>()

const state = computed(() => gitStateOf(props.project.id))
const status = computed(() => state.value.status)
const error = ref<string | null>(null)
const conflicted = computed(() =>
  (status.value?.files ?? []).filter((file) => file.group === 'conflicted')
)
const drawerOpen = computed(() => openDrawers.has(props.project.id))
const thread = useConflictThread(() => props.project)
const handing = ref(false)
const menu = ref<InstanceType<typeof ResolveWithMenu> | null>(null)
const split = ref<InstanceType<typeof AppSplitButton> | null>(null)
const manualItems = [{ key: 'manual', label: 'Resolve manually' }]

// The tab list hangs off the whole split button, not only its main part.
function openTabs(): void {
  menu.value?.toggle(split.value?.el ?? null)
}

function onManual(key: string): void {
  if (key === 'manual') resolve()
}

// The tab the conflict is handed to, by its live title, while its thread is open.
const assignee = computed(() => {
  const tabId = thread.value.status?.assignee
  return tabId ? (shellTitles[tabId] ?? 'a tab that is closed') : null
})

// While an agent holds the conflict the panel says so, with whether its turn is running, in place of
// the ways to start resolving.
const held = computed(() => modelHolds(props.project.id))
const assigneeVendor = computed(() => {
  const tabId = thread.value.status?.assignee
  return tabId ? agentVendorOf(props.project.id, tabId) : null
})
useAgentBusy(() => props.project)

const abortPrompt = computed(() =>
  status.value?.operation === 'merge'
    ? 'Click again to abort the merge'
    : 'Click again to abort the rebase'
)

function openResolver(): void {
  if (conflicted.value.length > 0) openConflict(props.project, conflicted.value[0].path)
}

const decisions = useFileDecisions(() => props.project)

// What waits for the human in a file while a model holds the conflict, in the words the resolver
// uses: questions first, then takes to review.
function statusOf(file: GitFile): string | null {
  if (!thread.value.status) return null
  return fileStatusText(decisions.value.find((d) => d.path === file.path)?.cards ?? null)
}

// A hand-over opens Decisions, where the model's questions and takes arrive as it reports them.
async function handOver(tabId: string): Promise<void> {
  handing.value = true
  error.value = null
  const refused = await handConflictTo(props.project, tabId, () =>
    writtenBeforeHandOver(props.project)
  )
  handing.value = false
  if (refused) {
    error.value = refused
    return
  }
  menu.value?.hide()
  setConflictMode(props.project.id, 'decisions')
  if (conflicted.value.length > 0) openConflict(props.project, conflicted.value[0].path)
}

// The refs are split out so the sentence can set them apart; without refs it is a plain sentence.
const message = computed(() => {
  const refs = status.value?.operationRefs ?? null
  if (status.value?.operation === 'merge') {
    return refs
      ? { lead: 'Conflict while trying to merge', from: refs.from, join: 'into', onto: refs.onto }
      : { lead: 'Conflict while merging.' }
  }
  return refs
    ? { lead: 'Conflict while rebasing', from: refs.from, join: 'onto', onto: refs.onto }
    : { lead: 'Conflict while rebasing.' }
})

function fileName(file: GitFile): string {
  return file.path.slice(file.path.lastIndexOf('/') + 1)
}

function fileDir(file: GitFile): string {
  const index = file.path.lastIndexOf('/')
  return index === -1 ? '' : file.path.slice(0, index)
}

function blocksTitle(file: GitFile): string {
  if (file.conflictBlocks == null) return file.path
  const blocks =
    file.conflictBlocks === 1 ? '1 conflict block' : `${file.conflictBlocks} conflict blocks`
  return `${file.path}: ${blocks} left`
}

function toggleDrawer(): void {
  if (openDrawers.has(props.project.id)) openDrawers.delete(props.project.id)
  else openDrawers.add(props.project.id)
}

function resolve(): void {
  setConflictMode(props.project.id, 'manual')
  if (conflicted.value.length > 0) openConflict(props.project, conflicted.value[0].path)
}

async function finish(action: 'continue' | 'abort'): Promise<void> {
  error.value = await finishOperation(props.project, action)
}
</script>

<template>
  <div class="conflict-panel">
    <p class="conflict-message">
      {{ message.lead }}
      <template v-if="message.from">
        <span class="conflict-ref">{{ message.from }}</span>
        {{ message.join }}
        <span class="conflict-ref">{{ message.onto }}</span>
      </template>
    </p>
    <p v-if="error" class="conflict-error">{{ error }}</p>
    <div v-if="held" class="conflict-working sk-ribbon sk-ribbon--left">
      <p class="working-who">
        <AgentIcon v-if="assigneeVendor" :agent-id="assigneeVendor" />
        <span class="assignee-name">{{ assignee }}</span>
      </p>
      <AgentWorking
        :working="agentBusyOf(project.id) === true"
        working-text="Resolving the conflict"
        idle-text="Waiting for you"
      />
    </div>
    <div v-if="held" class="conflict-buttons">
      <AppButton
        v-if="conflicted.length > 0"
        variant="primary"
        size="sm"
        class="conflict-action"
        @click="openResolver"
      >
        Open resolver
      </AppButton>
      <AppButton
        v-else
        variant="primary"
        size="sm"
        class="conflict-action"
        :disabled="state.busy !== null"
        @click="finish('continue')"
      >
        Continue
      </AppButton>
      <AppConfirmButton
        variant="danger"
        tone="error"
        size="sm"
        class="conflict-abort"
        :disabled="state.busy !== null"
        :confirm-label="abortPrompt"
        @confirm="finish('abort')"
      >
        Abort
      </AppConfirmButton>
    </div>
    <div v-else class="conflict-buttons">
      <template v-if="conflicted.length > 0">
        <AppSplitButton
          ref="split"
          variant="primary"
          size="sm"
          class="conflict-split"
          :disabled="state.busy !== null"
          :items="manualItems"
          menu-label="Other ways to resolve"
          title="Hand the whole conflict to a Claude or Codex tab"
          @click="openTabs"
          @menu="menu?.hide()"
          @select="onManual"
        >
          Resolve with agent
        </AppSplitButton>
        <ResolveWithMenu ref="menu" :project="project" :sending="handing" @pick="handOver" />
      </template>
      <AppButton
        v-else
        variant="primary"
        size="sm"
        class="conflict-action"
        :disabled="state.busy !== null"
        @click="finish('continue')"
      >
        Continue
      </AppButton>
      <AppButton
        variant="danger"
        size="sm"
        class="conflict-abort"
        :disabled="state.busy !== null"
        @click="finish('abort')"
      >
        Abort
      </AppButton>
    </div>
    <p v-if="assignee && !held" class="conflict-assignee">
      Handed to <span class="assignee-name">{{ assignee }}</span>
    </p>

    <AppEmptyState v-if="conflicted.length === 0" size="sm" title="All conflicts are resolved." />
    <section v-else>
      <AppDisclosure
        block
        label="Conflicted files"
        :count="conflicted.length"
        :open="drawerOpen"
        @update:open="toggleDrawer"
      />
      <ul v-if="drawerOpen" class="conflict-files">
        <li v-for="file in conflicted" :key="file.path">
          <button
            v-tip="blocksTitle(file)"
            class="conflict-file"
            @click="openConflict(project, file.path)"
          >
            <span class="file-name">{{ fileName(file) }}</span>
            <span class="file-dir">{{ fileDir(file) }}</span>
            <span v-if="statusOf(file)" class="file-status">{{ statusOf(file) }}</span>
            <span v-if="file.conflictBlocks != null" class="file-blocks">{{
              file.conflictBlocks
            }}</span>
          </button>
        </li>
      </ul>
    </section>
  </div>
</template>

<style scoped>
.conflict-panel {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  font-size: var(--text-xs);
}

.conflict-message {
  padding: 0 var(--space-2);
  color: var(--color-fg-primary);
}

.conflict-ref {
  color: var(--color-fg-accent);
  font-family: var(--font-mono);
  font-weight: var(--weight-medium);
  word-break: break-all;
}

.conflict-error {
  max-height: 120px;
  overflow-y: auto;
  padding: 0 var(--space-2);
  color: var(--color-error);
  white-space: pre-wrap;
  word-break: break-word;
}

.conflict-buttons {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  padding: 0 var(--space-2);
}

/* On one line the split button takes nearly all the free width, its grow factor dwarfing Abort's.
   At the column's narrowest width the two do not fit, so Abort wraps below and, alone on its line,
   grows to the full width as the split button above it. */
.conflict-buttons .conflict-split {
  flex: 1000 1 160px;
}

.conflict-buttons .conflict-action {
  flex: 1;
}

.conflict-buttons .conflict-abort {
  flex: 1 0 auto;
}

.conflict-working {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  margin: 0 var(--space-2);
  padding: var(--space-2);
  border: 1px solid var(--color-border-subtle);
  --ribbon-color: var(--color-violet);
  border-radius: var(--radius-md);
  background: var(--color-surface-1);
}

.working-who {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  margin: 0;
  min-width: 0;
}

.conflict-assignee {
  padding: 0 var(--space-2);
  color: var(--color-fg-muted);
}

.assignee-name {
  color: var(--color-fg-primary);
}

.conflict-files {
  max-height: 240px;
  overflow-y: auto;
  will-change: scroll-position;
  list-style: none;
  margin: 0;
  padding: 0;
}

.conflict-file {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  padding: 3px var(--space-2) 3px var(--space-5);
  background: transparent;
  border: none;
  border-radius: var(--radius-sm);
  color: var(--color-warning);
  font-family: var(--font-body);
  font-size: var(--text-xs);
  text-align: left;
  cursor: pointer;
}

.conflict-file:hover {
  background: var(--color-surface-2);
}

.file-name {
  flex-shrink: 1;
  min-width: 0;
  max-width: 60%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.file-dir {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-fg-muted);
}

/* What waits for the human in the file, neutral like everything the model reports. */
.file-status {
  flex-shrink: 0;
  padding: 0 var(--space-1);
  border-radius: var(--radius-sm);
  white-space: nowrap;
  background: var(--color-surface-2);
  color: var(--color-fg-secondary);
}

.file-blocks {
  flex-shrink: 0;
  color: var(--color-fg-muted);
  font-variant-numeric: tabular-nums;
}
</style>

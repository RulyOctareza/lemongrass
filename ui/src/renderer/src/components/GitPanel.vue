<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script setup lang="ts">
import {
  AppBanner,
  AppButton,
  AppCheckbox,
  AppDisclosure,
  AppEmptyState,
  AppIconButton,
  AppTextarea
} from '@sankasten'
import { computed, ref } from 'vue'
import {
  commitChanges,
  fetchAll,
  gitStateOf,
  isChecked,
  pushBranch,
  setAllChecked,
  toggleFile,
  toggleGroupFold
} from '../git'
import {
  activeConflictPath,
  activeDiffPath,
  openConflict,
  openDiff,
  openHistory,
  type ProjectRef
} from '../workspace'
import type { GitFile, GitFileGroup, GitFileKind } from '../../../preload/types'
import { setCommitHeight, sidebarSettings } from '../explorerSettings'
import GitIcon from './GitIcon.vue'
import GitConflictPanel from './GitConflictPanel.vue'
import GitBranchCreateModal from './GitBranchCreateModal.vue'
import GitBranchMenu from './GitBranchMenu.vue'
import GitCounts from './GitCounts.vue'
import GitDivergedModal from './GitDivergedModal.vue'
import GitMergeModal from './GitMergeModal.vue'
import GitStashSection from './GitStashSection.vue'

const props = defineProps<{
  project: ProjectRef
}>()

const rowError = ref<string | null>(null)
const rowNotice = ref<string | null>(null)
const state = computed(() => gitStateOf(props.project.id))
const status = computed(() => state.value.status)
const files = computed(() => status.value?.files ?? [])
const selectedPath = computed(
  () => activeDiffPath(props.project.id) ?? activeConflictPath(props.project.id)
)
const hasConflicts = computed(() => files.value.some((file) => file.kind === 'conflicted'))
// A stopped merge or rebase swaps the body for the conflict panel, since nothing else in the panel
// can be done until it is continued or aborted.
const conflictMode = computed(() => !!status.value?.operation)
// Uncommitted changes, staged ones included, are carried by main, so only states a stash cannot
// carry block the switcher.
const switchBlockedReason = computed((): string | null => {
  if (state.value.busy) return 'An operation is running'
  if (status.value?.operation) {
    return `Continue or abort the ${status.value.operation} before switching branches`
  }
  if (hasConflicts.value) return 'Resolve the conflicts before switching branches'
  return null
})
const checkedCount = computed(
  () => files.value.filter((file) => isChecked(props.project.id, file.path)).length
)
const allChecked = computed(
  () => files.value.length > 0 && checkedCount.value === files.value.length
)
const someChecked = computed(() => checkedCount.value > 0 && !allChecked.value)

const GROUPS: { id: GitFileGroup; label: string }[] = [
  { id: 'conflicted', label: 'Conflicts' },
  { id: 'changed', label: 'Changed' },
  { id: 'renamed', label: 'Renamed' },
  { id: 'stagedNew', label: 'Staged new' },
  { id: 'unstagedNew', label: 'Unstaged new' },
  { id: 'deleted', label: 'Deleted' }
]

const groups = computed(() =>
  GROUPS.map((group) => ({
    ...group,
    files: files.value.filter((file) => file.group === group.id)
  })).filter((group) => group.files.length > 0)
)

const KIND_LABELS: Record<GitFileKind, string> = {
  modified: 'Modified',
  added: 'Added',
  deleted: 'Deleted',
  renamed: 'Renamed',
  copied: 'Copied',
  typechange: 'Type changed',
  untracked: 'Untracked',
  conflicted: 'Conflicted'
}

function fileName(file: GitFile): string {
  return file.path.slice(file.path.lastIndexOf('/') + 1)
}

function fileDir(file: GitFile): string {
  const index = file.path.lastIndexOf('/')
  return index === -1 ? '' : file.path.slice(0, index)
}

function fileTitle(file: GitFile): string {
  const label = KIND_LABELS[file.kind]
  return file.origPath ? `${label}: ${file.origPath} to ${file.path}` : `${label}: ${file.path}`
}

const canCommit = computed(
  () =>
    !state.value.busy &&
    !hasConflicts.value &&
    !status.value?.operation &&
    checkedCount.value > 0 &&
    state.value.message.trim().length > 0
)

const pushBlockedReason = computed((): string | null => {
  if (status.value?.detached) return 'HEAD is detached'
  if (!status.value?.pushTarget) return 'No remote to push to'
  return null
})

const canPush = computed(() => canCommit.value && pushBlockedReason.value === null)

// Without an upstream the push sets one, so there is nothing to compare ahead against yet.
const pushOnlyBlockedReason = computed((): string | null => {
  if (pushBlockedReason.value) return pushBlockedReason.value
  if (status.value?.upstream && status.value.ahead === 0) return 'Nothing to push'
  return null
})

const pushOnlyTitle = computed(
  () => pushOnlyBlockedReason.value ?? `Push ${status.value?.branch} to ${status.value?.pushTarget}`
)

const fetchTitle = computed(() =>
  status.value?.branch && status.value.upstream
    ? `Fetch every remote and update ${status.value.branch}`
    : 'Fetch every remote'
)

// A conflicted file opens in the resolver, every other file in the diff tab.
function openFile(file: GitFile): void {
  if (file.kind === 'conflicted') openConflict(props.project, file.path)
  else openDiff(props.project, file.path)
}

async function fetchRemotes(): Promise<void> {
  rowError.value = null
  rowNotice.value = null
  const fetched = await fetchAll(props.project)
  rowError.value = fetched.error
  rowNotice.value = fetched.notice
}

async function push(): Promise<void> {
  rowError.value = null
  rowNotice.value = null
  rowError.value = await pushBranch(props.project)
}

const hint = computed((): string | null => {
  if (status.value?.operation) return 'Continue or abort the merge or rebase first.'
  if (hasConflicts.value) return 'Resolve conflicts before committing.'
  return null
})

// Each commit button spins for the run it started; a commit and push spins through its push too.
const committing = computed(() => state.value.busy === 'commit' && !state.value.commitAndPush)
const committingAndPushing = computed(() => state.value.busy !== null && state.value.commitAndPush)

const pushTitle = computed(() => {
  if (pushBlockedReason.value) return pushBlockedReason.value
  return `Commit, then push to ${status.value?.pushTarget}`
})
</script>

<template>
  <div class="git-panel">
    <div v-if="conflictMode" class="git-body">
      <GitConflictPanel :project="project" />
    </div>
    <div v-else class="git-body">
      <GitBranchMenu v-if="status?.isRepo" :project="project" :blocked-reason="switchBlockedReason">
        <GitIcon class="row-icon" name="branch" />
        <span class="row-name">{{ status.branch ?? 'detached HEAD' }}</span>
        <GitCounts :ahead="status.ahead" :behind="status.behind" />
      </GitBranchMenu>
      <div v-if="status?.isRepo" class="remote-line">
        <AppButton variant="ghost" size="sm" class="history-open" @click="openHistory(project)">
          <GitIcon class="row-icon" name="open" />
          History
        </AppButton>
        <span class="remote-spacer" />
        <!-- Fetch matches the blue behind count and Push the green ahead count. While one runs it
             stays enabled so its spinner shows at full strength; busy holds back its clicks. -->
        <AppIconButton
          size="sm"
          variant="tinted"
          tone="info"
          :label="fetchTitle"
          :busy="state.busy === 'fetch'"
          :disabled="state.busy !== null && state.busy !== 'fetch'"
          @click="fetchRemotes"
        >
          <GitIcon name="fetch" />
        </AppIconButton>
        <AppIconButton
          size="sm"
          variant="tinted"
          tone="success"
          :label="pushOnlyTitle"
          :busy="state.busy === 'push'"
          :disabled="
            (state.busy !== null && state.busy !== 'push') || pushOnlyBlockedReason !== null
          "
          @click="push"
        >
          <GitIcon name="push" />
        </AppIconButton>
      </div>
      <AppBanner v-if="rowError" tone="danger"
        ><p class="git-error">{{ rowError }}</p></AppBanner
      >
      <p v-if="rowNotice" class="git-notice">{{ rowNotice }}</p>
      <div class="changes-head">
        <AppCheckbox
          v-if="files.length > 0"
          size="sm"
          class="file-check"
          title="Select all"
          aria-label="Select all changes"
          :checked="allChecked"
          :indeterminate="someChecked"
          @click="setAllChecked(project.id, files, !allChecked)"
        />
        <p class="git-heading">Changes</p>
        <span v-if="files.length > 0" class="git-selected"
          >{{ checkedCount }} of {{ files.length }}</span
        >
      </div>
      <AppEmptyState v-if="!status" size="sm" loading title="Loading..." />
      <AppEmptyState v-else-if="!status.isRepo" size="sm" title="Not a git repository." />
      <template v-else>
        <AppEmptyState v-if="files.length === 0" size="sm" title="No changes" />
        <div v-else class="file-list">
          <section v-for="group in groups" :key="group.id" class="file-group">
            <AppDisclosure
              block
              :label="group.label"
              :count="group.files.length"
              :open="!state.foldedGroups.includes(group.id)"
              @update:open="toggleGroupFold(project.id, group.id)"
            />
            <ul v-if="!state.foldedGroups.includes(group.id)" class="group-files">
              <li v-for="file in group.files" :key="file.path" class="file-item">
                <AppCheckbox
                  size="sm"
                  class="file-check"
                  :aria-label="`Include ${file.path} in the commit`"
                  :checked="isChecked(project.id, file.path)"
                  @click="toggleFile(project.id, file.path)"
                />
                <button
                  v-tip="fileTitle(file)"
                  class="file-row"
                  :class="[file.group, { active: file.path === selectedPath }]"
                  @click="openFile(file)"
                >
                  <span class="file-name">{{ fileName(file) }}</span>
                  <span class="file-dir">{{ fileDir(file) }}</span>
                </button>
              </li>
            </ul>
          </section>
        </div>

        <GitStashSection :project="project" :has-changes="files.length > 0" />

        <AppTextarea
          v-model="state.message"
          :height="sidebarSettings.commitHeight"
          size="sm"
          rows="3"
          placeholder="Commit message"
          :disabled="state.busy !== null"
          @update:height="setCommitHeight"
        />
        <AppBanner v-if="state.error" tone="danger"
          ><p class="git-error">{{ state.error }}</p></AppBanner
        >
        <p v-if="hint" class="git-hint">{{ hint }}</p>
        <div class="git-actions">
          <AppButton
            size="sm"
            class="git-action"
            :disabled="!canCommit && !committing"
            :busy="committing"
            @click="commitChanges(project, false)"
          >
            Commit
          </AppButton>
          <AppButton
            variant="primary"
            size="sm"
            class="git-action"
            :disabled="!canPush && !committingAndPushing"
            :busy="committingAndPushing"
            :title="pushTitle"
            @click="commitChanges(project, true)"
          >
            Commit and push
          </AppButton>
        </div>
      </template>
    </div>

    <GitBranchCreateModal
      v-if="state.branchBase"
      :project="project"
      :initial-base="state.branchBase"
      :has-changes="files.length > 0"
      @close="state.branchBase = null"
    />
    <GitMergeModal
      v-if="state.mergeSource"
      :project="project"
      :source="state.mergeSource"
      @close="state.mergeSource = null"
    />
    <GitDivergedModal
      v-if="state.diverged"
      :project="project"
      :diverged="state.diverged"
      @close="state.diverged = null"
    />
  </div>
</template>

<style scoped>
.git-panel {
  flex: 1 1 auto;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.git-body {
  flex: 1 1 auto;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  overflow-y: auto;
  will-change: scroll-position;
  padding: var(--space-2) var(--space-3);
}

.remote-line {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
}

.remote-spacer {
  flex: 1;
}

.history-open {
  gap: 6px;
}

.row-icon {
  color: var(--color-fg-muted);
}

.row-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.history-open:hover:not(:disabled) .row-icon,
.history-open:focus-visible .row-icon {
  color: var(--color-fg-accent);
}

.changes-head {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 0 var(--space-2);
}

.git-heading {
  color: var(--color-fg-secondary);
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
}

.git-selected {
  margin-left: auto;
  color: var(--color-fg-muted);
  font-size: var(--text-xs);
}

.file-check {
  flex-shrink: 0;
}

.file-item {
  display: flex;
  align-items: center;
  gap: 2px;
  padding-left: var(--space-2);
}

.file-list {
  flex-shrink: 0;
  max-height: 180px;
  overflow-y: auto;
  will-change: scroll-position;
}

.group-files {
  list-style: none;
  margin: 0;
  padding: 0;
}

.file-row {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: 1;
  min-width: 0;
  padding: 3px var(--space-2);
  background: transparent;
  border: none;
  border-radius: var(--radius-sm);
  color: var(--color-fg-secondary);
  font-family: var(--font-body);
  font-size: var(--text-xs);
  text-align: left;
  cursor: pointer;
}

.file-row:hover {
  background: var(--color-surface-2);
  color: var(--color-fg-primary);
}

.file-row.active {
  /* Muted text reads as secondary on this tint, keeping it above its contrast floor. */
  --color-fg-muted: var(--color-fg-secondary);
  /* Dimmed text on this tint needs more opacity to stay above its contrast floor. */
  --opacity-text-dim: 0.8;
  background: var(--color-amber-muted);
  color: var(--color-fg-accent);
}

/* Name and directory take the group color, so the group is readable without a letter. */
.file-row.changed,
.file-row.renamed {
  color: var(--color-info);
}

.file-row.stagedNew {
  color: var(--color-success);
}

.file-row.unstagedNew {
  color: var(--color-error);
}

.file-row.deleted {
  color: var(--color-deleted);
}

.file-row.conflicted {
  color: var(--color-warning);
}

.file-row.changed .file-dir,
.file-row.renamed .file-dir,
.file-row.stagedNew .file-dir,
.file-row.unstagedNew .file-dir,
.file-row.deleted .file-dir,
.file-row.conflicted .file-dir {
  color: inherit;
  opacity: var(--opacity-text-dim);
}

.file-name {
  flex-shrink: 0;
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
  text-align: left;
}

.git-error {
  max-height: 120px;
  overflow-y: auto;
  font-size: var(--text-xs);
  white-space: pre-wrap;
  word-break: break-word;
}

.git-notice {
  padding: var(--space-2);
  background: var(--color-surface-2);
  border-radius: var(--radius-md);
  color: var(--color-fg-secondary);
  font-size: var(--text-xs);
}

.git-hint {
  padding: 0 var(--space-2);
  color: var(--color-fg-secondary);
  font-size: var(--text-xs);
}

.git-actions {
  display: flex;
  gap: var(--space-2);
  padding-bottom: var(--space-1);
}

/* The two actions split the narrow sidebar evenly. */
.git-actions .git-action {
  flex: 1;
}
</style>

<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script setup lang="ts">
import { computed, watch } from 'vue'
import { AppBanner, AppButton, AppEmptyState, AppModal, AppPad } from '@sankasten'
import WorkspaceLayout from './WorkspaceLayout.vue'
import {
  addShell,
  cancelShellPicker,
  confirmShellPicker,
  shellPicker,
  workspaceOf,
  type ProjectRef
} from '../workspace'
import { accountStore } from '../accounts'
import { depsStore } from '../deps'
import { agentMissing } from '../depsView'
import MarkedText from './MarkedText.vue'
import type { NamePart } from '../tabNames'
import { PICKABLE_SHELL_AGENTS, shellAgentById } from '../shellAgents'
import { groupMembersOf } from '../workingProjects'
import AgentIcon from './AgentIcon.vue'

const props = defineProps<{
  project: ProjectRef
  // The member of a group the human picked; the layout project above is the group's anchor.
  picked?: ProjectRef
}>()

const workspace = computed(() => workspaceOf(props.project.id))
const selectedAgentWarning = computed(() => shellAgentById(shellPicker.selectedId).warning)

// An agent the dependency check found missing stays selectable, so the pad can say why it cannot open.
const missing = (command: string): boolean => agentMissing(depsStore.state?.report, command)
const selectedMissing = computed(() => missing(shellAgentById(shellPicker.selectedId).command))
const missingParts = computed((): NamePart[] => [
  { text: `${shellAgentById(shellPicker.selectedId).label} is not installed. Install it in ` },
  { text: 'Settings', mark: true },
  { text: ', under ' },
  { text: 'Dependencies', mark: true },
  { text: '.' }
])
const showAccounts = computed(
  () => shellPicker.selectedId === 'claude' && accountStore.items.length > 0
)
// Only a Shell tab may start in a sibling; an agent tab of a group always launches at the anchor.
const startMembers = computed(() =>
  shellPicker.selectedId === 'shell' ? groupMembersOf(props.project.id) : undefined
)

// A new terminal starts where the human is looking: the picked member, which the explorer and git pane follow.
watch(
  () => shellPicker.open,
  (open) => {
    if (!open || shellPicker.startPath) return
    const members = groupMembersOf(props.project.id)
    if (!members) return
    const picked = members.find((member) => member.id === props.picked?.id)
    shellPicker.startPath = (picked ?? members[0]).path
  }
)
</script>

<template>
  <div class="workspace-view">
    <template v-if="workspace?.layout.root">
      <div class="layout-area">
        <WorkspaceLayout
          :node="workspace.layout.root"
          :project="project"
          :focused-pane-id="workspace.layout.focusedPaneId"
        />
      </div>
    </template>
    <AppEmptyState v-else layout="fill" title="Nothing open.">
      <template #action>
        <AppButton variant="primary" size="md" @click="addShell(project)">+ New shell</AppButton>
      </template>
    </AppEmptyState>

    <AppModal v-if="shellPicker.open" title="New shell" @close="cancelShellPicker">
      <p class="card-text">Which agent should this pane run?</p>
      <div class="agent-pads" role="listbox" aria-label="Shell agent">
        <AppPad
          v-for="agent in PICKABLE_SHELL_AGENTS"
          :key="agent.id"
          :label="agent.label"
          :detail="missing(agent.command) ? 'Not installed' : agent.hint"
          :mono="!missing(agent.command)"
          :tone="missing(agent.command) ? 'danger' : 'neutral'"
          :selected="shellPicker.selectedId === agent.id"
          role="option"
          :aria-selected="shellPicker.selectedId === agent.id"
          @click="shellPicker.selectedId = agent.id"
          @dblclick="confirmShellPicker(agent.id)"
        >
          <template #icon><AgentIcon :agent-id="agent.id" :size="24" /></template>
        </AppPad>
      </div>
      <template v-if="showAccounts">
        <p class="card-text">Which account should it use?</p>
        <div class="agent-list" role="listbox" aria-label="Claude account">
          <button
            type="button"
            class="agent-option"
            :class="{ selected: shellPicker.account === undefined }"
            role="option"
            :aria-selected="shellPicker.account === undefined"
            @click="shellPicker.account = undefined"
            @dblclick="confirmShellPicker()"
          >
            <span class="agent-label">primary</span>
            <span class="agent-hint">~/.claude</span>
          </button>
          <button
            v-for="account in accountStore.items"
            :key="account.name"
            type="button"
            class="agent-option"
            :class="{ selected: shellPicker.account === account.name }"
            role="option"
            :aria-selected="shellPicker.account === account.name"
            @click="shellPicker.account = account.name"
            @dblclick="confirmShellPicker()"
          >
            <span class="agent-label">{{ account.name }}</span>
            <span class="agent-hint">{{ account.dir }}</span>
          </button>
        </div>
      </template>
      <template v-if="startMembers">
        <p class="card-text">Where should it start?</p>
        <div class="agent-list" role="listbox" aria-label="Start folder">
          <button
            v-for="member in startMembers"
            :key="member.id"
            type="button"
            class="agent-option"
            :class="{ selected: shellPicker.startPath === member.path }"
            role="option"
            :aria-selected="shellPicker.startPath === member.path"
            @click="shellPicker.startPath = member.path"
            @dblclick="confirmShellPicker()"
          >
            <span v-tip="member.name" class="agent-label">{{ member.name }}</span>
            <span v-tip="member.path" class="agent-hint">{{ member.path }}</span>
          </button>
        </div>
      </template>
      <AppBanner v-if="selectedMissing"><MarkedText :parts="missingParts" /></AppBanner>
      <AppBanner v-else-if="selectedAgentWarning">{{ selectedAgentWarning }}</AppBanner>
      <template #footer>
        <AppButton size="md" @click="cancelShellPicker">Cancel</AppButton>
        <AppButton
          variant="primary"
          size="md"
          :disabled="selectedMissing"
          @click="confirmShellPicker()"
        >
          Open
        </AppButton>
      </template>
    </AppModal>
  </div>
</template>

<style scoped>
.workspace-view {
  position: relative;
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.layout-area {
  flex: 1;
  min-height: 0;
  display: flex;
}

.card-text {
  color: var(--color-fg-secondary);
  font-size: var(--text-sm);
  line-height: var(--leading-relaxed);
}

.agent-list {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
}

.agent-pads {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-2);
}

.agent-option {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: var(--space-3);
  width: 100%;
  padding: var(--space-2) var(--space-3);
  background: transparent;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md, 8px);
  color: var(--color-fg-secondary);
  font-family: var(--font-body);
  font-size: var(--text-sm);
  cursor: pointer;
  text-align: left;
  transition:
    background var(--duration-fast) var(--ease-out),
    border-color var(--duration-fast) var(--ease-out),
    color var(--duration-fast) var(--ease-out);
}

.agent-option:hover {
  background: var(--color-surface-2);
  color: var(--color-fg-primary);
}

.agent-option.selected {
  /* Muted text reads as secondary on this tint, keeping it above its contrast floor. */
  --color-fg-muted: var(--color-fg-secondary);
  border-color: var(--color-amber);
  background: var(--color-amber-muted);
  color: var(--color-fg-primary);
}

.agent-label {
  flex-shrink: 0;
  max-width: 60%;
  overflow: hidden;
  font-weight: var(--weight-medium);
  white-space: nowrap;
  text-overflow: ellipsis;
}

/* A long path gives way to the name and ends in an ellipsis; its tooltip holds the whole path. */
.agent-hint {
  min-width: 0;
  overflow: hidden;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--color-fg-muted);
  white-space: nowrap;
  text-overflow: ellipsis;
}
</style>

<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script setup lang="ts">
// The heads up over a shell that sat idle long enough for its next prompt to resend its whole large
// context at full price, so typing into it waits for the human's choice. It is written for every
// user, so it speaks of idle time and cost, never of caches. It is drawn by the pane over its body,
// never inside the terminal, so no terminal layer can sit above it, and it answers the keyboard, so
// it can never trap the tab.
import { computed, nextTick, onMounted, ref } from 'vue'
import { AppButton, AppIcon } from '@sankasten'
import { continueCold, nudgeWaiting } from '../coldTabs'
import { taskOfTab } from '../taskOwners'
import { contextStore } from '../usage'
import { ageNow } from '../ageClock'
import { focusShell } from '../shellRegistry'
import { closeTab, openFreshTabOnTask, type ProjectRef } from '../workspace'
import { isWorkgroupMember } from '../workgroups'
import MarkedText from './MarkedText.vue'
import { spanText } from '../elapsed'

const props = defineProps<{
  tabId: string
  paneId: string
  project: ProjectRef
}>()

const cardEl = ref<HTMLDivElement>()

const facts = computed(() => {
  const context = contextStore.tabs[props.tabId]
  if (!context) return null
  return {
    idle: spanText(ageNow.value - context.seen_at * 1000),
    nudge: nudgeWaiting(props.tabId),
    task: taskOfTab(props.project.path, props.tabId),
    // Mirrors openFreshTabOnTask, which keeps a workgroup member's shell open.
    replaces: !isWorkgroupMember(props.project.id, props.tabId)
  }
})

function onContinue(): void {
  continueCold(props.tabId)
  focusShell(props.tabId)
}

function onFreshTab(): void {
  const task = facts.value?.task
  if (task) openFreshTabOnTask(props.project, props.tabId, task)
}

function onClose(): void {
  closeTab(props.project, props.paneId, props.tabId)
}

// Escape continues. Enter takes no choice, because focus can land here while the human is typing in
// the terminal and both highlighted choices close the tab.
function onKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape') {
    event.preventDefault()
    onContinue()
  }
}

// Focus moves here only from this pane's own terminal, so a tab going idle never pulls the keyboard
// away from another pane the human is typing in.
onMounted(async () => {
  await nextTick()
  const body = cardEl.value?.closest('.pane-body')
  if (body && body.contains(document.activeElement)) cardEl.value?.focus()
})
</script>

<template>
  <div v-if="facts" class="cold-cover" @pointerdown.self="cardEl?.focus()">
    <div
      ref="cardEl"
      class="cold-card"
      role="alertdialog"
      aria-labelledby="cold-title"
      tabindex="-1"
      @keydown="onKeydown"
    >
      <div class="cold-head">
        <AppIcon class="cold-icon" name="warning" :size="18" />
        <p id="cold-title" class="cold-title">Idle for {{ facts.idle }}</p>
      </div>
      <div class="cold-facts">
        <p class="cold-text">Picking it up now may cost more than usual.</p>
        <p v-if="facts.task" class="cold-text">
          <MarkedText
            :parts="[
              { text: 'A new tab on ' },
              { text: facts.task, mark: true },
              {
                text: facts.replaces ? ' starts cheaper and replaces this one.' : ' starts cheaper.'
              }
            ]"
          />
        </p>
        <p v-if="facts.nudge" class="cold-text">
          A message from another tab is waiting. It arrives when you continue.
        </p>
      </div>
      <div class="cold-actions">
        <AppButton variant="ghost" @click="onContinue">Continue</AppButton>
        <AppButton v-if="facts.task" variant="primary" @click="onFreshTab">New tab</AppButton>
        <AppButton v-else variant="primary" @click="onClose">Close tab</AppButton>
      </div>
    </div>
  </div>
</template>

<style scoped>
/* Above every tab body in the pane, whatever stacking its own content sets up. */
.cold-cover {
  position: absolute;
  inset: 0;
  z-index: 20;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: var(--space-4);
  background: color-mix(in oklch, var(--color-surface-0) 82%, transparent);
}

.cold-card {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--space-3);
  max-width: 420px;
  padding: var(--space-5);
  background: var(--color-surface-2);
  border: 1px solid var(--color-amber-dim);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-lg);
  font-family: var(--font-body);
  outline: none;
}

.cold-card:focus-visible {
  border-color: var(--color-amber);
}

.cold-head {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.cold-icon {
  flex-shrink: 0;
  color: var(--color-amber);
}

.cold-title {
  margin: 0;
  color: var(--color-fg-primary);
  font-size: var(--text-md);
  font-weight: 600;
}

.cold-facts {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
}

.cold-text {
  margin: 0;
  color: var(--color-fg-secondary);
  font-size: var(--text-sm);
  line-height: var(--leading-snug);
}

.cold-actions {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  align-self: stretch;
  justify-content: flex-end;
  margin-top: var(--space-1);
}
</style>

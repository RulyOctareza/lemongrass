<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { AppBalloon, AppButton, AppInfoPopover } from '@sankasten'
import { seenText, tokenCount } from '../usage'
import { contextHeadsUp, contextLevel } from '../contextLevels'
import { balloonDue, dismissBalloon } from '../contextBalloons'
import { taskOfTab } from '../taskOwners'
import type { ContextUsage } from '../../../preload/types'

const props = defineProps<{
  context: ContextUsage
  tabId: string
  projectPath: string
  command: string
}>()

const percent = computed(() =>
  props.context.window_tokens > 0
    ? (props.context.used_tokens / props.context.window_tokens) * 100
    : 0
)
const level = computed(() => contextLevel(props.context))
const headsUp = computed(() => contextHeadsUp(props.context, props.command))

const title = computed(() =>
  [
    `Context: ${props.context.used_tokens.toLocaleString()} of ${props.context.window_tokens.toLocaleString()} tokens (${Math.round(percent.value)}%).`,
    headsUp.value,
    seenText(props.context.seen_at)
  ]
    .filter(Boolean)
    .join('\n')
)

const popoverId = `context-headsup-${useId()}`
const anchorEl = ref<HTMLElement | null>(null)
const open = ref(false)
const busy = ref(false)
const notice = ref('')
// The tab is still wrapping up from an earlier press, which only the human's next own prompt in the tab ends, so a
// second press would type the same line again. Read when the card opens, and set at once by a press.
const sent = ref(false)

// Each outcome main can report back from typing the line; a typed line needs no notice.
const NOTICES: Record<string, string> = {
  typing: 'The tab has a prompt in progress. Send or clear it, then press Wrap up again.',
  closed: 'The tab is no longer open.',
  invalid: 'The tab could not be asked to wrap up.'
}

async function wrapUp(): Promise<void> {
  busy.value = true
  notice.value = ''
  const outcome = await window.api.tabSessions.wrapUp(
    props.projectPath,
    props.tabId,
    taskOfTab(props.projectPath, props.tabId)
  )
  busy.value = false
  notice.value = NOTICES[outcome] ?? ''
  if (outcome === 'typed' || outcome === 'pending') sent.value = true
  if (outcome === 'typed') open.value = false
}

async function readSent(): Promise<void> {
  sent.value = await window.api.tabSessions
    .wrapUpActive(props.projectPath, props.tabId)
    .catch(() => false)
}

// A color change alone waits for the human to notice it, so each rise to orange and to red also pops a
// balloon at the meter until the human dismisses it; the card behind the meter keeps the full advice.
const BALLOON_TEXT: Record<string, string> = {
  warn: 'Context is getting full. Click the meter for details.',
  danger: 'Context is almost full. Click the meter to wrap up.'
}

const balloonText = computed(() =>
  !open.value && balloonDue(props.tabId, level.value) ? (BALLOON_TEXT[level.value] ?? null) : null
)

function dismiss(): void {
  dismissBalloon(props.tabId, level.value)
}

function toggle(): void {
  open.value = !open.value
  if (open.value) dismiss()
}

watch(open, (value) => {
  if (value) void readSent()
  else notice.value = ''
})
watch(
  () => props.tabId,
  () => {
    sent.value = false
  }
)
watch(
  level,
  (value) => {
    if (value === 'normal') dismissBalloon(props.tabId, value)
  },
  { immediate: true }
)
watch(headsUp, (value) => {
  if (!value) open.value = false
})
</script>

<template>
  <span ref="anchorEl" class="context-meter" :class="`context-meter-${level}`">
    <AppButton
      v-if="headsUp"
      v-tip="title"
      variant="inline"
      :aria-expanded="open"
      :aria-describedby="open ? popoverId : undefined"
      class="context-meter-button"
      @click="toggle"
    >
      <span class="context-meter-track">
        <span class="context-meter-fill" :style="{ width: `${Math.min(100, percent)}%` }" />
      </span>
      <span class="context-meter-value"
        >{{ tokenCount(context.used_tokens) }} / {{ tokenCount(context.window_tokens) }}</span
      >
    </AppButton>
    <span v-else v-tip="title" class="context-meter-plain">
      <span class="context-meter-track">
        <span class="context-meter-fill" :style="{ width: `${Math.min(100, percent)}%` }" />
      </span>
      <span class="context-meter-value"
        >{{ tokenCount(context.used_tokens) }} / {{ tokenCount(context.window_tokens) }}</span
      >
    </span>
  </span>
  <AppBalloon
    :anchor="balloonText ? anchorEl : null"
    :tone="level === 'danger' ? 'danger' : 'warning'"
    @dismiss="dismiss"
    >{{ balloonText }}</AppBalloon
  >
  <AppInfoPopover
    :id="popoverId"
    :anchor="open && headsUp ? anchorEl : null"
    interactive
    @close="open = false"
  >
    <span class="context-headsup">
      <span class="context-headsup-text">{{ headsUp }}</span>
      <span v-if="sent" class="context-headsup-sent"
        >This tab is wrapping up. Your next prompt in the tab ends it.</span
      >
      <span v-else-if="notice" class="context-headsup-notice">{{ notice }}</span>
      <span class="context-headsup-actions">
        <AppButton size="sm" variant="primary" :disabled="busy || sent" @click="wrapUp">{{
          sent ? 'Wrap up sent' : 'Wrap up'
        }}</AppButton>
      </span>
    </span>
  </AppInfoPopover>
</template>

<style scoped>
.context-meter {
  display: inline-flex;
  align-items: center;
  color: var(--color-fg-secondary);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.context-meter-plain,
.context-meter-button {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
}

.context-meter-track {
  position: relative;
  width: 48px;
  height: 4px;
  overflow: hidden;
  border-radius: var(--radius-pill);
  background: var(--color-surface-3);
}

.context-meter-fill {
  position: absolute;
  inset: 0 auto 0 0;
  border-radius: var(--radius-pill);
  background: var(--color-fg-secondary);
}

.context-meter-warn .context-meter-fill {
  background: var(--color-warning);
}

.context-meter-warn .context-meter-value {
  color: var(--color-warning);
}

.context-meter-danger .context-meter-fill {
  background: var(--color-error);
}

.context-meter-danger .context-meter-value {
  color: var(--color-error);
  font-weight: 600;
}

.context-headsup {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  max-width: 280px;
  font-size: var(--text-xs);
}

.context-headsup-notice {
  color: var(--color-warning);
}

.context-headsup-sent {
  color: var(--color-fg-muted);
}

.context-headsup-actions {
  display: flex;
  justify-content: flex-end;
}
</style>

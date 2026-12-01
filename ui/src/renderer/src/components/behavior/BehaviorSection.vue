<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { AppCheckbox, AppConfirmButton, AppEmptyState } from '@sankasten'
import { behaviorLog, clearBehaviorLog, loadBehaviorLog, setBehaviorLog } from '../../behaviorLog'
import { formatWhen } from './behaviorFormat'

const busy = ref(false)
const cleared = ref(false)
const failed = ref(false)

onMounted(loadBehaviorLog)

const since = computed(() => (behaviorLog.since ? formatWhen(behaviorLog.since) : ''))

async function toggle(): Promise<void> {
  if (busy.value) return
  busy.value = true
  cleared.value = false
  failed.value = !(await setBehaviorLog(!behaviorLog.enabled))
  busy.value = false
}

async function clear(): Promise<void> {
  busy.value = true
  failed.value = !(await clearBehaviorLog())
  cleared.value = !failed.value
  busy.value = false
}
</script>

<template>
  <p class="settings-text">
    Lemongrass records each tool call your agent tabs make, which gate refused it, the asks you
    answered and the tokens each model request used. The log stays on this machine. Commands, paths
    and prompts are never stored as text, so it can show that an agent retried a command without
    showing the command.
  </p>

  <AppEmptyState
    v-if="behaviorLog.loaded && !behaviorLog.available"
    size="sm"
    title="The behavior log is unavailable."
    detail="Lemongrass could not run its lgrassd helper."
  />

  <div v-else-if="behaviorLog.loaded" class="settings-group">
    <div class="behavior-head">
      <span class="behavior-title">Recording</span>
      <AppCheckbox
        :checked="behaviorLog.enabled"
        :disabled="busy"
        title="Shows the Behavior log button above Git in the side toolbar while on."
        @click="toggle"
      >
        Record behavior
      </AppCheckbox>
    </div>
    <div class="behavior-body">
      <dl v-if="behaviorLog.enabled" class="settings-facts">
        <dt>Recording since</dt>
        <dd>{{ since }}</dd>
        <dt>Where to look</dt>
        <dd>The Behavior log button above Git in the side toolbar.</dd>
      </dl>
      <AppEmptyState
        v-else
        size="sm"
        title="Off."
        detail="Nothing is recorded. What was recorded before stays until you clear it."
      />
    </div>
    <div class="behavior-foot">
      <span v-if="failed" class="behavior-status error">That did not work. Try again.</span>
      <span v-else-if="cleared" class="behavior-status">Cleared.</span>
      <span v-else class="behavior-status muted">Clearing keeps the switch as it is.</span>
      <AppConfirmButton
        variant="ghost"
        confirm-label="Click again to clear the behavior log"
        :disabled="busy"
        @confirm="clear"
      >
        Clear data
      </AppConfirmButton>
    </div>
  </div>
</template>

<style scoped>
.behavior-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-3);
  padding: var(--space-2) var(--space-3);
}

.behavior-title {
  color: var(--color-fg-primary);
  font-size: var(--text-sm);
  font-weight: var(--weight-medium);
}

.behavior-body {
  padding: var(--space-2) var(--space-3);
  border-top: 1px solid var(--color-border-default);
}

.behavior-foot {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-3);
  border-top: 1px solid var(--color-border-default);
}

.behavior-status {
  flex: 1;
  min-width: 0;
  color: var(--color-fg-primary);
  font-size: var(--text-xs);
}

.behavior-status.muted {
  color: var(--color-fg-muted);
}

.behavior-status.error {
  color: var(--color-error);
}
</style>

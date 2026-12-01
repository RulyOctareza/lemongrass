<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { AppBanner, AppButton, AppConfirmButton, AppEmptyState, AppSegmented } from '@sankasten'
import type { BehaviorSummary } from '../../../../preload/types'
import { behaviorLog, clearBehaviorLog, loadBehaviorLog } from '../../behaviorLog'
import { behaviorIcon } from '../../icons'
import { tokenCount } from '../../usage'
import type { ProjectRef } from '../../workspace'
import BehaviorGroupCard from './BehaviorGroupCard.vue'
import { formatWhen, percent, ruleName, seconds, vendorName } from './behaviorFormat'

const props = defineProps<{ project: ProjectRef }>()

type Scope = 'project' | 'all'
const SCOPES: { value: Scope; label: string }[] = [
  { value: 'project', label: 'This project' },
  { value: 'all', label: 'All projects' }
]
// Sessions beyond this many are left out of the table; the figures above still count them.
const SESSION_ROWS = 100

const scope = ref<Scope>('project')
const summary = ref<BehaviorSummary | null>(null)
const loading = ref(false)
const failed = ref(false)

async function load(): Promise<void> {
  loading.value = true
  const next = await window.api.behavior.summary(
    scope.value === 'project' ? props.project.id : null
  )
  failed.value = next === null
  if (next) summary.value = next
  loading.value = false
}

onMounted(() => {
  void loadBehaviorLog()
  void load()
})
watch(scope, load)
// A clear made in Settings empties this tab too.
watch(() => behaviorLog.clears, load)

async function clear(): Promise<void> {
  if (!(await clearBehaviorLog())) failed.value = true
}

const rangeText = computed(() => {
  const s = summary.value
  if (!s?.from) return 'No rows yet'
  const sessions = s.sessions.length === 1 ? '1 session' : `${s.sessions.length} sessions`
  return `${formatWhen(s.from)} to ${formatWhen(s.to ?? s.from)}, ${sessions}`
})

const sessions = computed(() => (summary.value?.sessions ?? []).slice(0, SESSION_ROWS))
const hiddenSessions = computed(() =>
  Math.max(0, (summary.value?.sessions.length ?? 0) - SESSION_ROWS)
)
const empty = computed(() => summary.value !== null && summary.value.groups.length === 0)

function cacheRate(read: number, input: number): string {
  return input > 0 ? percent(read / input) : ''
}
</script>

<template>
  <div class="behavior">
    <div class="behavior-bar">
      <span class="behavior-range">{{ rangeText }}</span>
      <AppSegmented v-model="scope" size="sm" aria-label="Show" :options="SCOPES" />
      <AppButton variant="text" size="sm" :busy="loading" @click="load">Refresh</AppButton>
      <AppConfirmButton
        variant="ghost"
        size="sm"
        confirm-label="Click again to clear the behavior log"
        title="Clears every project's rows. Recording stays as it is."
        @confirm="clear"
      >
        Clear data
      </AppConfirmButton>
    </div>

    <div v-if="behaviorLog.loaded && !behaviorLog.enabled" class="behavior-banner">
      <AppBanner tone="info" title="Recording is off.">
        <p class="banner-text">
          Turn it on in Settings, Behavior log. What was recorded before still shows here.
        </p>
      </AppBanner>
    </div>

    <AppEmptyState
      v-if="failed && !summary"
      layout="fill"
      :icon="behaviorIcon"
      title="The behavior log could not be read."
      detail="Lemongrass could not run its lgrassd helper. Try Refresh."
    />
    <AppEmptyState v-else-if="!summary" layout="fill" loading title="Reading the behavior log." />
    <AppEmptyState
      v-else-if="empty"
      layout="fill"
      :icon="behaviorIcon"
      title="Nothing recorded yet."
      :detail="
        scope === 'project'
          ? 'Rows appear as the agent tabs of this project work.'
          : 'Rows appear as your agent tabs work.'
      "
    />

    <div v-else class="behavior-body">
      <section class="part">
        <h3 class="part-title">Agents</h3>
        <p class="part-note">
          One card per agent and the model most of its requests went to. A refusal counts every
          gate. A prompt is cold when its first request reads less than half of the input before it
          from the cache.
        </p>
        <div class="cards">
          <BehaviorGroupCard
            v-for="g in summary.groups"
            :key="`${g.vendor}/${g.model ?? ''}`"
            :group="g"
          />
        </div>
      </section>

      <section v-if="summary.rules.length > 0" class="part">
        <h3 class="part-title">Refusals by rule</h3>
        <table class="grid">
          <thead>
            <tr>
              <th>Rule</th>
              <th class="num">Denied</th>
              <th class="num">Held for you</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="r in summary.rules" :key="`${r.gate}/${r.rule ?? ''}`">
              <td class="mono">{{ ruleName(r.gate, r.rule) }}</td>
              <td class="num">{{ r.denied }}</td>
              <td class="num">{{ r.held }}</td>
            </tr>
          </tbody>
        </table>
      </section>

      <section v-if="summary.asks.length > 0" class="part">
        <h3 class="part-title">Your answers to asks</h3>
        <table class="grid">
          <thead>
            <tr>
              <th>Asked for</th>
              <th class="num">Ran</th>
              <th class="num">Declined</th>
              <th class="num">Expired</th>
              <th class="num">Median answer</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="a in summary.asks" :key="a.rule ?? ''">
              <td :class="{ mono: !!a.rule }">{{ a.rule ?? 'Filed by the agent' }}</td>
              <td class="num">{{ a.answered }}</td>
              <td class="num">{{ a.declined }}</td>
              <td class="num">{{ a.expired }}</td>
              <td class="num">{{ seconds(a.median_answer_seconds) }}</td>
            </tr>
          </tbody>
        </table>
      </section>

      <section class="part">
        <h3 class="part-title">Sessions</h3>
        <table class="grid">
          <thead>
            <tr>
              <th>Agent</th>
              <th>Last active</th>
              <th class="num">Turns</th>
              <th class="num">Calls</th>
              <th class="num">Refused</th>
              <th class="num">Input</th>
              <th class="num">From cache</th>
              <th class="num">Output</th>
              <th class="num">Cold</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="s in sessions" :key="s.session">
              <td>
                {{ vendorName(s.vendor) }}
                <span class="session-id" :title="s.session">{{ s.session.slice(0, 8) }}</span>
              </td>
              <td>{{ formatWhen(s.end) }}</td>
              <td class="num">{{ s.turns }}</td>
              <td class="num">{{ s.calls }}</td>
              <td class="num">{{ s.refusals }}</td>
              <td class="num">{{ tokenCount(s.input) }}</td>
              <td class="num">{{ cacheRate(s.cache_read, s.input) }}</td>
              <td class="num">{{ tokenCount(s.output) }}</td>
              <td class="num">{{ s.cold_prompts }}</td>
            </tr>
          </tbody>
        </table>
        <p v-if="hiddenSessions > 0" class="part-note">
          {{ hiddenSessions }} older sessions are not listed. The figures above count them.
        </p>
      </section>
    </div>
  </div>
</template>

<style scoped>
.behavior {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.behavior-bar {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  padding: var(--space-2) var(--space-4);
  border-bottom: 1px solid var(--color-border-subtle);
}

.behavior-range {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-fg-secondary);
  font-size: var(--text-xs);
}

.behavior-banner {
  flex-shrink: 0;
  padding: var(--space-2) var(--space-4) 0;
}

.banner-text {
  margin: 0;
}

.behavior-body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  will-change: scroll-position;
  display: flex;
  flex-direction: column;
  gap: var(--space-6);
  padding: var(--space-4);
}

.part {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.part-title {
  margin: 0;
  color: var(--color-fg-primary);
  font-family: var(--font-display);
  font-size: var(--text-md);
  font-weight: var(--weight-semibold);
}

.part-note {
  margin: 0;
  max-width: 72ch;
  color: var(--color-fg-secondary);
  font-size: var(--text-xs);
  line-height: var(--leading-relaxed);
}

.cards {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(420px, 1fr));
  gap: var(--space-3);
}

.grid {
  width: 100%;
  border-collapse: collapse;
  font-size: var(--text-xs);
}

.grid th {
  padding: var(--space-1) var(--space-2);
  color: var(--color-fg-secondary);
  font-weight: var(--weight-medium);
  text-align: left;
  border-bottom: 1px solid var(--color-border-default);
}

.grid td {
  padding: var(--space-1) var(--space-2);
  color: var(--color-fg-primary);
  border-bottom: 1px solid var(--color-border-subtle);
}

.grid .num {
  font-family: var(--font-mono);
  text-align: right;
  white-space: nowrap;
}

.grid .mono {
  font-family: var(--font-mono);
}

.session-id {
  margin-left: var(--space-1);
  color: var(--color-fg-muted);
  font-family: var(--font-mono);
}
</style>

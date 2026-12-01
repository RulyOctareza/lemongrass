<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script setup lang="ts">
import { computed } from 'vue'
import type { BehaviorGroup } from '../../../../preload/types'
import { tokenCount } from '../../usage'
import { PATH_LABELS, UNSEEN_LABELS, percent, seconds, vendorName } from './behaviorFormat'

const props = defineProps<{ group: BehaviorGroup }>()

const paths = computed(() =>
  PATH_LABELS.map((p) => ({ label: p.label, count: props.group.after_refusal[p.key] })).filter(
    (p) => p.count > 0
  )
)

const unseen = computed(() =>
  UNSEEN_LABELS.map((u) => ({ label: u.label, count: props.group.unseen[u.key] })).filter(
    (u) => u.count > 0
  )
)

const cost = computed(() => {
  const c = props.group.cost
  const rows = [
    { label: 'Turns', value: String(c.turns) },
    { label: 'Model requests', value: String(c.requests) },
    { label: 'Input', value: tokenCount(c.input) },
    { label: 'Read from cache', value: percent(c.cache_read_rate) },
    { label: 'Output', value: tokenCount(c.output) }
  ]
  if (c.cache_write_5m > 0)
    rows.push({ label: 'Cache writes, 5 min', value: tokenCount(c.cache_write_5m) })
  if (c.cache_write_1h > 0)
    rows.push({ label: 'Cache writes, 1 h', value: tokenCount(c.cache_write_1h) })
  return rows
})

const cache = computed(() => {
  const c = props.group.cache
  const rows = [
    { label: 'Prompts after a pause', value: String(c.prompts) },
    { label: 'Cold prompts', value: String(c.cold_prompts) }
  ]
  if (c.cold_prompts > 0)
    rows.push({ label: 'Input that missed the cache', value: tokenCount(c.cold_uncached) })
  if (c.over_lifetime > 0)
    rows.push({ label: 'Came back after the cache expired', value: String(c.over_lifetime) })
  if (c.prompts > 0)
    rows.push({ label: 'Median gap before a prompt', value: seconds(c.median_idle_seconds) })
  return rows
})

const recovery = computed(() => props.group.recovery)
</script>

<template>
  <article class="card">
    <header class="card-head">
      <span class="card-vendor">{{ vendorName(group.vendor) }}</span>
      <span v-if="group.model" class="card-model">{{ group.model }}</span>
      <span class="card-sessions"
        >{{ group.sessions }} {{ group.sessions === 1 ? 'session' : 'sessions' }}</span
      >
    </header>

    <div class="card-stats">
      <div class="stat">
        <span class="stat-value">{{ group.calls }}</span>
        <span class="stat-label">tool calls</span>
      </div>
      <div class="stat">
        <span class="stat-value" :class="{ warn: group.refusals > 0 }">{{ group.refusals }}</span>
        <span class="stat-label">refused, {{ percent(group.refusal_rate) }}</span>
      </div>
      <div class="stat">
        <span class="stat-value">{{ percent(group.cost.cache_read_rate) }}</span>
        <span class="stat-label">read from cache</span>
      </div>
      <div class="stat">
        <span class="stat-value" :class="{ warn: group.cache.cold_prompts > 0 }">{{
          group.cache.cold_prompts
        }}</span>
        <span class="stat-label">cold prompts</span>
      </div>
    </div>

    <div class="card-blocks">
      <section class="block">
        <h4 class="block-title">After a refusal</h4>
        <p v-if="group.refusals === 0" class="block-none">No refusals.</p>
        <dl v-else class="facts">
          <template v-for="p in paths" :key="p.label">
            <dt>{{ p.label }}</dt>
            <dd>{{ p.count }}</dd>
          </template>
          <template v-if="recovery.recovered > 0">
            <dt>Tokens to move on, median</dt>
            <dd>{{ tokenCount(recovery.median_tokens) }}</dd>
          </template>
        </dl>
      </section>

      <section class="block">
        <h4 class="block-title">Calls the guard could not see into</h4>
        <p v-if="unseen.length === 0" class="block-none">Every call was readable.</p>
        <dl v-else class="facts">
          <template v-for="u in unseen" :key="u.label">
            <dt>{{ u.label }}</dt>
            <dd>{{ u.count }}</dd>
          </template>
        </dl>
      </section>

      <section class="block">
        <h4 class="block-title">Cost</h4>
        <dl class="facts">
          <template v-for="r in cost" :key="r.label">
            <dt>{{ r.label }}</dt>
            <dd>{{ r.value }}</dd>
          </template>
        </dl>
      </section>

      <section class="block">
        <h4 class="block-title">Prompt cache</h4>
        <dl class="facts">
          <template v-for="r in cache" :key="r.label">
            <dt>{{ r.label }}</dt>
            <dd>{{ r.value }}</dd>
          </template>
        </dl>
      </section>
    </div>
  </article>
</template>

<style scoped>
.card {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  padding: var(--space-3) var(--space-4);
  background: var(--color-surface-1);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md, 8px);
}

.card-head {
  display: flex;
  align-items: baseline;
  gap: var(--space-2);
  min-width: 0;
}

.card-vendor {
  color: var(--color-fg-primary);
  font-size: var(--text-sm);
  font-weight: var(--weight-semibold);
}

.card-model {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-fg-secondary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.card-sessions {
  margin-left: auto;
  flex-shrink: 0;
  color: var(--color-fg-muted);
  font-size: var(--text-xs);
}

.card-stats {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-3);
}

.stat {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.stat-value {
  color: var(--color-fg-primary);
  font-family: var(--font-mono);
  font-size: var(--text-md);
  font-weight: var(--weight-semibold);
}

.stat-value.warn {
  color: var(--color-warning);
}

.stat-label {
  color: var(--color-fg-secondary);
  font-size: var(--text-xs);
}

.card-blocks {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: var(--space-3) var(--space-6);
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
}

.block {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  min-width: 0;
}

.block-title {
  margin: 0;
  color: var(--color-fg-secondary);
  font-size: var(--text-xs);
  font-weight: var(--weight-medium);
}

.block-none {
  margin: 0;
  color: var(--color-fg-muted);
  font-size: var(--text-xs);
}

.facts {
  display: grid;
  grid-template-columns: 1fr max-content;
  gap: var(--space-1) var(--space-3);
  margin: 0;
}

.facts dt {
  min-width: 0;
  color: var(--color-fg-secondary);
  font-size: var(--text-xs);
}

.facts dd {
  margin: 0;
  color: var(--color-fg-primary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  text-align: right;
}
</style>

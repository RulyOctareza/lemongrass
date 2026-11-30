<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script setup lang="ts">
// The share of each turn's input the vendor served from its prompt cache, read by lgrassd from the
// session's own log. It is shown to teach how caching behaves and to compare vendors, so it reports
// what happened and never predicts.
import { computed, onBeforeUnmount, ref, useId, watch } from 'vue'
import { AppButton, AppInfoPopover } from '@sankasten'
import { tokenCount } from '../usage'
import type { TurnUsage } from '../../../preload/types'

const props = defineProps<{
  turns: TurnUsage[]
}>()

// Below this share most of the turn's input was sent fresh, at full price.
const LOW_RATE = 50

const popoverId = `cache-rate-${useId()}`
const anchorEl = ref<HTMLElement | null>(null)
const open = ref(false)

function rate(read: number, input: number): number {
  return input > 0 ? Math.round((read / input) * 100) : 0
}

const last = computed(() => {
  const turn = props.turns[props.turns.length - 1]
  return rate(turn.cache_read_tokens, turn.input_tokens)
})

// Oldest first, each numbered by its turn in the session, so the newest is at the bottom.
const rows = computed(() =>
  props.turns.map((turn) => ({
    n: turn.turn,
    rate: rate(turn.cache_read_tokens, turn.input_tokens),
    input: tokenCount(turn.input_tokens)
  }))
)

// Weighted by tokens, so a small turn cannot swing it.
const average = computed(() => {
  let read = 0
  let input = 0
  for (const turn of props.turns) {
    read += turn.cache_read_tokens
    input += turn.input_tokens
  }
  return rate(read, input)
})

function onPointerDown(event: PointerEvent): void {
  if (!anchorEl.value?.contains(event.target as Node)) open.value = false
}

function onKey(event: KeyboardEvent): void {
  if (event.key === 'Escape') open.value = false
}

function listen(on: boolean): void {
  if (on) {
    document.addEventListener('pointerdown', onPointerDown, true)
    document.addEventListener('keydown', onKey, true)
  } else {
    document.removeEventListener('pointerdown', onPointerDown, true)
    document.removeEventListener('keydown', onKey, true)
  }
}

watch(open, listen)
onBeforeUnmount(() => listen(false))
</script>

<template>
  <span ref="anchorEl" class="cache-rate" :class="{ 'cache-rate-low': last < LOW_RATE }">
    <AppButton
      variant="inline"
      :aria-expanded="open"
      :aria-describedby="open ? popoverId : undefined"
      title="Cache reads of the last turn"
      @click="open = !open"
    >
      {{ last }}%
    </AppButton>
  </span>
  <AppInfoPopover :id="popoverId" :anchor="open ? anchorEl : null">
    <span class="cache-rate-card">
      <span class="cache-rate-lead"
        >The share of each turn's input served from the prompt cache. Cached input costs a fraction
        of fresh input.</span
      >
      <span v-for="row in rows" :key="row.n" class="cache-rate-row">
        <span class="cache-rate-n">{{ row.n }}</span>
        <span class="cache-rate-track">
          <span
            class="cache-rate-fill"
            :class="{ 'cache-rate-fill-low': row.rate < LOW_RATE }"
            :style="{ width: `${row.rate}%` }"
          />
        </span>
        <span class="cache-rate-pct" :class="{ 'cache-rate-low': row.rate < LOW_RATE }"
          >{{ row.rate }}%</span
        >
        <span class="cache-rate-input">{{ row.input }}</span>
      </span>
      <span class="cache-rate-row cache-rate-average">
        <span class="cache-rate-average-label">Average</span>
        <span class="cache-rate-pct">{{ average }}%</span>
        <span class="cache-rate-input" />
      </span>
    </span>
  </AppInfoPopover>
</template>

<style scoped>
.cache-rate {
  display: inline-flex;
  font-variant-numeric: tabular-nums;
}

.cache-rate-low {
  color: var(--color-warning);
}

.cache-rate-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  font-variant-numeric: tabular-nums;
}

.cache-rate-lead {
  margin-bottom: var(--space-1);
  font-size: var(--text-xs);
}

.cache-rate-row {
  display: grid;
  grid-template-columns: 2.5em 1fr 3em 3.5em;
  align-items: center;
  gap: var(--space-2);
  font-size: var(--text-xs);
}

.cache-rate-n {
  color: var(--color-fg-muted);
  text-align: right;
}

.cache-rate-track {
  position: relative;
  height: 4px;
  overflow: hidden;
  border-radius: var(--radius-pill);
  background: var(--color-surface-3);
}

.cache-rate-fill {
  position: absolute;
  inset: 0 auto 0 0;
  border-radius: var(--radius-pill);
  background: var(--color-fg-secondary);
}

.cache-rate-fill-low {
  background: var(--color-warning);
}

.cache-rate-pct {
  color: var(--color-fg-primary);
  text-align: right;
}

.cache-rate-input {
  color: var(--color-fg-muted);
  text-align: right;
}

.cache-rate-average {
  margin-top: var(--space-1);
  padding-top: var(--space-2);
  border-top: 1px solid var(--color-border-default);
}

.cache-rate-average-label {
  grid-column: 1 / 3;
  color: var(--color-fg-primary);
  font-weight: 600;
}

.cache-rate-average .cache-rate-pct {
  font-weight: 600;
}
</style>

<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script setup lang="ts">
// Links a project to a group anchor: every open tab of both shows as a card colored by how cheap it is to pick
// up, the human keeps tabs by hand or with Reorganize, and Link closes the rest.
import { computed, onMounted, ref } from 'vue'
import { AppBanner, AppButton, AppEmptyState, AppModal, AppPad, AppSpinner } from '@sankasten'
import TabIcon from './TabIcon.vue'
import { linkCandidates, linkProjectTabs, type ProjectRef } from '../workspace'
import { tabKindOf } from '../tabKinds'
import { linkReorganized } from '../paneOrder'
import { contextStore } from '../usage'
import { idleMs, linkHeat, type LinkHeat } from '../linkHeat'
import { spanText } from '../elapsed'
import { taskOfDocPath } from '../taskOwners'
import { ageNow } from '../ageClock'
import type { Project, TabRecency, WorkspaceTab } from '../../../preload/types'

const props = defineProps<{
  anchor: Project
  sibling: Project
}>()

const emit = defineEmits<{
  close: []
  linked: [projects: Project[]]
}>()

interface Card {
  tab: WorkspaceTab
  project: Project
}

const anchorRef = computed((): ProjectRef => ({ id: props.anchor.id, path: props.anchor.path }))
const siblingRef = computed((): ProjectRef => ({ id: props.sibling.id, path: props.sibling.path }))

const cards = ref<Card[]>([])
const recency = ref<Record<string, TabRecency>>({})
const keep = ref(new Set<string>())
const loading = ref(true)
const busy = ref(false)
const error = ref('')

onMounted(async () => {
  const found = await linkCandidates(anchorRef.value, siblingRef.value)
  recency.value = found.recency
  cards.value = [
    ...found.anchorTabs.map((tab) => ({ tab, project: props.anchor })),
    ...found.siblingTabs.map((tab) => ({ tab, project: props.sibling }))
  ]
  keep.value = new Set(cards.value.map((card) => card.tab.id))
  loading.value = false
})

function cardsOf(project: Project): Card[] {
  return cards.value.filter((card) => card.project.id === project.id)
}

function heatOf(tab: WorkspaceTab): LinkHeat {
  return tab.kind === 'shell' ? linkHeat(contextStore.tabs[tab.id], ageNow.value) : 'unknown'
}

function labelOf(card: Card): string {
  const ref = card.project.id === props.anchor.id ? anchorRef.value : siblingRef.value
  const label = tabKindOf(card.tab).label(card.tab, { project: ref, active: false })
  return label.prefix ? `${label.prefix} / ${label.text}` : label.text
}

// Speaks of idle time and cost, never of the cache, like every other reminder in the app.
function detailOf(tab: WorkspaceTab): string {
  const heat = heatOf(tab)
  if (heat === 'warm') return 'Active recently'
  const idle = idleMs(contextStore.tabs[tab.id], ageNow.value)
  if (heat === 'large' && idle !== null) return `Idle ${spanText(idle)}, costly to resume`
  if (heat === 'idle' && idle !== null) return `Idle ${spanText(idle)}`
  const seen = recency.value[tab.id]?.seenAt
  return seen ? `Seen ${spanText(ageNow.value - seen)} ago` : 'Not seen yet'
}

const TONES: Record<LinkHeat, 'success' | 'neutral' | 'danger'> = {
  warm: 'success',
  idle: 'neutral',
  large: 'danger',
  unknown: 'neutral'
}

function toggle(tab: WorkspaceTab): void {
  const next = new Set(keep.value)
  if (next.has(tab.id)) next.delete(tab.id)
  else next.add(tab.id)
  keep.value = next
}

// A document counts as written when it belongs to a scratchpad task, the only documents lemongrass sees written.
function reorganize(): void {
  const tabs = cards.value.map((card) => card.tab)
  const sorted = linkReorganized(
    tabs,
    recency.value,
    ageNow.value,
    (tab) => heatOf(tab) === 'warm',
    (tab) => tab.kind === 'doc' && taskOfDocPath(tab.path) !== null,
    (tab) =>
      Math.max(
        recency.value[tab.id]?.activeAt ?? 0,
        (contextStore.tabs[tab.id]?.seen_at ?? 0) * 1000
      )
  )
  const position = new Map(sorted.order.map((tab, i) => [tab.id, i]))
  cards.value = [...cards.value].sort(
    (a, b) => (position.get(a.tab.id) ?? 0) - (position.get(b.tab.id) ?? 0)
  )
  keep.value = sorted.keep
}

const closing = computed(() => cards.value.length - keep.value.size)

async function link(): Promise<void> {
  busy.value = true
  error.value = ''
  try {
    const result = await window.api.projects.link(props.anchor.id, props.sibling.id)
    if (!result.ok) {
      error.value = result.error
      return
    }
    await linkProjectTabs(anchorRef.value, siblingRef.value, keep.value)
    emit('linked', result.projects)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AppModal
    scope="app"
    size="lg"
    :title="`Link ${sibling.name} to ${anchor.name}`"
    @close="emit('close')"
  >
    <p class="link-intro">
      Every new tab of the group starts in {{ anchor.name }}. Keep the tabs you still need; the rest
      close.
    </p>
    <AppBanner v-if="error" tone="danger" class="link-error">{{ error }}</AppBanner>
    <div v-if="loading" class="link-loading"><AppSpinner /></div>
    <AppEmptyState v-else-if="cards.length === 0" title="No tabs are open." />
    <template v-else>
      <section v-for="project in [anchor, sibling]" :key="project.id" class="link-section">
        <h3 class="link-heading">{{ project.name }}</h3>
        <p v-if="cardsOf(project).length === 0" class="link-none">No tabs are open.</p>
        <div v-else class="link-grid">
          <AppPad
            v-for="card in cardsOf(project)"
            :key="card.tab.id"
            size="sm"
            :label="labelOf(card)"
            :detail="detailOf(card.tab)"
            :tone="TONES[heatOf(card.tab)]"
            :selected="keep.has(card.tab.id)"
            :aria-pressed="keep.has(card.tab.id)"
            @click="toggle(card.tab)"
          >
            <template #icon>
              <TabIcon
                :shapes="tabKindOf(card.tab).icon"
                :mark="tabKindOf(card.tab).mark?.(card.tab)"
              />
            </template>
          </AppPad>
        </div>
      </section>
    </template>
    <template #footer>
      <AppButton :disabled="loading || busy || cards.length === 0" @click="reorganize">
        Reorganize
      </AppButton>
      <span class="link-spacer" />
      <AppButton :disabled="busy" @click="emit('close')">Cancel</AppButton>
      <AppButton variant="primary" :disabled="loading || busy" @click="link">
        {{ closing > 0 ? `Link and close ${closing}` : 'Link' }}
      </AppButton>
    </template>
  </AppModal>
</template>

<style scoped>
.link-intro {
  margin: 0 0 var(--space-3);
  color: var(--color-fg-secondary);
  font-size: var(--text-sm);
  line-height: var(--leading-normal);
}

.link-error {
  margin-bottom: var(--space-3);
}

.link-loading {
  display: flex;
  justify-content: center;
  padding: var(--space-6);
}

.link-section + .link-section {
  margin-top: var(--space-4);
}

.link-heading {
  margin: 0 0 var(--space-2);
  color: var(--color-fg-primary);
  font-size: var(--text-sm);
  font-weight: var(--weight-semibold);
}

.link-none {
  margin: 0;
  color: var(--color-fg-muted);
  font-size: var(--text-xs);
}

.link-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
  gap: var(--space-2);
}

.link-spacer {
  flex: 1;
}
</style>

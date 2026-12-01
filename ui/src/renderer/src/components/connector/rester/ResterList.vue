<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { describeError, noteResterChange, vaultSession } from '../../../vaultSession'
import type { VaultResterSummary } from '../../../../../preload/types'
import { environmentHueStyle } from '../../../environmentHue'
import { matchesQuery, previewAddress, resterDomains } from '../listFilter'
import { AppButton, AppChip, AppConfirmButton, AppEmptyState, AppInput } from '@sankasten'
import ResterCreateForm from './ResterCreateForm.vue'
import ResterDetail from './ResterDetail.vue'

const props = defineProps<{
  visible: boolean
}>()

const resters = ref<string[]>([])
const loading = ref(false)
const listError = ref('')
const showCreate = ref(false)
const openName = ref<string | null>(null)
const deletingName = ref<string | null>(null)
const query = ref('')
const summaries = ref<Record<string, VaultResterSummary>>({})
const summaryError = ref('')

const shownResters = computed(() =>
  resters.value.filter((name) =>
    matchesQuery(query.value, [name, ...resterDomains(summaries.value[name])])
  )
)

// Domains live inside the encrypted rester, so a failure here leaves search matching names only.
async function refreshSummaries(): Promise<void> {
  summaryError.value = ''
  try {
    const list = await window.api.vault.listResterSummaries(vaultSession.passphrase)
    summaries.value = Object.fromEntries(list.map((s) => [s.Name, s]))
  } catch (err) {
    summaryError.value = `Search covers names only. ${describeError(err)}`
  }
}

async function refresh(): Promise<void> {
  loading.value = true
  listError.value = ''
  try {
    resters.value = await window.api.vault.listResters()
  } catch (err) {
    listError.value = describeError(err)
  } finally {
    loading.value = false
  }
  refreshSummaries()
}

// A card previews at most this many environments; the rest are counted, not listed.
const PREVIEW_ENVIRONMENTS = 3

function environmentsOf(name: string): { Name: string; BaseURL: string; Origin: string }[] {
  return summaries.value[name]?.Environments ?? []
}

async function deleteRester(name: string): Promise<void> {
  deletingName.value = name
  try {
    await window.api.vault.deleteRester(name)
    noteResterChange()
    await refresh()
  } catch (err) {
    listError.value = describeError(err)
  } finally {
    deletingName.value = null
  }
}

async function onCreated(name: string): Promise<void> {
  showCreate.value = false
  await refresh()
  openName.value = name
}

async function closeDetail(): Promise<void> {
  openName.value = null
  await refresh()
}

onMounted(refresh)

watch(
  () => props.visible,
  (visible) => {
    if (visible && openName.value === null) refresh()
  }
)
</script>

<template>
  <div class="section">
    <ResterDetail v-if="openName !== null" :name="openName" @close="closeDetail" />

    <template v-else>
      <div class="section-toolbar">
        <p class="hint">
          Saved systems with their environments, users and login. Channels are created from a
          rester.
        </p>
        <AppButton
          v-if="!showCreate"
          size="sm"
          variant="primary"
          class="new-channel-button"
          @click="showCreate = true"
        >
          + New rester
        </AppButton>
      </div>

      <ResterCreateForm
        v-if="showCreate"
        :taken="resters"
        @created="onCreated"
        @cancel="showCreate = false"
      />

      <p v-if="listError" class="error-text">{{ listError }}</p>
      <AppEmptyState v-else-if="loading" loading title="Loading..." />
      <AppEmptyState v-else-if="resters.length === 0" title="No resters yet." />

      <template v-else>
        <div class="list-filter">
          <AppInput
            v-model="query"
            size="sm"
            type="text"
            spellcheck="false"
            icon="search"
            placeholder="Search by name or domain"
          />
        </div>
        <p v-if="summaryError" class="error-text">{{ summaryError }}</p>
        <AppEmptyState v-if="shownResters.length === 0" title="No rester matches." />

        <div v-else class="rester-grid">
          <div
            v-for="name in shownResters"
            :key="name"
            class="rester-card"
            @click="openName = name"
          >
            <div class="rester-card-head">
              <span class="rester-card-name">{{ name }}</span>
              <AppChip v-if="summaries[name]" tone="quiet">
                {{ environmentsOf(name).length }}
                {{ environmentsOf(name).length === 1 ? 'environment' : 'environments' }}
              </AppChip>
            </div>

            <div v-if="environmentsOf(name).length > 0" class="rester-card-envs">
              <div
                v-for="(env, index) in environmentsOf(name).slice(0, PREVIEW_ENVIRONMENTS)"
                :key="env.Name"
                class="rester-card-env"
              >
                <span class="env-name" :style="environmentHueStyle(index)">{{ env.Name }}</span>
                <span class="rester-card-env-domains">
                  <span v-if="env.BaseURL" v-tip="env.BaseURL">
                    <span class="rester-card-env-kind">API</span>
                    {{ previewAddress(env.BaseURL) }}
                  </span>
                  <span v-if="env.Origin" v-tip="env.Origin">
                    <span class="rester-card-env-kind">Web</span>
                    {{ previewAddress(env.Origin) }}
                  </span>
                  <span v-if="!env.BaseURL && !env.Origin" class="rester-card-env-kind">
                    No domain
                  </span>
                </span>
              </div>
              <span v-if="environmentsOf(name).length > PREVIEW_ENVIRONMENTS" class="hint">
                +{{ environmentsOf(name).length - PREVIEW_ENVIRONMENTS }} more
              </span>
            </div>
            <p v-else-if="summaries[name]" class="hint">No environments yet.</p>

            <div class="rester-card-actions">
              <AppButton size="sm" @click.stop="openName = name">Open</AppButton>
              <AppConfirmButton
                variant="danger"
                size="sm"
                :disabled="deletingName === name"
                @click.stop
                @confirm="deleteRester(name)"
              >
                {{ deletingName === name ? 'Deleting...' : 'Delete' }}
              </AppConfirmButton>
            </div>
          </div>
        </div>
      </template>
    </template>
  </div>
</template>

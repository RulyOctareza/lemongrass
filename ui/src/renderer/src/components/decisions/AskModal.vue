<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script setup lang="ts">
// The modal for one ask, opened from the OS notification or the Decisions section over whatever view
// is showing. A locked vault is unlocked in place first, which unlocks it for the whole app. The ask's
// texts are model output, so they are only ever interpolated as text.
import { computed, nextTick, ref, watch } from 'vue'
import '../../vault.css'
import type { Ask } from '../../../../preload/types'
import { askState, closeAsk } from '../../asks'
import { describeError, noteVaultActivity, vaultSession } from '../../vaultSession'
import {
  AppButton,
  AppChip,
  AppEmptyState,
  AppModal,
  AppModalActions,
  AppTextarea
} from '@sankasten'
import VaultUnlockGate from '../VaultUnlockGate.vue'
import AskCommandCard from './AskCommandCard.vue'
import AskDbGrant from './AskDbGrant.vue'
import AskResterGrant from './AskResterGrant.vue'
import { noteAskAnswered } from '../../notifications'
import { askStateLabel, askTypeLabel } from './askLabels'
import { askParts, askProject, loadAskProjects, loadAskWorking } from './askOrigin'
import { useRunReveal } from './runReveal'
import MarkedText from '../MarkedText.vue'

const ask = ref<Ask | null>(null)
const loadError = ref('')
const connections = ref<string[]>([])
const resters = ref<string[]>([])
let loadSeq = 0

const title = computed(() => (ask.value ? askTypeLabel(ask.value.type) : 'Decision'))

loadAskProjects()

async function load(quiet: boolean): Promise<void> {
  const id = askState.openId
  if (!id || !vaultSession.unlocked) return
  const seq = ++loadSeq
  if (!quiet) {
    ask.value = null
    loadError.value = ''
  }
  try {
    const next = await window.api.ask.get(vaultSession.passphrase, id)
    if (seq !== loadSeq) return
    ask.value = next
    loadAskWorking([next.tab_id])
    loadError.value = ''
    if (next.state !== 'waiting') return
    if (next.type === 'db') connections.value = await window.api.vault.listConnections()
    if (next.type === 'rester') resters.value = await window.api.vault.listResters()
  } catch (err) {
    if (seq === loadSeq) loadError.value = describeError(err)
  }
}

watch(
  () => [askState.openId, vaultSession.unlocked] as const,
  ([id, unlocked]) => {
    if (!id) ask.value = null
    else if (unlocked) void load(false)
  },
  { immediate: true }
)

watch(
  () => askState.version,
  () => void load(true)
)

function onCommandChanged(): void {
  void load(true)
}

function onDbCreated(result: { channel: { ID: string }; shortId: string }): void {
  vaultSession.shortIdByChannel[result.channel.ID] = result.shortId
  if (ask.value) noteAskAnswered(ask.value, 'granted')
  closeAsk()
}

function onHttpCreated(result: { channel: { ID: string }; shortId: string }): void {
  vaultSession.shortIdByHTTPChannel[result.channel.ID] = result.shortId
  if (ask.value) noteAskAnswered(ask.value, 'granted')
  closeAsk()
}

const note = ref('')
// Decline is a second step: the note field shows only once the human means to decline. The form
// stays mounted behind it, so Back returns to what was already filled in.
const declineStep = ref(false)
const declining = ref(false)
const declineError = ref('')
const noteInput = ref<InstanceType<typeof AppTextarea> | null>(null)
const dbGrant = ref<InstanceType<typeof AskDbGrant> | null>(null)

watch(
  () => askState.openId,
  () => {
    note.value = ''
    declineStep.value = false
    declineError.value = ''
  }
)

function startDecline(): void {
  declineStep.value = true
  declineError.value = ''
  void nextTick(() => noteInput.value?.focus())
}

function cancelDecline(): void {
  declineStep.value = false
  declineError.value = ''
}

async function declineChannel(): Promise<void> {
  if (!ask.value || declining.value) return
  declining.value = true
  declineError.value = ''
  try {
    await window.api.ask.decline(
      vaultSession.passphrase,
      ask.value.id,
      note.value.trim(),
      ask.value.type === 'db' ? dbGrant.value?.declineExtra() : undefined
    )
    noteAskAnswered(ask.value, 'declined')
    closeAsk()
  } catch (err) {
    declineError.value = describeError(err)
  } finally {
    declining.value = false
  }
}

function askedAt(iso: string): string {
  const at = new Date(iso)
  if (Number.isNaN(at.getTime())) return ''
  return at.toLocaleString([], {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit'
  })
}

// Running shows only once the command has run a moment, like the card's running view.
const runRevealed = useRunReveal(() => ask.value)

// Waiting needs no chip: the actions below say it. A finished command reads as done too.
const status = computed(() => {
  const state = ask.value?.state
  if (state === 'answered') return { label: 'Done', tone: 'done' }
  if (state === 'running')
    return runRevealed.value ? { label: askStateLabel(state), tone: 'running' } : null
  if (state === 'declined' || state === 'expired')
    return { label: askStateLabel(state), tone: 'muted' }
  return null
})

function listWords(items: string[]): string {
  if (items.length <= 1) return items[0] ?? ''
  return `${items.slice(0, -1).join(', ')} and ${items[items.length - 1]}`
}

const outcome = computed(() => {
  const a = ask.value
  if (!a || a.type === 'command') return ''
  if (a.state === 'answered') {
    const channel = a.short_id ? `channel ${a.short_id}` : 'the channel'
    const granted = a.granted
    if (a.type === 'db' && granted?.tables?.length && granted.operations?.length)
      return `The requester has ${channel}, with ${listWords(granted.operations)} on ${listWords(granted.tables)}.`
    if (a.type === 'rester' && granted?.methods?.length)
      return `The requester has ${channel}, with ${listWords(granted.methods)}.`
    return `The requester has ${channel}.`
  }
  if (a.state === 'declined') return 'The requester has your decline and its note.'
  if (a.state === 'expired') return 'The ask expired with no answer.'
  return ''
})

// Each requested table left out of the grant or the decline, as the requester reads it.
const removedLines = computed(() =>
  (ask.value?.removed_tables ?? []).map((r) => `Table ${r.table} was left out: ${r.reason}.`)
)
</script>

<template>
  <!-- The activity listeners sit on the modal, not the body, so the footer's actions count too. -->
  <AppModal
    v-if="askState.openId"
    scope="app"
    size="md"
    :title="title"
    @close="closeAsk"
    @click.capture="noteVaultActivity"
    @keydown.capture="noteVaultActivity"
  >
    <!-- The project sits beside the title, apart from the sentence, so a skimming eye still catches
         which project an ask comes from before approving it. -->
    <template v-if="ask" #title-aside>
      <AppChip tone="info" :subpath="askProject(ask).folder || undefined" :title="ask.cwd">
        {{ askProject(ask).project }}
      </AppChip>
    </template>
    <div class="vault-tab ask-body">
      <VaultUnlockGate v-if="!vaultSession.unlocked" />

      <template v-else>
        <p v-if="loadError" class="error-text">{{ loadError }}</p>
        <AppEmptyState v-else-if="!ask" layout="fill" loading title="Loading..." />

        <template v-else>
          <div class="ask-head">
            <p class="ask-lead"><MarkedText :parts="askParts(ask)" /></p>
            <div class="ask-meta-row">
              <p class="ask-meta">Asked {{ askedAt(ask.created_at) }}.</p>
              <span v-if="status" class="ask-status" :class="`ask-status--${status.tone}`">
                {{ status.label }}
              </span>
            </div>
          </div>

          <AskCommandCard
            v-if="ask.type === 'command'"
            :key="ask.id"
            :ask="ask"
            @changed="onCommandChanged"
            @done="closeAsk"
          />

          <template v-else>
            <div v-if="ask.type === 'rester'" class="field-block">
              <span class="field-label">Message</span>
              <pre class="untrusted">{{ ask.message }}</pre>
            </div>
            <div v-if="ask.reason" class="field-block">
              <span class="field-label">Reason</span>
              <pre class="untrusted">{{ ask.reason }}</pre>
            </div>

            <template v-if="outcome">
              <p class="hint">{{ outcome }}</p>
              <p v-for="line in removedLines" :key="line" class="hint">{{ line }}</p>
            </template>

            <template v-else-if="ask.state === 'waiting'">
              <div v-show="!declineStep" class="channel-step">
                <template v-if="ask.type === 'db'">
                  <p class="hint">
                    Approving creates the channel with the tables and operations below and sends its
                    short id to the requester.
                  </p>
                  <p v-if="connections.length === 0" class="hint">
                    Add a database connection in the Vault first.
                  </p>
                  <AskDbGrant
                    v-else
                    ref="dbGrant"
                    :key="ask.id"
                    :ask="ask"
                    :connections="connections"
                    :show-actions="!declineStep"
                    @created="onDbCreated"
                    @decline="startDecline"
                  />
                  <AppModalActions v-if="connections.length === 0 && !declineStep">
                    <AppButton @click="startDecline">Decline</AppButton>
                  </AppModalActions>
                </template>
                <template v-else>
                  <p class="hint">
                    Approving creates an API channel with the methods below and sends its short id
                    to the requester.
                  </p>
                  <p v-if="resters.length === 0" class="hint">Add a rester in the Vault first.</p>
                  <AskResterGrant
                    v-else
                    :key="ask.id"
                    :ask="ask"
                    :resters="resters"
                    :show-actions="!declineStep"
                    @created="onHttpCreated"
                    @decline="startDecline"
                  />
                  <AppModalActions v-if="resters.length === 0 && !declineStep">
                    <AppButton @click="startDecline">Decline</AppButton>
                  </AppModalActions>
                </template>
              </div>

              <div v-if="declineStep" class="field-block">
                <label class="field-label" for="ask-channel-note">Note for the requester</label>
                <AppTextarea
                  id="ask-channel-note"
                  ref="noteInput"
                  v-model="note"
                  size="sm"
                  :rows="2"
                  placeholder="Why you decline, or what to do instead"
                />
                <p v-if="declineError" class="error-text">{{ declineError }}</p>
                <AppModalActions>
                  <AppButton :disabled="declining" @click="cancelDecline">Back</AppButton>
                  <AppButton variant="primary" :disabled="declining" @click="declineChannel">
                    {{ declining ? 'Declining...' : 'Send decline' }}
                  </AppButton>
                </AppModalActions>
              </div>
            </template>
          </template>
        </template>
      </template>
    </div>
  </AppModal>
</template>

<style>
.vault-tab.ask-body {
  display: flex;
  flex: none;
  flex-direction: column;
  gap: var(--space-3);
  overflow: visible;
}

/* In the modal the gate sizes to its content. Its info popover would sit outside the gate, where the
   gate's own scroll area counts it even while hidden, so here it joins the flow only while shown. */
.vault-tab.ask-body .vault-gate {
  padding: 0;
  overflow: visible;
}

.vault-tab.ask-body .vault-gate .unlock-head {
  flex-wrap: wrap;
}

.vault-tab.ask-body .vault-gate .info-popover {
  display: none;
  position: static;
  flex-basis: 100%;
}

.vault-tab.ask-body .vault-gate .info-trigger:hover + .info-popover,
.vault-tab.ask-body .vault-gate .info-trigger:focus-visible + .info-popover {
  display: block;
}

/* The cap follows the window so a short screen is not filled by nested scroll areas. */
.vault-tab .untrusted {
  max-height: min(240px, 25vh);
  margin: 0;
  padding: var(--space-2) var(--space-3);
  overflow: auto;
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-md);
  background: var(--color-surface-2);
  color: var(--color-fg-primary);
  font-family: var(--font-body);
  font-size: var(--text-sm);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.vault-tab .untrusted.mono {
  font-family: var(--font-mono);
}
</style>

<style scoped>
.ask-head {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
}

.ask-meta-row {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.ask-status {
  flex-shrink: 0;
  padding: 2px 10px;
  border-radius: var(--radius-pill);
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
}

.ask-status--done {
  background: var(--color-success-muted);
  color: var(--color-success);
}

.ask-status--running {
  background: var(--color-jade-muted);
  color: var(--color-jade);
}

.ask-status--muted {
  background: var(--color-surface-3);
  color: var(--color-fg-secondary);
}

.ask-lead {
  margin: 0;
  color: var(--color-fg-primary);
  font-size: var(--text-base);
  font-weight: var(--weight-semibold);
}

.ask-meta {
  margin: 0;
  color: var(--color-fg-secondary);
  font-size: var(--text-xs);
}

.channel-step {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}
</style>

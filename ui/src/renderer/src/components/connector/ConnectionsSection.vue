<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script setup lang="ts">
import { computed, onMounted, ref, toRef, watch } from 'vue'
import { vaultSession, describeError } from '../../vaultSession'
import {
  AppButton,
  AppCheckbox,
  AppEmptyState,
  AppInput,
  AppSwitcher,
  AppConfirmButton
} from '@sankasten'
import type { ConnectionTestNotice, ResolvedSSHHost } from '../../../../preload/types'
import ConnectionNoticeBanner from './ConnectionNoticeBanner.vue'
import {
  composeConnectionString as composeFields,
  parseConnectionString,
  type EngineChoice
} from '../../connectionString'
import { matchesQuery } from './listFilter'

const props = defineProps<{
  visible: boolean
}>()

const vaultUnlocked = toRef(vaultSession, 'unlocked')
const sessionPassphrase = toRef(vaultSession, 'passphrase')

const connections = ref<string[]>([])
const connectionQuery = ref('')
const shownConnections = computed(() =>
  connections.value.filter((name) => matchesQuery(connectionQuery.value, [name]))
)
const connectionsLoading = ref(false)
const connectionsError = ref('')
const sshHostByConnection = ref<Record<string, string>>({})
const sshHostByConnectionError = ref('')

async function refreshConnections(): Promise<void> {
  connectionsLoading.value = true
  connectionsError.value = ''
  try {
    connections.value = await window.api.vault.listConnections()
  } catch (err) {
    connectionsError.value = describeError(err)
  } finally {
    connectionsLoading.value = false
  }
  await refreshSSHHostByConnection()
}

// The alias lives inside each encrypted connection string, so reading it takes the passphrase.
async function refreshSSHHostByConnection(): Promise<void> {
  if (!vaultUnlocked.value) return
  sshHostByConnectionError.value = ''
  try {
    sshHostByConnection.value = await window.api.vault.connectionSSHHosts(sessionPassphrase.value)
  } catch (err) {
    sshHostByConnectionError.value = describeError(err)
  }
}

type RowStatus = 'verifying' | 'ok' | 'error'

const rowStatus = ref<Record<string, RowStatus>>({})
const rowStatusMessage = ref<Record<string, string>>({})
// A caveat on a passing test, which stays a green Connected since the connection itself works.
const rowNotice = ref<Record<string, ConnectionTestNotice | null>>({})

async function verifyRow(name: string): Promise<void> {
  rowStatus.value[name] = 'verifying'
  try {
    rowNotice.value[name] = await window.api.vault.testSavedConnection(
      sessionPassphrase.value,
      name
    )
    rowStatus.value[name] = 'ok'
    rowStatusMessage.value[name] = 'Connected'
  } catch (err) {
    rowStatus.value[name] = 'error'
    rowStatusMessage.value[name] = describeError(err)
    rowNotice.value[name] = null
  }
}

async function verifyAllConnections(): Promise<void> {
  if (!vaultUnlocked.value) return
  await Promise.all(connections.value.map(verifyRow))
}

async function testRow(name: string): Promise<void> {
  if (!vaultUnlocked.value) return
  await verifyRow(name)
}

function capsuleLabel(status?: RowStatus): string {
  switch (status) {
    case 'verifying':
      return 'Testing…'
    case 'ok':
      return 'Connected'
    case 'error':
      return 'Invalid'
    default:
      return 'Not tested'
  }
}

type TestStatus = 'idle' | 'testing' | 'ok' | 'error'

const defaultPorts: Record<EngineChoice, string> = {
  mysql: '3306',
  mariadb: '3306',
  postgres: '5432'
}

const showConnectionForm = ref(false)
const editingConnectionName = ref<string | null>(null)
const loadingConnectionName = ref<string | null>(null)
const preservedConnectionQuery = ref('')
const newConnectionName = ref('')
const newConnectionEngine = ref<EngineChoice>('mysql')
const newConnectionHost = ref('')
const newConnectionPort = ref(defaultPorts.mysql)
const newConnectionUser = ref('')
const newConnectionPassword = ref('')
const newConnectionDatabase = ref('')
const useSSHTunnel = ref(false)
const newConnectionSSHHost = ref('')
const sshConfigHosts = ref<string[]>([])
const sshConfigHostsError = ref('')
const resolvedSSHHost = ref<ResolvedSSHHost | null>(null)
const resolvedSSHHostError = ref('')
const resolvingSSHHost = ref(false)
const connectionFormError = ref('')
const creatingConnection = ref(false)

const newConnectionTestStatus = ref<TestStatus>('idle')
const newConnectionTestError = ref('')
// A passing test can still carry a caveat, such as a reduced function check, which does not block Save.
const newConnectionTestNotice = ref<ConnectionTestNotice | null>(null)

// Any field the composed string is built from invalidates a previous test.
watch(
  [
    newConnectionEngine,
    newConnectionHost,
    newConnectionPort,
    newConnectionUser,
    newConnectionPassword,
    newConnectionDatabase,
    useSSHTunnel,
    newConnectionSSHHost
  ],
  () => {
    newConnectionTestStatus.value = 'idle'
    newConnectionTestError.value = ''
    newConnectionTestNotice.value = null
  }
)

function composeConnectionString(): string {
  return composeFields({
    engine: newConnectionEngine.value,
    host: newConnectionHost.value,
    port: newConnectionPort.value,
    user: newConnectionUser.value,
    password: newConnectionPassword.value,
    database: newConnectionDatabase.value,
    sshHost: useSSHTunnel.value ? newConnectionSSHHost.value : '',
    query: preservedConnectionQuery.value
  })
}

async function loadSSHConfigHosts(): Promise<void> {
  sshConfigHostsError.value = ''
  try {
    sshConfigHosts.value = await window.api.vault.listSSHHosts()
  } catch (err) {
    sshConfigHosts.value = []
    sshConfigHostsError.value = describeError(err)
  }
}

// A stored alias that is no longer in the config stays pickable and is marked, never dropped.
const sshHostItems = computed(() => {
  const items = sshConfigHosts.value.map((host) => ({ id: host, label: host }))
  const current = newConnectionSSHHost.value
  if (current && !sshConfigHosts.value.includes(current)) {
    items.unshift({ id: current, label: `${current} (not in ~/.ssh/config)` })
  }
  return items
})

let resolveSeq = 0

async function resolvePickedSSHHost(): Promise<void> {
  const seq = ++resolveSeq
  resolvedSSHHost.value = null
  resolvedSSHHostError.value = ''
  const alias = newConnectionSSHHost.value
  if (!useSSHTunnel.value || !alias) {
    resolvingSSHHost.value = false
    return
  }
  resolvingSSHHost.value = true
  try {
    const resolved = await window.api.vault.resolveSSHHost(alias)
    if (seq === resolveSeq) resolvedSSHHost.value = resolved
  } catch (err) {
    if (seq === resolveSeq) resolvedSSHHostError.value = describeError(err)
  } finally {
    if (seq === resolveSeq) resolvingSSHHost.value = false
  }
}

watch([useSSHTunnel, newConnectionSSHHost], resolvePickedSSHHost)

function describeResolvedSSHHost(host: ResolvedSSHHost): string {
  const target = `${host.user ? host.user + '@' : ''}${host.hostname}${host.port ? ':' + host.port : ''}`
  return host.proxyJump ? `${target}, through ${host.proxyJump}` : target
}

function toggleSSHTunnel(): void {
  useSSHTunnel.value = !useSSHTunnel.value
  if (useSSHTunnel.value) void loadSSHConfigHosts()
}

function openConnectionForm(): void {
  editingConnectionName.value = null
  preservedConnectionQuery.value = ''
  newConnectionName.value = ''
  newConnectionEngine.value = 'mysql'
  newConnectionHost.value = ''
  newConnectionPort.value = defaultPorts.mysql
  newConnectionUser.value = ''
  newConnectionPassword.value = ''
  newConnectionDatabase.value = ''
  useSSHTunnel.value = false
  newConnectionSSHHost.value = ''
  connectionFormError.value = ''
  newConnectionTestStatus.value = 'idle'
  newConnectionTestError.value = ''
  newConnectionTestNotice.value = null
  showConnectionForm.value = true
}

function cancelConnectionForm(): void {
  showConnectionForm.value = false
}

async function openConnectionEdit(name: string): Promise<void> {
  if (!vaultUnlocked.value || loadingConnectionName.value) return
  loadingConnectionName.value = name
  connectionsError.value = ''
  try {
    const stored = await window.api.vault.getConnection(sessionPassphrase.value, name)
    const parsed = parseConnectionString(stored)
    editingConnectionName.value = name
    preservedConnectionQuery.value = parsed.query
    newConnectionName.value = name
    newConnectionEngine.value = parsed.engine
    newConnectionHost.value = parsed.host
    newConnectionPort.value = parsed.port
    newConnectionUser.value = parsed.user
    newConnectionPassword.value = parsed.password
    newConnectionDatabase.value = parsed.database
    useSSHTunnel.value = parsed.sshHost !== ''
    newConnectionSSHHost.value = parsed.sshHost
    if (useSSHTunnel.value) void loadSSHConfigHosts()
    connectionFormError.value = ''
    newConnectionTestStatus.value = 'idle'
    newConnectionTestError.value = ''
    newConnectionTestNotice.value = null
    showConnectionForm.value = true
  } catch (err) {
    connectionsError.value = describeError(err)
  } finally {
    loadingConnectionName.value = null
  }
}

// Only fills the port when it is empty or still at an engine default.
const engineItems: { id: EngineChoice; label: string }[] = [
  { id: 'mysql', label: 'MySQL' },
  { id: 'mariadb', label: 'MariaDB' },
  { id: 'postgres', label: 'Postgres' }
]

function pickEngine(id: string): void {
  newConnectionEngine.value = id as EngineChoice
  onEngineChange()
}

function onEngineChange(): void {
  if (!newConnectionPort.value || Object.values(defaultPorts).includes(newConnectionPort.value)) {
    newConnectionPort.value = defaultPorts[newConnectionEngine.value]
  }
}

const canTestNewConnection = computed(
  () =>
    newConnectionHost.value.trim().length > 0 &&
    (!useSSHTunnel.value || newConnectionSSHHost.value !== '') &&
    newConnectionTestStatus.value !== 'testing'
)

async function testNewConnection(): Promise<void> {
  if (!canTestNewConnection.value) return
  newConnectionTestStatus.value = 'testing'
  newConnectionTestError.value = ''
  newConnectionTestNotice.value = null
  try {
    newConnectionTestNotice.value = await window.api.vault.testConnection(composeConnectionString())
    newConnectionTestStatus.value = 'ok'
  } catch (err) {
    newConnectionTestStatus.value = 'error'
    newConnectionTestError.value = describeError(err)
  }
}

async function submitConnection(): Promise<void> {
  if (
    !newConnectionName.value.trim() ||
    !vaultUnlocked.value ||
    newConnectionTestStatus.value !== 'ok' ||
    creatingConnection.value
  )
    return
  creatingConnection.value = true
  connectionFormError.value = ''
  try {
    if (editingConnectionName.value !== null) {
      await window.api.vault.updateConnection(
        sessionPassphrase.value,
        editingConnectionName.value,
        composeConnectionString()
      )
    } else {
      await window.api.vault.putCredential(
        sessionPassphrase.value,
        newConnectionName.value.trim(),
        composeConnectionString()
      )
    }
    showConnectionForm.value = false
    await refreshConnections()
    await verifyAllConnections()
  } catch (err) {
    connectionFormError.value = describeError(err)
  } finally {
    creatingConnection.value = false
  }
}

const deletingConnectionName = ref<string | null>(null)

async function deleteConnection(name: string): Promise<void> {
  deletingConnectionName.value = name
  try {
    await window.api.vault.deleteConnection(name)
    delete rowStatus.value[name]
    delete rowStatusMessage.value[name]
    delete rowNotice.value[name]
    await refreshConnections()
  } catch (err) {
    connectionsError.value = describeError(err)
  } finally {
    deletingConnectionName.value = null
  }
}

onMounted(() => {
  refreshConnections().then(verifyAllConnections)
})

watch(
  () => props.visible,
  (visible) => {
    if (visible) refreshConnections()
  }
)
</script>

<template>
  <div class="section">
    <div class="section-toolbar">
      <p class="hint">Saved database credentials. Channels are created from a connection.</p>
      <AppButton
        v-if="!showConnectionForm"
        size="sm"
        variant="primary"
        class="new-channel-button"
        @click="openConnectionForm"
      >
        + New connection
      </AppButton>
    </div>

    <div v-if="showConnectionForm" class="inline-section">
      <h4 class="inline-section-title">
        {{ editingConnectionName !== null ? 'Edit connection' : 'New connection' }}
      </h4>

      <div>
        <label class="field-label" for="conn-name">Name</label>
        <AppInput
          id="conn-name"
          v-model="newConnectionName"
          type="text"
          placeholder="e.g. staging-db"
          :disabled="editingConnectionName !== null"
          autofocus
        />
      </div>

      <div class="ssh-tunnel">
        <AppCheckbox :checked="useSSHTunnel" @click="toggleSSHTunnel">Use SSH tunnel</AppCheckbox>
        <template v-if="useSSHTunnel">
          <label class="field-label">SSH host</label>
          <AppSwitcher
            framed
            :items="sshHostItems"
            :active-id="newConnectionSSHHost || null"
            placeholder="Pick a host from ~/.ssh/config"
            empty-text="No Host entries in ~/.ssh/config."
            @select="(host) => (newConnectionSSHHost = host)"
          />
          <p v-if="sshConfigHostsError" class="error-text">{{ sshConfigHostsError }}</p>
          <p v-if="resolvingSSHHost" class="hint">Reading the host from your ssh config...</p>
          <p v-else-if="resolvedSSHHostError" class="error-text">{{ resolvedSSHHostError }}</p>
          <p v-else-if="resolvedSSHHost" class="hint">
            Tunnel goes to {{ describeResolvedSSHHost(resolvedSSHHost) }}
          </p>
        </template>
      </div>

      <div class="field-grid">
        <div>
          <span class="field-label">Engine</span>
          <AppSwitcher
            :items="engineItems"
            :active-id="newConnectionEngine"
            placeholder="Engine"
            empty-text="No engines."
            framed
            :disabled="editingConnectionName !== null"
            @select="pickEngine"
          />
        </div>
        <div>
          <label class="field-label" for="conn-host">
            {{ useSSHTunnel ? 'Database host, from the SSH host' : 'Host' }}
          </label>
          <AppInput
            id="conn-host"
            v-model="newConnectionHost"
            type="text"
            placeholder="localhost"
          />
        </div>
        <div>
          <label class="field-label" for="conn-port">Port</label>
          <AppInput id="conn-port" v-model="newConnectionPort" type="text" placeholder="3306" />
        </div>
        <div>
          <label class="field-label" for="conn-database">Database</label>
          <AppInput
            id="conn-database"
            v-model="newConnectionDatabase"
            type="text"
            placeholder="db name"
          />
        </div>
        <div>
          <label class="field-label" for="conn-user">Username</label>
          <AppInput id="conn-user" v-model="newConnectionUser" type="text" placeholder="db user" />
        </div>
        <div>
          <label class="field-label" for="conn-password">Password</label>
          <AppInput
            id="conn-password"
            v-model="newConnectionPassword"
            type="password"
            placeholder="db password"
          />
        </div>
      </div>

      <div class="test-row">
        <AppButton :disabled="!canTestNewConnection" @click="testNewConnection">
          {{ newConnectionTestStatus === 'testing' ? 'Testing...' : 'Test connection' }}
        </AppButton>
        <span
          class="test-status"
          :class="{
            'test-status-ok': newConnectionTestStatus === 'ok',
            'test-status-error': newConnectionTestStatus === 'error'
          }"
        >
          <template v-if="newConnectionTestStatus === 'ok'">✓ Connected</template>
          <template v-else-if="newConnectionTestStatus === 'error'">
            ✗ {{ newConnectionTestError }}
          </template>
          <template v-else-if="newConnectionTestStatus === 'testing'">Testing...</template>
          <template v-else>Not tested yet</template>
        </span>
        <ConnectionNoticeBanner
          v-if="newConnectionTestStatus === 'ok' && newConnectionTestNotice"
          class="test-row-notice"
          :notice="newConnectionTestNotice"
        />
      </div>

      <p v-if="!vaultUnlocked" class="hint">Unlock the vault above before saving.</p>

      <p v-if="connectionFormError" class="error-text">{{ connectionFormError }}</p>

      <div class="create-actions">
        <AppButton @click="cancelConnectionForm">Cancel</AppButton>
        <AppButton
          variant="primary"
          :disabled="
            !newConnectionName.trim() ||
            !vaultUnlocked ||
            newConnectionTestStatus !== 'ok' ||
            creatingConnection
          "
          :title="
            !vaultUnlocked
              ? 'Unlock the vault first'
              : newConnectionTestStatus !== 'ok'
                ? 'Test the connection before saving'
                : ''
          "
          @click="submitConnection"
        >
          {{ creatingConnection ? 'Saving...' : 'Save' }}
        </AppButton>
      </div>
    </div>

    <p v-if="sshHostByConnectionError" class="error-text">{{ sshHostByConnectionError }}</p>
    <p v-if="connectionsError" class="error-text">{{ connectionsError }}</p>
    <AppEmptyState v-else-if="connectionsLoading" loading title="Loading..." />
    <AppEmptyState v-else-if="connections.length === 0" title="No connections yet." />

    <template v-else>
      <div class="list-filter">
        <AppInput
          v-model="connectionQuery"
          size="sm"
          icon="search"
          spellcheck="false"
          placeholder="Search by name"
        />
      </div>
      <AppEmptyState v-if="shownConnections.length === 0" title="No connection matches." />
    </template>

    <div
      v-if="!connectionsError && !connectionsLoading && shownConnections.length > 0"
      class="channel-list"
    >
      <div v-for="name in shownConnections" :key="name" class="channel-row">
        <div class="channel-info">
          <span class="channel-db">{{ name }}</span>
          <span v-if="sshHostByConnection[name]" class="value-capsule">
            via {{ sshHostByConnection[name] }}
          </span>
          <span
            v-tip="rowStatusMessage[name] || ''"
            class="status-capsule"
            :class="'status-' + (rowStatus[name] ?? 'idle')"
          >
            {{ capsuleLabel(rowStatus[name]) }}
          </span>
        </div>
        <div class="channel-actions">
          <AppButton
            size="sm"
            :disabled="!vaultUnlocked || rowStatus[name] === 'verifying'"
            :title="!vaultUnlocked ? 'Unlock the vault first' : ''"
            @click="testRow(name)"
          >
            {{ rowStatus[name] === 'verifying' ? 'Testing...' : 'Test' }}
          </AppButton>
          <AppButton
            size="sm"
            :disabled="!vaultUnlocked || loadingConnectionName === name"
            :title="!vaultUnlocked ? 'Unlock the vault first' : ''"
            @click="openConnectionEdit(name)"
          >
            {{ loadingConnectionName === name ? 'Loading...' : 'Edit' }}
          </AppButton>
          <AppConfirmButton
            size="sm"
            variant="danger"
            :disabled="deletingConnectionName === name"
            @confirm="deleteConnection(name)"
          >
            {{ deletingConnectionName === name ? 'Deleting...' : 'Delete' }}
          </AppConfirmButton>
        </div>
        <ConnectionNoticeBanner
          v-if="rowStatus[name] === 'ok' && rowNotice[name]"
          class="channel-row-notice"
          :notice="rowNotice[name]!"
        />
      </div>
    </div>
  </div>
</template>

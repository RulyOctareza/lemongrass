<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { AppTooltipHost } from '@sankasten'
import ProjectSidebar from './components/ProjectSidebar.vue'
import ProjectSwitcher from './components/ProjectSwitcher.vue'
import HeaderBar from './components/HeaderBar.vue'
import SearchEverywhere from './components/SearchEverywhere.vue'
// A copy of ui/build/icon.svg, so the header mark matches the app icon; replace both together.
import brandMark from './assets/brand-mark.svg'
import WorkspaceView from './components/WorkspaceView.vue'
import SettingsModal from './components/SettingsModal.vue'
import GuideModal from './components/GuideModal.vue'
import WorkgroupApprovalModal from './components/WorkgroupApprovalModal.vue'
import AskModal from './components/decisions/AskModal.vue'
import WorkgroupJoinModal from './components/WorkgroupJoinModal.vue'
import ProjectTrustModal from './components/ProjectTrustModal.vue'
import LinkDialog from './components/LinkDialog.vue'
import ZoomIndicator from './components/ZoomIndicator.vue'
import SetupLayer from './components/deps/SetupLayer.vue'
import ProjectSelector from './components/ProjectSelector.vue'
import { loadAccounts } from './accounts'
import { startContextFeed, startUsagePolling } from './usage'
import { startColdTabs } from './coldTabs'
import { startDepsFeed } from './deps'
import { registerCenterHost, type SettingsSection } from './notifications'
import { restoreZoom, setZoom, stepZoom } from './zoom'
import { projectHue, withAssignedHues } from './projectHues'
import {
  cancelShellPicker,
  decoupleProjectTabs,
  ensureLoaded,
  refreshReadOnlyDocs,
  setProjectGroups,
  shellPicker,
  shellTabIds,
  type ProjectRef
} from './workspace'
import { groupOf, layoutProjectOf, siblingsOf } from './projectGroups'
import { setWorkingProjects, watchWorking } from './workingProjects'
import type { Project, BiblioTree } from '../../preload/types'

const projects = ref<Project[]>([])
const activeProjectId = ref<string | null>(null)

// Fetched on first visit and kept live by onBiblioChanged, including a biblio/ created after that visit.
const biblioByProject = reactive<Record<string, BiblioTree | null>>({})
const loadedProjects = reactive<Record<string, boolean>>({})
const closing = ref(false)
const settingsOpen = ref(false)
const settingsSection = ref<SettingsSection | undefined>()
const guideOpen = ref(false)
const trustPrompt = ref<Project | null>(null)
const trustBusy = ref(false)

const activeProject = computed((): Project | undefined =>
  projects.value.find((p) => p.id === activeProjectId.value)
)
const activeRef = computed(
  (): ProjectRef | undefined =>
    activeProject.value && { id: activeProject.value.id, path: activeProject.value.path }
)
// A linked group works in its anchor's layout whichever member the human picked; the explorer, biblio and git
// follow the picked project.
const layoutProject = computed(() => layoutProjectOf(projects.value, activeProjectId.value))
const layoutRef = computed(
  (): ProjectRef | undefined =>
    layoutProject.value && { id: layoutProject.value.id, path: layoutProject.value.path }
)

function setProjects(list: Project[]): void {
  projects.value = list
  setProjectGroups(list)
  setWorkingProjects(list)
}
const biblioTree = computed((): BiblioTree | null =>
  activeProjectId.value ? (biblioByProject[activeProjectId.value] ?? null) : null
)

// With the project selector chosen for start-up, nothing is selected, so no workspace loads and no
// shell spawns until the human picks a project.
async function restoreUiState(): Promise<void> {
  const saved = await window.api.uiState.load()
  void restoreZoom(saved.zoomFactor)
  setProjects(await withAssignedHues(await window.api.projects.list()))
  if (saved.startup === 'projectSelector' || projects.value.length === 0) return
  const last = projects.value.find((p) => p.id === saved.lastProjectId)
  await selectProject((last ?? projects.value[0]).id)
}

async function selectProject(id: string): Promise<void> {
  // shellPicker.placement pins the project it was opened for, so a project switch while it is open must cancel it.
  if (shellPicker.open) cancelShellPicker()
  activeProjectId.value = id
  window.api.uiState.save({ lastProjectId: id })
  const project = projects.value.find((p) => p.id === id)
  if (project && project.trusted === undefined) trustPrompt.value = project
  if (project && groupOf(projects.value, id)) void window.api.projects.focus(id)
  const layout = layoutProjectOf(projects.value, id)
  if (!project || !layout || (loadedProjects[layout.id] && biblioByProject[id] !== undefined))
    return
  await ensureLoaded({ id, path: project.path })
  biblioByProject[id] = await window.api.biblio.tree(project.path)
  loadedProjects[layout.id] = true
}

const linking = ref<{ anchor: Project; sibling: Project } | null>(null)

function openLink(anchorId: string, siblingId: string): void {
  const anchor = projects.value.find((p) => p.id === anchorId)
  const sibling = projects.value.find((p) => p.id === siblingId)
  if (anchor && sibling) linking.value = { anchor, sibling }
}

async function onLinked(list: Project[]): Promise<void> {
  linking.value = null
  await onGroupsChanged(list)
}

// lgrassd leaves the group first, resetting every working project on the leaving projects; then their own tabs
// return to their layouts, still running. Returns lgrassd's refusal, which the switcher shows on the row, or null.
async function leaveGroup(
  anchorId: string,
  siblingIds: string[],
  dissolve: boolean
): Promise<string | null> {
  const anchor = projects.value.find((p) => p.id === anchorId)
  if (!anchor) return 'The group is no longer registered.'
  const result = dissolve
    ? await window.api.projects.dissolve(anchorId)
    : await window.api.projects.unlink(siblingIds[0])
  if (!result.ok) return result.error
  for (const id of siblingIds) {
    const sibling = projects.value.find((p) => p.id === id)
    if (!sibling) continue
    await decoupleProjectTabs(
      { id: anchor.id, path: anchor.path },
      { id: sibling.id, path: sibling.path }
    )
  }
  await onGroupsChanged(result.projects)
  return null
}

// Decouples a sibling, or dissolves the group when given its anchor.
function leave(projectId: string): Promise<string | null> {
  const group = groupOf(projects.value, projectId)
  if (!group) return Promise.resolve('The project is not linked any more.')
  if (group.anchor.id !== projectId) return leaveGroup(group.anchor.id, [projectId], false)
  const siblings = siblingsOf(projects.value, projectId).map((p) => p.id)
  return leaveGroup(projectId, siblings, true)
}

// After a link, decouple or dissolve: the registry changed, and the open project may now work in another layout.
async function onGroupsChanged(list: Project[]): Promise<void> {
  setProjects(await withAssignedHues(list))
  if (activeProjectId.value) await selectProject(activeProjectId.value)
}

registerCenterHost({
  activeProjectId: () => activeProjectId.value,
  selectProject,
  openSettings: (section) => {
    settingsSection.value = section
    settingsOpen.value = true
  }
})

async function refreshBiblio(): Promise<void> {
  const id = activeProjectId.value
  if (!id || !activeProject.value) return
  biblioByProject[id] = await window.api.biblio.tree(activeProject.value.path)
}

// Fires whenever anything adds/removes a file under a project's biblio/ --
// not only the app's own createScratchpad IPC call.
async function onBiblioChanged(projectPath: string): Promise<void> {
  const project = projects.value.find((p) => p.path === projectPath)
  if (!project) return
  biblioByProject[project.id] = await window.api.biblio.tree(projectPath)
  void refreshReadOnlyDocs({ id: project.id, path: project.path })
}

async function answerTrust(trusted: boolean): Promise<void> {
  const project = trustPrompt.value
  if (!project) return
  trustBusy.value = true
  try {
    const updated = await window.api.projects.setTrust(project.id, trusted)
    if (updated) {
      setProjects(projects.value.map((p) => (p.id === updated.id ? updated : p)))
    }
  } finally {
    trustBusy.value = false
    trustPrompt.value = null
  }
}

// Main refuses a delete while any shell runs for the project, so nothing of it is live here. Its in-memory workspace
// stays, so adding the folder back in this session restores it as it was.
function onProjectDeleted(id: string): void {
  setProjects(projects.value.filter((p) => p.id !== id))
  delete loadedProjects[id]
  delete biblioByProject[id]
  if (trustPrompt.value?.id === id) trustPrompt.value = null
  if (activeProjectId.value !== id) return
  if (shellPicker.open) cancelShellPicker()
  activeProjectId.value = null
}

async function addProject(): Promise<void> {
  const project = await window.api.projects.add()
  if (!project) return
  const listed = projects.value.find((p) => p.id === project.id)
    ? projects.value
    : [...projects.value, project]
  setProjects(await withAssignedHues(listed))
  await selectProject(project.id)
}

// Captured, not bubbled -- xterm treats some Ctrl+key combos (Ctrl+- among
// them) as shell input and cancels the browser event on its own element
// before it would ever bubble up to a window-level listener.
function onKeydown(event: KeyboardEvent): void {
  if (!(event.ctrlKey || event.metaKey)) return
  if (event.key === '=' || event.key === '+') {
    event.preventDefault()
    event.stopPropagation()
    void stepZoom(1)
  } else if (event.key === '-') {
    event.preventDefault()
    event.stopPropagation()
    void stepZoom(-1)
  } else if (event.key === '0') {
    event.preventDefault()
    event.stopPropagation()
    setZoom(1)
  }
}

let unsubscribeBiblio: (() => void) | undefined
let unsubscribeClosing: (() => void) | undefined

onMounted(() => {
  void restoreUiState()
  watchWorking(() =>
    layoutProject.value && groupOf(projects.value, layoutProject.value.id)
      ? shellTabIds(layoutProject.value.id)
      : []
  )
  void loadAccounts()
  startUsagePolling()
  startContextFeed()
  startColdTabs()
  startDepsFeed()
  window.addEventListener('keydown', onKeydown, { capture: true })
  unsubscribeBiblio = window.api.biblio.onChanged(onBiblioChanged)
  unsubscribeClosing = window.api.windowControls.onClosing(() => (closing.value = true))
})
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown, { capture: true })
  unsubscribeBiblio?.()
  unsubscribeClosing?.()
})
</script>

<template>
  <div class="shell">
    <HeaderBar
      :project-hue="activeProject && projectHue(activeProject)"
      @open-settings="settingsOpen = true"
      @open-guide="guideOpen = true"
    >
      <template #title>
        <img class="brand-mark" :src="brandMark" alt="" width="18" height="18" />
        <span class="wordmark">lemongrass</span>
        <span class="switcher-zone">
          <ProjectSwitcher
            :projects="projects"
            :active-project-id="activeProjectId"
            :leave="leave"
            @select="selectProject"
            @add="addProject"
            @deleted="onProjectDeleted"
            @link="openLink"
          />
        </span>
      </template>
      <template #center>
        <SearchEverywhere :project="activeRef" :biblio-tree="biblioTree" />
      </template>
    </HeaderBar>

    <div class="body-row">
      <ProjectSidebar
        :project="activeRef"
        :layout="layoutRef"
        :tree="biblioTree"
        @refresh-biblio="refreshBiblio"
      />

      <div v-if="layoutRef && loadedProjects[layoutRef.id]" class="main">
        <WorkspaceView :project="layoutRef" :picked="activeRef" />
      </div>

      <div v-else-if="!activeProject" class="main">
        <ProjectSelector
          :projects="projects"
          @select="selectProject"
          @add="addProject"
          @deleted="onProjectDeleted"
        />
      </div>
    </div>

    <SettingsModal
      v-if="settingsOpen"
      :projects="projects"
      :active-project-id="activeProjectId"
      :initial-section="settingsSection"
      @close="((settingsOpen = false), (settingsSection = undefined))"
    />
    <GuideModal v-if="guideOpen" @close="guideOpen = false" />
    <WorkgroupApprovalModal />
    <AskModal />
    <WorkgroupJoinModal />
    <ZoomIndicator />
    <SetupLayer />
    <LinkDialog
      v-if="linking"
      :anchor="linking.anchor"
      :sibling="linking.sibling"
      @close="linking = null"
      @linked="onLinked"
    />
    <ProjectTrustModal
      v-if="trustPrompt"
      :project="trustPrompt"
      :busy="trustBusy"
      @answer="answerTrust"
      @close="trustPrompt = null"
    />

    <div v-if="closing" class="closing-overlay">
      <div class="closing-card">
        <span class="closing-spinner"></span>
        <div class="closing-text">
          <p class="closing-title">Closing agent sessions</p>
          <p class="closing-detail">
            Saving each Codex session so it can resume on the next launch.
          </p>
        </div>
      </div>
    </div>
    <AppTooltipHost />
  </div>
</template>

<style scoped>
.closing-overlay {
  position: fixed;
  inset: 0;
  z-index: 1000;
  display: flex;
  align-items: center;
  justify-content: center;
  background: color-mix(in srgb, var(--color-surface-0) 80%, transparent);
}

.closing-card {
  display: flex;
  align-items: center;
  gap: var(--space-4);
  padding: var(--space-5) var(--space-6);
  background: var(--color-surface-2);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
}

.closing-spinner {
  width: 16px;
  height: 16px;
  border: 2px solid var(--color-border-default);
  border-top-color: var(--color-amber);
  border-radius: 50%;
  animation: closing-spin 0.8s linear infinite;
}

.closing-title {
  color: var(--color-fg-primary);
  font-family: var(--font-body);
  font-size: var(--text-sm);
  font-weight: var(--weight-medium);
}

.closing-detail {
  margin-top: var(--space-1);
  color: var(--color-fg-secondary);
  font-family: var(--font-body);
  font-size: var(--text-xs);
}

@keyframes closing-spin {
  to {
    transform: rotate(360deg);
  }
}

.shell {
  height: 100%;
  display: flex;
  flex-direction: column;
  background: var(--color-surface-0);
}

.brand-mark {
  display: block;
  width: 18px;
  height: 18px;
  flex-shrink: 0;
  margin-right: var(--space-2);
}

.wordmark {
  font-family: var(--font-display);
  font-size: var(--text-md);
  font-weight: var(--weight-bold);
  color: var(--color-fg-primary);
  letter-spacing: var(--tracking-snug);
}

.switcher-zone {
  margin-left: var(--space-3);
  -webkit-app-region: no-drag;
}

.body-row {
  flex: 1;
  min-height: 0;
  display: flex;
}

.main {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  gap: var(--space-2);
}
</style>

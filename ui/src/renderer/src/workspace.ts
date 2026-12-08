// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { nextTick, reactive, watch } from 'vue'
import * as tree from './layoutTree'
import { revealLine } from './lineReveal'
import { biblioImageUrl, renderReaderMarkdown } from './readerMarkdown'
import type { DropZone, EdgeZone } from './layoutTree'
import {
  disposeShell,
  focusShell,
  onShellAccountChange,
  onShellExit,
  setShellArgs,
  setShellResume
} from './shellRegistry'
import { accountIsDeleted, preferredAccount, setPreferredAccount } from './accounts'
import { setShellPlaceAccess } from './shellMarks'
import { depsStore } from './deps'
import { agentMissing } from './depsView'
import { defaultGroupColor, groupColorVar, isGroupColor, type GroupColor } from './groupColors'
import { isWorkgroupMember, tabGroup, workgroupStateOf } from './workgroups'
import {
  noteThinkerGone,
  noteThinkerStarted,
  startThinkers,
  takeHeldArgs,
  type ThinkerToStart
} from './thinkerHold'
import { stopFiles } from './components/ssh/files/filesStore'
import { forgetServerEditor } from './components/ssh/editor/remoteFiles'
import { isTabKind } from './tabKindNames'
import {
  canOpenBiblioMedia,
  isMediaPath,
  mediaDirOf,
  newestGalleryTab,
  nextGallerySeq,
  retargetGalleryTab,
  type GalleryRoot
} from './galleryRouting'
import { onTabState } from './tabStates'
import { refreshTaskOwners, taskOfDocPath, taskOfTab } from './taskOwners'
import { STALE_AFTER_MS, reorganizedTabs, staleTabs } from './paneOrder'
import { contextStore } from './usage'
import {
  preferredShellAgentId,
  resumeArgs,
  setPreferredShellAgentId,
  shellAgentByCommand,
  shellAgentById,
  type ShellAgent
} from './shellAgents'
import type {
  WorkgroupSpawnMember,
  WorkgroupSpawnRequest,
  WorkgroupSpawnResult,
  TabRecency,
  WorkspaceLayoutState,
  WorkspaceTab
} from '../../preload/types'

export interface ProjectRef {
  id: string
  path: string
}

// Only markdown is rendered or edited; other scratchpad files open in a read-only viewer chosen by kind.
export type DocKind = 'markdown' | 'text' | 'image' | 'video' | 'binary' | 'tooLarge'

export interface DocEntry {
  kind: DocKind
  editable: boolean
  // Raw markdown for editable docs, raw text for a text file.
  content: string
  html: string
  // An image's or video's mtime, appended to its URL so a rewritten file is not served from cache.
  mediaVersion: number
  status: 'loading' | 'ready' | 'missing'
  // Last content known to match disk, for editable docs -- lets flushDoc
  // tell an external write (another pane, a model) apart from its own echo.
  baseline: string
}

interface Workspace {
  layout: WorkspaceLayoutState
}

// Open documents per project, apart from layouts: a linked sibling's documents sit in the anchor's layout.
interface Contents {
  docs: Record<string, DocEntry>
  // Project files open in 'file' tabs, by project-relative path. Kept apart from docs, whose paths
  // are relative to biblio/, so the same relative path in both never shares an entry.
  files: Record<string, DocEntry>
}

type DocTab = Extract<WorkspaceTab, { kind: 'doc' }>
type FileTab = Extract<WorkspaceTab, { kind: 'file' }>
type GalleryTab = Extract<WorkspaceTab, { kind: 'gallery' }>
type DiffTab = Extract<WorkspaceTab, { kind: 'diff' }>
type ConflictTab = Extract<WorkspaceTab, { kind: 'conflict' }>
type HistoryTab = Extract<WorkspaceTab, { kind: 'history' }>
type VaultTab = Extract<WorkspaceTab, { kind: 'connector' }>
type ShellTab = Extract<WorkspaceTab, { kind: 'shell' }>
type WorkgroupTab = Extract<WorkspaceTab, { kind: 'workgroup' }>
type WebTab = Extract<WorkspaceTab, { kind: 'web' }>
type DeviceTab = Extract<WorkspaceTab, { kind: 'device' }>
type ResterClientTab = Extract<WorkspaceTab, { kind: 'resterClient' }>
type BehaviorTab = Extract<WorkspaceTab, { kind: 'behavior' }>
type SSHServerTab = Extract<WorkspaceTab, { kind: 'sshServer' }>

const AUTOSAVE_MS = 600
const LAYOUT_SAVE_MS = 400

export type ShellPlacement =
  | { kind: 'tab'; project: ProjectRef; paneId?: string }
  | { kind: 'split'; project: ProjectRef; paneId: string; zone: EdgeZone }
  | { kind: 'openDoc'; project: ProjectRef; paneId: string; tabId: string }

export const shellPicker = reactive<{
  open: boolean
  placement: ShellPlacement | null
  selectedId: string
  account: string | undefined
  // The folder a Shell tab starts in, picked from the sibling group; agents always launch at the anchor.
  startPath: string | undefined
}>({
  open: false,
  placement: null,
  selectedId: preferredShellAgentId(),
  account: undefined,
  startPath: undefined
})

const workspaces = reactive<Record<string, Workspace>>({})
const contents = reactive<Record<string, Contents>>({})
// Layout projects only: a linked sibling never loads a layout of its own.
const projectRefs = new Map<string, ProjectRef>()
const initPromises = new Map<string, Promise<void>>()
const docSaveTimers = new Map<string, ReturnType<typeof setTimeout>>()
const layoutSaveTimers = new Map<string, ReturnType<typeof setTimeout>>()
// Every registered project, for resolving a tab's projectId to its folder.
const knownProjects = new Map<string, ProjectRef>()
// A linked sibling's id to its anchor's. The group works in the anchor's layout, so every layout operation asked
// of a sibling lands there, while documents and tab-owned state stay with the project they belong to.
const layoutAliases = reactive<Record<string, string>>({})

export interface GroupedProject {
  id: string
  path: string
  anchor?: string
}

export function setProjectGroups(projects: GroupedProject[]): void {
  knownProjects.clear()
  for (const p of projects) knownProjects.set(p.id, { id: p.id, path: p.path })
  for (const id of Object.keys(layoutAliases)) delete layoutAliases[id]
  for (const p of projects) {
    if (p.anchor && p.anchor !== p.id && knownProjects.has(p.anchor)) layoutAliases[p.id] = p.anchor
  }
}

// The project whose layout a project works in: its anchor while linked, else itself.
export function layoutIdOf(projectId: string): string {
  return layoutAliases[projectId] ?? projectId
}

function layoutRefOf(project: ProjectRef): ProjectRef {
  const id = layoutIdOf(project.id)
  return projectRefs.get(id) ?? knownProjects.get(id) ?? project
}

export function workspaceOf(projectId: string): Workspace | undefined {
  return workspaces[layoutIdOf(projectId)]
}

export function documentsOf(projectId: string): Contents | undefined {
  return contents[projectId]
}

function contentOf(projectId: string): Contents {
  if (!contents[projectId]) contents[projectId] = { docs: {}, files: {} }
  return contents[projectId]
}

// The project a tab in a layout belongs to.
export function tabProjectId(layoutId: string, tab: WorkspaceTab): string {
  return ('projectId' in tab && tab.projectId) || layoutId
}

// The project a tab's content and tab-owned state belong to, from any project working in the tab's layout.
export function tabProjectRef(project: ProjectRef, tab: WorkspaceTab): ProjectRef {
  const layout = layoutRefOf(project)
  const id = tabProjectId(layout.id, tab)
  return id === layout.id ? layout : (knownProjects.get(id) ?? layout)
}

function belongs(project: ProjectRef, tab: WorkspaceTab): boolean {
  return tabProjectId(layoutIdOf(project.id), tab) === project.id
}

// A tab opened from a sibling's panes names the sibling, since it sits in the anchor's layout.
function ownedBy<T extends WorkspaceTab>(project: ProjectRef, tab: T): T {
  return layoutIdOf(project.id) === project.id ? tab : { ...tab, projectId: project.id }
}

export function isMarkdownPath(path: string): boolean {
  return path.endsWith('.md')
}

export function isEditablePath(path: string): boolean {
  return (
    isMarkdownPath(path) &&
    path.startsWith('scratchpad/') &&
    !path.startsWith('scratchpad/archive/')
  )
}

export function projectRelativePath(path: string): string {
  return `biblio/${path}`
}

function newDocTab(path: string): DocTab {
  return { id: crypto.randomUUID(), kind: 'doc', path }
}

function newFileTab(path: string): FileTab {
  return { id: crypto.randomUUID(), kind: 'file', path }
}

function newGalleryTab(root: GalleryRoot, path: string, createdSeq: number): GalleryTab {
  return {
    id: crypto.randomUUID(),
    kind: 'gallery',
    root,
    dir: mediaDirOf(path),
    path,
    createdSeq
  }
}

// Signals GalleryView to take keyboard focus when opened or activated, matching shell tab focus.
export const galleryFocus = reactive({ tabId: '', seq: 0 })

function requestGalleryFocus(tabId: string): void {
  galleryFocus.tabId = tabId
  galleryFocus.seq += 1
}

// A document tab reads a file or folder of media and can be split, duplicated, copied or read in a shell.
export function isDocumentTab(tab: WorkspaceTab): tab is DocTab | FileTab | GalleryTab {
  return tab.kind === 'doc' || tab.kind === 'file' || tab.kind === 'gallery'
}

// The project-relative path a document tab shows, for Copy path and Read in a new shell.
export function documentPath(tab: WorkspaceTab): string | null {
  if (tab.kind === 'doc') return projectRelativePath(tab.path)
  if (tab.kind === 'file') return tab.path
  if (tab.kind === 'gallery')
    return tab.root === 'biblio' ? projectRelativePath(tab.path) : tab.path
  return null
}

function newDiffTab(path: string): DiffTab {
  return { id: crypto.randomUUID(), kind: 'diff', path }
}

function newConflictTab(path: string): ConflictTab {
  return { id: crypto.randomUUID(), kind: 'conflict', path }
}

function newHistoryTab(): HistoryTab {
  return { id: crypto.randomUUID(), kind: 'history' }
}

// The persisted tab kind stays 'connector' so saved layouts keep loading.
function newVaultTab(): VaultTab {
  return { id: crypto.randomUUID(), kind: 'connector' }
}

function newDeviceTab(): DeviceTab {
  return { id: crypto.randomUUID(), kind: 'device' }
}

function newResterClientTab(): ResterClientTab {
  return { id: crypto.randomUUID(), kind: 'resterClient' }
}

function newBehaviorTab(): BehaviorTab {
  return { id: crypto.randomUUID(), kind: 'behavior' }
}

function newSSHServerTab(alias: string): SSHServerTab {
  return { id: crypto.randomUUID(), kind: 'sshServer', alias }
}

function newWorkgroupTab(groupId: number): WorkgroupTab {
  return { id: crypto.randomUUID(), kind: 'workgroup', groupId }
}

function newWebTab(shellTabId: string): WebTab {
  return { id: crypto.randomUUID(), kind: 'web', shellTabId }
}

function tabsOf(projectId: string): WorkspaceTab[] {
  return tree.allLeaves(workspaces[layoutIdOf(projectId)].layout.root).flatMap((leaf) => leaf.tabs)
}

function newShellTab(
  project: ProjectRef,
  agent: ShellAgent,
  account?: string,
  startPath?: string
): ShellTab {
  const count = tabsOf(project.id).filter(
    (tab) => tab.kind === 'shell' && tab.command === agent.command
  ).length
  return {
    id: crypto.randomUUID(),
    kind: 'shell',
    label: `${agent.label} ${count + 1}`,
    command: agent.command,
    // Every new agent tab of a group launches at the anchor, so the group shares one prompt cache entry. A Shell tab
    // holds no agent session, so it may start in any member.
    cwd: (agent.id === 'shell' && startPath) || layoutRefOf(project).path,
    ...(account ? { account } : {})
  }
}

function focusShellAfterMount(tabId: string): void {
  void nextTick(() => focusShell(tabId))
}

export function openShellPicker(placement: ShellPlacement): void {
  shellPicker.placement = placement
  shellPicker.selectedId = preferredShellAgentId()
  shellPicker.account = preferredAccount()
  // WorkspaceView sets the picked project, since a placement names the group's layout project.
  shellPicker.startPath = undefined
  shellPicker.open = true
}

export function cancelShellPicker(): void {
  shellPicker.open = false
  shellPicker.placement = null
}

export function confirmShellPicker(agentId?: string): void {
  const placement = shellPicker.placement
  if (!placement) return
  const agent = shellAgentById(agentId ?? shellPicker.selectedId)
  // The check found this agent's CLI missing, so a tab would only fail; the picker says where to install it.
  if (agentMissing(depsStore.state?.report, agent.command)) return
  setPreferredShellAgentId(agent.id)
  const account = agent.id === 'claude' ? shellPicker.account : undefined
  if (agent.id === 'claude') setPreferredAccount(account)
  const startPath = agent.id === 'shell' ? shellPicker.startPath : undefined
  shellPicker.open = false
  shellPicker.placement = null
  shellPicker.selectedId = agent.id

  if (placement.kind === 'tab') {
    addShellWithAgent(placement.project, agent, placement.paneId, account, startPath)
    return
  }
  if (placement.kind === 'split') {
    addShellInNewPaneWithAgent(
      placement.project,
      placement.paneId,
      placement.zone,
      agent,
      account,
      startPath
    )
    return
  }
  openInNewShellWithAgent(
    placement.project,
    placement.paneId,
    placement.tabId,
    agent,
    account,
    startPath
  )
}

// Every open tab that belongs to a project, in whichever layout it sits.
function tabsOwnedBy(projectId: string): WorkspaceTab[] {
  return Object.entries(workspaces).flatMap(([layoutId, workspace]) =>
    tree
      .allLeaves(workspace.layout.root)
      .flatMap((leaf) => leaf.tabs)
      .filter((tab) => tabProjectId(layoutId, tab) === projectId)
  )
}

function openPaths(projectId: string): string[] {
  const paths = tabsOwnedBy(projectId).flatMap((tab) => (tab.kind === 'doc' ? [tab.path] : []))
  return [...new Set(paths)]
}

function openFilePaths(projectId: string): string[] {
  const paths = tabsOwnedBy(projectId).flatMap((tab) => (tab.kind === 'file' ? [tab.path] : []))
  return [...new Set(paths)]
}

export function isTabOpen(projectId: string, tabId: string): boolean {
  return workspaces[layoutIdOf(projectId)]
    ? tabsOf(projectId).some((tab) => tab.id === tabId)
    : false
}

// The open shell tab with this id in any loaded project, for asks and events that name a tab only by its id.
export function shellTabById(tabId: string): { project: ProjectRef; tab: ShellTab } | null {
  for (const [projectId, workspace] of Object.entries(workspaces)) {
    const project = projectRefs.get(projectId)
    if (!project) continue
    for (const leaf of tree.allLeaves(workspace.layout.root)) {
      const tab = leaf.tabs.find((t) => t.id === tabId)
      if (tab?.kind === 'shell') return { project, tab }
    }
  }
  return null
}

// Opens or focuses a shell tab's Watch tab from main, which knows the shell only by its tab id.
export function watchShellBrowser(shellTabId: string): void {
  const found = shellTabById(shellTabId)
  if (!found) return
  const root = workspaces[layoutIdOf(found.project.id)]?.layout.root ?? null
  const leaf = tree.findLeafByTab(root, shellTabId)
  if (leaf) openWeb(found.project, leaf.id, shellTabId)
}

export function focusTab(project: ProjectRef, tabId: string): void {
  const root = workspaces[layoutIdOf(project.id)]?.layout.root ?? null
  const leaf = tree.findLeafByTab(root, tabId)
  if (root && leaf) commit(project, tree.setActiveTab(root, leaf.id, tabId), leaf.id)
}

export function groupColorOf(projectId: string, groupId: number): GroupColor {
  const chosen = workspaces[layoutIdOf(projectId)]?.layout.groupColors?.[String(groupId)]
  return isGroupColor(chosen) ? chosen : defaultGroupColor(groupId)
}

export function setGroupColor(projectId: string, groupId: number, color: GroupColor): void {
  const layout = workspaces[layoutIdOf(projectId)]?.layout
  if (!layout) return
  layout.groupColors = { ...layout.groupColors, [String(groupId)]: color }
}

export interface TabBand {
  color: string
  leader: boolean
  groupName: string
}

export function tabBand(projectId: string, tab: WorkspaceTab): TabBand | null {
  const group = tabGroup(projectId, tab)
  if (!group) return null
  return {
    color: groupColorVar(groupColorOf(projectId, group.id)),
    leader: group.leader,
    groupName: workgroupStateOf(projectId).names[group.id] ?? 'Workgroup'
  }
}

export function focusedWorkgroupId(projectId: string): number | null {
  const layout = workspaces[layoutIdOf(projectId)]?.layout
  if (!layout) return null
  const leaf = tree.findLeaf(layout.root, layout.focusedPaneId)
  const tab = leaf?.tabs.find((t) => t.id === leaf.activeTabId)
  return tab?.kind === 'workgroup' ? tab.groupId : null
}

export function shellTabIds(projectId: string): string[] {
  return workspaces[layoutIdOf(projectId)]
    ? tabsOf(projectId).flatMap((t) => (t.kind === 'shell' ? [t.id] : []))
    : []
}

export function liveShellCount(projectId: string): number {
  return workspaces[layoutIdOf(projectId)]
    ? tabsOf(projectId).filter((t) => t.kind === 'shell').length
    : 0
}

export function docTabCount(projectId: string): number {
  return workspaces[layoutIdOf(projectId)] ? tabsOf(projectId).filter(isDocumentTab).length : 0
}

async function loadDoc(project: ProjectRef, path: string, force = false): Promise<void> {
  const docs = contentOf(project.id).docs
  const existing = docs[path]
  if (existing?.status === 'ready' && !force) return
  if (existing?.status === 'ready' && existing.editable) {
    const raw = await window.api.biblio.read(project.path, path)
    if (raw === null) markMissing(project, path)
    else if (raw !== existing.baseline && !docSaveTimers.has(`${project.id}:${path}`)) {
      existing.content = raw
      existing.baseline = raw
    }
    return
  }

  const editable = isEditablePath(path)
  if (!existing) {
    docs[path] = {
      kind: 'markdown',
      editable,
      content: '',
      html: '',
      mediaVersion: 0,
      status: 'loading',
      baseline: ''
    }
  }
  if (!isMarkdownPath(path)) {
    await loadFile(project, path)
    return
  }
  const raw = await window.api.biblio.read(project.path, path)
  const entry = contents[project.id]?.docs[path]
  if (!entry) return
  if (raw === null) {
    entry.status = 'missing'
    return
  }
  if (editable) {
    entry.content = raw
    entry.baseline = raw
  } else entry.html = renderReaderMarkdown(raw, path, biblioImageUrl(project.path))
  entry.status = 'ready'
}

async function loadFile(project: ProjectRef, path: string): Promise<void> {
  const result = await window.api.biblio.readFile(project.path, path)
  const entry = contents[project.id]?.docs[path]
  if (!entry) return
  if (result === null) {
    entry.status = 'missing'
    return
  }
  entry.kind = result.kind
  entry.content = result.kind === 'text' ? result.text : ''
  entry.mediaVersion = result.kind === 'image' || result.kind === 'video' ? result.modifiedMs : 0
  entry.status = 'ready'
}

function markMissing(project: ProjectRef, path: string): void {
  const key = `${project.id}:${path}`
  clearTimeout(docSaveTimers.get(key))
  docSaveTimers.delete(key)
  const doc = contents[project.id]?.docs[path]
  if (doc) doc.status = 'missing'
}

async function flushDoc(project: ProjectRef, path: string): Promise<void> {
  const key = `${project.id}:${path}`
  const timer = docSaveTimers.get(key)
  if (!timer) return
  clearTimeout(timer)
  docSaveTimers.delete(key)
  const doc = contents[project.id]?.docs[path]
  if (!doc || doc.status !== 'ready') return

  // The file may have changed on disk since we last synced it -- another
  // pane or a model writing to the same scratchpad file. Saving our buffer
  // in that case would silently discard that write, so disk wins instead.
  const onDisk = await window.api.biblio.read(project.path, path)
  const current = contents[project.id]?.docs[path]
  if (!current) return
  if (onDisk === null) {
    markMissing(project, path)
    return
  }
  if (onDisk !== current.baseline) {
    current.content = onDisk
    current.baseline = onDisk
    return
  }

  if (current.content === current.baseline) return
  const ok = await window.api.biblio.write(project.path, path, current.content)
  if (ok) current.baseline = current.content
}

export function editDoc(project: ProjectRef, path: string, value: string): void {
  const doc = contents[project.id]?.docs[path]
  if (!doc || doc.content === value) return
  doc.content = value
  const key = `${project.id}:${path}`
  clearTimeout(docSaveTimers.get(key))
  docSaveTimers.set(
    key,
    setTimeout(() => flushDoc(project, path), AUTOSAVE_MS)
  )
}

function scheduleLayoutSave(projectId: string): void {
  clearTimeout(layoutSaveTimers.get(projectId))
  // A sibling's own layout stays as it was saved at link while the group works in the anchor's.
  if (layoutAliases[projectId] || !workspaces[projectId]) return
  layoutSaveTimers.set(
    projectId,
    setTimeout(() => {
      const layout = workspaces[projectId]?.layout
      if (!layout) return
      window.api.workspaceLayouts.save(
        projectId,
        layout.root || Object.keys(layout.groupColors ?? {}).length
          ? JSON.parse(JSON.stringify(layout))
          : null
      )
    }, LAYOUT_SAVE_MS)
  )
}

// Drops documents no tab in any layout shows, so a sibling's documents survive as long as the anchor's layout
// shows them.
function pruneDocs(): void {
  for (const [projectId, content] of Object.entries(contents)) {
    const project = knownProjects.get(projectId) ?? projectRefs.get(projectId)
    const used = new Set(openPaths(projectId))
    for (const path of Object.keys(content.docs)) {
      if (used.has(path)) continue
      if (project) flushDoc(project, path)
      delete content.docs[path]
    }
    const usedFiles = new Set(openFilePaths(projectId))
    for (const path of Object.keys(content.files)) {
      if (!usedFiles.has(path)) delete content.files[path]
    }
  }
}

function recencyOf(projectId: string): Record<string, TabRecency> {
  const layout = workspaces[layoutIdOf(projectId)].layout
  if (!layout.recency) layout.recency = {}
  return layout.recency
}

// A pane's active tab is on screen, so it is stamped seen both when it is shown and when it is
// replaced, and entries of closed tabs are dropped.
function stampSeen(
  projectId: string,
  before: tree.LayoutNode<WorkspaceTab> | null,
  after: tree.LayoutNode<WorkspaceTab> | null
): void {
  const recency = recencyOf(projectId)
  const now = Date.now()
  for (const leaf of [...tree.allLeaves(before), ...tree.allLeaves(after)]) {
    if (leaf.activeTabId) recency[leaf.activeTabId] = { ...recency[leaf.activeTabId], seenAt: now }
  }
  const open = new Set(tree.allLeaves(after).flatMap((leaf) => leaf.tabs.map((tab) => tab.id)))
  for (const tabId of Object.keys(recency)) if (!open.has(tabId)) delete recency[tabId]
}

function commit(
  project: ProjectRef,
  root: tree.LayoutNode<WorkspaceTab> | null,
  focusPaneId?: string | null
): void {
  const layout = workspaces[layoutIdOf(project.id)].layout
  stampSeen(layoutIdOf(project.id), layout.root, root)
  layout.root = root
  if (focusPaneId !== undefined) layout.focusedPaneId = focusPaneId
  const leaves = tree.allLeaves(root)
  if (!leaves.some((leaf) => leaf.id === layout.focusedPaneId)) {
    layout.focusedPaneId = leaves[0]?.id ?? null
  }
  pruneDocs()
}

async function refreshDocs(project: ProjectRef): Promise<void> {
  const paths = new Set([...openPaths(project.id), ...Object.keys(contentOf(project.id).docs)])
  await Promise.all([...paths].map((path) => loadDoc(project, path, true)))
}

// A shell kept from a linked sibling keeps its session in the sibling's store, where it registered at launch.
async function restoreShellSessions(
  project: ProjectRef,
  root: tree.LayoutNode<WorkspaceTab> | null
): Promise<void> {
  const shellTabs = tree
    .allLeaves(root)
    .flatMap((leaf) => leaf.tabs)
    .filter((tab): tab is ShellTab => tab.kind === 'shell')
  const paths = [...new Set(shellTabs.map((tab) => tabProjectRef(project, tab).path))]
  const sessionsByPath = new Map(
    await Promise.all(
      paths.map(async (path) => [path, await window.api.tabSessions.list(path)] as const)
    )
  )
  for (const tab of shellTabs) {
    const sessionId = sessionsByPath.get(tabProjectRef(project, tab).path)?.[tab.id]
    const args = sessionId ? resumeArgs(tab.command, sessionId) : null
    if (args) setShellResume(tab.id, args)
    const held = takeHeldArgs(tab.id)
    if (!args && held) setShellArgs(tab.id, held)
  }
}

// A saved layout can hold a tab of a kind this build no longer has, which no pane could render.
function withKnownKinds(
  root: tree.LayoutNode<WorkspaceTab> | null
): tree.LayoutNode<WorkspaceTab> | null {
  let next = root
  for (const leaf of tree.allLeaves(root)) {
    for (const tab of leaf.tabs) {
      if (!isTabKind(tab.kind)) next = next && tree.closeTab(next, leaf.id, tab.id)
    }
  }
  return next
}

const layoutWatchers = new Map<string, () => void>()

// Loads a layout project's saved layout. A tab kept from a linked sibling registered in the sibling's store, so
// that store is cleared too; a sibling never loads a layout of its own while linked, so nothing else clears it.
async function init(project: ProjectRef): Promise<void> {
  subscribeFileChanges()
  const saved = await window.api.workspaceLayouts.load(project.id)
  const savedRoot = withKnownKinds(saved?.root ?? null)
  const storePaths = new Set([project.path])
  for (const tab of tree.allLeaves(savedRoot).flatMap((leaf) => leaf.tabs)) {
    if (tab.kind === 'shell') storePaths.add(tabProjectRef(project, tab).path)
  }
  await Promise.all([...storePaths].map((path) => window.api.tabSessions.clear(path)))
  await restoreShellSessions(project, savedRoot)
  adoptLayout(project, {
    root: savedRoot,
    focusedPaneId: saved?.focusedPaneId ?? null,
    groupColors: saved?.groupColors ?? {},
    recency: saved?.recency ?? {}
  })
  void refreshTaskOwners(project.path)
  await loadOpenDocuments(project)
}

function adoptLayout(project: ProjectRef, layout: WorkspaceLayoutState): void {
  workspaces[project.id] = { layout }
  const leaves = tree.allLeaves(layout.root)
  const adopted = workspaces[project.id].layout
  if (!leaves.some((leaf) => leaf.id === adopted.focusedPaneId)) {
    adopted.focusedPaneId = leaves[0]?.id ?? null
  }
  // Tabs saved before recency was recorded start their clock now rather than counting as stale.
  const recency = recencyOf(project.id)
  const loadedAt = Date.now()
  const allTabs = tree.allLeaves(adopted.root).flatMap((leaf) => leaf.tabs)
  let nextSeq = nextGallerySeq(allTabs)
  for (const tab of allTabs) {
    recency[tab.id] ??= { seenAt: loadedAt }
    if (tab.kind === 'gallery' && typeof tab.createdSeq !== 'number') {
      tab.createdSeq = nextSeq++
    }
  }
  layoutWatchers.get(project.id)?.()
  layoutWatchers.set(
    project.id,
    watch(
      () => workspaces[project.id]?.layout,
      () => scheduleLayoutSave(project.id),
      { deep: true }
    )
  )
}

async function loadOpenDocuments(project: ProjectRef): Promise<void> {
  const tabs = tree.allLeaves(workspaces[project.id]?.layout.root ?? null).flatMap((l) => l.tabs)
  await Promise.all(
    tabs.map((tab) => {
      const owner = tabProjectRef(project, tab)
      if (tab.kind === 'doc') return loadDoc(owner, tab.path)
      if (tab.kind === 'file') return loadProjectFile(owner, tab.path)
      return Promise.resolve()
    })
  )
}

// First call loads the saved layout; later calls only refresh documents. A linked sibling loads its anchor's
// layout instead of its own.
export function ensureLoaded(project: ProjectRef): Promise<void> {
  const layoutId = layoutIdOf(project.id)
  if (layoutId !== project.id) {
    const anchor = projectRefs.get(layoutId) ?? knownProjects.get(layoutId)
    if (anchor) return ensureLoaded(anchor).then(() => refreshDocs(project))
  }
  projectRefs.set(project.id, project)
  const existing = initPromises.get(project.id)
  if (existing) return existing.then(() => refreshDocs(project))
  const loading = init(project)
  initPromises.set(project.id, loading)
  return loading
}

export function refreshReadOnlyDocs(project: ProjectRef): Promise<void> {
  if (contents[project.id]) return refreshDocs(project)
  const initialized = initPromises.get(project.id)
  return initialized ? initialized.then(() => refreshDocs(project)) : Promise.resolve()
}

export function activePath(projectId: string): string | null {
  const layout = workspaces[layoutIdOf(projectId)]?.layout
  if (!layout) return null
  const leaf = tree.findLeaf(layout.root, layout.focusedPaneId)
  const tab = leaf?.tabs.find((t) => t.id === leaf.activeTabId)
  const matches = tab?.kind === 'doc' || (tab?.kind === 'gallery' && tab.root === 'biblio')
  return matches && tabProjectId(layoutIdOf(projectId), tab) === projectId ? tab.path : null
}

// Focuses the tab that shows a path, in the focused pane first and otherwise wherever it is, or
// adds one to the focused pane. A tree click never creates a duplicate. `split` always adds a new
// tab in a pane split off the right of the focused one. Returns the tab shown.
function openPathTab(
  project: ProjectRef,
  shows: (tab: WorkspaceTab) => boolean,
  create: () => WorkspaceTab,
  load: () => void,
  split = false
): string {
  const layout = workspaces[layoutIdOf(project.id)].layout
  const showsHere = (tab: WorkspaceTab): boolean => belongs(project, tab) && shows(tab)
  const createHere = (): WorkspaceTab => ownedBy(project, create())
  const root = layout.root
  if (!root) {
    const leaf = tree.createLeaf<WorkspaceTab>([createHere()])
    commit(project, leaf, leaf.id)
    load()
    return leaf.tabs[0].id
  }
  const leaves = tree.allLeaves(root)
  const focused = leaves.find((leaf) => leaf.id === layout.focusedPaneId) ?? leaves[0]
  if (split) {
    const tab = createHere()
    const next = tree.splitWithTab(root, focused.id, 'right', tab)
    commit(project, next, tree.findLeafByTab(next, tab.id)?.id)
    load()
    return tab.id
  }
  const hasPath = (leaf: (typeof leaves)[number]): boolean => leaf.tabs.some(showsHere)
  const holder = hasPath(focused) ? focused : leaves.find(hasPath)
  if (holder) {
    const tab = holder.tabs.find(showsHere)!
    commit(project, tree.setActiveTab(root, holder.id, tab.id), holder.id)
    return tab.id
  }
  const tab = createHere()
  commit(project, tree.addTab(root, focused.id, tab), focused.id)
  load()
  return tab.id
}

// Retargets the newest open gallery tab to a file's directory, or opens one in the focused pane.
// Earlier gallery tabs stay untouched as references when the user has duplicated the gallery.
export function openGallery(
  project: ProjectRef,
  mediaRoot: GalleryRoot,
  path: string,
  split = false
): void {
  const layoutId = layoutIdOf(project.id)
  const layout = workspaces[layoutId].layout
  const root = layout.root
  if (!root) {
    const tab = ownedBy(project, newGalleryTab(mediaRoot, path, 1))
    const leaf = tree.createLeaf<WorkspaceTab>([tab])
    commit(project, leaf, leaf.id)
    requestGalleryFocus(tab.id)
    return
  }
  const leaves = tree.allLeaves(root)
  const allTabs = leaves.flatMap((leaf) => leaf.tabs)
  const focused = leaves.find((leaf) => leaf.id === layout.focusedPaneId) ?? leaves[0]
  if (split) {
    const tab = ownedBy(project, newGalleryTab(mediaRoot, path, nextGallerySeq(allTabs)))
    const next = tree.splitWithTab(root, focused.id, 'right', tab)
    commit(project, next, tree.findLeafByTab(next, tab.id)?.id)
    requestGalleryFocus(tab.id)
    return
  }
  const target = newestGalleryTab(allTabs)
  if (target) {
    target.root = mediaRoot
    target.dir = mediaDirOf(path)
    target.path = path
    if (layoutId === project.id) delete target.projectId
    else target.projectId = project.id
    const holder = tree.findLeafByTab(root, target.id)
    if (holder) {
      commit(project, tree.setActiveTab(root, holder.id, target.id), holder.id)
      requestGalleryFocus(target.id)
      return
    }
  }
  const tab = ownedBy(project, newGalleryTab(mediaRoot, path, nextGallerySeq(allTabs)))
  commit(project, tree.addTab(root, focused.id, tab), focused.id)
  requestGalleryFocus(tab.id)
}

export function setGalleryPath(project: ProjectRef, tabId: string, path: string): void {
  const root = workspaces[layoutIdOf(project.id)]?.layout.root ?? null
  if (!root) return
  const tab = tree
    .allLeaves(root)
    .flatMap((leaf) => leaf.tabs)
    .find((t): t is GalleryTab => t.id === tabId && t.kind === 'gallery')
  if (!tab) return
  tab.path = path
  tab.dir = mediaDirOf(path)
}

export function openFile(project: ProjectRef, path: string): void {
  if (canOpenBiblioMedia(path)) {
    openGallery(project, 'biblio', path)
    return
  }
  openPathTab(
    project,
    (tab) => tab.kind === 'doc' && tab.path === path,
    () => newDocTab(path),
    () => void loadDoc(project, path)
  )
}

export function openProjectFile(project: ProjectRef, path: string): void {
  if (isMediaPath(path)) {
    openGallery(project, 'project', path)
    return
  }
  openPathTab(
    project,
    (tab) => tab.kind === 'file' && tab.path === path,
    () => newFileTab(path),
    () => void loadProjectFile(project, path)
  )
}

// Opens a Search Everywhere result: a path under biblio/ as a document tab, any other as a file
// tab, scrolled to `line` when given. A document tab renders markdown, so it has no line to go to.
export function openSearchHit(
  project: ProjectRef,
  projectPath: string,
  options: { line?: number; split?: boolean } = {}
): void {
  if (projectPath.startsWith('biblio/')) {
    const path = projectPath.slice('biblio/'.length)
    if (canOpenBiblioMedia(path)) {
      openGallery(project, 'biblio', path, options.split)
      return
    }
    openPathTab(
      project,
      (tab) => tab.kind === 'doc' && tab.path === path,
      () => newDocTab(path),
      () => void loadDoc(project, path),
      options.split
    )
    return
  }
  if (isMediaPath(projectPath)) {
    openGallery(project, 'project', projectPath, options.split)
    return
  }
  const tabId = openPathTab(
    project,
    (tab) => tab.kind === 'file' && tab.path === projectPath,
    () => newFileTab(projectPath),
    () => void loadProjectFile(project, projectPath),
    options.split
  )
  if (options.line) revealLine(tabId, options.line)
}

export function activeFilePath(projectId: string): string | null {
  const layout = workspaces[layoutIdOf(projectId)]?.layout
  if (!layout) return null
  const leaf = tree.findLeaf(layout.root, layout.focusedPaneId)
  const tab = leaf?.tabs.find((t) => t.id === leaf.activeTabId)
  const matches = tab?.kind === 'file' || (tab?.kind === 'gallery' && tab.root === 'project')
  return matches && tabProjectId(layoutIdOf(projectId), tab) === projectId ? tab.path : null
}

// Reads a project file into its entry. A loaded entry is reread only when forced, which the file
// view does on every show so a tab whose folder has no watch is still current when looked at.
export async function loadProjectFile(
  project: ProjectRef,
  path: string,
  force = false
): Promise<void> {
  const files = contentOf(project.id).files
  const existing = files[path]
  if (existing && existing.status !== 'missing' && !force) return
  if (!existing) {
    files[path] = {
      kind: 'text',
      editable: false,
      content: '',
      html: '',
      mediaVersion: 0,
      status: 'loading',
      baseline: ''
    }
  }
  const result = await window.api.projectFiles.readFile(project.path, path)
  const entry = contents[project.id]?.files[path]
  if (!entry) return
  if (result === null) {
    entry.status = 'missing'
    return
  }
  entry.kind = result.kind
  entry.content = result.kind === 'text' ? result.text : ''
  entry.mediaVersion = result.kind === 'image' || result.kind === 'video' ? result.modifiedMs : 0
  entry.status = 'ready'
}

// Points file and gallery tabs at a renamed or moved path, the path itself and anything under it.
export function retargetFileTabs(project: ProjectRef, from: string, to: string): void {
  const moved = (path: string): string | null =>
    path === from ? to : path.startsWith(`${from}/`) ? to + path.slice(from.length) : null
  for (const tab of tabsOwnedBy(project.id)) {
    if (tab.kind === 'gallery') {
      const updated = retargetGalleryTab(tab, 'project', from, to)
      if (!updated) continue
      tab.dir = updated.dir
      tab.path = updated.path
      continue
    }
    if (tab.kind !== 'file') continue
    const next = moved(tab.path)
    if (next === null) continue
    tab.path = next
    void loadProjectFile(project, next, true)
  }
  pruneDocs()
}

function isAtOrUnder(path: string, prefix: string): boolean {
  return path === prefix || path.startsWith(`${prefix}/`)
}

// Saves pending edits of open biblio docs at or under a path, so a move does not leave an
// autosave writing to the old location.
export async function flushDocsUnder(project: ProjectRef, prefix: string): Promise<void> {
  const content = contents[project.id]
  if (!content) return
  await Promise.all(
    Object.keys(content.docs)
      .filter((path) => isAtOrUnder(path, prefix))
      .map((path) => flushDoc(project, path))
  )
}

// The biblio counterpart of retargetFileTabs; paths are biblio-relative. A doc moved into or out
// of the archive reloads with the editability of its new place.
export function retargetDocTabs(project: ProjectRef, from: string, to: string): void {
  for (const tab of tabsOwnedBy(project.id)) {
    if (tab.kind === 'gallery') {
      const updated = retargetGalleryTab(tab, 'biblio', from, to)
      if (!updated) continue
      tab.dir = updated.dir
      tab.path = updated.path
      continue
    }
    if (tab.kind !== 'doc' || !isAtOrUnder(tab.path, from)) continue
    const next = to + tab.path.slice(from.length)
    tab.path = next
    void loadDoc(project, next, true)
  }
  pruneDocs()
}

let fileChangesSubscribed = false

// A watched folder changed: reread the open files in it.
function subscribeFileChanges(): void {
  if (fileChangesSubscribed) return
  fileChangesSubscribed = true
  window.api.projectFiles.onChanged((change) => {
    const project = projectRefByPath(change.projectPath)
    const content = project && contents[project.id]
    if (!content) return
    for (const path of Object.keys(content.files)) {
      const dir = path.includes('/') ? path.slice(0, path.lastIndexOf('/')) : ''
      if (dir === change.dir) void loadProjectFile(project, path, true)
    }
  })
}

export function activeDiffPath(projectId: string): string | null {
  const layout = workspaces[layoutIdOf(projectId)]?.layout
  if (!layout) return null
  const leaf = tree.findLeaf(layout.root, layout.focusedPaneId)
  const tab = leaf?.tabs.find((t) => t.id === leaf.activeTabId)
  return tab?.kind === 'diff' && tabProjectId(layoutIdOf(projectId), tab) === projectId
    ? tab.path
    : null
}

// One diff tab per project: opening another file retargets the existing tab wherever it lives.
export function openDiff(project: ProjectRef, path: string): void {
  const layout = workspaces[layoutIdOf(project.id)].layout
  const root = layout.root
  if (!root) {
    const leaf = tree.createLeaf<WorkspaceTab>([ownedBy(project, newDiffTab(path))])
    commit(project, leaf, leaf.id)
    return
  }
  const leaves = tree.allLeaves(root)
  for (const leaf of leaves) {
    const existing = leaf.tabs.find(
      (tab): tab is DiffTab => tab.kind === 'diff' && belongs(project, tab)
    )
    if (!existing) continue
    existing.path = path
    commit(project, tree.setActiveTab(root, leaf.id, existing.id), leaf.id)
    return
  }
  const focused = leaves.find((leaf) => leaf.id === layout.focusedPaneId) ?? leaves[0]
  commit(project, tree.addTab(root, focused.id, ownedBy(project, newDiffTab(path))), focused.id)
}

// A resolver view saves its draft on unmount only while a conflict tab is still open, so closing
// the tab drops it.
export function hasConflictTab(projectId: string): boolean {
  const layoutId = layoutIdOf(projectId)
  return (
    !!workspaces[layoutId] &&
    tabsOf(projectId).some(
      (tab) => tab.kind === 'conflict' && tabProjectId(layoutId, tab) === projectId
    )
  )
}

export function activeConflictPath(projectId: string): string | null {
  const layout = workspaces[layoutIdOf(projectId)]?.layout
  if (!layout) return null
  const leaf = tree.findLeaf(layout.root, layout.focusedPaneId)
  const tab = leaf?.tabs.find((t) => t.id === leaf.activeTabId)
  return tab?.kind === 'conflict' && tabProjectId(layoutIdOf(projectId), tab) === projectId
    ? tab.path
    : null
}

// The open conflict tab and its pane. One tab serves the whole conflict session; a layout saved
// when every file had its own tab may still hold several, and the first one is used.
function findConflictTab(
  project: ProjectRef,
  root: tree.LayoutNode<WorkspaceTab>
): { leaf: tree.LayoutLeaf<WorkspaceTab>; tab: ConflictTab } | null {
  for (const leaf of tree.allLeaves(root)) {
    const tab = leaf.tabs.find(
      (t): t is ConflictTab => t.kind === 'conflict' && belongs(project, t)
    )
    if (tab) return { leaf, tab }
  }
  return null
}

// Shows a file in the conflict tab, which keeps the unsaved middle of every file it showed, and
// focuses the tab wherever it lives.
export function openConflict(project: ProjectRef, path: string): void {
  const layout = workspaces[layoutIdOf(project.id)].layout
  const root = layout.root
  if (!root) {
    const leaf = tree.createLeaf<WorkspaceTab>([ownedBy(project, newConflictTab(path))])
    commit(project, leaf, leaf.id)
    return
  }
  const found = findConflictTab(project, root)
  if (found) {
    found.tab.path = path
    commit(project, tree.setActiveTab(root, found.leaf.id, found.tab.id), found.leaf.id)
    return
  }
  const leaves = tree.allLeaves(root)
  const focused = leaves.find((leaf) => leaf.id === layout.focusedPaneId) ?? leaves[0]
  commit(project, tree.addTab(root, focused.id, ownedBy(project, newConflictTab(path))), focused.id)
}

// The file picker in the conflict tab's toolbar, which switches the file in place.
export function setConflictPath(project: ProjectRef, tabId: string, path: string): void {
  const root = workspaces[layoutIdOf(project.id)]?.layout.root
  if (!root) return
  const tab = tree
    .allLeaves(root)
    .flatMap((leaf) => leaf.tabs)
    .find((t): t is ConflictTab => t.id === tabId && t.kind === 'conflict')
  if (!tab || tab.path === path) return
  tab.path = path
  commit(project, root)
}

// Opens a model's submitted file without taking the human's place: the conflict tab switches to it
// and becomes the active tab of its own pane, or of the model's pane when none is open, and the
// focused pane, and so the keyboard focus, stay where they are. The human may be typing elsewhere.
export function openConflictBeside(project: ProjectRef, path: string, besideTabId: string): void {
  const layout = workspaces[layoutIdOf(project.id)]?.layout
  const root = layout?.root
  if (!root) {
    if (layout)
      commit(project, tree.createLeaf<WorkspaceTab>([ownedBy(project, newConflictTab(path))]))
    return
  }
  const found = findConflictTab(project, root)
  if (found) {
    found.tab.path = path
    commit(project, tree.setActiveTab(root, found.leaf.id, found.tab.id))
    return
  }
  const leaves = tree.allLeaves(root)
  const home =
    tree.findLeafByTab(root, besideTabId) ??
    leaves.find((leaf) => leaf.id === layout.focusedPaneId) ??
    leaves[0]
  commit(project, tree.addTab(root, home.id, ownedBy(project, newConflictTab(path))))
}

// The loaded project at a path, for events from main that name a project only by its path.
export function projectRefByPath(path: string): ProjectRef | null {
  for (const project of projectRefs.values()) if (project.path === path) return project
  for (const project of knownProjects.values()) if (project.path === path) return project
  return null
}

// One history tab per project: opening it again focuses the existing tab wherever it lives.
export function openHistory(project: ProjectRef): void {
  const layout = workspaces[layoutIdOf(project.id)].layout
  const root = layout.root
  if (!root) {
    const leaf = tree.createLeaf<WorkspaceTab>([ownedBy(project, newHistoryTab())])
    commit(project, leaf, leaf.id)
    return
  }
  const leaves = tree.allLeaves(root)
  for (const leaf of leaves) {
    const existing = leaf.tabs.find((tab) => tab.kind === 'history' && belongs(project, tab))
    if (!existing) continue
    commit(project, tree.setActiveTab(root, leaf.id, existing.id), leaf.id)
    return
  }
  const focused = leaves.find((leaf) => leaf.id === layout.focusedPaneId) ?? leaves[0]
  commit(project, tree.addTab(root, focused.id, ownedBy(project, newHistoryTab())), focused.id)
}

// One vault tab per project: opening it again focuses the existing tab wherever it lives.
export function openVault(project: ProjectRef): void {
  const layout = workspaces[layoutIdOf(project.id)].layout
  const root = layout.root
  if (!root) {
    const leaf = tree.createLeaf<WorkspaceTab>([newVaultTab()])
    commit(project, leaf, leaf.id)
    return
  }
  const leaves = tree.allLeaves(root)
  for (const leaf of leaves) {
    const existing = leaf.tabs.find((tab) => tab.kind === 'connector')
    if (!existing) continue
    commit(project, tree.setActiveTab(root, leaf.id, existing.id), leaf.id)
    return
  }
  const focused = leaves.find((leaf) => leaf.id === layout.focusedPaneId) ?? leaves[0]
  commit(project, tree.addTab(root, focused.id, newVaultTab()), focused.id)
}

// One device tab per project: opening it again focuses the existing tab wherever it lives.
export function openDevice(project: ProjectRef): void {
  openSingletonTab(project, 'device', newDeviceTab)
}

// One Rester Client tab per project, focused wherever it lives when opened again.
export function openResterClient(project: ProjectRef): void {
  openSingletonTab(project, 'resterClient', newResterClientTab)
}

// One Behavior log tab per project, focused wherever it lives when opened again.
export function openBehaviorLog(project: ProjectRef): void {
  openSingletonTab(project, 'behavior', newBehaviorTab)
}

// Every open adds a new tab, so one server can sit in several panes side by side. A repeat costs
// no second login: server terminals share the first one's ControlMaster connection.
export function openSSHServer(project: ProjectRef, alias: string): void {
  const layout = workspaces[layoutIdOf(project.id)].layout
  const root = layout.root
  const tab = newSSHServerTab(alias)
  if (!root) {
    const leaf = tree.createLeaf<WorkspaceTab>([tab])
    commit(project, leaf, leaf.id)
    focusShellAfterMount(tab.id)
    return
  }
  const leaves = tree.allLeaves(root)
  const focused = leaves.find((leaf) => leaf.id === layout.focusedPaneId) ?? leaves[0]
  commit(project, tree.addTab(root, focused.id, tab), focused.id)
  focusShellAfterMount(tab.id)
}

// A server's open tabs in pane order, with the pane each sits in, for the server's capsule.
export function sshServerTabs(
  projectId: string,
  alias: string
): { tabId: string; paneId: string; showing: boolean }[] {
  const root = workspaces[layoutIdOf(projectId)]?.layout.root ?? null
  return tree
    .allLeaves(root)
    .flatMap((leaf) =>
      leaf.tabs
        .filter((tab) => tab.kind === 'sshServer' && tab.alias === alias)
        .map((tab) => ({ tabId: tab.id, paneId: leaf.id, showing: leaf.activeTabId === tab.id }))
    )
}

function openSingletonTab(
  project: ProjectRef,
  kind: WorkspaceTab['kind'],
  create: () => WorkspaceTab
): void {
  const layout = workspaces[layoutIdOf(project.id)].layout
  const root = layout.root
  if (!root) {
    const leaf = tree.createLeaf<WorkspaceTab>([create()])
    commit(project, leaf, leaf.id)
    return
  }
  const leaves = tree.allLeaves(root)
  for (const leaf of leaves) {
    const existing = leaf.tabs.find((tab) => tab.kind === kind)
    if (!existing) continue
    commit(project, tree.setActiveTab(root, leaf.id, existing.id), leaf.id)
    return
  }
  const focused = leaves.find((leaf) => leaf.id === layout.focusedPaneId) ?? leaves[0]
  commit(project, tree.addTab(root, focused.id, create()), focused.id)
}

// One tab per workgroup: opening it again focuses the existing tab wherever it lives.
export function openWorkgroup(project: ProjectRef, groupId: number): void {
  const layout = workspaces[layoutIdOf(project.id)].layout
  const root = layout.root
  if (!root) {
    const leaf = tree.createLeaf<WorkspaceTab>([newWorkgroupTab(groupId)])
    commit(project, leaf, leaf.id)
    return
  }
  const leaves = tree.allLeaves(root)
  for (const leaf of leaves) {
    const existing = leaf.tabs.find((tab) => tab.kind === 'workgroup' && tab.groupId === groupId)
    if (!existing) continue
    commit(project, tree.setActiveTab(root, leaf.id, existing.id), leaf.id)
    return
  }
  const focused = leaves.find((leaf) => leaf.id === layout.focusedPaneId) ?? leaves[0]
  commit(project, tree.addTab(root, focused.id, newWorkgroupTab(groupId)), focused.id)
}

// One web tab per shell tab: opening it again focuses the existing tab wherever it lives,
// otherwise it opens in a new pane to the right of the shell.
export function openWeb(project: ProjectRef, paneId: string, shellTabId: string): void {
  const root = workspaces[layoutIdOf(project.id)].layout.root
  if (!root) return
  const existing = tree
    .allLeaves(root)
    .find((leaf) => leaf.tabs.some((tab) => tab.kind === 'web' && tab.shellTabId === shellTabId))
  if (existing) {
    const tab = existing.tabs.find((t) => t.kind === 'web' && t.shellTabId === shellTabId)!
    commit(project, tree.setActiveTab(root, existing.id, tab.id), existing.id)
    return
  }
  const tab = newWebTab(shellTabId)
  const next = tree.splitWithTab(root, paneId, 'right', tab)
  commit(project, next, tree.findLeafByTab(next, tab.id)?.id)
}

export function addShell(project: ProjectRef, paneId?: string): void {
  openShellPicker({ kind: 'tab', project, paneId })
}

function addShellWithAgent(
  project: ProjectRef,
  agent: ShellAgent,
  paneId?: string,
  account?: string,
  startPath?: string
): void {
  const layout = workspaces[layoutIdOf(project.id)].layout
  const tab = newShellTab(project, agent, account, startPath)
  const root = layout.root
  if (!root) {
    const leaf = tree.createLeaf<WorkspaceTab>([tab])
    commit(project, leaf, leaf.id)
    focusShellAfterMount(tab.id)
    return
  }
  const leaves = tree.allLeaves(root)
  const target =
    leaves.find((leaf) => leaf.id === paneId) ??
    leaves.find((leaf) => leaf.id === layout.focusedPaneId) ??
    leaves[0]
  commit(project, tree.addTab(root, target.id, tab), target.id)
  focusShellAfterMount(tab.id)
}

export function addShellInNewPane(project: ProjectRef, paneId: string, zone: EdgeZone): void {
  openShellPicker({ kind: 'split', project, paneId, zone })
}

function addShellInNewPaneWithAgent(
  project: ProjectRef,
  paneId: string,
  zone: EdgeZone,
  agent: ShellAgent,
  account?: string,
  startPath?: string
): void {
  const root = workspaces[layoutIdOf(project.id)].layout.root
  if (!root) return
  const tab = newShellTab(project, agent, account, startPath)
  const next = tree.splitWithTab(root, paneId, zone, tab)
  commit(project, next, tree.findLeafByTab(next, tab.id)?.id)
  focusShellAfterMount(tab.id)
}

export function openInNewShell(project: ProjectRef, paneId: string, tabId: string): void {
  openShellPicker({ kind: 'openDoc', project, paneId, tabId })
}

function openInNewShellWithAgent(
  project: ProjectRef,
  paneId: string,
  tabId: string,
  agent: ShellAgent,
  account?: string,
  startPath?: string
): void {
  const root = workspaces[layoutIdOf(project.id)].layout.root
  const source = tree.findLeaf(root, paneId)?.tabs.find((tab) => tab.id === tabId)
  const path = source ? documentPath(source) : null
  if (!root || path === null) return
  const tab = newShellTab(project, agent, account, startPath)
  // The 'shell' agent spawns zsh directly, which treats a positional prompt argument as a script path to source.
  if (agent.id !== 'shell') {
    setShellArgs(
      tab.id,
      startingPromptArgs(
        agent.command,
        `Read ${path} and discuss it with the user. Discussing does not replace your usual procedure: orient yourself first, as your instructions say.`
      )
    )
  }
  const next = tree.splitWithTab(root, paneId, 'right', tab)
  commit(project, next, tree.findLeafByTab(next, tab.id)?.id)
  focusShellAfterMount(tab.id)
}

// Replaces a shell with a new tab of the same agent and account, started on that shell's task from
// its files, for when the shell's own context has gone cold and would cost its whole size to resume.
// A workgroup member's shell stays open beside the new tab, since closing it would take the member
// out of its group and the new tab would not join in its place.
export function openFreshTabOnTask(project: ProjectRef, shellTabId: string, slug: string): void {
  const root = workspaces[layoutIdOf(project.id)].layout.root
  const leaf = tree.findLeaf(root, tree.findLeafByTab(root, shellTabId)?.id ?? null)
  const source = leaf?.tabs.find((tab) => tab.id === shellTabId)
  if (!root || !leaf || source?.kind !== 'shell') return
  const agent = shellAgentByCommand(source.command)
  if (!agent) return
  const tab = newShellTab(project, agent, source.account)
  setShellArgs(
    tab.id,
    startingPromptArgs(
      agent.command,
      `Resume the task ${slug} from biblio/scratchpad/${slug}/. Another tab worked it until its prompt cache went cold; pick up from the task's files, as your instructions say for a resumed task.`
    )
  )
  const index = leaf.tabs.indexOf(source) + 1
  commit(project, tree.addTab(root, leaf.id, tab, index), leaf.id)
  if (!isWorkgroupMember(project.id, shellTabId)) closeTab(project, leaf.id, shellTabId)
  focusShellAfterMount(tab.id)
}

export function focusPane(project: ProjectRef, paneId: string): void {
  workspaces[layoutIdOf(project.id)].layout.focusedPaneId = paneId
}

export function activateTab(project: ProjectRef, paneId: string, tabId: string): void {
  const root = workspaces[layoutIdOf(project.id)].layout.root
  if (!root) return
  commit(project, tree.setActiveTab(root, paneId, tabId), paneId)
  const active = tabsOf(project.id).find((tab) => tab.id === tabId)
  if (active && hasTerminal(active)) {
    focusShellAfterMount(tabId)
  } else if (active?.kind === 'gallery') {
    requestGalleryFocus(tabId)
  }
}

// A workgroup member keeps its saved session so its tab can be reopened with the same identity.
function hasTerminal(tab: WorkspaceTab): boolean {
  return tab.kind === 'shell' || tab.kind === 'sshServer'
}

// A server tab's terminal is never registered as an agent session, so it only needs disposing,
// with its file helper and its editor's open files.
function discardTerminal(project: ProjectRef, tab: WorkspaceTab): void {
  if (tab.kind === 'shell') discardShell(project, tab.id)
  else if (tab.kind === 'sshServer') {
    disposeShell(tab.id)
    stopFiles(tab.id)
    forgetServerEditor(tab.id)
  }
}

function discardShell(project: ProjectRef, tabId: string): void {
  noteThinkerGone(tabId)
  disposeShell(tabId)
  if (!isWorkgroupMember(project.id, tabId)) void window.api.tabSessions.forget(project.path, tabId)
}

export function closeTab(project: ProjectRef, paneId: string, tabId: string): void {
  const root = workspaces[layoutIdOf(project.id)].layout.root
  if (!root) return
  const tab = tree.findLeaf(root, paneId)?.tabs.find((t) => t.id === tabId)
  if (tab) discardTerminal(tabProjectRef(project, tab), tab)
  commit(project, tree.closeTab(root, paneId, tabId))
}

export function resizeSplit(project: ProjectRef, splitId: string, sizes: number[]): void {
  const root = workspaces[layoutIdOf(project.id)].layout.root
  if (root)
    workspaces[layoutIdOf(project.id)].layout.root = tree.setSplitSizes(root, splitId, sizes)
}

export function placeTab(
  project: ProjectRef,
  fromPaneId: string,
  tabId: string,
  toPaneId: string,
  zone: DropZone,
  duplicate: boolean,
  index?: number
): void {
  const root = workspaces[layoutIdOf(project.id)].layout.root
  if (!root) return
  const source = tree.findLeaf(root, fromPaneId)?.tabs.find((tab) => tab.id === tabId)
  if (!source || (duplicate && !isDocumentTab(source))) return
  const nextSeq =
    duplicate && source.kind === 'gallery'
      ? nextGallerySeq(tree.allLeaves(root).flatMap((leaf) => leaf.tabs))
      : null
  const result = tree.placeTab(root, fromPaneId, tabId, toPaneId, zone, duplicate, index)
  if (!result) return
  if (nextSeq !== null && result.placed.kind === 'gallery') {
    result.placed.createdSeq = nextSeq
  }
  commit(project, result.root, tree.findLeafByTab(result.root, result.placed.id)?.id)
  if (result.placed.kind === 'gallery') requestGalleryFocus(result.placed.id)
}

export function duplicateTabInPane(project: ProjectRef, paneId: string, tabId: string): void {
  const root = workspaces[layoutIdOf(project.id)].layout.root
  if (!root) return
  const leaf = tree.findLeaf(root, paneId)
  if (!leaf) return
  const index = leaf.tabs.findIndex((tab) => tab.id === tabId)
  if (index === -1) return
  placeTab(project, paneId, tabId, paneId, 'center', true, index + 1)
}

function closeMatching(
  project: ProjectRef,
  matches: (tab: WorkspaceTab) => boolean,
  paneId?: string
): void {
  let root = workspaces[layoutIdOf(project.id)].layout.root
  if (!root) return
  for (const leaf of tree.allLeaves(root)) {
    if (paneId && leaf.id !== paneId) continue
    for (const tab of leaf.tabs) {
      if (!root || !matches(tab)) continue
      discardTerminal(tabProjectRef(project, tab), tab)
      root = tree.closeTab(root, leaf.id, tab.id)
    }
  }
  commit(project, root)
}

export function closeUnder(project: ProjectRef, prefix: string): void {
  closeMatching(
    project,
    (tab) =>
      belongs(project, tab) &&
      ((tab.kind === 'doc' && isAtOrUnder(tab.path, prefix)) ||
        (tab.kind === 'gallery' &&
          tab.root === 'biblio' &&
          (isAtOrUnder(tab.path, prefix) || isAtOrUnder(tab.dir, prefix))))
  )
}

export function closeAllDocuments(project: ProjectRef): void {
  closeMatching(project, isDocumentTab)
}

export function closeAllTabs(project: ProjectRef): void {
  closeMatching(project, () => true)
}

export function closeOtherTabs(project: ProjectRef, paneId: string, keepTabId: string): void {
  closeMatching(project, (tab) => tab.id !== keepTabId, paneId)
}

export function closeTabsInPane(project: ProjectRef, paneId: string): void {
  closeMatching(project, () => true, paneId)
}

export function closeDocumentsInPane(project: ProjectRef, paneId: string): void {
  closeMatching(project, isDocumentTab, paneId)
}

// The task a tab belongs to: a shell's from the edit log, a scratchpad document's from its path.
export function taskOfWorkspaceTab(project: ProjectRef, tab: WorkspaceTab): string | null {
  if (tab.kind === 'shell') return taskOfTab(tabProjectRef(project, tab).path, tab.id)
  if (tab.kind === 'doc') return taskOfDocPath(tab.path)
  if (tab.kind === 'gallery' && tab.root === 'biblio') return taskOfDocPath(tab.path)
  if (tab.kind === 'file' && tab.path.startsWith('biblio/')) return taskOfDocPath(tab.path.slice(7))
  return null
}

export async function reorganizePane(project: ProjectRef, paneId: string): Promise<void> {
  await refreshTaskOwners(project.path)
  // Read after the refresh, so tabs opened or closed meanwhile are in the order.
  const root = workspaces[layoutIdOf(project.id)].layout.root
  const leaf = tree.findLeaf(root, paneId)
  if (!root || !leaf) return
  const recency = recencyOf(project.id)
  const order = reorganizedTabs(
    leaf.tabs,
    recency,
    (tab) => taskOfWorkspaceTab(project, tab),
    // A shell's last response outlives the app run, so a tab idle for days sorts as idle even when
    // it has not worked since the app started.
    (tab) =>
      Math.max(recency[tab.id]?.activeAt ?? 0, (contextStore.tabs[tab.id]?.seen_at ?? 0) * 1000)
  ).map((tab) => tab.id)
  commit(project, tree.setTabOrder(root, paneId, order))
}

// A pane's tabs unused for over a day: documents off screen that long, and sessions whose agent
// last responded that long ago. A session that owns a task is left out, since closing it would end
// the session holding that work; the idle task reminder speaks for it instead. A session with no
// recorded response, such as a Codex tab, cannot be judged and is left out too.
export function staleTabsInPane(projectId: string, paneId: string, now: number): WorkspaceTab[] {
  const leaf = tree.findLeaf(workspaces[layoutIdOf(projectId)]?.layout.root ?? null, paneId)
  const project = projectRefs.get(layoutIdOf(projectId))
  if (!leaf || !project) return []
  const docs = staleTabs(leaf.tabs, leaf.activeTabId, recencyOf(projectId), now, isDocumentTab)
  const sessions = leaf.tabs.filter((tab) => {
    if (tab.kind !== 'shell' || tab.id === leaf.activeTabId) return false
    const seenAt = contextStore.tabs[tab.id]?.seen_at
    if (!seenAt || taskOfTab(tabProjectRef(project, tab).path, tab.id)) return false
    return now - seenAt * 1000 > STALE_AFTER_MS
  })
  return [...docs, ...sessions]
}

export function closeTabsInPaneById(project: ProjectRef, paneId: string, tabIds: string[]): void {
  const ids = new Set(tabIds)
  closeMatching(project, (tab) => ids.has(tab.id), paneId)
}

// A project's layout as it stands: in memory when loaded this run, else as last saved.
async function currentLayout(project: ProjectRef): Promise<WorkspaceLayoutState> {
  const loaded = workspaces[project.id]?.layout
  if (loaded) return JSON.parse(JSON.stringify(loaded))
  const saved = await window.api.workspaceLayouts.load(project.id)
  return {
    root: withKnownKinds(saved?.root ?? null),
    focusedPaneId: saved?.focusedPaneId ?? null,
    groupColors: saved?.groupColors ?? {},
    recency: saved?.recency ?? {}
  }
}

export interface LinkCandidates {
  // The tabs of the layout the group works in, and the tabs of the project being linked.
  anchorTabs: WorkspaceTab[]
  siblingTabs: WorkspaceTab[]
  recency: Record<string, TabRecency>
}

export async function linkCandidates(
  anchor: ProjectRef,
  sibling: ProjectRef
): Promise<LinkCandidates> {
  await ensureLoaded(anchor)
  const siblingLayout = await currentLayout(sibling)
  const tabsIn = (root: tree.LayoutNode<WorkspaceTab> | null): WorkspaceTab[] =>
    tree.allLeaves(root).flatMap((leaf) => leaf.tabs)
  return {
    anchorTabs: tabsIn(workspaces[anchor.id]?.layout.root ?? null),
    siblingTabs: tabsIn(siblingLayout.root),
    recency: { ...siblingLayout.recency, ...recencyOf(anchor.id) }
  }
}

// Stops a layout's autosave and drops it from memory without saving, so its saved copy stays as it is.
function dropLayout(projectId: string): void {
  layoutWatchers.get(projectId)?.()
  layoutWatchers.delete(projectId)
  clearTimeout(layoutSaveTimers.get(projectId))
  layoutSaveTimers.delete(projectId)
  delete workspaces[projectId]
  initPromises.delete(projectId)
  projectRefs.delete(projectId)
}

function withoutTabs(
  root: tree.LayoutNode<WorkspaceTab> | null,
  drop: (tab: WorkspaceTab) => boolean
): tree.LayoutNode<WorkspaceTab> | null {
  let next = root
  for (const leaf of tree.allLeaves(root)) {
    for (const tab of leaf.tabs) if (next && drop(tab)) next = tree.closeTab(next, leaf.id, tab.id)
  }
  return next
}

// Adds tabs to a layout's focused pane, or to a new pane when the layout has none.
function appendTabs(
  layout: WorkspaceLayoutState,
  tabs: WorkspaceTab[]
): tree.LayoutNode<WorkspaceTab> | null {
  if (tabs.length === 0) return layout.root
  if (!layout.root) return tree.createLeaf<WorkspaceTab>(tabs)
  const leaves = tree.allLeaves(layout.root)
  const target = leaves.find((leaf) => leaf.id === layout.focusedPaneId) ?? leaves[0]
  let next: tree.LayoutNode<WorkspaceTab> = layout.root
  for (const tab of tabs) next = tree.addTab(next, target.id, tab)
  return next
}

// Applies the link dialog after lgrassd linked the projects. Tabs not kept close, ending their sessions. The
// sibling's kept tabs move into the anchor's layout with their own folder and store, and the sibling's own layout
// is saved without the closed tabs and then left alone until it decouples.
export async function linkProjectTabs(
  anchor: ProjectRef,
  sibling: ProjectRef,
  keep: Set<string>
): Promise<void> {
  await ensureLoaded(anchor)
  closeMatching(anchor, (tab) => !keep.has(tab.id))
  const inMemory = !!workspaces[sibling.id]
  const siblingLayout = await currentLayout(sibling)
  const siblingTabs = tree.allLeaves(siblingLayout.root).flatMap((leaf) => leaf.tabs)
  const kept = siblingTabs.filter((tab) => keep.has(tab.id))
  for (const tab of siblingTabs) {
    if (keep.has(tab.id) || !hasTerminal(tab)) continue
    if (inMemory) discardTerminal(sibling, tab)
    else if (tab.kind === 'shell') void window.api.tabSessions.forget(sibling.path, tab.id)
  }
  // A sibling not loaded this run still holds the previous run's tab rows, which its own load would have cleared.
  if (!inMemory) await window.api.tabSessions.clear(sibling.path)
  const keptRoot = withoutTabs(siblingLayout.root, (tab) => !keep.has(tab.id))
  if (!inMemory) await restoreShellSessions(sibling, keptRoot)
  window.api.workspaceLayouts.save(sibling.id, { ...siblingLayout, root: keptRoot })
  dropLayout(sibling.id)

  const moved = kept.map((tab): WorkspaceTab => {
    const owned = { ...tab, projectId: sibling.id }
    return owned.kind === 'shell' ? { ...owned, cwd: owned.cwd ?? sibling.path } : owned
  })
  const layout = workspaces[anchor.id].layout
  const recency = recencyOf(anchor.id)
  for (const tab of moved)
    recency[tab.id] ??= siblingLayout.recency?.[tab.id] ?? { seenAt: Date.now() }
  commit(anchor, appendTabs(layout, moved))
  await loadOpenDocuments(anchor)
}

// Before lgrassd unlinks a sibling: the tabs that belong to it leave the anchor's layout, still running, and return
// to the sibling's own layout as it was saved at link. Its shells that closed while linked are dropped from it.
export async function decoupleProjectTabs(anchor: ProjectRef, sibling: ProjectRef): Promise<void> {
  const anchorLayout = workspaces[anchor.id]?.layout
  const owned = anchorLayout
    ? tree
        .allLeaves(anchorLayout.root)
        .flatMap((leaf) => leaf.tabs)
        .filter((tab) => tabProjectId(anchor.id, tab) === sibling.id)
    : []
  const ownedIds = new Set(owned.map((tab) => tab.id))
  if (anchorLayout)
    commit(
      anchor,
      withoutTabs(anchorLayout.root, (tab) => ownedIds.has(tab.id))
    )

  dropLayout(sibling.id)
  const saved = await currentLayout(sibling)
  const root = withoutTabs(saved.root, (tab) => tab.kind === 'shell' && !ownedIds.has(tab.id))
  const present = new Set(tree.allLeaves(root).flatMap((leaf) => leaf.tabs.map((tab) => tab.id)))
  const returning = owned
    .filter((tab) => !present.has(tab.id))
    .map((tab): WorkspaceTab => {
      const own: WorkspaceTab & { projectId?: string } = { ...tab }
      delete own.projectId
      return own
    })
  const layout: WorkspaceLayoutState = { ...saved, root }
  layout.root = appendTabs(layout, returning)
  window.api.workspaceLayouts.save(sibling.id, layout)
  // Adopted in memory rather than loaded, since a load clears the store rows of the shells still running.
  projectRefs.set(sibling.id, sibling)
  adoptLayout(sibling, layout)
  initPromises.set(sibling.id, Promise.resolve())
  await loadOpenDocuments(sibling)
}

// A Shell tab's folder and pin live on the saved tab, so the layout's own save keeps them across a restart.
setShellPlaceAccess({
  pin: (tabId) => shellTabById(tabId)?.tab.pin,
  cwd: (tabId) => shellTabById(tabId)?.tab.cwd,
  setCwd: (tabId, cwd) => {
    const tab = shellTabById(tabId)?.tab
    if (tab) tab.cwd = cwd
  },
  setPin: (tabId, pin) => {
    const tab = shellTabById(tabId)?.tab
    if (!tab) return
    if (pin) tab.pin = pin
    else delete tab.pin
  }
})

onShellAccountChange((tabId, account) => {
  for (const projectId of Object.keys(workspaces)) {
    const tab = tabsOf(projectId).find((candidate) => candidate.id === tabId)
    if (tab?.kind !== 'shell') continue
    if (account) tab.account = account
    else delete tab.account
    return
  }
})

onTabState((tabId, state) => {
  for (const projectId of Object.keys(workspaces)) {
    if (!tabsOf(projectId).some((tab) => tab.id === tabId)) continue
    if (state === 'working') {
      const recency = recencyOf(projectId)
      recency[tabId] = { ...recency[tabId], activeAt: Date.now() }
    } else {
      const project = projectRefs.get(projectId)
      if (project) void refreshTaskOwners(project.path)
    }
    return
  }
})

onShellExit((tabId) => {
  for (const [projectId, project] of projectRefs) {
    const root = workspaces[layoutIdOf(projectId)]?.layout.root
    const leaf = tree.findLeafByTab(root ?? null, tabId)
    if (root && leaf) {
      closeTab(project, leaf.id, tabId)
      return
    }
  }
})

const THINKER_ACCOUNTS_KEY = 'lemongrass.thinkerAccounts'

// A closed thinker's tab leaves the layout, so its account is kept here by tab id for a reopen.
function thinkerAccounts(): Record<string, string> {
  try {
    const saved = JSON.parse(localStorage.getItem(THINKER_ACCOUNTS_KEY) ?? '{}')
    return saved && typeof saved === 'object' ? saved : {}
  } catch {
    return {}
  }
}

function rememberThinkerAccounts(entries: Record<string, string>): void {
  try {
    localStorage.setItem(THINKER_ACCOUNTS_KEY, JSON.stringify({ ...thinkerAccounts(), ...entries }))
  } catch {
    return
  }
}

export function shellAccountOf(projectPath: string, tabId: string): string {
  const project = [...projectRefs.values()].find((ref) => ref.path === projectPath)
  const tab = project ? tabsOf(project.id).find((candidate) => candidate.id === tabId) : undefined
  return tab?.kind === 'shell' && tab.account && !accountIsDeleted(tab.account) ? tab.account : ''
}

// A positional prompt starts the session with it as the first message, which extra system prompt text does not.
// Reopens a closed member in the leader's pane under its original tab id, resuming the saved session when there is one.
export async function reopenWorkgroupMember(
  project: ProjectRef,
  member: { tabId: string; label: string; vendor: string },
  leaderTabId: string
): Promise<void> {
  if (isTabOpen(project.id, member.tabId)) return focusTab(project, member.tabId)
  const agent = shellAgentById(member.vendor)
  const sessionId = (await window.api.tabSessions.list(project.path))[member.tabId]
  const args = sessionId ? resumeArgs(agent.command, sessionId) : null
  if (args) setShellResume(member.tabId, args)

  const leaderTab = tabsOf(project.id).find((candidate) => candidate.id === leaderTabId)
  const remembered = thinkerAccounts()[member.tabId]
  const account =
    remembered !== undefined
      ? remembered
      : leaderTab?.kind === 'shell'
        ? leaderTab.account
        : undefined
  const tab: ShellTab = {
    id: member.tabId,
    kind: 'shell',
    label: member.label,
    command: agent.command,
    cwd: layoutRefOf(project).path,
    thinker: true,
    ...(agent.command === 'claude' && account ? { account } : {})
  }
  const root = workspaces[layoutIdOf(project.id)].layout.root
  if (!root) {
    const leaf = tree.createLeaf<WorkspaceTab>([tab])
    commit(project, leaf, leaf.id)
    return
  }
  const leaves = tree.allLeaves(root)
  const target =
    tree.findLeafByTab(root, leaderTabId) ??
    leaves.find((leaf) => leaf.id === workspaces[layoutIdOf(project.id)].layout.focusedPaneId) ??
    leaves[0]
  commit(
    project,
    tree.setActiveTab(tree.addTab(root, target.id, tab), target.id, tab.id),
    target.id
  )
}

// agy drops a bare positional prompt, so its starting prompt goes through -i, which opens the TUI and submits it.
function startingPromptArgs(command: string, prompt: string): string[] {
  return command === 'agy' ? ['-i', prompt] : [prompt]
}

function workgroupArgs(member: WorkgroupSpawnMember): string[] {
  const modelFlag = member.vendor === 'codex' ? '-m' : '--model'
  return [
    ...(member.model ? [modelFlag, member.model] : []),
    ...startingPromptArgs(member.vendor, member.prompt)
  ]
}

function spawnWorkgroup(request: WorkgroupSpawnRequest): WorkgroupSpawnResult {
  const project = [...projectRefs.values()].find((ref) => ref.path === request.projectPath)
  const root = project ? workspaces[layoutIdOf(project.id)]?.layout.root : null
  const leaderLeaf = tree.findLeafByTab(root ?? null, request.leaderTabId)
  if (!project || !root)
    return { ok: false, error: 'the leader project is not open in the workspace' }
  if (!leaderLeaf) return { ok: false, error: 'the leader tab is not in the workspace' }

  const leaderTab = leaderLeaf.tabs.find((tab) => tab.id === request.leaderTabId)
  const leaderAccount = leaderTab?.kind === 'shell' ? leaderTab.account : undefined
  const remembered: Record<string, string> = {}
  const thinkers: ThinkerToStart[] = []
  const argsByTab = new Map<string, string[]>()
  let next = root
  for (const member of request.members) {
    const account = request.accountsChosen ? member.account : leaderAccount
    if (member.vendor === 'claude') remembered[member.tabId] = account ?? ''
    const tab: ShellTab = {
      id: member.tabId,
      kind: 'shell',
      label: member.label,
      command: shellAgentById(member.vendor).command,
      cwd: project.path,
      thinker: true,
      ...(member.vendor === 'claude' && account ? { account } : {})
    }
    const args = workgroupArgs(member)
    setShellArgs(tab.id, args)
    argsByTab.set(tab.id, args)
    thinkers.push({
      spec: { id: tab.id, command: tab.command, cwd: tab.cwd, account: tab.account, thinker: true },
      vendor: member.vendor,
      account: tab.account,
      model: member.model
    })
    next = tree.addTab(next, leaderLeaf.id, tab)
  }
  rememberThinkerAccounts(remembered)
  // Held tabs are marked before the commit, so a held tab shown at once draws its preparing state instead of starting its shell.
  startThinkers(project.path, thinkers, (tabId) => argsByTab.get(tabId) ?? [])
  commit(project, tree.setActiveTab(next, leaderLeaf.id, request.leaderTabId))
  return { ok: true }
}

window.api.workgroup.onThinkerStarted(noteThinkerStarted)

window.api.workgroup.onSpawn((request) => {
  let result: WorkgroupSpawnResult
  try {
    result = spawnWorkgroup(request)
  } catch (err) {
    result = { ok: false, error: err instanceof Error ? err.message : String(err) }
  }
  window.api.workgroup.reportSpawn(request.requestId, result)
})

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import type { Component } from 'vue'
import type { IconShape } from '@sankasten'
import ConflictView from './components/conflict/ConflictView.vue'
import DeviceView from './components/DeviceView.vue'
import DiffViewer from './components/DiffViewer.vue'
import DocView from './components/DocView.vue'
import FileView from './components/FileView.vue'
import GalleryView from './components/GalleryView.vue'
import HistoryView from './components/HistoryView.vue'
import { serverHasDirtyFiles } from './components/ssh/editor/remoteFiles'
import ResterClientView from './components/resterClient/ResterClientView.vue'
import BehaviorLogView from './components/behavior/BehaviorLogView.vue'
import ShellView from './components/ShellView.vue'
import SSHServerView from './components/ssh/SSHServerView.vue'
import { shellSized } from './shellRegistry'
import VaultPanel from './components/VaultPanel.vue'
import WebPane from './components/WebPane.vue'
import WorkgroupPane from './components/WorkgroupPane.vue'
import { shellTitles } from './shellRegistry'
import { projectTabTitle } from './tabTitles'
import { groupMembersOf } from './workingProjects'
import { workgroupStateOf } from './workgroups'
import {
  behaviorIcon,
  deviceIcon,
  galleryIcon,
  historyIcon,
  resterClientIcon,
  sshIcon,
  vaultIcon,
  webIcon
} from './icons'
import { VENDOR_MARKS, type VendorMark } from './vendorMarks'
import type { ProjectRef } from './workspace'
import type { WorkspaceTab } from '../../preload/types'

export type { IconShape }

export interface TabLabel {
  prefix?: string
  text: string
  // Unsaved edits, such as a server tab's open files: the close mark shows a dot and asks for a
  // second click.
  dirty?: boolean
}

export interface TabContext {
  project: ProjectRef
  active: boolean
}

type KindName = WorkspaceTab['kind']
type TabOf<K extends KindName> = Extract<WorkspaceTab, { kind: K }>

interface TabKind<T extends WorkspaceTab> {
  icon: IconShape[]
  // Drawn in place of icon for a tab that runs a vendor's agent.
  mark?: (tab: T) => VendorMark | undefined
  label: (tab: T, ctx: TabContext) => TabLabel
  title: (tab: T, ctx: TabContext) => string
  body: Component
  // A kept alive body stays mounted while its tab is in the background.
  keepAlive: boolean
  // While true, a background body stays laid out at the pane's size, invisible, instead of
  // display: none. A terminal needs this until its first fit, so its agent spawns at the pane's
  // size instead of growing by rows on first show.
  keepLayout?: (tab: T) => boolean
  bodyProps: (tab: T, ctx: TabContext) => Record<string, unknown>
}

// A biblio doc drops its .md suffix like the biblio tree does; a project file keeps its full name.
function pathLabel(path: string, keepSuffix = false): TabLabel {
  const segments = (keepSuffix ? path : path.replace(/\.md$/, '')).split('/')
  return { prefix: segments[segments.length - 2], text: segments[segments.length - 1] }
}

function shellLabel(tab: TabOf<'shell'>): string {
  return shellTitles[tab.id] ?? tab.label
}

const kinds: { [K in KindName]: TabKind<TabOf<K>> } = {
  shell: {
    icon: [{ tag: 'path', attrs: { d: 'M2.5 4.5l3 2.5-3 2.5M7 10h4.5' } }],
    mark: (tab) => VENDOR_MARKS[tab.command],
    label: (tab) => ({ text: shellLabel(tab) }),
    title: shellLabel,
    body: ShellView,
    keepAlive: true,
    keepLayout: (tab) => !shellSized[tab.id],
    bodyProps: (tab, ctx) => ({
      active: ctx.active,
      project: ctx.project,
      spec: {
        id: tab.id,
        command: tab.command,
        cwd: tab.cwd,
        project: ctx.project.path,
        pin: tab.pin,
        account: tab.account,
        thinker: tab.thinker
      }
    })
  },
  doc: {
    icon: [],
    label: (tab) => pathLabel(tab.path),
    title: (tab) => tab.path,
    body: DocView,
    keepAlive: false,
    bodyProps: (tab, ctx) => ({ project: ctx.project, tab })
  },
  // A project file opened from the sidebar explorer, read-only; path is project-relative.
  file: {
    icon: [],
    label: (tab) => pathLabel(tab.path, true),
    title: (tab) => tab.path,
    body: FileView,
    keepAlive: false,
    bodyProps: (tab, ctx) => ({ project: ctx.project, tab })
  },
  // A folder media gallery; path is relative to its root ('biblio' or 'project').
  gallery: {
    icon: galleryIcon,
    label: (tab) => pathLabel(tab.path, true),
    title: (tab) => (tab.root === 'biblio' ? `biblio/${tab.path}` : tab.path),
    body: GalleryView,
    keepAlive: false,
    bodyProps: (tab, ctx) => ({ project: ctx.project, tab })
  },
  diff: {
    icon: [
      { tag: 'rect', attrs: { x: 1.5, y: 2, width: 11, height: 10, rx: 1.5 } },
      { tag: 'path', attrs: { d: 'M7 2v10M3.5 5.5h2M9 8.5h2' } }
    ],
    label: (tab) => ({ prefix: 'diff', text: tab.path.slice(tab.path.lastIndexOf('/') + 1) }),
    title: (tab) => `Diff: ${tab.path}`,
    body: DiffViewer,
    keepAlive: false,
    bodyProps: (tab, ctx) => ({ project: ctx.project, path: tab.path })
  },
  conflict: {
    icon: [
      { tag: 'rect', attrs: { x: 1.5, y: 2, width: 11, height: 10, rx: 1.5 } },
      { tag: 'path', attrs: { d: 'M5 2v10M9 2v10' } }
    ],
    label: (tab) => ({ prefix: 'conflict', text: tab.path.slice(tab.path.lastIndexOf('/') + 1) }),
    title: (tab) => `Resolve conflicts: ${tab.path}`,
    body: ConflictView,
    // Kept alive so an unsaved middle pane survives switching tabs. One tab serves the whole
    // conflict session; path is the file it shows.
    keepAlive: true,
    bodyProps: (tab, ctx) => ({ project: ctx.project, path: tab.path, tabId: tab.id })
  },
  history: {
    icon: historyIcon,
    label: () => ({ text: 'History' }),
    title: () => 'Git history',
    body: HistoryView,
    keepAlive: true,
    bodyProps: (_tab, ctx) => ({ project: ctx.project })
  },
  // The persisted kind stays 'connector' so saved layouts keep loading.
  connector: {
    icon: vaultIcon,
    label: () => ({ text: 'Vault' }),
    title: () => 'Vault',
    body: VaultPanel,
    keepAlive: true,
    bodyProps: (_tab, ctx) => ({ active: ctx.active })
  },
  device: {
    icon: deviceIcon,
    label: () => ({ text: 'Device' }),
    title: () => 'Device',
    body: DeviceView,
    // Kept alive so switching tabs does not restart the mirror on the phone.
    keepAlive: true,
    bodyProps: () => ({})
  },
  resterClient: {
    icon: resterClientIcon,
    label: () => ({ text: 'Rester Client' }),
    title: () => 'Rester Client',
    body: ResterClientView,
    // Kept alive so an unsent draft and the last response survive switching tabs.
    keepAlive: true,
    bodyProps: () => ({})
  },
  behavior: {
    icon: behaviorIcon,
    label: () => ({ text: 'Behavior log' }),
    title: () => 'Behavior log',
    body: BehaviorLogView,
    keepAlive: false,
    bodyProps: (_tab, ctx) => ({ project: ctx.project })
  },
  sshServer: {
    icon: sshIcon,
    // Dirty while its editor holds unsaved files, so closing it takes a second click.
    label: (tab) => ({ text: tab.alias, dirty: serverHasDirtyFiles(tab.id) }),
    title: (tab) => `ssh ${tab.alias}`,
    body: SSHServerView,
    keepAlive: true,
    keepLayout: (tab) => !shellSized[tab.id],
    bodyProps: (tab, ctx) => ({ tabId: tab.id, alias: tab.alias, active: ctx.active })
  },
  workgroup: {
    icon: [
      { tag: 'circle', attrs: { cx: 7, cy: 3.5, r: 1.7 } },
      { tag: 'circle', attrs: { cx: 3, cy: 10.5, r: 1.7 } },
      { tag: 'circle', attrs: { cx: 11, cy: 10.5, r: 1.7 } },
      { tag: 'path', attrs: { d: 'M6 5l-2 4M8 5l2 4M4.7 10.5h4.6' } }
    ],
    label: (tab, ctx) => ({ prefix: 'workgroup', text: workgroupName(tab, ctx) }),
    title: (tab, ctx) => workgroupName(tab, ctx),
    body: WorkgroupPane,
    keepAlive: true,
    bodyProps: (tab, ctx) => ({ project: ctx.project, groupId: tab.groupId, active: ctx.active })
  },
  web: {
    icon: webIcon,
    label: (tab) => ({ prefix: 'web', text: shellTitles[tab.shellTabId] ?? 'browser' }),
    title: (tab) => `Browser of ${shellTitles[tab.shellTabId] ?? 'a shell tab'}`,
    body: WebPane,
    // The native view is attached only while the tab is active, so the body can unmount.
    keepAlive: false,
    bodyProps: (tab) => ({ shellTabId: tab.shellTabId })
  }
}

function workgroupName(tab: TabOf<'workgroup'>, ctx: TabContext): string {
  return workgroupStateOf(ctx.project.id).names[tab.groupId] ?? 'Workgroup'
}

export function tabKindOf(tab: WorkspaceTab): TabKind<WorkspaceTab> {
  return kinds[tab.kind] as unknown as TabKind<WorkspaceTab>
}

// The tab's tooltip, naming its project when that project is in a sibling group.
export function tabTitle(tab: WorkspaceTab, ctx: TabContext): string {
  const title = tabKindOf(tab).title(tab, ctx)
  return projectTabTitle(tab.kind, title, ctx.project.id, groupMembersOf(ctx.project.id))
}

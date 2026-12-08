<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script setup lang="ts">
import {
  AppActivity,
  AppBanner,
  AppButton,
  AppConfirmButton,
  AppIcon,
  AppIconButton,
  AppTabAction,
  AppMenuButton,
  AppTabClose,
  pointAnchor,
  useMenuPlacement,
  vWheelScrollX,
  type MenuItem
} from '@sankasten'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import TabIcon from './TabIcon.vue'
import StripIcon from './StripIcon.vue'
import UsageMeters from './UsageMeters.vue'
import ContextMeter from './ContextMeter.vue'
import CacheRateMeter from './CacheRateMeter.vue'
import { accountLabel, accountStore } from '../accounts'
import {
  claudeUsage,
  compactAgyWindows,
  contextStore,
  resetText,
  seenText,
  tokenCount,
  usageStore
} from '../usage'
import {
  activateTab,
  addShell,
  addShellInNewPane,
  closeAllDocuments,
  closeAllTabs,
  closeDocumentsInPane,
  closeOtherTabs,
  closeTab,
  closeTabsInPane,
  closeTabsInPaneById,
  docTabCount,
  duplicateTabInPane,
  openFreshTabOnTask,
  documentPath,
  isDocumentTab,
  focusPane,
  openInNewShell,
  openWeb,
  openDevice,
  placeTab,
  reorganizePane,
  staleTabsInPane,
  tabProjectRef,
  tabBand,
  type ProjectRef
} from '../workspace'
import { ageNow } from '../ageClock'
import { taskOfTab } from '../taskOwners'
import {
  closeReminderFor,
  largeIdleReminderFor,
  idleTaskReminderFor,
  type CloseReminder,
  type IdleTaskReminder,
  type LargeIdleReminder
} from '../closeReminder'
import { type NamePart } from '../tabNames'
import MarkedText from './MarkedText.vue'
import ColdCacheWarning from './ColdCacheWarning.vue'
import { coldAssumed, coldWarningShown, continueCold } from '../coldTabs'
import { spanText } from '../elapsed'
import { tabKindOf, tabTitle, type TabContext } from '../tabKinds'
import { tabGlow } from '../tabGlow'
import { isWorkgroupMember, joinVendor, liveGroupsOf, openJoin } from '../workgroups'
import type { UsageWindow, WorkgroupInfo } from '../../../preload/types'
import type { DropZone, EdgeZone } from '../layoutTree'
import { currentTabDrag, startTabDrag } from '../tabDrag'
import { tabActivity } from '../tabStates'
import { tabHasBrowser, tabHasDevice } from '../tabTools'
import { deviceIcon, webIcon } from '../icons'
import { groupMembersOf, workingProjectOf } from '../workingProjects'
import { projectAt, shellFolders, shellRunning, togglePin } from '../shellMarks'
import { isShellEntry } from '../shellAgents'
import { isWindows } from '../platform'
import type { WorkspaceLayoutNode, WorkspaceTab } from '../../../preload/types'

type Leaf = Extract<WorkspaceLayoutNode, { type: 'leaf' }>

const props = defineProps<{
  leaf: Leaf
  project: ProjectRef
  focused: boolean
}>()

const TAB_MIME = 'application/x-lemongrass-doc-tab'
const EDGE_RATIO = 0.25

const activeTab = computed(() => props.leaf.tabs.find((t) => t.id === props.leaf.activeTabId))

// A tab kept from a linked sibling, or opened from its panes, reads and keeps its state in that sibling.
function tabContext(tab: WorkspaceTab): TabContext {
  return { project: tabProjectRef(props.project, tab), active: tab.id === props.leaf.activeTabId }
}

function ownerPath(tab: WorkspaceTab): string {
  return tabProjectRef(props.project, tab).path
}

const shellGroup = computed(() => {
  const active = props.leaf.tabs.find((tab) => tab.id === props.leaf.activeTabId)
  return active?.kind === 'shell' ? tabBand(props.project.id, active) : null
})

// Every shell of a sibling group names the project it works on, launched or switched there, since a group tab can
// work in any member and the launch folder alone does not say which.
const shellWorking = computed(() => {
  const active = props.leaf.tabs.find((tab) => tab.id === props.leaf.activeTabId)
  if (active?.kind !== 'shell') return undefined
  const members = groupMembersOf(props.project.id)
  if (!members) return undefined
  const launch = tabProjectRef(props.project, active)
  // A Shell tab is wherever its shell's folder is, and names no project once it leaves every member.
  const folder = isShellEntry(active.command) ? (shellFolders[active.id] ?? active.cwd) : undefined
  const inFolder = folder ? projectAt(folder, members, isWindows) : undefined
  if (folder && !inFolder) return undefined
  const working = inFolder
    ? { project: inFolder, switched: false }
    : workingProjectOf(active.id, launch.id)
  if (!working) return undefined
  const others = members.filter((p) => p.id !== working.project.id).map((p) => p.name)
  // Two names at most, so a large group keeps the tooltip to one line; the switcher lists the whole group.
  const linked =
    others.length > 2
      ? `${others.slice(0, 2).join(', ')} and ${others.length - 2} more`
      : others.join(' and ')
  const from = members.find((p) => p.id === launch.id)
  const tip = `This tab works in ${working.project.name}, linked with ${linked}.`
  return {
    project: working.project,
    tip: working.switched && from ? `${tip} It switched here from ${from.name}.` : tip
  }
})

// A Shell tab's command that runs again when lemongrass reopens: shown while a command runs, or while a restored
// pin waits for its first prompt.
const shellPin = computed(() => {
  const active = activeTab.value
  if (active?.kind !== 'shell' || !isShellEntry(active.command)) return null
  const running = shellRunning[active.id]
  if (!active.pin && !running) return null
  const command = active.pin ?? running
  return {
    tabId: active.id,
    command,
    pinned: !!active.pin,
    tip: active.pin
      ? `${command}\nRuns again when lemongrass reopens. Click to unpin.`
      : `${command}\nPin it to run it again when lemongrass reopens.`
  }
})

const shellAccount = computed(() => {
  const active = props.leaf.tabs.find((tab) => tab.id === props.leaf.activeTabId)
  if (active?.kind !== 'shell' || active.command !== 'claude') return null
  if (!active.account && accountStore.items.length === 0) return null
  return accountLabel(active.account)
})

const shellCommand = computed(() =>
  activeTab.value?.kind === 'shell' ? (activeTab.value.command ?? '') : ''
)

// The project the Wrap up line's task and the tab's marks belong to.
const shellProjectPath = computed(() =>
  activeTab.value ? tabProjectRef(props.project, activeTab.value).path : props.project.path
)

const shellContext = computed(() => {
  const active = props.leaf.tabs.find((tab) => tab.id === props.leaf.activeTabId)
  if (active?.kind !== 'shell' || !['claude', 'agy', 'codex'].includes(active.command ?? ''))
    return null
  return contextStore.tabs[active.id] ?? null
})

const shellTurns = computed(() => {
  const active = props.leaf.tabs.find((tab) => tab.id === props.leaf.activeTabId)
  if (active?.kind !== 'shell' || !['claude', 'agy', 'codex'].includes(active.command ?? ''))
    return null
  const turns = contextStore.turns[active.id]
  return turns?.length ? turns : null
})

const shellUsage = computed(() => {
  const active = props.leaf.tabs.find((tab) => tab.id === props.leaf.activeTabId)
  if (active?.kind !== 'shell') return null
  let windows: UsageWindow[] | undefined
  let seenAt = 0
  if (active.command === 'claude') {
    const usage = claudeUsage(active.account)
    windows = usage?.windows
    seenAt = usage?.seen_at ?? 0
  } else if (active.command === 'codex') {
    windows = usageStore.codex?.windows
    seenAt = usageStore.codex?.seen_at ?? 0
  } else if (active.command === 'agy') {
    windows = usageStore.agy?.windows
    seenAt = usageStore.agy?.seen_at ?? 0
  }
  if (!windows || windows.length === 0) return null
  return {
    windows: active.command === 'agy' ? compactAgyWindows(windows) : windows,
    seenAt,
    title: [...windows.map((w) => resetText(w)), seenText(seenAt)].join('\n')
  }
})

const tabBar = ref<HTMLDivElement>()

watch(
  () => props.leaf.activeTabId,
  async (tabId) => {
    await nextTick()
    tabBar.value?.querySelector(`[data-tab-id="${tabId}"]`)?.scrollIntoView({
      inline: 'nearest',
      block: 'nearest'
    })
  },
  { immediate: true }
)

function onTabDragStart(event: DragEvent, tabId: string): void {
  if (!event.dataTransfer) return
  event.dataTransfer.effectAllowed = 'copyMove'
  event.dataTransfer.setData(TAB_MIME, JSON.stringify({ paneId: props.leaf.id, tabId }))
  startTabDrag(event, event.currentTarget as HTMLElement, { paneId: props.leaf.id, tabId })
}

const bodyEl = ref<HTMLDivElement>()
const dropZone = ref<DropZone | null>(null)
const dropDuplicate = ref(false)

function isTabDrag(event: DragEvent): boolean {
  return event.dataTransfer?.types.includes(TAB_MIME) ?? false
}

function zoneAt(event: MouseEvent): DropZone {
  const rect = bodyEl.value!.getBoundingClientRect()
  const x = (event.clientX - rect.left) / rect.width
  const y = (event.clientY - rect.top) / rect.height
  const nearest = Math.min(x, 1 - x, y, 1 - y)
  if (nearest > EDGE_RATIO) return 'center'
  if (nearest === x) return 'left'
  if (nearest === 1 - x) return 'right'
  return nearest === y ? 'up' : 'down'
}

function onBodyDragOver(event: DragEvent): void {
  if (!isTabDrag(event)) return
  event.preventDefault()
  event.stopPropagation()
  dropZone.value = zoneAt(event)
  dropDuplicate.value = event.altKey
  if (event.dataTransfer) event.dataTransfer.dropEffect = event.altKey ? 'copy' : 'move'
}

function onBodyDragLeave(event: DragEvent): void {
  if (!bodyEl.value?.contains(event.relatedTarget as Node | null)) dropZone.value = null
}

function receiveDrop(event: DragEvent, zone: DropZone, index?: number): void {
  const raw = event.dataTransfer?.getData(TAB_MIME)
  if (!raw) return
  const { paneId, tabId } = JSON.parse(raw) as { paneId: string; tabId: string }
  placeTab(props.project, paneId, tabId, props.leaf.id, zone, event.altKey, index)
}

function onBodyDrop(event: DragEvent): void {
  if (!isTabDrag(event)) return
  event.preventDefault()
  event.stopPropagation()
  const zone = dropZone.value ?? 'center'
  dropZone.value = null
  receiveDrop(event, zone)
}

function stripTabs(): HTMLElement[] {
  return [...(tabBar.value?.querySelectorAll<HTMLElement>(':scope > .tab') ?? [])]
}

// Where a strip drop lands: before the first tab whose middle is right of the pointer.
function stripIndexAt(event: DragEvent): number {
  const index = stripTabs().findIndex((el) => {
    const rect = el.getBoundingClientRect()
    return event.clientX < rect.left + rect.width / 2
  })
  return index === -1 ? props.leaf.tabs.length : index
}

const insertX = ref<number | null>(null)

// The bar sits in the middle of the gap before the tab at `index`, or after the last tab. A move
// onto the dragged tab's own slot changes nothing, so it shows no bar.
function insertXAt(index: number, altKey: boolean): number | null {
  const drag = currentTabDrag()
  if (drag && !altKey && drag.paneId === props.leaf.id) {
    const from = props.leaf.tabs.findIndex((t) => t.id === drag.tabId)
    if (index === from || index === from + 1) return null
  }
  const tabs = stripTabs()
  if (tabs.length === 0 || !tabBar.value) return null
  const gap = parseFloat(getComputedStyle(tabBar.value).columnGap) || 0
  if (index < tabs.length) return tabs[index].offsetLeft - gap / 2
  const last = tabs[tabs.length - 1]
  return last.offsetLeft + last.offsetWidth + gap / 2
}

function onTabBarDragOver(event: DragEvent): void {
  if (!isTabDrag(event)) return
  event.preventDefault()
  if (event.dataTransfer) event.dataTransfer.dropEffect = event.altKey ? 'copy' : 'move'
  insertX.value = insertXAt(stripIndexAt(event), event.altKey)
}

function onTabBarDragLeave(event: DragEvent): void {
  if (!tabBar.value?.contains(event.relatedTarget as Node | null)) insertX.value = null
}

function onTabBarDrop(event: DragEvent): void {
  if (!isTabDrag(event)) return
  event.preventDefault()
  insertX.value = null
  receiveDrop(event, 'center', stripIndexAt(event))
}

function clearDropMarks(): void {
  insertX.value = null
  dropZone.value = null
}

const menu = ref<{ tabId: string; x: number; y: number } | null>(null)
const menuTab = computed(() => props.leaf.tabs.find((t) => t.id === menu.value?.tabId))
const tabMenuEl = ref<HTMLElement | null>(null)
const tabMenuStyle = useMenuPlacement(tabMenuEl, () =>
  menu.value ? pointAnchor(menu.value.x, menu.value.y) : null
)

const MENU_DIRECTIONS: { zone: EdgeZone; label: string }[] = [
  { zone: 'right', label: 'Right' },
  { zone: 'down', label: 'Below' },
  { zone: 'left', label: 'Left' },
  { zone: 'up', label: 'Above' }
]

const PANE_ICONS: Record<EdgeZone, { divider: string; fill: [number, number, number, number] }> = {
  right: { divider: 'M7 2v10', fill: [7, 2, 5.5, 10] },
  left: { divider: 'M7 2v10', fill: [1.5, 2, 5.5, 10] },
  up: { divider: 'M1.5 7h11', fill: [1.5, 2, 11, 5] },
  down: { divider: 'M1.5 7h11', fill: [1.5, 7, 11, 5] }
}

function openMenu(event: MouseEvent, tabId: string): void {
  menu.value = { tabId, x: event.clientX, y: event.clientY }
}

function menuPlace(zone: EdgeZone, duplicate: boolean): void {
  if (!menu.value) return
  placeTab(props.project, props.leaf.id, menu.value.tabId, props.leaf.id, zone, duplicate)
  menu.value = null
}

function menuDuplicate(): void {
  if (!menu.value) return
  duplicateTabInPane(props.project, props.leaf.id, menu.value.tabId)
  menu.value = null
}

function menuClose(): void {
  if (!menu.value) return
  closeTab(props.project, props.leaf.id, menu.value.tabId)
  menu.value = null
}

const TAB_ICON = [
  'M2.2 4.2h9.6c.7 0 1.2.5 1.2 1.2v5.4c0 .7-.5 1.2-1.2 1.2H2.2c-.7 0-1.2-.5-1.2-1.2V5.4c0-.7.5-1.2 1.2-1.2Z',
  'M3.5 2h3.2',
  'M5.2 6.2l3.6 3.6M8.8 6.2l-3.6 3.6'
]

const DOC_ICON = [
  'M2.5 4.5v7.3c0 .7.5 1.2 1.2 1.2h5.8',
  'M5.7 2.2h4.6c.7 0 1.2.5 1.2 1.2v6.4c0 .7-.5 1.2-1.2 1.2H5.7c-.7 0-1.2-.5-1.2-1.2V3.4c0-.7.5-1.2 1.2-1.2Z',
  'M6.7 5.1l2.6 2.6M9.3 5.1L6.7 7.7'
]

const closeActions = computed(() => {
  const paneHasDocs = props.leaf.tabs.some(isDocumentTab)
  return [
    {
      key: 'other',
      label: 'Close Other Tabs',
      icon: TAB_ICON,
      disabled: props.leaf.tabs.length < 2
    },
    { key: 'paneTabs', label: 'Close All Tabs In Pane', icon: TAB_ICON, disabled: false },
    { key: 'paneDocs', label: 'Close Documents In Pane', icon: DOC_ICON, disabled: !paneHasDocs },
    {
      key: 'allDocs',
      label: 'Close All Documents',
      icon: DOC_ICON,
      disabled: docTabCount(props.project.id) === 0
    },
    { key: 'allTabs', label: 'Close All Tabs', icon: TAB_ICON, disabled: false }
  ]
})

function runCloseAction(key: string): void {
  if (key === 'other') {
    if (props.leaf.activeTabId) closeOtherTabs(props.project, props.leaf.id, props.leaf.activeTabId)
  } else if (key === 'paneTabs') closeTabsInPane(props.project, props.leaf.id)
  else if (key === 'paneDocs') closeDocumentsInPane(props.project, props.leaf.id)
  else if (key === 'allDocs') closeAllDocuments(props.project)
  else closeAllTabs(props.project)
}

function menuCloseAction(key: string): void {
  if (!menu.value) return
  menu.value = null
  runCloseAction(key)
}

const REORGANIZE_ICON = [
  'M2 3.5h10',
  'M2 7h6.5',
  'M2 10.5h3.5',
  'M10.5 6.5v5',
  'M8.8 9.8l1.7 1.7 1.7-1.7'
]

// The pane frame with a divider, split vertically for a pane to the right, horizontally for one below.
const PANE_FRAME =
  'M3 2h8a1.5 1.5 0 0 1 1.5 1.5v7a1.5 1.5 0 0 1-1.5 1.5H3a1.5 1.5 0 0 1-1.5-1.5v-7A1.5 1.5 0 0 1 3 2z'

const paneMenuItems = computed((): MenuItem[] => [
  { key: 'shell-right', label: 'New shell to the right', icon: [PANE_FRAME, 'M7 2v10'] },
  { key: 'shell-down', label: 'New shell below', icon: [PANE_FRAME, 'M1.5 7h11'] },
  {
    key: 'reorganize',
    label: 'Reorganize',
    title: 'Shells by latest activity, each with its task documents, then the rest by last viewed',
    icon: REORGANIZE_ICON,
    disabled: props.leaf.tabs.length < 2
  }
])

function onPaneMenu(key: string): void {
  if (key === 'reorganize') void reorganizePane(props.project, props.leaf.id)
  else if (key === 'shell-right') addShellInNewPane(props.project, props.leaf.id, 'right')
  else if (key === 'shell-down') addShellInNewPane(props.project, props.leaf.id, 'down')
}

// Dismissing hides the notice for the tabs stale at that moment; a tab that goes stale later
// brings it back.
const dismissedStale = ref(new Set<string>())
const staleDocs = computed(() => staleTabsInPane(props.project.id, props.leaf.id, ageNow.value))
// Documents count from when they were last on screen, sessions from their agent's last response.
const STALE_NAMES_SHOWN = 3

// Names the tabs it means, so the human sees what Close them would close before pressing it. Tab
// labels can be model-written, so each is marked.
const staleParts = computed((): NamePart[] => {
  const tabs = staleDocs.value
  const docs = tabs.filter((tab) => tab.kind !== 'shell').length
  const sessions = tabs.length - docs
  const counts = [
    docs ? (docs === 1 ? '1 document' : `${docs} documents`) : '',
    sessions ? (sessions === 1 ? '1 session' : `${sessions} sessions`) : ''
  ].filter(Boolean)
  const verb = tabs.length === 1 ? 'has' : 'have'
  // Named as the tab strip names them, parent folder included, since bare document names repeat
  // across tasks.
  const names = tabs.slice(0, STALE_NAMES_SHOWN).map((tab) => {
    const label = tabKindOf(tab).label(tab, tabContext(tab))
    return label.prefix ? `${label.prefix} / ${label.text}` : label.text
  })
  const more = tabs.length - names.length
  const listed: NamePart[] = names.flatMap((name, i) => {
    const last = i === names.length - 1
    const joint = i === 0 ? '' : last && !more ? ' and ' : ', '
    return [{ text: joint }, { text: name, mark: true }]
  })
  return [
    { text: `In this pane, ${counts.join(' and ')} ${verb} not been used for over a day: ` },
    ...listed,
    { text: more ? ` and ${more} more.` : '.' }
  ]
})

const showStale = computed(() => staleDocs.value.some((tab) => !dismissedStale.value.has(tab.id)))

function dismissStale(): void {
  dismissedStale.value = new Set([...dismissedStale.value, ...staleDocs.value.map((tab) => tab.id)])
}

function closeStale(): void {
  closeTabsInPaneById(
    props.project,
    props.leaf.id,
    staleDocs.value.map((tab) => tab.id)
  )
}

// Reminders are tab scoped: a banner speaks only for the tab the pane is showing, and every other
// tab's reminder lives in the notification center. A dismiss holds for the reminder's idle stretch,
// named by the tab's last response, so the next stretch shows it again until the task is closed.
const dismissedReminders = ref(new Set<string>())

function reminderKey(
  kind: string,
  reminder: { tabId: string; task: string; seenAt: number }
): string {
  return `${kind}:${reminder.tabId}:${reminder.task}:${reminder.seenAt}`
}

function dismissReminder(key: string): void {
  dismissedReminders.value = new Set([...dismissedReminders.value, key])
}

// Finished every Plans item while the prompt cache is still warm: closing the task now reads the
// cached context instead of resending it at full price.
const closeReminders = computed((): CloseReminder[] => {
  const tab = activeTab.value
  if (tab?.kind !== 'shell') return []
  const reminder = closeReminderFor(ownerPath(tab), tab.id, ageNow.value)
  if (!reminder || dismissedReminders.value.has(reminderKey('close', reminder))) return []
  return [reminder]
})

// The shown tab stopped working on an unfinished task long enough ago to have been forgotten.
const idleReminders = computed((): IdleTaskReminder[] => {
  const tab = activeTab.value
  if (tab?.kind !== 'shell') return []
  const reminder = idleTaskReminderFor(ownerPath(tab), tab.id, ageNow.value)
  if (!reminder || dismissedReminders.value.has(reminderKey('idle', reminder))) return []
  return [reminder]
})

// An idle-only tab over a large context with no task reminder due.
const largeIdleReminders = computed((): LargeIdleReminder[] => {
  const tab = activeTab.value
  if (tab?.kind !== 'shell') return []
  const reminder = largeIdleReminderFor(ownerPath(tab), tab.id, ageNow.value)
  if (!reminder || dismissedReminders.value.has(reminderKey('large', { ...reminder, task: '' })))
    return []
  return [reminder]
})

function largeIdleParts(reminder: LargeIdleReminder): NamePart[] {
  return [
    { text: 'This tab' },
    {
      text: ` has sat idle ${spanText(reminder.idleMs)} over ${tokenCount(reminder.tokens)} tokens of context. Its next prompt could be costly.`
    }
  ]
}

function closeReminderParts(reminder: CloseReminder): NamePart[] {
  if (reminder.idleOnly) {
    return [
      { text: 'This tab' },
      { text: ' finished every Plans item of ' },
      { text: reminder.task, mark: true },
      { text: '. Close the task when you are ready.' }
    ]
  }
  return [
    { text: 'This tab' },
    { text: ' finished every Plans item of ' },
    { text: reminder.task, mark: true },
    { text: '. Closing the task now is still cheap.' }
  ]
}

function idleReminderParts(reminder: IdleTaskReminder): NamePart[] {
  const task = { text: reminder.task, mark: true }
  if (reminder.awaitingApproval) {
    return [
      { text: 'This tab finished ' },
      task,
      { text: '. The task is waiting for your approval.' }
    ]
  }
  const cost =
    reminder.tokens !== null
      ? ` Its context is ${tokenCount(reminder.tokens)} tokens, so the next prompt could be costly.`
      : ''
  return [
    { text: 'This tab stopped working on ' },
    task,
    { text: ` ${spanText(reminder.idleMs)} ago, but the task is not finished.${cost}` }
  ]
}

// The soft counterpart of the cold warning, for a lifetime lemongrass only assumed: the same idle
// heads up, holding nothing, and a dismiss lasts until the tab's next response.
const assumedCold = computed(() => {
  const tab = activeTab.value
  if (tab?.kind !== 'shell' || !coldAssumed(tab.id)) return null
  const context = contextStore.tabs[tab.id]
  if (!context) return null
  const task = taskOfTab(ownerPath(tab), tab.id)
  const parts: NamePart[] = [
    { text: 'This tab' },
    {
      text: ` has been idle for ${spanText(ageNow.value - context.seen_at * 1000)}. Picking it up now may cost more than usual.`
    }
  ]
  if (task) {
    // Mirrors openFreshTabOnTask, which keeps a workgroup member's shell open.
    const replaces = !isWorkgroupMember(props.project.id, tab.id)
    parts.push(
      { text: ' A new tab on ' },
      { text: task, mark: true },
      { text: replaces ? ' starts cheaper and replaces this one.' : ' starts cheaper.' }
    )
  }
  return { tabId: tab.id, task, parts }
})

function closeTask(reminder: CloseReminder): void {
  void window.api.tabSessions.closeTask(reminder.tabId, reminder.task)
  dismissReminder(reminderKey('close', reminder))
}

const copiedTabId = ref<string | null>(null)
let copiedTimer: ReturnType<typeof setTimeout> | undefined

const SHORT_TAB_ID_LENGTH = 8

async function copyTabId(tabId: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(tabId.slice(0, SHORT_TAB_ID_LENGTH))
  } catch {
    return
  }
  copiedTabId.value = tabId
  clearTimeout(copiedTimer)
  copiedTimer = setTimeout(() => (copiedTabId.value = null), 1500)
}

const menuJoinGroups = computed((): WorkgroupInfo[] | null =>
  menuTab.value && joinVendor(props.project.id, menuTab.value)
    ? liveGroupsOf(props.project.id)
    : null
)

function menuJoin(group: WorkgroupInfo): void {
  const tab = menuTab.value
  if (!tab) return
  openJoin(props.project, group, tab, tabKindOf(tab).label(tab, tabContext(tab)).text)
  menu.value = null
}

function menuCopyTabId(): void {
  if (!menu.value) return
  void copyTabId(menu.value.tabId)
  menu.value = null
}

async function copyPath(tabId: string): Promise<void> {
  const tab = props.leaf.tabs.find((t) => t.id === tabId)
  const path = tab ? documentPath(tab) : null
  if (path === null) return
  try {
    await navigator.clipboard.writeText(path)
  } catch {
    return
  }
  copiedTabId.value = tabId
  clearTimeout(copiedTimer)
  copiedTimer = setTimeout(() => (copiedTabId.value = null), 1500)
}

function menuCopyPath(): void {
  if (!menu.value) return
  void copyPath(menu.value.tabId)
  menu.value = null
}

function menuWatchBrowser(): void {
  if (!menu.value) return
  openWeb(props.project, props.leaf.id, menu.value.tabId)
  menu.value = null
}

function menuOpenInShell(): void {
  if (!menu.value) return
  openInNewShell(props.project, props.leaf.id, menu.value.tabId)
  menu.value = null
}

function dismissMenu(): void {
  menu.value = null
}

function onKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape') dismissMenu()
}

onMounted(() => {
  window.addEventListener('pointerdown', dismissMenu)
  window.addEventListener('keydown', onKeydown)
  window.addEventListener('blur', dismissMenu)
  window.addEventListener('dragend', clearDropMarks, true)
})

onBeforeUnmount(() => {
  clearTimeout(copiedTimer)
  window.removeEventListener('pointerdown', dismissMenu)
  window.removeEventListener('keydown', onKeydown)
  window.removeEventListener('blur', dismissMenu)
  window.removeEventListener('dragend', clearDropMarks, true)
})
</script>

<template>
  <div
    class="workspace-pane"
    :class="{ focused }"
    @pointerdown.capture="focusPane(project, leaf.id)"
  >
    <div class="tab-header">
      <div
        ref="tabBar"
        v-wheel-scroll-x
        class="tab-bar sk-scroll-slim"
        @dragover="onTabBarDragOver"
        @dragleave="onTabBarDragLeave"
        @drop="onTabBarDrop"
      >
        <span v-if="insertX !== null" class="tab-insert" :style="{ left: `${insertX}px` }" />
        <div
          v-for="tab in leaf.tabs"
          :key="tab.id"
          v-tip="tabTitle(tab, tabContext(tab))"
          class="tab"
          :class="{
            active: tab.id === leaf.activeTabId,
            glow: tabGlow.tabId === tab.id && tab.id !== leaf.activeTabId
          }"
          :data-tab-id="tab.id"
          draggable="true"
          @click="activateTab(project, leaf.id, tab.id)"
          @contextmenu.prevent="openMenu($event, tab.id)"
          @dragstart="onTabDragStart($event, tab.id)"
        >
          <template v-if="tabBand(project.id, tab)">
            <svg
              v-if="tabBand(project.id, tab)?.leader"
              class="tab-band-star"
              viewBox="0 0 14 14"
              :style="{ fill: tabBand(project.id, tab)?.color }"
            >
              <path d="M7 1l1.8 3.9 4.2.5-3.1 2.9.8 4.2L7 10.4 3.3 12.5l.8-4.2L1 5.4l4.2-.5z" />
            </svg>
            <span
              v-else
              class="tab-band"
              :style="{ background: tabBand(project.id, tab)?.color }"
            />
          </template>
          <!-- Only shell tabs run an agent, so only they have a hook state. -->
          <AppActivity
            v-if="tab.kind === 'shell' && tabActivity(tab.id)"
            :state="tabActivity(tab.id)!"
          />
          <TabIcon
            v-else-if="tabKindOf(tab).icon.length"
            :shapes="tabKindOf(tab).icon"
            :mark="tabKindOf(tab).mark?.(tab)"
          />
          <!-- What the shell's agent is driving right now; each opens the tab that shows it. -->
          <template v-if="tab.kind === 'shell'">
            <AppTabAction
              v-if="tabHasBrowser(tab.id)"
              label="Browser open. Click to watch it."
              @click="openWeb(project, leaf.id, tab.id)"
            >
              <TabIcon :shapes="webIcon" />
            </AppTabAction>
            <AppTabAction
              v-if="tabHasDevice(tab.id)"
              label="Phone in use. Click to open Device."
              @click="openDevice(project)"
            >
              <TabIcon :shapes="deviceIcon" />
            </AppTabAction>
          </template>
          <span class="tab-label">
            <span v-if="tabKindOf(tab).label(tab, tabContext(tab)).prefix" class="tab-parent">
              {{ tabKindOf(tab).label(tab, tabContext(tab)).prefix }} /
            </span>
            {{ tabKindOf(tab).label(tab, tabContext(tab)).text }}
          </span>
          <!-- Unsaved edits: a dot until hovered, and a second click to close without saving. -->
          <AppTabClose
            :label="`Close ${tabKindOf(tab).label(tab, tabContext(tab)).text}`"
            :dirty="tabKindOf(tab).label(tab, tabContext(tab)).dirty"
            @close="closeTab(project, leaf.id, tab.id)"
          />
        </div>
      </div>

      <div class="pane-actions">
        <span class="action-divider" />
        <AppIconButton
          icon="plus"
          label="New shell"
          size="sm"
          class="new-shell"
          @click="addShell(project, leaf.id)"
        />
        <template v-if="activeTab && isDocumentTab(activeTab)">
          <AppIconButton
            label="Read in a new shell"
            size="sm"
            @click="openInNewShell(project, leaf.id, activeTab.id)"
          >
            <svg
              viewBox="0 0 14 14"
              fill="none"
              stroke="currentColor"
              stroke-width="1.2"
              stroke-linecap="round"
              stroke-linejoin="round"
            >
              <path d="M2.5 4.5l3 2.5-3 2.5M7 10h4.5" />
            </svg>
          </AppIconButton>
          <AppIconButton
            :icon="copiedTabId === activeTab.id ? 'check' : 'copy'"
            :label="copiedTabId === activeTab.id ? 'Copied' : 'Copy path'"
            size="sm"
            @click="copyPath(activeTab.id)"
          />
        </template>
        <AppMenuButton size="sm" :items="paneMenuItems" label="Pane menu" @select="onPaneMenu">
          <svg viewBox="0 0 14 14" fill="currentColor" stroke="none">
            <circle cx="3" cy="7" r="1.1" />
            <circle cx="7" cy="7" r="1.1" />
            <circle cx="11" cy="7" r="1.1" />
          </svg>
        </AppMenuButton>
      </div>
    </div>

    <div
      ref="bodyEl"
      class="pane-body"
      :class="{ glow: !!tabGlow.tabId && tabGlow.tabId === leaf.activeTabId }"
      @dragover.capture="onBodyDragOver"
      @dragleave="onBodyDragLeave"
      @drop.capture="onBodyDrop"
    >
      <template v-for="tab in leaf.tabs" :key="tab.id">
        <component
          :is="tabKindOf(tab).body"
          v-if="tabKindOf(tab).keepAlive || tab.id === leaf.activeTabId"
          v-show="tab.id === leaf.activeTabId || tabKindOf(tab).keepLayout?.(tab)"
          :class="{ 'tab-behind': tabKindOf(tab).keepLayout?.(tab) && tab.id !== leaf.activeTabId }"
          v-bind="tabKindOf(tab).bodyProps(tab, tabContext(tab))"
        />
      </template>

      <ColdCacheWarning
        v-if="activeTab?.kind === 'shell' && coldWarningShown(activeTab.id)"
        :key="activeTab.id"
        :tab-id="activeTab.id"
        :pane-id="leaf.id"
        :project="project"
      />

      <!-- Floats over the top of the body, so a notice never moves the terminal under it. -->
      <div
        v-if="
          closeReminders.length ||
          idleReminders.length ||
          largeIdleReminders.length ||
          showStale ||
          assumedCold
        "
        class="pane-notices"
      >
        <div v-if="assumedCold">
          <AppBanner tone="info" floating>
            <MarkedText :parts="assumedCold.parts" capitalize />
            <template #actions>
              <AppButton
                v-if="assumedCold.task"
                size="sm"
                variant="ghost"
                @click="openFreshTabOnTask(project, assumedCold.tabId, assumedCold.task)"
              >
                New tab
              </AppButton>
              <AppIconButton
                icon="close"
                label="Dismiss"
                size="sm"
                @click="continueCold(assumedCold.tabId)"
              />
            </template>
          </AppBanner>
        </div>
        <div v-for="reminder in closeReminders" :key="reminder.tabId">
          <AppBanner tone="info" floating>
            <MarkedText :parts="closeReminderParts(reminder)" capitalize />
            <template #actions>
              <AppButton size="sm" variant="primary" @click="closeTask(reminder)">
                Close task
              </AppButton>
              <AppIconButton
                icon="close"
                label="Dismiss"
                size="sm"
                @click="dismissReminder(reminderKey('close', reminder))"
              />
            </template>
          </AppBanner>
        </div>
        <div v-for="reminder in idleReminders" :key="`idle-${reminder.tabId}`">
          <AppBanner tone="info" floating>
            <MarkedText :parts="idleReminderParts(reminder)" capitalize />
            <template #actions>
              <AppIconButton
                icon="close"
                label="Dismiss"
                size="sm"
                @click="dismissReminder(reminderKey('idle', reminder))"
              />
            </template>
          </AppBanner>
        </div>
        <div v-for="reminder in largeIdleReminders" :key="`large-${reminder.tabId}`">
          <AppBanner tone="info" floating>
            <MarkedText :parts="largeIdleParts(reminder)" capitalize />
            <template #actions>
              <AppIconButton
                icon="close"
                label="Dismiss"
                size="sm"
                @click="dismissReminder(reminderKey('large', { ...reminder, task: '' }))"
              />
            </template>
          </AppBanner>
        </div>

        <div v-if="showStale">
          <AppBanner tone="info" floating>
            <MarkedText :parts="staleParts" />
            <template #actions>
              <AppConfirmButton variant="ghost" size="sm" @confirm="closeStale">
                Close them
              </AppConfirmButton>
              <AppIconButton icon="close" label="Dismiss" size="sm" @click="dismissStale" />
            </template>
          </AppBanner>
        </div>
      </div>

      <div v-if="dropZone" class="drop-overlay" :class="dropZone">
        <span v-if="dropDuplicate" class="drop-copy">Copy</span>
      </div>
    </div>

    <div
      v-if="
        shellGroup ||
        shellWorking ||
        shellPin ||
        shellAccount ||
        shellUsage ||
        shellContext ||
        shellTurns
      "
      class="group-strip"
    >
      <span v-if="shellAccount" v-tip="`Account: ${shellAccount}`" class="strip-item">
        <StripIcon name="account" />
        {{ shellAccount }}
      </span>
      <span
        v-if="shellGroup"
        v-tip="`Workgroup: ${shellGroup.groupName}${shellGroup.leader ? ', leader' : ''}`"
        class="strip-item"
      >
        <StripIcon name="workgroup" />
        <span class="strip-group" :style="{ '--group-color': shellGroup.color }">
          <svg v-if="shellGroup.leader" class="strip-group-star" viewBox="0 0 14 14">
            <path d="M7 1l1.8 3.9 4.2.5-3.1 2.9.8 4.2L7 10.4 3.3 12.5l.8-4.2L1 5.4l4.2-.5z" />
          </svg>
          {{ shellGroup.groupName }}
        </span>
      </span>
      <span v-if="shellWorking" v-tip="shellWorking.tip" class="strip-item">
        <StripIcon name="home" />
        {{ shellWorking.project.name }}
      </span>
      <span v-if="shellPin" class="strip-item">
        <AppIconButton
          size="xs"
          :pressed="shellPin.pinned"
          :label="shellPin.pinned ? 'Unpin command' : 'Pin command'"
          :title="shellPin.tip"
          @click="togglePin(shellPin.tabId)"
        >
          <!-- The glyph takes the button's color, so a pinned command reads amber on the pressed fill. -->
          <StripIcon name="pin" inherit />
        </AppIconButton>
        <span class="strip-command">{{ shellPin.command }}</span>
      </span>
      <span v-if="shellUsage" v-tip="shellUsage.title" class="strip-item">
        <StripIcon name="usage" />
        <UsageMeters
          :windows="shellUsage.windows"
          :seen-at="shellUsage.seenAt"
          :tooltip="shellUsage.title"
          compact
        />
      </span>
      <span v-if="shellContext" class="strip-item">
        <StripIcon name="context" />
        <ContextMeter
          :context="shellContext"
          :tab-id="leaf.activeTabId ?? ''"
          :project-path="shellProjectPath"
          :command="shellCommand"
        />
      </span>
      <span v-if="shellTurns" class="strip-item">
        <StripIcon name="cache" />
        <CacheRateMeter :turns="shellTurns" />
      </span>
    </div>

    <div
      v-if="menu && menuTab"
      ref="tabMenuEl"
      class="tab-menu"
      :style="tabMenuStyle"
      @pointerdown.stop
    >
      <p class="menu-heading">Move to new pane</p>
      <button
        v-for="direction in MENU_DIRECTIONS"
        :key="`move-${direction.zone}`"
        class="menu-item"
        :disabled="leaf.tabs.length === 1"
        @click="menuPlace(direction.zone, false)"
      >
        <svg
          class="menu-icon"
          width="14"
          height="14"
          viewBox="0 0 14 14"
          fill="none"
          stroke="currentColor"
          stroke-width="1.2"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <rect x="1.5" y="2" width="11" height="10" rx="1.5" />
          <path :d="PANE_ICONS[direction.zone].divider" />
          <rect
            :x="PANE_ICONS[direction.zone].fill[0]"
            :y="PANE_ICONS[direction.zone].fill[1]"
            :width="PANE_ICONS[direction.zone].fill[2]"
            :height="PANE_ICONS[direction.zone].fill[3]"
            fill="currentColor"
            fill-opacity="0.35"
            stroke="none"
          />
        </svg>
        {{ direction.label }}
      </button>
      <template v-if="isDocumentTab(menuTab)">
        <template v-if="menuTab.kind === 'gallery'">
          <div class="menu-divider" />
          <button class="menu-item" @click="menuDuplicate">
            <svg
              class="menu-icon"
              width="14"
              height="14"
              viewBox="0 0 14 14"
              fill="none"
              stroke="currentColor"
              stroke-width="1.2"
              stroke-linecap="round"
              stroke-linejoin="round"
            >
              <rect x="4.5" y="4.5" width="7.5" height="7.5" rx="1.2" />
              <path
                d="M9.5 4.5V3.2A1.2 1.2 0 0 0 8.3 2H3.2A1.2 1.2 0 0 0 2 3.2v5.1a1.2 1.2 0 0 0 1.2 1.2h1.3"
              />
            </svg>
            Duplicate
          </button>
        </template>
        <p class="menu-heading">Duplicate into new pane</p>
        <button
          v-for="direction in MENU_DIRECTIONS"
          :key="`split-${direction.zone}`"
          class="menu-item"
          @click="menuPlace(direction.zone, true)"
        >
          <svg
            class="menu-icon"
            width="14"
            height="14"
            viewBox="0 0 14 14"
            fill="none"
            stroke="currentColor"
            stroke-width="1.2"
            stroke-linecap="round"
            stroke-linejoin="round"
          >
            <rect x="1.5" y="2" width="11" height="10" rx="1.5" />
            <path :d="PANE_ICONS[direction.zone].divider" />
          </svg>
          {{ direction.label }}
        </button>
        <div class="menu-divider" />
        <button class="menu-item" @click="menuOpenInShell">
          <svg
            class="menu-icon"
            width="14"
            height="14"
            viewBox="0 0 14 14"
            fill="none"
            stroke="currentColor"
            stroke-width="1.2"
            stroke-linecap="round"
            stroke-linejoin="round"
          >
            <path d="M2.5 4.5l3 2.5-3 2.5M7 10h4.5" />
          </svg>
          Read in a new shell
        </button>
        <button class="menu-item" @click="menuCopyPath">
          <AppIcon class="menu-icon" name="copy" :size="14" />
          Copy path
        </button>
      </template>
      <button v-else-if="menuTab.kind === 'shell'" class="menu-item" @click="menuCopyTabId">
        <AppIcon class="menu-icon" name="copy" :size="14" />
        Copy tab id
      </button>
      <button v-if="menuTab.kind === 'shell'" class="menu-item" @click="menuWatchBrowser">
        <svg
          class="menu-icon"
          width="14"
          height="14"
          viewBox="0 0 14 14"
          fill="none"
          stroke="currentColor"
          stroke-width="1.2"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <circle cx="7" cy="7" r="5.2" />
          <path
            d="M1.8 7h10.4M7 1.8c-1.6 1.6-2.4 3.3-2.4 5.2s.8 3.6 2.4 5.2c1.6-1.6 2.4-3.3 2.4-5.2S8.6 3.4 7 1.8Z"
          />
        </svg>
        Watch browser
      </button>
      <template v-if="menuJoinGroups">
        <div class="menu-divider" />
        <p class="menu-heading">Add to workgroup</p>
        <button
          v-for="group in menuJoinGroups"
          :key="`join-${group.id}`"
          class="menu-item"
          @click="menuJoin(group)"
        >
          {{ group.name }}
        </button>
        <button v-if="!menuJoinGroups.length" class="menu-item" disabled>No live workgroup</button>
      </template>
      <div class="menu-divider" />
      <AppConfirmButton
        v-for="action in closeActions"
        :key="action.key"
        class="menu-item"
        :disabled="action.disabled"
        @confirm="menuCloseAction(action.key)"
      >
        <svg
          class="menu-icon"
          width="14"
          height="14"
          viewBox="0 0 14 14"
          fill="none"
          stroke="currentColor"
          stroke-width="1.2"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <path v-for="d in action.icon" :key="d" :d="d" />
        </svg>
        {{ action.label }}
      </AppConfirmButton>
      <div class="menu-divider" />
      <button class="menu-item" @click="menuClose">
        <AppIcon class="menu-icon" name="close" :size="14" />
        Close tab
      </button>
    </div>
  </div>
</template>

<style scoped>
.workspace-pane {
  height: 100%;
  width: 100%;
  min-height: 0;
  min-width: 0;
  display: flex;
  flex-direction: column;
}

.tab-header {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  min-width: 0;
}

.workspace-pane.focused .tab-header {
  box-shadow: inset 0 -1px 0 var(--color-amber);
}

.pane-actions {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: var(--space-1);
  padding: var(--space-3) var(--space-4) var(--space-2) 0;
}

.pane-notices {
  position: absolute;
  top: var(--space-2);
  left: var(--space-4);
  right: var(--space-4);
  z-index: 21;
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

/* New shell acts on the pane and the document actions after it on the open tab, so a wider gap
   stands in for a divider there; the header's one divider is at the tab strip. */
.new-shell {
  margin-right: var(--space-1);
}

.action-divider {
  width: 1px;
  height: 16px;
  margin: 0 var(--space-1);
  background: var(--color-border-default);
}

/* The strip stops short of the pane's buttons, which open with a divider, so a tab scrolled up
   to the edge is clipped in open space instead of running into the + as if it owned it. */
.tab-bar {
  position: relative;
  flex: 1;
  min-width: 0;
  margin-right: var(--space-3);
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-3) var(--space-4) var(--space-2);
  overflow-x: auto;
  overflow-y: hidden;
}

/* Where a dragged tab lands on the strip. Inside the scrolling strip so it scrolls with the tabs. */
.tab-insert {
  position: absolute;
  top: var(--space-3);
  bottom: var(--space-2);
  width: 2px;
  margin-left: -1px;
  border-radius: var(--radius-pill);
  background: var(--color-amber);
  pointer-events: none;
}

.tab {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: var(--space-2);
  max-width: 260px;
  padding: var(--space-2) var(--space-4);
  border-radius: var(--radius-pill);
  color: var(--color-fg-secondary);
  font-family: var(--font-body);
  font-size: var(--text-sm);
  cursor: pointer;
  transition: background var(--duration-fast) var(--ease-out);
}

.tab:hover {
  background: var(--color-surface-1);
}

.tab.active {
  /* Muted text reads as secondary on this tint, keeping it above its contrast floor. */
  --color-fg-muted: var(--color-fg-secondary);
  background: var(--color-amber-muted);
  color: var(--color-fg-accent);
}

.tab.active .tab-parent {
  color: var(--color-amber-dim);
}

.tab-band {
  flex-shrink: 0;
  width: 3px;
  height: 14px;
  border-radius: var(--radius-pill);
}

.tab-band-star {
  flex-shrink: 0;
  width: 13px;
  height: 13px;
}

.group-strip {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: var(--space-6);
  padding: var(--space-1) var(--space-4);
  color: var(--color-fg-secondary);
  font-family: var(--font-body);
  font-size: var(--text-xs);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.strip-item {
  display: flex;
  align-items: center;
  gap: var(--space-2);
}

.strip-command {
  overflow: hidden;
  font-family: var(--font-mono);
  text-overflow: ellipsis;
}

.strip-group {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  padding: 0 var(--space-2);
  border-radius: var(--radius-pill);
  background: color-mix(in srgb, var(--group-color) 28%, transparent);
  color: var(--color-fg-primary);
}

.strip-group-star {
  flex-shrink: 0;
  width: 10px;
  height: 10px;
  fill: var(--group-color);
}

.tab-label {
  min-width: 3ch;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.tab-parent {
  color: var(--color-fg-muted);
}

.pane-body {
  position: relative;
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

/* A picker row is pointing at this pane's tab. Drawn over the body, since a terminal fills it.
   Jade, as the go action it leads to; amber stays for focus. */
.pane-body.glow::after {
  content: '';
  position: absolute;
  inset: 0;
  z-index: 5;
  pointer-events: none;
  box-shadow:
    inset 0 0 0 2px var(--color-jade),
    inset 0 0 24px var(--color-jade-muted);
}

.tab.glow {
  /* Muted text reads as secondary on this tint, keeping it above its contrast floor. */
  --color-fg-muted: var(--color-fg-secondary);
  background: var(--color-jade-muted);
  box-shadow: inset 0 0 0 1px var(--color-jade);
}

/* Keeps the pane's size for the fit but sits out of view. xterm pauses drawing only when its own
   IntersectionObserver sees the terminal off screen, which visibility alone does not do. A
   transform moves the box without changing the size the fit reads. */
.pane-body > .tab-behind {
  position: absolute;
  inset: 0;
  visibility: hidden;
  pointer-events: none;
  transform: translateX(-200vw);
}

.drop-overlay {
  position: absolute;
  z-index: 5;
  pointer-events: none;
  background: var(--color-amber-muted);
  border: 2px solid var(--color-amber);
  border-radius: var(--radius-lg);
  display: flex;
  align-items: flex-start;
  justify-content: flex-end;
}

.drop-overlay.center {
  inset: 0;
}
.drop-overlay.left {
  inset: 0 50% 0 0;
}
.drop-overlay.right {
  inset: 0 0 0 50%;
}
.drop-overlay.up {
  inset: 0 0 50% 0;
}
.drop-overlay.down {
  inset: 50% 0 0 0;
}

.drop-copy {
  margin: var(--space-2);
  padding: var(--space-1) var(--space-2);
  background: var(--color-amber);
  color: var(--color-bg-primary);
  border-radius: var(--radius-sm);
  font-size: var(--text-xs);
  font-weight: var(--weight-semibold);
}

.tab-menu {
  position: fixed;
  /* Its natural width, so a menu near the window's edge moves instead of squeezing. */
  width: max-content;
  white-space: nowrap;
  z-index: 50;
  min-width: 160px;
  padding: var(--space-2);
  background: var(--layer-float);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-lg);
}

.menu-heading {
  padding: var(--space-1) var(--space-2);
  color: var(--color-fg-muted);
  font-size: var(--text-xs);
}

.menu-item {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  width: 100%;
  padding: var(--space-1) var(--space-3);
  background: transparent;
  border: none;
  border-radius: var(--radius-sm);
  color: var(--color-fg-primary);
  font-family: var(--font-body);
  font-size: var(--text-sm);
  text-align: left;
  cursor: pointer;
  transition:
    background var(--duration-fast) var(--ease-out),
    color var(--duration-fast) var(--ease-out);
}

.menu-icon {
  flex-shrink: 0;
  color: var(--color-fg-secondary);
}

.menu-item:hover:not(:disabled) {
  background: var(--layer-float-hover);
}

.menu-item:hover:not(:disabled) .menu-icon {
  color: var(--color-fg-primary);
}

.menu-item:disabled {
  color: var(--color-fg-muted);
  cursor: default;
}

.menu-divider {
  height: 1px;
  margin: var(--space-2) 0;
  background: var(--color-border-subtle);
}
</style>

<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script setup lang="ts">
// Not AppSwitcher: each row carries a second line and its own delete action, which a button row of
// AppSwitcher cannot hold. The dropdown renders in body for the same reason AppSwitcher's does.
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  AppBadge,
  AppBanner,
  AppContextMenu,
  AppIcon,
  AppIconButton,
  AppInput,
  AppMonogram,
  type AppInputHandle,
  type MenuAnchor,
  type MenuItem,
  placeFloat,
  pointAnchor,
  placementStyle
} from '@sankasten'
import MarkedText from './MarkedText.vue'
import { useProjectDelete } from '../projectDelete'
import { projectHue } from '../projectHues'
import { groupedOrder, groupOf, linkTarget, siblingsOf } from '../projectGroups'
import { decoupleParts } from '../groupCopy'
import { shellTabIds } from '../workspace'
import type { NamePart } from '../tabNames'
import type { Project } from '../../../preload/types'

const props = defineProps<{
  projects: Project[]
  activeProjectId: string | null
  // Decouples a sibling or dissolves the group of an anchor; resolves to lgrassd's refusal, or null once done.
  leave: (projectId: string) => Promise<string | null>
}>()

const emit = defineEmits<{
  select: [id: string]
  add: []
  deleted: [id: string]
  // The armed Link opens the link dialog, which runs the link once the human picks the tabs to keep.
  link: [anchorId: string, siblingId: string]
}>()

const GAP = 8

const open = ref(false)
const rootRef = ref<HTMLElement | null>(null)
const triggerRef = ref<HTMLElement | null>(null)
const dropdownRef = ref<HTMLElement | null>(null)
const listRef = ref<HTMLElement | null>(null)
const searchRef = ref<AppInputHandle | null>(null)
const query = ref('')
const highlighted = ref(0)
const dropdownStyle = ref<Record<string, string>>({})
const placed = ref(false)
// Live shells are reread on every opening.
const { refreshLiveShells, refusal: deleteRefusal, remove: removeProject } = useProjectDelete()
const home = ref('')
let naturalHeight = 0

// The row's second line is only the folder the project sits in, with ~ for home: the name is already
// on the first line, and the parent is what tells two same-named projects apart.
function parentLabel(path: string): string {
  const cut = Math.max(path.lastIndexOf('/'), path.lastIndexOf('\\'))
  const parent = cut > 0 ? path.slice(0, cut) : path
  const h = home.value
  if (!h) return parent
  if (parent === h) return '~'
  return parent.startsWith(h + '/') || parent.startsWith(h + '\\')
    ? '~' + parent.slice(h.length)
    : parent
}

const activeProject = computed(() => props.projects.find((p) => p.id === props.activeProjectId))
const activeLabel = computed(() => activeProject.value?.name ?? 'No project')

// A linked group stays together, its anchor first and its siblings under it.
const rows = computed(() => groupedOrder(props.projects))

const shownRows = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return rows.value
  return rows.value.filter(
    ({ project: p }) => p.name.toLowerCase().includes(q) || p.path.toLowerCase().includes(q)
  )
})

const shown = computed(() => shownRows.value.map((row) => row.project))

// The row whose actions menu is open, where the menu opens from, and what its decouple confirm says.
const actionsFor = ref<string | null>(null)
const menuAnchor = ref<MenuAnchor | null>(null)
const decoupleText = ref<NamePart[] | null>(null)
// A refused decouple or dissolve, shown in the menu it was clicked in until the menu closes.
const actionError = ref('')
// The menu closes on the pointerdown that starts a click on its own toggle, so that click must not
// reopen it. Set before the menu's own pointerdown listener runs, since this one is registered first.
let closedFor: string | null = null
const MENU_GAP = 4

function onPointerDownFirst(event: PointerEvent): void {
  const toggle = (event.target as Element).closest('[data-actions-for]')
  const id = toggle?.getAttribute('data-actions-for') ?? null
  closedFor = id && id === actionsFor.value ? id : null
}
const leaving = ref(false)

function linkAnchor(project: Project): Project | undefined {
  return linkTarget(props.projects, props.activeProjectId, project.id)
}

function hasActions(project: Project): boolean {
  return !!linkAnchor(project) || !!groupOf(props.projects, project.id)
}

// Tabs whose working project is one of the leaving projects lose access to it; tabs launched there go home with
// it, so they are not counted.
async function loadDecoupleText(project: Project): Promise<void> {
  decoupleText.value = null
  const group = groupOf(props.projects, project.id)
  if (!group) return
  const leaving =
    project.id === group.anchor.id ? siblingsOf(props.projects, project.id) : [project]
  const leavingIds = new Set(leaving.map((p) => p.id))
  const working = await window.api.projects.working(shellTabIds(group.anchor.id))
  const tabs = Object.keys(working).filter((tabId) => leavingIds.has(working[tabId]))
  const owners = await Promise.all(leaving.map((p) => window.api.projects.owners(p.id)))
  const tasks = [
    ...new Set(owners.flatMap((map) => tabs.flatMap((tabId) => (map[tabId] ? [map[tabId]] : []))))
  ]
  if (actionsFor.value !== project.id) return
  decoupleText.value = decoupleParts(
    leaving.map((p) => p.name),
    tabs.length,
    tasks
  )
}

function openActions(project: Project, anchor: MenuAnchor): void {
  actionsFor.value = project.id
  menuAnchor.value = anchor
  actionError.value = ''
  void loadDecoupleText(project)
}

// From the toggle the menu hangs under it, right edges aligned, and goes above when there is no room below.
function toggleActions(project: Project, event: MouseEvent): void {
  if (closedFor === project.id) {
    closedFor = null
    return
  }
  const rect = (event.currentTarget as HTMLElement).getBoundingClientRect()
  openActions(project, {
    x: { start: rect.left, end: rect.right, prefer: 'backward' },
    y: { start: rect.bottom + MENU_GAP, end: rect.top - MENU_GAP }
  })
}

function openActionsAt(project: Project, event: MouseEvent): void {
  if (!hasActions(project)) return
  event.preventDefault()
  openActions(project, pointAnchor(event.clientX, event.clientY))
}

function closeActions(): void {
  actionsFor.value = null
}

const menuProject = computed(() => props.projects.find((p) => p.id === actionsFor.value))
const menuRole = computed(() => {
  const project = menuProject.value
  const group = project && groupOf(props.projects, project.id)
  if (!group) return 'single'
  return group.anchor.id === project.id ? 'anchor' : 'sibling'
})
const menuLinksTo = computed(() => menuProject.value && linkAnchor(menuProject.value))

const menuItems = computed<MenuItem[]>(() => {
  const project = menuProject.value
  if (!project) return []
  const anchor = menuLinksTo.value
  if (anchor) {
    return [
      {
        key: 'link',
        label: `Link to ${anchor.name}`,
        confirm: true,
        confirmLabel: 'Click again to link. Next you pick which tabs stay open.',
        confirmTone: 'jade'
      }
    ]
  }
  if (menuRole.value === 'single') return []
  const anchorRow = menuRole.value === 'anchor'
  return [
    {
      key: 'leave',
      label: anchorRow ? 'Dissolve group' : 'Decouple',
      confirm: true,
      disabled: leaving.value,
      confirmLabel: anchorRow
        ? 'Click again to dissolve the group.'
        : `Click again to decouple ${project.name}.`
    }
  ]
})

function onMenuSelect(key: string): void {
  const project = menuProject.value
  if (!project) return
  if (key === 'link') confirmLink(project)
  else if (key === 'leave') void confirmDecouple(project)
}

function confirmLink(project: Project): void {
  const anchor = linkAnchor(project)
  open.value = false
  if (anchor) emit('link', anchor.id, project.id)
}

async function confirmDecouple(project: Project): Promise<void> {
  leaving.value = true
  actionError.value = ''
  try {
    const refusal = await props.leave(project.id)
    if (refusal) actionError.value = refusal
    else open.value = false
  } finally {
    leaving.value = false
  }
}

watch(shown, () => {
  highlighted.value = Math.min(highlighted.value, Math.max(shown.value.length - 1, 0))
})

function place(): void {
  const trigger = triggerRef.value
  const dropdown = dropdownRef.value
  if (!trigger || !dropdown) return
  const p = placeFloat(trigger.getBoundingClientRect(), dropdown.offsetWidth, naturalHeight, GAP)
  dropdownStyle.value = placementStyle(p)
  placed.value = true
}

function listen(on: boolean): void {
  const method = on ? 'addEventListener' : 'removeEventListener'
  window[method]('resize', place)
  document[method]('scroll', place, true)
}

watch(open, (isOpen) => listen(isOpen))

async function toggleOpen(): Promise<void> {
  if (open.value) {
    open.value = false
    return
  }
  query.value = ''
  actionsFor.value = null
  const active = shown.value.findIndex((p) => p.id === props.activeProjectId)
  highlighted.value = Math.max(active, 0)
  placed.value = false
  dropdownStyle.value = {}
  open.value = true
  void refreshLiveShells()
  await nextTick()
  naturalHeight = dropdownRef.value?.offsetHeight ?? 0
  place()
  searchRef.value?.focus()
  scrollHighlightedIntoView()
}

function pick(id: string): void {
  emit('select', id)
  open.value = false
}

function pickAdd(): void {
  emit('add')
  open.value = false
}

function scrollHighlightedIntoView(): void {
  const row = listRef.value?.querySelectorAll('.project-row')[highlighted.value]
  row?.scrollIntoView({ block: 'nearest' })
}

function move(step: number): void {
  if (shown.value.length === 0) return
  highlighted.value = (highlighted.value + step + shown.value.length) % shown.value.length
  void nextTick(scrollHighlightedIntoView)
}

function pickHighlighted(): void {
  const project = shown.value[highlighted.value]
  if (project) pick(project.id)
}

async function remove(id: string): Promise<void> {
  if (await removeProject(id)) emit('deleted', id)
}

function onDocumentClickOutside(event: MouseEvent): void {
  if (!open.value) return
  const target = event.target as Node
  if (rootRef.value?.contains(target) || dropdownRef.value?.contains(target)) return
  open.value = false
}

onMounted(async () => {
  document.addEventListener('click', onDocumentClickOutside, true)
  window.addEventListener('pointerdown', onPointerDownFirst, true)
  home.value = await window.api.projects.home()
})
onBeforeUnmount(() => {
  document.removeEventListener('click', onDocumentClickOutside, true)
  window.removeEventListener('pointerdown', onPointerDownFirst, true)
  listen(false)
})
</script>

<template>
  <div ref="rootRef" class="project-switcher">
    <button
      ref="triggerRef"
      type="button"
      class="sk-plain-trigger trigger"
      :style="activeProject && { '--trigger-hue': `var(--color-${projectHue(activeProject)})` }"
      :aria-expanded="open"
      @click="toggleOpen"
    >
      <AppMonogram
        v-if="activeProject"
        :name="activeProject.name"
        :hue="projectHue(activeProject)"
      />
      <span class="trigger-label">{{ activeLabel }}</span>
      <AppIcon class="sk-trigger-caret" name="chevronDown" :size="9" />
    </button>

    <Teleport to="body">
      <div
        v-if="open"
        ref="dropdownRef"
        class="dropdown sk-float"
        :class="{ placed }"
        :style="dropdownStyle"
      >
        <AppInput
          ref="searchRef"
          v-model="query"
          class="search"
          icon="search"
          size="sm"
          spellcheck="false"
          placeholder="Search projects"
          @keydown.down.prevent="move(1)"
          @keydown.up.prevent="move(-1)"
          @keydown.enter.prevent="pickHighlighted"
          @keydown.escape="open = false"
        />
        <div ref="listRef" class="project-list" role="listbox">
          <template v-for="({ project, role }, i) in shownRows" :key="project.id">
            <div
              class="project-row"
              role="option"
              :aria-selected="project.id === activeProjectId"
              :class="{
                'is-active': project.id === activeProjectId,
                'is-highlighted': i === highlighted,
                'is-sibling': role === 'sibling'
              }"
              @mouseenter="highlighted = i"
              @contextmenu="openActionsAt(project, $event)"
            >
              <button
                type="button"
                class="project-pick"
                :title="project.path"
                @click="pick(project.id)"
              >
                <span class="active-dot" aria-hidden="true" />
                <AppMonogram :name="project.name" :hue="projectHue(project)" />
                <span class="project-text">
                  <span class="project-name">{{ project.name }}</span>
                  <span class="project-path">{{ parentLabel(project.path) }}</span>
                </span>
                <AppBadge
                  v-if="role === 'anchor'"
                  class="anchor-badge"
                  tone="neutral"
                  size="sm"
                  title="Every new tab of the group starts here"
                >
                  Anchor
                </AppBadge>
              </button>
              <AppIconButton
                v-if="hasActions(project)"
                class="row-action"
                label="Project actions"
                :data-actions-for="project.id"
                size="xs"
                :pressed="actionsFor === project.id"
                @click="toggleActions(project, $event)"
              >
                <svg viewBox="0 0 14 14" fill="currentColor" stroke="none">
                  <circle cx="3" cy="7" r="1.1" />
                  <circle cx="7" cy="7" r="1.1" />
                  <circle cx="11" cy="7" r="1.1" />
                </svg>
              </AppIconButton>
              <AppIconButton
                v-if="deleteRefusal(project.id)"
                class="delete"
                icon="trash"
                label="Delete project"
                size="xs"
                :title="deleteRefusal(project.id)"
                disabled
              />
              <AppIconButton
                v-else
                :key="project.id"
                class="delete"
                icon="trash"
                label="Delete project"
                size="xs"
                tone="danger"
                confirm
                confirm-label="Click again to delete. The folder is not touched, and lemongrass keeps its data for 30 days."
                @confirm="remove(project.id)"
              />
            </div>
          </template>
          <p v-if="projects.length === 0" class="sk-menu-empty">No projects yet.</p>
          <p v-else-if="shown.length === 0" class="sk-menu-empty">No match.</p>
        </div>
        <button type="button" class="add-item" @click="pickAdd">
          <span class="icon">+</span>
          <span>Add project</span>
        </button>
        <!-- Inside the dropdown, so its clicks count as inside and the switcher stays open behind it. -->
        <AppContextMenu
          v-if="actionsFor && menuAnchor && menuItems.length"
          :anchor="menuAnchor"
          :items="menuItems"
          @select="onMenuSelect"
          @close="closeActions"
        >
          <template v-if="!menuLinksTo" #note>
            <AppBanner v-if="actionError" tone="danger">{{ actionError }}</AppBanner>
            <p class="menu-note-text">
              <MarkedText v-if="decoupleText" :parts="decoupleText" />
              <template v-else>Checking the tabs working on it.</template>
            </p>
          </template>
        </AppContextMenu>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.project-switcher {
  position: relative;
}

/* The project in the header carries more weight than a plain trigger: the full text color and
   semibold, so it holds its own beside the wordmark. */
.trigger {
  /* Over the header's gradient in the project's hue, so hovering or opening it deepens that hue
     rather than laying a grey patch on it. Opaque, mixed into the surface like the gradient. */
  --plain-trigger-fill: color-mix(
    in oklch,
    var(--trigger-hue, var(--color-amber)) 24%,
    var(--color-surface-1)
  );
  color: var(--color-fg-primary);
  font-weight: var(--weight-semibold);
}

.trigger-label {
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* Above the app modal, below the app's closing overlay. Hidden until placed, so it never flashes at
   the window corner. */
.dropdown {
  position: fixed;
  top: 0;
  left: 0;
  z-index: 950;
  width: 340px;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  visibility: hidden;
}

.dropdown.placed {
  visibility: visible;
}

.search {
  margin: var(--space-2) var(--space-2) 0;
}

.project-list {
  flex: 1 1 auto;
  min-height: 0;
  max-height: 360px;
  overflow-y: auto;
  will-change: scroll-position;
  padding: var(--space-2);
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.project-row {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding-right: var(--space-2);
  border-radius: var(--radius-md);
  transition: background var(--duration-fast) var(--ease-out);
}

/* The list stays neutral; the dot marks the open project, and the project's hue lives on the
   trigger and the header. */
.project-row.is-active,
.project-row.is-highlighted {
  background: var(--layer-float-hover);
}

/* The dot centers on the whole row, and name and path stack in one column after it, so both lines
   start at the same x. */
.project-pick {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: 6px var(--space-2);
  background: transparent;
  border: none;
  font-family: var(--font-body);
  text-align: left;
  cursor: pointer;
}

.project-text {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 1px;
}

.project-name,
.project-path {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.project-name {
  color: var(--color-fg-primary);
  font-size: var(--text-sm);
  font-weight: var(--weight-medium);
}

.project-path {
  color: var(--color-fg-muted);
  font-size: var(--text-xs);
}

/* Every row keeps the dot's slot, so names line up whichever row is active. */
.active-dot {
  flex-shrink: 0;
  width: 6px;
  height: 6px;
  border-radius: 50%;
}

.project-row.is-active .active-dot {
  background: var(--color-fg-primary);
}

/* Shown only on the row under the pointer or keyboard; hidden keeps its space, so the path's width
   never jumps. The actions toggle stays while its actions are unfolded. */
.delete,
.row-action {
  visibility: hidden;
}

.project-row.is-highlighted .delete,
.project-row:focus-within .delete,
.project-row.is-highlighted .row-action,
.project-row:focus-within .row-action,
.row-action[aria-pressed='true'] {
  visibility: visible;
}

/* A sibling sits under its anchor, indented behind a rule so the group reads as one block. */
.project-row.is-sibling {
  margin-left: var(--space-4);
  border-left: 1px solid var(--color-border-default);
  border-radius: 0 var(--radius-md) var(--radius-md) 0;
}

.anchor-badge {
  flex-shrink: 0;
}

.menu-note-text {
  margin: 0;
}

.add-item {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  padding: var(--space-2) var(--space-3);
  background: transparent;
  border: none;
  border-top: 1px solid var(--color-border-default);
  color: var(--color-fg-secondary);
  font-family: var(--font-body);
  font-size: var(--text-sm);
  text-align: left;
  cursor: pointer;
  transition:
    background var(--duration-fast) var(--ease-out),
    color var(--duration-fast) var(--ease-out);
}

.add-item:hover {
  background: var(--color-amber);
  color: var(--color-on-fill);
}

.icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 16px;
  font-size: var(--text-sm);
  line-height: 1;
}
</style>

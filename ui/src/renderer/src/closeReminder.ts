// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import {
  closeReminderDue,
  closeReminderDueAt,
  idleOnly,
  idleReminderDueAt,
  idleSince,
  largeIdleTokens
} from '../../preload/cacheState'
import { tabHookState } from './tabStates'
import { taskOfTab, taskPlanStatus } from './taskOwners'
import { contextStore } from './usage'

// The pane banners and the notification watcher both read these, so they agree on when a reminder
// is due. Each reminder belongs to one idle stretch, named by the tab's last response (seenAt): a
// dismiss or a notification holds for that stretch, and the next one reminds again.

export interface CloseReminder {
  tabId: string
  task: string
  seenAt: number
  // When it became due, in epoch milliseconds.
  dueAt: number
  // The vendor has no cache lifetime, so the reminder comes at the idle mark and asks for no hurry.
  idleOnly: boolean
}

// A shell that finished every Plans item of its task, has sat idle long enough to have been left,
// and whose prompt cache is still warm: closing now reads the cached context instead of resending
// it.
export function closeReminderFor(
  projectPath: string,
  tabId: string,
  nowMs: number
): CloseReminder | null {
  if (tabHookState(tabId) !== 'idle') return null
  const task = taskOfTab(projectPath, tabId)
  const context = contextStore.tabs[tabId]
  if (!task || !context || taskPlanStatus(projectPath, task) !== 'done') return null
  if (idleOnly(context)) {
    const dueAt = idleReminderDueAt(context)
    if (dueAt === null || nowMs < dueAt) return null
    const seenAt = idleSince(context) ?? context.seen_at
    return { tabId, task, seenAt, dueAt, idleOnly: true }
  }
  if (!closeReminderDue(context, nowMs)) return null
  return {
    tabId,
    task,
    seenAt: context.seen_at,
    dueAt: closeReminderDueAt(context),
    idleOnly: false
  }
}

export interface IdleTaskReminder {
  tabId: string
  task: string
  seenAt: number
  dueAt: number
  // Time since the tab's last response, or since its Codex turn ended.
  idleMs: number
  // Only the user approval item is open: the work waits for the human, not the agent.
  awaitingApproval: boolean
  // Context tokens of an idle-only tab over the large threshold, which the banner names.
  tokens: number | null
}

// A shell that owns a task with open Plans items and has sat idle long enough that the human may
// have forgotten it.
export function idleTaskReminderFor(
  projectPath: string,
  tabId: string,
  nowMs: number
): IdleTaskReminder | null {
  if (tabHookState(tabId) !== 'idle') return null
  const task = taskOfTab(projectPath, tabId)
  const context = contextStore.tabs[tabId]
  if (!task || !context) return null
  const status = taskPlanStatus(projectPath, task)
  if (status === 'done') return null
  const since = idleSince(context)
  const dueAt = idleReminderDueAt(context)
  if (since === null || dueAt === null || nowMs < dueAt) return null
  return {
    tabId,
    task,
    seenAt: since,
    dueAt,
    idleMs: nowMs - since * 1000,
    awaitingApproval: status === 'approval',
    tokens: largeIdleTokens(context)
  }
}

export interface LargeIdleReminder {
  tabId: string
  seenAt: number
  dueAt: number
  idleMs: number
  tokens: number
}

// An idle-only tab over a large context with no task reminder due: its next prompt may resend that
// context uncached, and nothing else on the tab says so. A task reminder names the size instead, so
// a tab never shows both.
export function largeIdleReminderFor(
  projectPath: string,
  tabId: string,
  nowMs: number
): LargeIdleReminder | null {
  if (tabHookState(tabId) !== 'idle') return null
  const context = contextStore.tabs[tabId]
  const tokens = context ? largeIdleTokens(context) : null
  if (!context || tokens === null) return null
  const since = idleSince(context)
  const dueAt = idleReminderDueAt(context)
  if (since === null || dueAt === null || nowMs < dueAt) return null
  if (closeReminderFor(projectPath, tabId, nowMs) || idleTaskReminderFor(projectPath, tabId, nowMs))
    return null
  return { tabId, seenAt: since, dueAt, idleMs: nowMs - since * 1000, tokens }
}

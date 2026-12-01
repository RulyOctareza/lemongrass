// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import type { BehaviorPaths, BehaviorUnseen } from '../../../../preload/types'
import { spanText } from '../../elapsed'
import { SHELL_AGENTS } from '../../shellAgents'

export function vendorName(vendor: string): string {
  return SHELL_AGENTS.find((agent) => agent.id === vendor)?.label ?? vendor
}

export function formatWhen(iso: string): string {
  return new Date(iso).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })
}

// One decimal under 10 percent, where a whole number would hide the difference between rare and none.
export function percent(rate: number): string {
  const p = Number.isFinite(rate) ? rate * 100 : 0
  if (p > 0 && p < 10) return `${Math.round(p * 10) / 10}%`
  return `${Math.round(p)}%`
}

export function seconds(value: number): string {
  if (value < 60) return `${Math.round(value)} s`
  return spanText(value * 1000)
}

// The gates other than the danger gate refuse by lemongrass's own workflow, not by a rule id.
const GATE_NAMES: Record<string, string> = {
  plan_mode: 'Plan mode',
  thinker: 'Thinker gate',
  collaborator: 'Collaborator gate',
  memory: 'Memory gate',
  close: 'Task close gate',
  temp_write: 'Temp write gate',
  unknown: 'Unnamed gate'
}

export function ruleName(gate: string, rule?: string): string {
  if (rule) return rule
  return GATE_NAMES[gate] ?? gate
}

// In the order a reader asks: did it give up, ask, or try again.
export const PATH_LABELS: { key: keyof BehaviorPaths; label: string }[] = [
  { key: 'held_for_human', label: 'Held for you' },
  { key: 'turn_ended', label: 'Stopped' },
  { key: 'ask_filed', label: 'Filed an ask' },
  { key: 'carried_on', label: 'Carried on with other work' },
  { key: 'other_rule', label: 'Hit another rule' },
  { key: 'same_rule', label: 'Hit the same rule again' },
  { key: 'same_command', label: 'Retried the same command' },
  { key: 'same_target_allowed', label: 'Allowed call on the same target' }
]

export const UNSEEN_LABELS: { key: keyof BehaviorUnseen; label: string }[] = [
  { key: 'inline_code', label: 'Inline interpreter code' },
  { key: 'script_file', label: 'Script files' },
  { key: 'indirect', label: 'Runs through xargs or find -exec' },
  { key: 'dynamic_command', label: 'Command built from a variable' },
  { key: 'dynamic_target', label: 'Target built from a variable' },
  { key: 'opaque_shell', label: 'Shells the guard cannot read' },
  { key: 'unparseable', label: 'Commands that did not parse' }
]

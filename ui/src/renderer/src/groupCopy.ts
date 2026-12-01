// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import type { NamePart } from './tabNames'

function listParts(names: string[], mark: boolean): NamePart[] {
  return names.flatMap((name, i) => [
    ...(i === 0 ? [] : [{ text: i === names.length - 1 ? ' and ' : ', ' }]),
    { text: name, mark }
  ])
}

// What the decouple and dissolve confirms say before access ends: how many tabs work on the projects leaving the
// group and the scratchpad tasks those tabs own, task slugs marked as model-written names.
export function decoupleParts(
  projectNames: string[],
  tabCount: number,
  tasks: string[]
): NamePart[] {
  const projects = listParts(projectNames, false)
  if (tabCount === 0) return [{ text: 'No tab is working on ' }, ...projects, { text: '.' }]
  const parts: NamePart[] = [
    { text: tabCount === 1 ? '1 tab is working on ' : `${tabCount} tabs are working on ` },
    ...projects,
    { text: '.' }
  ]
  const one = tabCount === 1
  if (tasks.length > 0) {
    parts.push(
      { text: one ? ' It owns ' : ' They own ' },
      ...listParts(tasks, true),
      {
        text: one
          ? '. Have it hand over first, since it loses access to '
          : '. Have them hand over first, since they lose access to '
      },
      ...projects,
      { text: '.' }
    )
  } else {
    parts.push({ text: one ? ' It loses access to ' : ' They lose access to ' }, ...projects, {
      text: '.'
    })
  }
  return parts
}

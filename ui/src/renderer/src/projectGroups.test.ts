// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import assert from 'node:assert/strict'
import { test } from 'node:test'
import { groupedOrder, groupOf, layoutProjectOf, linkTarget } from './projectGroups.ts'

const projects = [
  { id: 'a' },
  { id: 'x' },
  { id: 'y', anchor: 'x' },
  { id: 'z', anchor: 'x' },
  { id: 'orphan', anchor: 'gone' }
]

test('a group is found from any member, anchor first', () => {
  for (const id of ['x', 'y', 'z']) {
    assert.deepEqual(
      groupOf(projects, id)?.members.map((p) => p.id),
      ['x', 'y', 'z']
    )
  }
  assert.equal(groupOf(projects, 'a'), undefined)
  assert.equal(groupOf(projects, 'orphan'), undefined)
})

test('a sibling works in its anchor layout, anything else in its own', () => {
  assert.equal(layoutProjectOf(projects, 'y')?.id, 'x')
  assert.equal(layoutProjectOf(projects, 'x')?.id, 'x')
  assert.equal(layoutProjectOf(projects, 'orphan')?.id, 'orphan')
})

test('linking goes to the open group anchor and refuses members and the open project', () => {
  assert.equal(linkTarget(projects, 'a', 'orphan')?.id, 'a')
  assert.equal(linkTarget(projects, 'y', 'a')?.id, 'x')
  assert.equal(linkTarget(projects, 'x', 'a')?.id, 'x')
  assert.equal(linkTarget(projects, 'a', 'a'), undefined)
  assert.equal(linkTarget(projects, 'a', 'y'), undefined)
  assert.equal(linkTarget(projects, 'a', 'x'), undefined)
  assert.equal(linkTarget(projects, null, 'a'), undefined)
})

test('the switcher order keeps each group together with its anchor first', () => {
  const ordered = [{ id: 'y', anchor: 'x' }, { id: 'a' }, { id: 'x' }, { id: 'b' }]
  assert.deepEqual(
    groupedOrder(ordered).map((row) => `${row.project.id}:${row.role}`),
    ['a:single', 'x:anchor', 'y:sibling', 'b:single']
  )
})

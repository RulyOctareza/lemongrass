// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { test } from 'node:test'
import assert from 'node:assert/strict'
import { projectTabTitle } from './tabTitles.ts'

const group = [
  { id: 'a', name: 'app' },
  { id: 'b', name: 'server' }
]

test('a project tab in a group names its project, the anchor included', () => {
  assert.equal(projectTabTitle('file', 'cmd/main.go', 'b', group), 'server: cmd/main.go')
  assert.equal(
    projectTabTitle('doc', 'scratchpad/x/prd.md', 'a', group),
    'app: scratchpad/x/prd.md'
  )
  assert.equal(projectTabTitle('history', 'Git history', 'b', group), 'server: Git history')
})

test('a project in no group keeps its title', () => {
  assert.equal(projectTabTitle('file', 'cmd/main.go', 'b', undefined), 'cmd/main.go')
})

test('shells and tabs of no project keep their title in a group', () => {
  assert.equal(projectTabTitle('shell', 'Deploy plan', 'a', group), 'Deploy plan')
  assert.equal(projectTabTitle('connector', 'Vault', 'a', group), 'Vault')
  assert.equal(
    projectTabTitle('web', 'Browser of a shell tab', 'a', group),
    'Browser of a shell tab'
  )
})

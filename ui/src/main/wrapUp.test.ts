// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// @ts-ignore
import assert from 'node:assert/strict'
import { test } from 'node:test'
// @ts-ignore
import { wrapUpLine } from './wrapUp.ts'

test('the wrap-up line names the task the tab owns', () => {
  assert.equal(
    wrapUpLine('fix-x'),
    "[lg] the human asks you to wrap up now: run lgrass how work wrapping fix-x and follow it. Until the human's next prompt only lgrass commands and edits under biblio/ are allowed."
  )
})

test('without a task the line asks for the session to be written into the scratchpad', () => {
  assert.match(wrapUpLine(null), /^\[lg\] the human asks you to wrap up now: write what matters/)
})

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// The hook recognises the wrap-up line by its opening words (wrapUpLinePrefix in internal/hook/wrapup.go), so the
// two must start the same way.
const WRAP_UP_PREFIX = '[lg] the human asks you to wrap up now'

export function wrapUpLine(slug: string | null): string {
  return slug
    ? `${WRAP_UP_PREFIX}: run lgrass how work wrapping ${slug} and follow it. Until the human's next prompt only lgrass commands and edits under biblio/ are allowed.`
    : `${WRAP_UP_PREFIX}: write what matters from this session into its task's files under biblio/scratchpad/. Until the human's next prompt only lgrass commands and edits under biblio/ are allowed.`
}

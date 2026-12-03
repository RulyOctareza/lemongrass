<!-- SPDX-License-Identifier: MPL-2.0 -->
<!-- Copyright (C) 2026 The Lemongrass Authors -->

<script setup lang="ts">
import { AppCheckbox } from '@sankasten'
import {
  compactionSettings,
  setManagedCompaction,
  type CompactionAgent
} from '../compactionSettings'

defineProps<{ agent: CompactionAgent; vendor: string; defaultPoint: string }>()
</script>

<template>
  <div class="settings-group">
    <div class="settings-group-head">
      <span class="settings-group-title">Compaction</span>
      <AppCheckbox
        :checked="compactionSettings[agent]"
        title="Applies to tabs opened after the change."
        @click="setManagedCompaction(agent, !compactionSettings[agent])"
      >
        Keep long sessions whole
      </AppCheckbox>
    </div>
    <p class="settings-text settings-group-text">
      {{ vendor }} compacts a long session at {{ defaultPoint }} by default, replacing it with a
      short summary. While this is on, new {{ vendor }} tabs compact only near the end of their
      window, and the context meter tells you when it is time to wrap up.
    </p>
  </div>
</template>

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { test } from 'node:test'
import assert from 'node:assert/strict'
import { isSafeCommand, words } from './safeCommands.ts'

test('monitors and follows pass', () => {
  for (const line of [
    'htop',
    'top -d 2',
    'btop',
    'nvtop',
    'tail -f /var/log/messages',
    'tail -n 100 -F app.log',
    "tail -f 'my log.txt'",
    'journalctl -f -u sshd',
    'journalctl --follow',
    'dmesg -w',
    'dmesg --follow -H',
    'nvidia-smi -l 1',
    'nvidia-smi --query-gpu=utilization.gpu,memory.used --format=csv -l 2',
    'watch -n 1 nvidia-smi',
    'watch -n1 -d free -h',
    'watch "df -h"',
    'watch date +%T',
    'watch sensors',
    'watch uptime'
  ]) {
    assert.equal(isSafeCommand(line), true, line)
  }
})

test('shell syntax is refused even around a monitor', () => {
  for (const line of [
    'htop; rm -rf x',
    'htop && reboot',
    'htop | tee out',
    'tail -f x > y',
    'watch -n 1 "nvidia-smi | head"',
    'watch $(echo nvidia-smi)',
    'tail -f `ls`',
    'htop # note',
    'top\nrm x',
    'tail -f "unclosed'
  ]) {
    assert.equal(isSafeCommand(line), false, line)
  }
})

test('anything not on the list, a path or an assignment is refused', () => {
  for (const line of [
    'npm run dev',
    'sudo htop',
    './htop',
    '/usr/bin/htop',
    'FOO=1 htop',
    'tail x.log',
    'journalctl -u sshd',
    'dmesg',
    'nvidia-smi',
    'watch',
    'watch -n 1',
    'watch rm -rf x',
    'watch -n 1 htop',
    'vim notes.md',
    ''
  ]) {
    assert.equal(isSafeCommand(line), false, line)
  }
})

test('flags that write state are refused', () => {
  for (const line of [
    'journalctl -f --vacuum-time=1s',
    'journalctl -f --rotate',
    'dmesg -w -c',
    'dmesg -wC',
    'dmesg -w --clear',
    'dmesg -w -n 1',
    'nvidia-smi -pl 100 -l 1',
    'nvidia-smi -r',
    'watch nvidia-smi --gpu-reset',
    'watch date -s 12:00',
    'watch date 120812002026',
    'watch sensors -s'
  ]) {
    assert.equal(isSafeCommand(line), false, line)
  }
})

test('words unwraps quotes and refuses an unclosed one', () => {
  assert.deepEqual(words(`tail -f "a b" 'c d' e`), ['tail', '-f', 'a b', 'c d', 'e'])
  assert.deepEqual(words(`watch ''`), ['watch', ''])
  assert.equal(words('tail "x'), undefined)
})

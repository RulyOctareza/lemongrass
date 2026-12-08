// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// Which command lines a Shell tab pins by itself, so they run again when lemongrass reopens. Only read-only
// monitors pass, because lemongrass reruns them unasked; anything else is pinned only by the human's click.

// Anything a shell would read as more than one simple command, an expansion, a redirection or a comment. Quotes
// stay allowed, since nothing inside them can expand once `$`, backquote and backslash are refused.
const SHELL_SYNTAX = /[|;&<>`$(){}\\!#\n\r]/

// Monitors that only display, whatever their arguments.
const MONITORS = new Set(['htop', 'top', 'btop', 'nvtop'])

// Commands `watch` may repeat, each checked by its own rule below.
const WATCH_TARGETS = new Set(['nvidia-smi', 'free', 'df', 'uptime', 'sensors', 'date'])

// `watch` options that take a value as the next word.
const WATCH_VALUE_OPTIONS = new Set(['-n', '--interval'])

// Splits on whitespace and unwraps quotes. Undefined for an unclosed quote.
export function words(line: string): string[] | undefined {
  const out: string[] = []
  let current = ''
  let inWord = false
  let quote: string | undefined
  for (const ch of line) {
    if (quote) {
      if (ch === quote) quote = undefined
      else current += ch
      continue
    }
    if (ch === '"' || ch === "'") {
      quote = ch
      inWord = true
      continue
    }
    if (/\s/.test(ch)) {
      if (inWord) out.push(current)
      current = ''
      inWord = false
      continue
    }
    current += ch
    inWord = true
  }
  if (quote) return undefined
  if (inWord) out.push(current)
  return out
}

// A short flag cluster such as `-wH` holds the letter, or the long form matches.
function hasFlag(args: string[], short: string, long: string): boolean {
  return args.some(
    (arg) =>
      arg === long ||
      arg.startsWith(`${long}=`) ||
      (/^-[A-Za-z0-9]+$/.test(arg) && arg.slice(1).includes(short))
  )
}

function hasAnyShort(args: string[], letters: string): boolean {
  return args.some(
    (arg) => /^-[A-Za-z0-9]+$/.test(arg) && [...letters].some((l) => arg.slice(1).includes(l))
  )
}

// journalctl flags that delete, rotate or write journal state.
const JOURNAL_WRITES =
  /^--(vacuum-[a-z]+|rotate|flush|sync|relinquish-var|smart-relinquish-var|setup-keys|update-catalog)(=|$)/

// nvidia-smi changes clocks, power and modes through flags; only these read.
const NVIDIA_READ_FLAGS = new Set(['-q', '--query', '-L', '--list-gpus', '-x', '--xml-format'])
const NVIDIA_READ_VALUED = new Set([
  '-i',
  '--id',
  '-d',
  '--display',
  '-l',
  '--loop',
  '-lms',
  '--loop-ms'
])
const NVIDIA_READ_ASSIGNED =
  /^--(query-gpu|query-compute-apps|format|display|id|loop|loop-ms)=[\w.,\- ]*$/

function nvidiaSmiReads(args: string[]): boolean {
  for (let i = 0; i < args.length; i++) {
    const arg = args[i]
    if (NVIDIA_READ_FLAGS.has(arg) || NVIDIA_READ_ASSIGNED.test(arg)) continue
    if (NVIDIA_READ_VALUED.has(arg) && i + 1 < args.length && /^[\w.,]+$/.test(args[i + 1])) {
      i++
      continue
    }
    return false
  }
  return true
}

// date sets the clock with -s or a bare MMDDhhmm word, so only display forms pass.
function dateReads(args: string[]): boolean {
  return args.every(
    (arg) =>
      arg.startsWith('+') ||
      ['-u', '--utc', '--universal', '-R', '--rfc-email'].includes(arg) ||
      /^(-I|--iso-8601)(=?[a-z]*)$/.test(arg)
  )
}

function watchTargetReads(program: string, args: string[]): boolean {
  if (!WATCH_TARGETS.has(program)) return false
  if (program === 'nvidia-smi') return nvidiaSmiReads(args)
  if (program === 'date') return dateReads(args)
  if (program === 'sensors') return !hasFlag(args, 's', '--set')
  return true
}

// watch runs the words after its options through `sh -c` joined by spaces, so they are split again.
function watchReads(args: string[]): boolean {
  let i = 0
  while (i < args.length && args[i].startsWith('-')) {
    if (WATCH_VALUE_OPTIONS.has(args[i])) i++
    i++
  }
  const inner = words(args.slice(i).join(' '))
  if (!inner || inner.length === 0) return false
  return watchTargetReads(inner[0], inner.slice(1))
}

// Whether a command line is a read-only monitor lemongrass may rerun by itself.
export function isSafeCommand(line: string): boolean {
  if (SHELL_SYNTAX.test(line)) return false
  const all = words(line.trim())
  if (!all || all.length === 0) return false
  const [program, ...args] = all
  // A bare name only: a path could point at any script that happens to share the name.
  if (program.includes('/') || program.includes('=')) return false
  if (MONITORS.has(program)) return true
  if (program === 'tail') return hasFlag(args, 'f', '--follow') || hasAnyShort(args, 'F')
  if (program === 'journalctl') {
    return hasFlag(args, 'f', '--follow') && !args.some((arg) => JOURNAL_WRITES.test(arg))
  }
  if (program === 'dmesg') {
    const follows = hasFlag(args, 'w', '--follow') || hasAnyShort(args, 'W')
    const writes =
      hasAnyShort(args, 'cCDEn') ||
      args.some((arg) => /^--(clear|read-clear|console-[a-z]+)(=|$)/.test(arg))
    return follows && !writes
  }
  if (program === 'nvidia-smi') return nvidiaSmiReads(args) && args.length > 0
  if (program === 'watch') return watchReads(args)
  return false
}

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { mkdirSync, writeFileSync } from 'node:fs'
import { basename, delimiter, join } from 'node:path'
import type { Env } from './winExec'

// The Shell entry's stored command, see shellBinary.ts.
export const SHELL_COMMAND = 'zsh'

// Inherited by everything the Shell tab runs. `lgrassd hook` ends any agent session that carries it without
// LGRASS_TAB_ID, which catches every way past the shims: a full path, `command claude` after an rc reorder, npx.
export const SHELL_TAB_ENV = 'LGRASS_SHELL_TAB'

// The private OSC number the init reports on, read by `shellMarks.ts` in the renderer, which must use the same one.
// Each report is `ESC ] 7717 ; <kind> ; <value> BEL`: `prompt` with the shell's folder at every prompt, and `start`
// with the command line about to run. A value holding a control character is sent empty, because xterm drops
// control characters inside an OSC and would join a multi-line command into a different one.
export const MARK_OSC = 7717

// zsh reads its startup files from ZDOTDIR, so the tab points it at ours and passes the user's own along in this.
const USER_ZDOTDIR_ENV = 'LGRASS_USER_ZDOTDIR'

// An agent started inside a Shell tab has no tab id, so lemongrass cannot route, restore or orient it.
const BLOCKED_AGENTS: Record<string, string> = {
  claude: 'Claude',
  codex: 'Codex',
  agy: 'Antigravity'
}

export interface ShellTabLaunch {
  args: string[]
  env: Env
}

// No apostrophes, so the text sits inside any shell's quotes unchanged.
function message(label: string): string {
  return `lemongrass: ${label} does not run inside a Shell tab, because lemongrass cannot track it there. Open a ${label} tab from New shell instead.`
}

function sq(value: string): string {
  return `'${value.replace(/'/g, `'\\''`)}'`
}

function fishQuote(value: string): string {
  return `'${value.replace(/\\/g, '\\\\').replace(/'/g, "\\'")}'`
}

function psQuote(value: string): string {
  return `'${value.replace(/'/g, "''")}'`
}

// Run after the user's own rc files, so an rc that puts the real binary back in front of PATH does not win. A
// function also outlives later PATH changes, and the PATH prefix catches `command claude`.
function posixInit(dir: string, rehash: string): string {
  const lines = [
    `unalias ${Object.keys(BLOCKED_AGENTS).join(' ')} 2>/dev/null`,
    `PATH=${sq(dir)}:"$PATH"`,
    ...Object.keys(BLOCKED_AGENTS).map((name) => `${name}() { ${sq(join(dir, name))} "$@"; }`),
    rehash
  ]
  return lines.join('\n') + '\n'
}

const POSIX_MARK = `__lg_mark() { local v="$2"; [[ $v == *[[:cntrl:]]* ]] && v=; printf '\\e]${MARK_OSC};%s;%s\\a' "$1" "$v"; }`

// bash has no preexec, so the start report comes from PS0, expanded in a subshell after a line is read, and the line
// from `history 1`, since `fc -l` skips the newest entry when it takes it for the fc call itself. A line history did not keep (a leading space under ignorespace, a HISTIGNORE match, history off)
// leaves the last entry's number unchanged and is sent empty, unless only duplicates are dropped, where an unchanged
// number means the same line ran again.
const BASH_MARKS = [
  POSIX_MARK,
  `__lg_histnum() { local HISTTIMEFORMAT= h; h=$(builtin history 1); h="\${h#"\${h%%[![:space:]]*}"}"; printf '%s' "\${h%%[!0-9]*}"; }`,
  `__lg_prompt() { __lg_seen=$(__lg_histnum); __lg_mark prompt "$PWD"; }`,
  `__lg_start() {`,
  `  local HISTTIMEFORMAT= h n t`,
  `  [[ -o history ]] || { __lg_mark start ''; return; }`,
  `  h=$(builtin history 1)`,
  `  [[ $h == *$'\\n'* ]] && { __lg_mark start ''; return; }`,
  `  read -r n t <<<"$h"`,
  `  if [[ $n == "$__lg_seen" ]] && [[ $HISTCONTROL == *ignorespace* || $HISTCONTROL == *ignoreboth* || -n $HISTIGNORE ]]; then t=; fi`,
  `  __lg_mark start "$t"`,
  `}`,
  `PROMPT_COMMAND="__lg_prompt\${PROMPT_COMMAND:+;$PROMPT_COMMAND}"`,
  `PS0='$(__lg_start)'"$PS0"`
].join('\n')

const ZSH_MARKS = [
  POSIX_MARK,
  `__lg_precmd() { __lg_mark prompt "$PWD"; }`,
  `__lg_preexec() { __lg_mark start "$1"; }`,
  `autoload -Uz add-zsh-hook`,
  `add-zsh-hook precmd __lg_precmd`,
  `add-zsh-hook preexec __lg_preexec`
].join('\n')

const FISH_MARKS = [
  `function __lg_mark; set -l v $argv[2]; string match -qr '[\\x00-\\x1f\\x7f]' -- "$v"; and set v ''; printf '\\e]${MARK_OSC};%s;%s\\a' $argv[1] "$v"; end`,
  `function __lg_prompt --on-event fish_prompt; __lg_mark prompt "$PWD"; end`,
  `function __lg_preexec --on-event fish_preexec; __lg_mark start "$argv[1]"; end`
].join('\n')

// The prompt function is wrapped so a prompt the user's profile set keeps drawing; the line comes from PSReadLine's
// read function, absent when PSReadLine is not loaded, which leaves only the folder report.
const PWSH_MARKS = [
  `function global:__lg_mark($k, $v) { if ($v -match '[\\x00-\\x1f\\x7f]') { $v = '' }; [Console]::Write([char]27 + ']${MARK_OSC};' + $k + ';' + $v + [char]7) }`,
  `$global:__lg_prompt = $function:prompt`,
  `function global:prompt { $p = ''; if ($PWD.Provider.Name -eq 'FileSystem') { $p = $PWD.ProviderPath }; __lg_mark 'prompt' $p; & $global:__lg_prompt }`,
  `if (Test-Path Function:\\PSConsoleHostReadLine) { $global:__lg_read = $function:PSConsoleHostReadLine; function global:PSConsoleHostReadLine { $line = & $global:__lg_read; if ($line.Trim()) { __lg_mark 'start' $line }; $line } }`
]

function shellFiles(dir: string, platform: NodeJS.Platform): Record<string, string> {
  const files: Record<string, string> = {}
  for (const [name, label] of Object.entries(BLOCKED_AGENTS)) {
    if (platform === 'win32') {
      files[`${name}.cmd`] = `@echo off\r\necho ${message(label)} 1>&2\r\nexit /b 1\r\n`
    } else {
      files[name] = `#!/bin/sh\necho "${message(label)}" >&2\nexit 1\n`
    }
  }
  if (platform === 'win32') return files
  files['bashrc'] =
    `[ -f "$HOME/.bashrc" ] && . "$HOME/.bashrc"\n${posixInit(dir, 'hash -r')}${BASH_MARKS}\n`
  // zsh reads .zshenv then .zshrc from ZDOTDIR. The user's .zshenv runs with their own ZDOTDIR and may change it,
  // and ours is restored afterwards so zsh still reads our .zshrc, which hands ZDOTDIR back before their .zshrc.
  files['zsh/.zshenv'] = [
    `__lg_self="$ZDOTDIR"`,
    `ZDOTDIR="\${${USER_ZDOTDIR_ENV}:-$HOME}"`,
    `[ -f "$ZDOTDIR/.zshenv" ] && . "$ZDOTDIR/.zshenv"`,
    `${USER_ZDOTDIR_ENV}="$ZDOTDIR"`,
    `ZDOTDIR="$__lg_self"`,
    `unset __lg_self`,
    ''
  ].join('\n')
  files['zsh/.zshrc'] = [
    `ZDOTDIR="$${USER_ZDOTDIR_ENV}"`,
    `unset ${USER_ZDOTDIR_ENV}`,
    `[ -f "$ZDOTDIR/.zshrc" ] && . "$ZDOTDIR/.zshrc"`,
    posixInit(dir, 'rehash') + ZSH_MARKS,
    ''
  ].join('\n')
  files['init.fish'] =
    [
      `functions -e ${Object.keys(BLOCKED_AGENTS).join(' ')}`,
      `set -gx PATH ${fishQuote(dir)} $PATH`,
      ...Object.keys(BLOCKED_AGENTS).map(
        (name) => `function ${name}; ${fishQuote(join(dir, name))} $argv; end`
      ),
      FISH_MARKS
    ].join('\n') + '\n'
  return files
}

// Rewritten on every Shell spawn, so an app update replaces older files. A write failure leaves the hook guard.
export function writeShellShims(
  home: string,
  platform: NodeJS.Platform = process.platform
): string | undefined {
  const dir = join(home, '.lemongrass', 'shellbin')
  try {
    mkdirSync(join(dir, 'zsh'), { recursive: true })
    for (const [name, body] of Object.entries(shellFiles(dir, platform))) {
      writeFileSync(join(dir, name), body, { mode: 0o755 })
    }
    return dir
  } catch {
    return undefined
  }
}

// Windows keeps the variable as Path after withPath, so the key is matched without case. A tab id inherited from
// the app's own environment would make the hook take an agent in this tab for a real agent tab, so it is dropped.
export function shellTabEnv(env: Env, shimDir: string | undefined): Env {
  const out: Env = { ...env, [SHELL_TAB_ENV]: '1' }
  delete out.LGRASS_TAB_ID
  if (!shimDir) return out
  const key = Object.keys(out).find((k) => k.toLowerCase() === 'path') ?? 'PATH'
  const current = out[key]
  out[key] = current ? `${shimDir}${delimiter}${current}` : shimDir
  return out
}

// How each shell is started so the init runs after the user's own startup files. Any other shell, cmd.exe included,
// keeps only the PATH shims and the hook guard.
export function shellInit(file: string, dir: string, env: Env): ShellTabLaunch {
  const name = basename(file.replace(/\\/g, '/'))
    .toLowerCase()
    .replace(/\.exe$/, '')
  if (name === 'bash') return { args: ['--rcfile', join(dir, 'bashrc')], env: {} }
  if (name === 'zsh') {
    const user = env.ZDOTDIR ? { [USER_ZDOTDIR_ENV]: env.ZDOTDIR } : {}
    return { args: [], env: { ZDOTDIR: join(dir, 'zsh'), ...user } }
  }
  if (name === 'fish')
    return { args: ['--init-command', `source ${fishQuote(join(dir, 'init.fish'))}`], env: {} }
  if (name === 'pwsh' || name === 'powershell') {
    const script = [
      `$env:Path = ${psQuote(dir + ';')} + $env:Path`,
      ...Object.keys(BLOCKED_AGENTS).flatMap((agent) => [
        `Remove-Item Alias:${agent} -ErrorAction SilentlyContinue`,
        `function global:${agent} { & ${psQuote(`${dir}\\${agent}.cmd`)} @args }`
      ]),
      ...PWSH_MARKS
    ].join('; ')
    return { args: ['-NoExit', '-Command', script], env: {} }
  }
  return { args: [], env: {} }
}

export function shellTabLaunch(
  file: string,
  args: string[],
  env: Env,
  home: string,
  platform: NodeJS.Platform = process.platform
): ShellTabLaunch {
  const dir = writeShellShims(home, platform)
  const tabEnv = shellTabEnv(env, dir)
  if (!dir) return { args, env: tabEnv }
  const init = shellInit(file, dir, env)
  return { args: [...init.args, ...args], env: { ...tabEnv, ...init.env } }
}

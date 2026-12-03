// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { readFileSync, realpathSync } from 'node:fs'
import { homedir } from 'node:os'
import { basename, dirname, join, resolve } from 'node:path'

const LONG_CONTEXT_WINDOW = 1_000_000
const COMPACT_LIMIT = 'model_auto_compact_token_limit'
const COMPACT_SCOPE = 'model_auto_compact_token_limit_scope'
const CONTEXT_WINDOW = 'model_context_window'

type ConfigEntry = { key: string; value: string; topLevel: boolean }

function defaultSystemConfig(): string {
  return process.platform === 'win32'
    ? join(process.env.ProgramData || 'C:\\ProgramData', 'OpenAI', 'Codex', 'config.toml')
    : '/etc/codex/config.toml'
}

function readConfig(path: string): string {
  try {
    return readFileSync(path, 'utf8')
  } catch (error) {
    if (['ENOENT', 'ENOTDIR'].includes((error as NodeJS.ErrnoException).code ?? '')) return ''
    throw error
  }
}

function unquote(value: string): string {
  return value.replace(/^("|')(.*)\1$/, '$2')
}

function configProvidesContext({ key, value }: ConfigEntry): boolean {
  return (
    key === CONTEXT_WINDOW ||
    key === 'model_catalog_json' ||
    (key === 'model_provider' && unquote(value) !== 'openai')
  )
}

function configEntries(text: string): ConfigEntry[] {
  const firstTable = text.search(/^[ \t]*\[/m)
  // A declaration in an ambiguous TOML scope can suppress a default flag, but
  // only top-level values can describe the meter's compaction point.
  return Array.from(
    text.matchAll(/^[ \t]*([\w-]+|"[\w-]+"|'[\w-]+')[ \t]*=[ \t]*([^\r\n#]*)/gm),
    (match) => ({
      key: unquote(match[1]),
      value: match[2].trim(),
      topLevel: firstTable < 0 || match.index < firstTable
    })
  )
}

function projectConfigs(cwd: string): string[] {
  const dir = realpathSync(cwd)
  const paths = [join(dir, 'config.toml')]
  for (let current = dir; ; current = dirname(current)) {
    paths.push(join(current, '.codex', 'config.toml'))
    if (dirname(current) === current) return paths
  }
}

function launchConfig(
  args: readonly string[],
  cwd: string,
  codexHome: string,
  systemConfig: string
): ConfigEntry[] | undefined {
  const overrides: ConfigEntry[] = []
  let profile: string | undefined
  let directory = cwd
  for (let i = 0; i < args.length; i++) {
    const arg = args[i]
    if (arg === '--') break
    if (arg === '--oss') return undefined

    const option = /^(--(?:config|profile|cd))(?:=(.*))?$|^(-[cpC])(.*)$/s.exec(arg)
    if (!option) continue
    const flag = option[1] ?? option[3]
    const inline = option[2] ?? (option[4]?.replace(/^=/, '') || undefined)
    const value = inline ?? args[++i]
    if (value === undefined) continue

    if (flag === '-p' || flag === '--profile') profile = value
    else if (flag === '-C' || flag === '--cd') directory = resolve(cwd, value)
    else {
      const eq = value.indexOf('=')
      if (eq < 0) continue
      const key = unquote(value.slice(0, eq).trim())
      const setting = value.slice(eq + 1).trim()
      overrides.push({ key, value: setting, topLevel: true })
      if (key === 'profile') profile = unquote(setting)
    }
  }

  try {
    const configs = [readConfig(systemConfig), readConfig(join(codexHome, 'config.toml'))]
    const settings = configs.flatMap(configEntries)
    profile ??= settings.findLast(({ key }) => key === 'profile')?.value
    if (profile) {
      profile = unquote(profile)
      if (basename(profile) !== profile) return undefined
      settings.push(...configEntries(readConfig(join(codexHome, `${profile}.config.toml`))))
    }
    for (const path of projectConfigs(directory).reverse()) {
      settings.push(...configEntries(readConfig(path)))
    }
    return [...settings, ...overrides]
  } catch {
    return undefined
  }
}

// A launch flag outranks config files. Apply it as a default only while the local
// config leaves the choice to Codex. Model selection and the cap stay with Codex.
export function codexContextArgs(
  args: readonly string[],
  cwd: string,
  codexHome = process.env.CODEX_HOME || join(homedir(), '.codex'),
  systemConfig = defaultSystemConfig()
): string[] {
  const settings = launchConfig(args, cwd, codexHome, systemConfig)
  if (!settings || settings.some(configProvidesContext)) return []
  return ['-c', `${CONTEXT_WINDOW}=${LONG_CONTEXT_WINDOW}`]
}

export function codexCompactionArgs(
  args: readonly string[],
  cwd: string,
  managed: boolean,
  codexHome = process.env.CODEX_HOME || join(homedir(), '.codex'),
  systemConfig = defaultSystemConfig()
): string[] {
  if (!managed) return []
  const settings = launchConfig(args, cwd, codexHome, systemConfig)
  if (!settings || settings.some(({ key }) => key === COMPACT_LIMIT || key === COMPACT_SCOPE)) {
    return []
  }
  return [
    '-c',
    `${COMPACT_SCOPE}=body_after_prefix`,
    '-c',
    `${COMPACT_LIMIT}=${LONG_CONTEXT_WINDOW}`
  ]
}

function tokenSetting(value: string): number {
  if (!/^[+-]?(?:0|[1-9](?:_?[0-9])*)$/.test(value)) return NaN
  const tokens = Number(value.replaceAll('_', ''))
  return Number.isSafeInteger(tokens) ? tokens : NaN
}

// Hooks inherit this snapshot through the PTY environment. The rollout has the
// live model and usable window, but omits the launch's threshold and scope.
export function codexCompactionEnv(
  args: readonly string[],
  cwd: string,
  managed: boolean,
  codexHome = process.env.CODEX_HOME || join(homedir(), '.codex'),
  systemConfig = defaultSystemConfig()
): Record<string, string> {
  if (managed) return {}
  const settings = launchConfig(args, cwd, codexHome, systemConfig)
  if (!settings) return {}

  const relevant = settings.filter(({ key }) =>
    [
      COMPACT_LIMIT,
      COMPACT_SCOPE,
      CONTEXT_WINDOW,
      'model_provider',
      'model_catalog_json',
      'model_post_turn_compact_threshold_percent'
    ].includes(key)
  )
  if (relevant.some(({ key, topLevel }) => !topLevel || key === 'model_catalog_json')) return {}
  const values = new Map(relevant.map(({ key, value }) => [key, value]))
  if (unquote(values.get('model_provider') ?? 'openai') !== 'openai') return {}

  const rawWindow = values.get(CONTEXT_WINDOW)
  const rawLimit = values.get(COMPACT_LIMIT)
  const scope = unquote(values.get(COMPACT_SCOPE) ?? 'total')
  const rawPostTurnPercent = values.get('model_post_turn_compact_threshold_percent')
  const window = rawWindow === undefined ? LONG_CONTEXT_WINDOW : tokenSetting(rawWindow)
  const limit = rawLimit === undefined ? undefined : tokenSetting(rawLimit)
  const postTurnPercent = rawPostTurnPercent === undefined ? 0 : tokenSetting(rawPostTurnPercent)
  if (
    !Number.isFinite(window) ||
    window <= 0 ||
    (limit !== undefined && !Number.isFinite(limit)) ||
    (scope !== 'total' && scope !== 'body_after_prefix') ||
    postTurnPercent !== 0
  ) {
    return {}
  }
  return { LGRASS_CODEX_COMPACTION_CONFIG: JSON.stringify({ window, limit, scope }) }
}

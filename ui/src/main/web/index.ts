// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { BrowserWindow, ipcMain } from 'electron'
import type { WebBounds, WebState } from '../../preload/types'
import { vaultCall } from '../vault'
import { accessSync, constants, statSync } from 'fs'
import { basename, isAbsolute } from 'path'
import {
  click,
  press,
  refTarget,
  settle,
  type,
  upload,
  waitGone,
  waitText,
  waitUrl
} from './actions'
import { runLogin } from './login'
import { checkRecordTarget, ffmpegEncoder, Recorder, summaryText, type FrameSource } from './record'
import { checkedDep } from '../deps'
import { scrubText, secretFieldValues } from './redact'
import {
  Instance,
  closeHolder,
  dropHost,
  holderWindow,
  hostOf,
  isHolder,
  setHost,
  updateHostBounds
} from './instance'
import { isHttpUrl, type Page } from './page'
import { WebError, type WebFlags, type WebLoginFields, type WebResult } from './types'

const instances = new Map<string, Instance>()

function broadcast(state: WebState): void {
  for (const win of BrowserWindow.getAllWindows()) {
    if (!win.isDestroyed() && !isHolder(win)) win.webContents.send('web:state', state)
  }
}

function closedState(tabId: string): WebState {
  return { tabId, url: '', title: '', user: '', open: false }
}

export function getState(tabId: string): WebState {
  return instances.get(tabId)?.state() ?? closedState(tabId)
}

export function attachView(tabId: string, window: BrowserWindow, bounds: WebBounds): void {
  setHost(tabId, { window, bounds })
  const active = instances.get(tabId)?.active
  if (active) instances.get(tabId)?.show(active.page, { window, bounds })
}

export function setBounds(tabId: string, bounds: WebBounds): void {
  const host = updateHostBounds(tabId, bounds)
  const active = instances.get(tabId)?.active
  if (host && active) active.page.view.setBounds(bounds)
}

export function detachView(tabId: string): void {
  if (!dropHost(tabId)) return
  const active = instances.get(tabId)?.active
  if (active) instances.get(tabId)?.park(active.page)
}

// Every tab with a browser open, for a renderer that loads after the pushes were sent.
export function openStates(): WebState[] {
  return [...instances.values()].map((inst) => inst.state())
}

// Ends a tab's browser: its pages, their sessions and their views, and finishes a running recording, whose
// summary the promise carries. Safe to call for a tab with none.
export function destroyInstance(tabId: string): Promise<string> {
  const inst = instances.get(tabId)
  instances.delete(tabId)
  return inst?.destroy() ?? Promise.resolve('')
}

// The holder window counts as a window, so it must go too or the app would not quit when the main one closes.
export function destroyAllInstances(): void {
  for (const tabId of [...instances.keys()]) destroyInstance(tabId)
  closeHolder()
}

export function registerWebHandlers(): void {
  ipcMain.handle('web:attach', (event, tabId: string, bounds: WebBounds) => {
    const window = BrowserWindow.fromWebContents(event.sender)
    if (window) attachView(tabId, window, bounds)
  })
  ipcMain.handle('web:set-bounds', (_event, tabId: string, bounds: WebBounds) =>
    setBounds(tabId, bounds)
  )
  ipcMain.handle('web:detach', (_event, tabId: string) => detachView(tabId))
  ipcMain.handle('web:get-state', (_event, tabId: string) => getState(tabId))
  ipcMain.handle('web:open-tabs', () => openStates())
}

function instanceFor(tabId: string, channelId: string): Instance {
  const existing = instances.get(tabId)
  if (existing && existing.channelId === channelId) return existing
  // A tab that switches to another channel starts a clean browser: the old pages belong to the old rester.
  existing?.destroy()
  const created = new Instance(tabId, channelId, broadcast)
  instances.set(tabId, created)
  return created
}

interface Switched {
  page: Page
  // Set when the user's page had been logged out and the login steps ran again.
  note: string
}

// The page for a user, logging in when that user has none yet. The vault reply is the only place the login
// values exist, and only runLogin reads them.
async function pageFor(inst: Instance, requested: string): Promise<Switched> {
  if (requested === '' && inst.active) return { page: inst.active.page, note: '' }
  if (requested === '' && inst.failedUser) throw new WebError(noUserText(inst))
  try {
    return await switchTo(inst, requested)
  } catch (err) {
    // An explicit switch that fails must not leave the previous user acting under a name the model no longer means.
    if (requested !== '') inst.deactivate(requested)
    throw err
  }
}

function noUserText(inst: Instance): string {
  return `the last switch to ${inst.failedUser} failed, so no user is active: run user <name> or open <path> --user <name> first`
}

// Asks the vault for a user's login material and keeps what redaction needs. requested may be empty for a
// channel with a single web user; the reply names the user as the pages are keyed.
async function loginFields(
  inst: Instance,
  requested: string
): Promise<{ login: WebLoginFields; user: string }> {
  const login = await vaultCall<WebLoginFields>('web_login_fields', {
    channel_id: inst.channelId,
    user: requested
  })
  inst.hints.tokenPlacement = login.token_placement?.Name ? login.token_placement : null
  inst.hints.tokenPath = login.token_path ?? ''
  const user = login.user || requested || 'user'
  inst.origin = login.origin
  for (const value of secretFieldValues(login.fields ?? {}, [user, requested]))
    inst.secrets.add(value)
  return { login, user }
}

async function switchTo(inst: Instance, requested: string): Promise<Switched> {
  const { login, user } = await loginFields(inst, requested)
  const existing = inst.pages.get(user)
  let note = ''
  if (existing) {
    // A page showing a password field was logged out, by the app, the model or the human, and reusing it would
    // leave every open on the login form. Naming the user logs in again; open without --user never does, so
    // the login page itself stays testable.
    const loggedOut =
      (login.login ?? []).length > 0 && (await existing.passwordFieldVisible().catch(() => false))
    if (!loggedOut) {
      inst.activate(user, existing)
      return { page: existing, note }
    }
    inst.drop(user)
    note = `${user}'s page showed a login form, so the session had ended: logged in again`
  }
  const page = inst.newPage()
  await page.open()
  inst.pages.set(user, page)
  try {
    await runLogin(page, login, user)
  } catch (err) {
    inst.pages.delete(user)
    page.destroy()
    throw new WebError(`${err instanceof Error ? err.message : String(err)}\nno user is active now`)
  }
  // The login's own requests are dropped, so no credential sent or returned there can ever be listed.
  page.capture.clear()
  inst.activate(user, page)
  return { page, note }
}

// The web side of flush: ends the named user's page, or every page of the channel, so the next open or user
// logs in from the start.
async function flush(inst: Instance, requested: string): Promise<number> {
  if (requested === '') {
    const users = [...inst.pages.keys()]
    for (const user of users) inst.drop(user)
    inst.failedUser = ''
    return users.length
  }
  const { user } = await loginFields(inst, requested)
  const flushed = inst.drop(user)
  if (inst.failedUser === user) inst.failedUser = ''
  return flushed ? 1 : 0
}

// Said once each time the page comes to show a password field, so a model whose session ended learns how to
// get back in without the hint repeating on every step of a login page test.
const loginHinted = new WeakSet<Page>()

async function loginHint(inst: Instance, page: Page): Promise<string> {
  const showing = await page.passwordFieldVisible().catch(() => false)
  if (!showing) {
    loginHinted.delete(page)
    return ''
  }
  if (loginHinted.has(page)) return ''
  loginHinted.add(page)
  const user = inst.active?.user ?? '<name>'
  return `the page shows a password field: if ${user}'s session ended, open <path> --user ${user} logs in again, or flush --user ${user} ends the session`
}

function activePage(inst: Instance): Page {
  if (!inst.active)
    throw new WebError(inst.failedUser ? noUserText(inst) : 'no page is open yet: run open first')
  return inst.active.page
}

function resolveUrl(inst: Instance, target: string): string {
  if (isHttpUrl(target)) return target
  if (!inst.origin)
    throw new WebError(`open: ${target} needs a full address, the channel has no origin`)
  const url = new URL(target, inst.origin).toString()
  if (!isHttpUrl(url)) throw new WebError(`open: ${target} is not an http or https address`)
  return url
}

// What an action returns: what it did, how the page settled, counts of the requests and console errors it
// caused, and what changed on the page. The requests themselves are listed only when the model asks with network.
async function report(
  inst: Instance,
  page: Page,
  label: string,
  action: number,
  switchNote = ''
): Promise<string> {
  const note = await settle(page)
  await page.capture.settled()
  const snapshot = await page.actionSnapshot()
  const hint = await loginHint(inst, page)
  return [
    `as ${inst.active?.user ?? ''}`,
    switchNote,
    `action ${action}: ${label}`,
    page.capture.takeHumanSummary(),
    page.capture.takeDownloadNotes(),
    note,
    hint,
    page.capture.actionSummary(action),
    snapshot
  ]
    .filter((part) => part !== '')
    .join('\n')
}

// A request id as network prints it, r12, or the bare number. #12 is taken too, for a quoted copy.
function requestId(arg: string): number {
  const match = /^[r#]?(\d+)$/i.exec(arg.trim())
  if (!match) throw new WebError(`network: ${arg} is not a request id, give it as r12`)
  return Number(match[1])
}

// The CLI checked the files already; the app checks again, since it is the one that hands them to the page.
function checkUploadFile(file: string): void {
  if (!isAbsolute(file)) throw new WebError(`upload: ${file} is not an absolute path`)
  let regular = false
  try {
    regular = statSync(file).isFile()
    accessSync(file, constants.R_OK)
  } catch {
    throw new WebError(`upload: ${file} does not exist or cannot be read`)
  }
  if (!regular) throw new WebError(`upload: ${file} is not a regular file`)
}

// The active page, looked up again on every frame, so a recording follows a user switch. Only a page a Watch
// tab shows keeps painting; one parked in the hidden holder window paints once and then never again.
function frameSource(inst: Instance): () => FrameSource | 'hidden' | null {
  return () => {
    const page = inst.active?.page
    if (!page) return null
    return hostOf(inst.tabId) ? page : 'hidden'
  }
}

// Recording needs the page shown, so the shell's Watch tab is opened or focused, which also lets the human see
// what is recorded.
function requestWatch(tabId: string): void {
  for (const win of BrowserWindow.getAllWindows()) {
    if (!win.isDestroyed() && !isHolder(win)) win.webContents.send('web:watch', tabId)
  }
}

async function record(inst: Instance, args: string[], flags: WebFlags): Promise<WebResult> {
  const sub = args[0] ?? ''
  if (sub === 'start') {
    if (inst.recorder?.isRunning())
      throw new WebError(
        `record start: already recording to ${inst.recorder.out}, run record stop first`
      )
    const out = flags.out ?? ''
    checkRecordTarget(out, flags.confirm === 'true')
    activePage(inst)
    const ffmpeg = await checkedDep('ffmpeg')
    if (!ffmpeg?.path)
      throw new WebError(
        `record start: ${ffmpeg?.message || 'ffmpeg is not installed, Settings under Dependencies checks again'}`
      )
    const encoder = await ffmpegEncoder(ffmpeg.path, out)
    inst.recorder = new Recorder(out, frameSource(inst), encoder)
    requestWatch(inst.tabId)
    return {
      text: `recording to ${out}, shown in the Watch tab, which opened for it; frames are skipped while a password field is visible or no Watch tab shows the page; run record stop to save it`
    }
  }
  if (sub === 'stop') {
    const recorder = inst.recorder
    if (!recorder) throw new WebError('record stop: nothing is being recorded')
    inst.recorder = undefined
    return { text: summaryText(await recorder.stop()) }
  }
  throw new WebError('record: usage: record start --out <file.mp4> [--confirm] | record stop')
}

function needArgs(command: string, args: string[], count: number, usage: string): void {
  if (args.length < count) throw new WebError(`${command}: missing argument, usage: ${usage}`)
}

async function run(
  inst: Instance,
  command: string,
  args: string[],
  flags: WebFlags
): Promise<WebResult> {
  const user = flags.user ?? ''
  if (command === 'open') {
    needArgs(command, args, 1, 'open <path-or-url> [--user <name>]')
    const { page, note } = await pageFor(inst, user)
    const action = page.capture.startAction()
    const url = resolveUrl(inst, args[0])
    await page.goto(url)
    return { text: await report(inst, page, `opened ${page.url()}`, action, note) }
  }
  if (command === 'user') {
    needArgs(command, args, 1, 'user <name>')
    const { page, note } = await pageFor(inst, args[0])
    page.capture.startAction()
    return {
      text: [`active user: ${inst.active?.user ?? args[0]}`, note, await page.snapshot()]
        .filter((part) => part !== '')
        .join('\n')
    }
  }
  if (command === 'record') return record(inst, args, flags)
  if (command === 'flush') {
    const flushed = await flush(inst, user)
    return { text: JSON.stringify({ flushed }) }
  }
  const page = activePage(inst)
  if (command === 'snapshot')
    return {
      text: [
        `as ${inst.active?.user ?? ''}`,
        page.capture.takeHumanSummary(),
        page.capture.takeDownloadNotes(),
        await page.snapshot({ within: flags.within || undefined })
      ]
        .filter((part) => part !== '')
        .join('\n')
    }
  if (command === 'network') {
    await page.capture.settled()
    const since = flags.since === undefined || flags.since === '' ? undefined : Number(flags.since)
    if (since !== undefined && !Number.isInteger(since))
      throw new WebError('network: --since takes an action number')
    if (args.length > 0) {
      const id = requestId(args[0])
      const text = page.capture.request(id)
      if (text === undefined)
        throw new WebError(`network: there is no request r${id}, run network to list them`)
      return { text }
    }
    return { text: page.capture.network({ failed: flags.failed === 'true', since }) }
  }
  if (command === 'console')
    return { text: page.capture.consoleLog({ errors: flags.errors === 'true' }) }
  if (command === 'screenshot') return { text: 'screenshot taken', data: await page.screenshot() }
  const action = page.capture.startAction()
  if (command === 'back') {
    await page.back()
    return { text: await report(inst, page, `went back to ${page.url()}`, action) }
  }
  if (command === 'reload') {
    await page.reload()
    return { text: await report(inst, page, `reloaded ${page.url()}`, action) }
  }
  if (command === 'click') {
    needArgs(command, args, 1, 'click <ref>')
    await page.verifyRef(args[0])
    const target = refTarget(page, args[0])
    await click(page, target)
    return { text: await report(inst, page, `clicked ${target.label}`, action) }
  }
  if (command === 'type') {
    needArgs(command, args, 2, 'type <ref> <text> [--submit]')
    await page.verifyRef(args[0])
    const target = refTarget(page, args[0])
    await type(page, target, args.slice(1).join(' '))
    if (flags.submit === 'true') await press(page, 'Enter')
    const submitted = flags.submit === 'true' ? ' and pressed Enter' : ''
    return { text: await report(inst, page, `typed into ${target.label}${submitted}`, action) }
  }
  if (command === 'press') {
    needArgs(command, args, 1, 'press <key>')
    await press(page, args[0])
    return { text: await report(inst, page, `pressed ${args[0]}`, action) }
  }
  if (command === 'upload') {
    needArgs(command, args, 2, 'upload <ref> <file>...')
    const files = args.slice(1)
    for (const file of files) checkUploadFile(file)
    const { backendNodeId } = await page.verifyRef(args[0])
    const target = refTarget(page, args[0])
    await upload(page, target, backendNodeId, files)
    const names = files.map((f) => basename(f)).join(', ')
    return { text: await report(inst, page, `uploaded ${names} to ${target.label}`, action) }
  }
  if (command === 'download') {
    needArgs(command, args, 1, 'download <ref> --out <file-or-directory>')
    await page.verifyRef(args[0])
    const target = refTarget(page, args[0])
    const downloads = inst.downloads.get(page)
    if (!downloads) throw new WebError('download: this page cannot download')
    const got = await downloads.catchDownload(() => click(page, target), target.label)
    const label = `downloaded ${got.name} (${got.data.length} bytes) by clicking ${target.label}`
    return {
      text: await report(inst, page, label, action),
      data: got.data.toString('base64'),
      name: got.name
    }
  }
  if (command === 'wait') {
    if (flags.text) await waitText(page, flags.text)
    else if (flags.gone) await waitGone(page, flags.gone)
    else if (flags.url) await waitUrl(page, flags.url)
    else throw new WebError('wait: give --text <text>, --gone <ref> or --url <pattern>')
    return { text: await report(inst, page, 'wait condition met', action) }
  }
  throw new WebError(`unknown web command ${command}`)
}

// close never starts a browser. It waits for a command still running on the tab, then ends the browser.
async function closeInstance(tabId: string): Promise<WebResult> {
  const inst = instances.get(tabId)
  if (!inst) return { text: 'no browser was open' }
  const scrub = (text: string): string => scrubText(text, inst.secrets, inst.hints)
  await inst.run(async () => undefined).catch(() => undefined)
  const saved = await destroyInstance(tabId)
  return { text: scrub(['closed the browser', saved].filter((part) => part !== '').join('\n')) }
}

export async function execute(
  tabId: string,
  channelId: string,
  command: string,
  args: string[],
  flags: WebFlags
): Promise<WebResult> {
  if (tabId === '') throw new WebError('web commands only work inside a lemongrass tab')
  if (command === 'close') return closeInstance(tabId)
  holderWindow()
  const inst = instanceFor(tabId, channelId)
  // The one scrub: whatever the command built, success or failure, passes through it before it leaves.
  const scrub = (text: string): string => scrubText(text, inst.secrets, inst.hints)
  try {
    const result = await inst.run(() => run(inst, command, args, flags))
    return {
      text: scrub(result.text),
      data: result.data,
      name: result.name === undefined ? undefined : scrub(result.name)
    }
  } catch (err) {
    throw new WebError(scrub(err instanceof Error ? err.message : String(err)))
  }
}

interface WebRequest {
  tab_id?: string
  channel_id?: string
  command?: string
  args?: string[]
  flags?: WebFlags
}

// The app socket's `web` op. Any failure becomes the model-facing error text.
export async function handleWebOp(
  request: WebRequest
): Promise<{ ok: boolean; text?: string; data?: string; name?: string; error?: string }> {
  try {
    const result = await execute(
      String(request.tab_id ?? ''),
      String(request.channel_id ?? ''),
      String(request.command ?? ''),
      (request.args ?? []).map(String),
      request.flags ?? {}
    )
    return { ok: true, text: result.text, data: result.data, name: result.name }
  } catch (err) {
    return { ok: false, error: err instanceof Error ? err.message : String(err) }
  }
}

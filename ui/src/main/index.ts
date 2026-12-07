// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

import { app, BrowserWindow } from 'electron'
import { join } from 'path'
import { electronApp, optimizer, is } from '@electron-toolkit/utils'
import icon from '../../resources/icon.png?asset'
import {
  beginShutdown,
  hasGracefulShells,
  killAllShells,
  registerPtyHandlers,
  stopGracefulShells
} from './pty'
import { loadLoginEnv } from './loginPath'
import { loadWindowsPath } from './windowsPath'
import { registerTabSessionHandlers } from './tabSessions'
import { registerAccountHandlers } from './accounts'
import { registerUsageHandlers } from './usage'
import { registerBehaviorHandlers } from './behavior'
import { registerColdTabHandlers } from './coldTabs'
import { registerUpdateHandlers } from './updater'
import { registerNotificationHandlers } from './notifications'
import { registerDepsHandlers } from './deps'
import { registerCreditsHandlers } from './credits'
import { openWindowOpenUrl, registerExternalLinkHandlers } from './externalLinks'
import { registerProjectHandlers } from './projects'
import { registerProjectGroupHandlers } from './projectGroups'
import { startProjectPurge } from './projectPurge'
import { setTrustBinary } from './projectTrust'
import { registerWorkspaceLayoutHandlers } from './workspaceLayouts'
import { registerUiStateHandlers } from './uiState'
import { themeArgument, watchSystemTheme, windowBackground } from './appearance'
import {
  rememberWindowState,
  restoreWindowMode,
  savedWindowBounds,
  savedZoomFactor
} from './windowState'
import { registerBiblioHandlers, registerBiblioImageScheme, closeBiblioWatchers } from './biblio'
import { registerProjectFileHandlers, closeProjectFileWatchers } from './projectFiles'
import { registerGitHandlers } from './git'
import { registerReviewHandlers } from './review'
import { registerConflictAgentHandlers } from './conflictAgent'
import { flushBranchNotices } from './gitBranch'
import { registerDeviceHandlers, stopAllDevices } from './device'
import { registerVaultHandlers } from './vault'
import { registerAskTerminal } from './askTerminal'
import { registerResterClientHandlers } from './resterClient'
import { registerSSHPaneHandlers } from './sshPane'
import { killAllRuns } from './sshRun'
import { registerNodeHandlers } from './node'
import {
  registerWindowControlHandlers,
  windowChromeOptions,
  wireMaximizeEvents
} from './windowControls'
import { installLgrass, installLgrassd, installLgrassconf } from './lgrassInstall'
import { ensureDaemonsRunning, killDaemons } from './daemons'
import { migrateStore } from './storeMigrate'
import { startWorkgroupBridge, stopWorkgroupBridge } from './workgroupBridge'
import { registerWorkgroupHandlers } from './workgroups'
import { destroyAllInstances } from './web'
import { registerDeviceTabHandlers } from './deviceTabs'

let mainWindow: BrowserWindow | undefined

function createWindow(): void {
  let closing = false
  const bounds = savedWindowBounds()
  const zoomFactor = savedZoomFactor(bounds)
  const win = new BrowserWindow({
    ...bounds,
    show: false,
    backgroundColor: windowBackground(),
    ...windowChromeOptions(zoomFactor),
    autoHideMenuBar: true,
    ...(process.platform === 'linux' ? { icon } : {}),
    webPreferences: {
      preload: join(__dirname, '../preload/index.js'),
      sandbox: false,
      zoomFactor,
      additionalArguments: [themeArgument()]
    }
  })
  mainWindow = win
  wireMaximizeEvents(win)

  win.on('ready-to-show', () => {
    restoreWindowMode(win)
    win.show()
  })

  win.on('close', (event) => {
    if (closing) return
    rememberWindowState(win)
    event.preventDefault()
    closing = true
    beginShutdown()
    if (hasGracefulShells()) win.webContents.send('window:closing')
    void stopGracefulShells().finally(() => win.destroy())
  })

  // Otherwise mainWindow keeps pointing at a destroyed BrowserWindow after
  // close. Accessing .webContents on it throws "Object has been
  // destroyed" for any handler still holding this getter.
  win.on('closed', () => {
    mainWindow = undefined
    destroyAllInstances()
  })

  win.webContents.setWindowOpenHandler((details) => {
    void openWindowOpenUrl(details.url)
    return { action: 'deny' }
  })

  if (is.dev && process.env['ELECTRON_RENDERER_URL']) {
    win.loadURL(process.env['ELECTRON_RENDERER_URL'])
  } else {
    win.loadFile(join(__dirname, '../renderer/index.html'))
  }
}

registerBiblioImageScheme()

app.whenReady().then(async () => {
  electronApp.setAppUserModelId('com.lemongrass.app')

  // Toggles DevTools with F12 in dev, blocks CommandOrControl+R in prod.
  app.on('browser-window-created', (_, window) => {
    optimizer.watchWindowShortcuts(window, { zoom: true })
  })

  // Before anything spawns a child, so PTYs and tools see the login shell's PATH, or on Windows the registry's.
  if (process.platform === 'win32') loadWindowsPath()
  else loadLoginEnv()

  const lgrassPath = installLgrass()
  const lgrassdPath = installLgrassd()
  installLgrassconf()
  if (lgrassdPath) {
    // Before the daemons and the window, so no daemon, hook or restored tab opens a store that still needs migrating.
    await migrateStore(lgrassdPath)
    void ensureDaemonsRunning(lgrassdPath)
  }

  registerNotificationHandlers(() => mainWindow)
  registerPtyHandlers(() => mainWindow?.webContents, lgrassdPath)
  registerAskTerminal()
  registerAccountHandlers(lgrassdPath)
  registerUsageHandlers(lgrassdPath, () => mainWindow?.webContents)
  registerBehaviorHandlers(lgrassdPath)
  registerColdTabHandlers(() => mainWindow?.webContents)
  registerUpdateHandlers(() => mainWindow)
  registerDepsHandlers(lgrassdPath, () => mainWindow)
  registerCreditsHandlers()
  registerExternalLinkHandlers()
  setTrustBinary(lgrassdPath)
  registerProjectHandlers(() => mainWindow)
  registerProjectGroupHandlers(lgrassdPath)
  startProjectPurge(lgrassdPath)
  registerWorkspaceLayoutHandlers()
  registerUiStateHandlers(() => mainWindow)
  watchSystemTheme(() => mainWindow)
  registerTabSessionHandlers(lgrassdPath)
  registerBiblioHandlers(() => mainWindow?.webContents)
  registerProjectFileHandlers(() => mainWindow?.webContents)
  registerGitHandlers(lgrassdPath)
  registerReviewHandlers()
  registerDeviceHandlers(() => mainWindow?.webContents)
  registerDeviceTabHandlers(lgrassPath)
  registerVaultHandlers()
  registerResterClientHandlers()
  registerSSHPaneHandlers(lgrassdPath)
  registerNodeHandlers()
  registerWindowControlHandlers(() => mainWindow)
  startWorkgroupBridge(() => mainWindow, lgrassdPath)
  registerWorkgroupHandlers(lgrassPath)
  registerConflictAgentHandlers(lgrassPath, () => mainWindow)

  createWindow()

  app.on('activate', function () {
    // On macOS it's common to re-create a window in the app when the
    // dock icon is clicked and there are no other windows open.
    if (BrowserWindow.getAllWindows().length === 0) createWindow()
  })
})

// The window's close handler defers the close to stop shells gracefully, and Electron treats a deferred close as
// cancelling app.quit(), so a requested quit is finished in window-all-closed. Without this, a quit on macOS (Cmd+Q,
// an update restart) would leave the app running with no window.
let quitRequested = false

app.on('before-quit', () => {
  quitRequested = true
  stopWorkgroupBridge()
  flushBranchNotices()
})

// macOS apps conventionally stay alive with no windows open until Cmd+Q.
app.on('window-all-closed', () => {
  killAllShells()
  stopAllDevices()
  killAllRuns()
  killDaemons()
  closeBiblioWatchers()
  closeProjectFileWatchers()
  if (process.platform !== 'darwin' || quitRequested) {
    app.quit()
  }
})

// SPDX-License-Identifier: MPL-2.0
// Copyright (C) 2026 The Lemongrass Authors

// The environment for adb, which may start the adb server: ADB_MDNS=0 unless the user set it. adb 37's
// mDNS backend aborts the whole server on some service names seen on the LAN, dropping every phone, and
// lemongrass uses no mDNS. Only the process that starts the server decides, so a server started by
// Flutter or an IDE keeps its own setting. lgrass does the same in internal/android Env.
export function adbEnv(base: NodeJS.ProcessEnv): NodeJS.ProcessEnv {
  if (base.ADB_MDNS !== undefined) return base
  return { ...base, ADB_MDNS: '0' }
}

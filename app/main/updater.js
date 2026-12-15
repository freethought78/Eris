// Live updates (DESIGN.md section 6, "Order, revised"): the app follows its
// servers. It checks for a newer Eris when a server it connects to is newer
// than it (conn.svelte.js), or when asked (Check for updates). When a server
// is newer, updating is compulsory (DESIGN.md 16.14): App.svelte downloads it
// at once and installs it as soon as it's ready, and the app starts again by
// itself and connects to its servers. Otherwise it says there's a newer
// version and updates on the user's word.
//
// Two ways (DESIGN.md 16.38): usually a code update (main/codeupdate.js: only
// Eris's code, the helper and the server, a few MB, started by main/boot.js);
// a full installer (electron-updater) only when Electron itself changed. Eris
// Test (16.37) follows its own track's lists and installers.
//
// Works in the Windows installer's copy and in the Linux AppImage. A copy run
// from the source folder doesn't update (its state is "dev"). ERIS_UPDATE_URL
// points the installer updates at another place with the same files, for testing.
const { app } = require('electron')
const path = require('node:path')
const { autoUpdater } = require('electron-updater')
const code = require('./codeupdate.js')

const TEST = process.env.ERIS_TRACK === 'test'
const VERSION = require('../package.json').version // the code that's running
const codeRoot = () => path.join(app.getPath('userData'), 'code')

let state = { state: 'idle' }
let send = () => {}
let pending = null // a code update's list, when that's the way
let installed = false // a code update is in place: restart into it

function set(s) {
  state = s
  send(state)
}

function canUpdate() {
  if (process.env.ERIS_UPDATE_URL) return true
  if (!app.isPackaged) return false
  if (process.platform === 'linux' && !process.env.APPIMAGE) return false // only the AppImage can replace itself
  return true
}

const fail = (err) => set({ state: 'error', error: String(err?.message || err) })

async function check() {
  if (!canUpdate()) {
    set({ state: 'dev' })
    return
  }
  if (process.env.ERIS_UPDATE_URL) return autoUpdater.checkForUpdates().catch(fail)
  set({ state: 'checking' })
  try {
    const list = await code.fetchList(code.listURL(TEST ? 'test' : 'stable'))
    const way = code.plan(list, { running: VERSION, base: process.env.ERIS_BASE, root: codeRoot() })
    pending = null
    if (way === 'latest') return set({ state: 'latest', version: VERSION })
    if (way === 'failed') return fail(`Eris ${list.version} didn't start properly on this PC; waiting for the next version`)
    if (way === 'code') {
      pending = list
      return set({ state: 'available', version: list.version })
    }
    await autoUpdater.checkForUpdates() // a new Electron: the full installer
  } catch (err) {
    fail(err)
  }
}

async function download() {
  if (!pending) return autoUpdater.downloadUpdate().catch(fail)
  const list = pending
  try {
    set({ state: 'downloading', version: list.version, percent: 0 })
    await code.install(list, { root: codeRoot(), progress: (p) => set({ state: 'downloading', version: list.version, percent: Math.round(p * 100) }) })
    installed = true
    set({ state: 'ready', version: list.version })
  } catch (err) {
    fail(err)
  }
}

function setup(sendFn) {
  send = sendFn
  autoUpdater.autoDownload = false
  autoUpdater.autoInstallOnAppQuit = false
  autoUpdater.allowPrerelease = TEST
  if (process.env.ERIS_UPDATE_URL) {
    autoUpdater.forceDevUpdateConfig = true
    autoUpdater.setFeedURL({ provider: 'generic', url: process.env.ERIS_UPDATE_URL })
  }
  autoUpdater.on('update-available', (i) => set({ state: 'available', version: i.version }))
  autoUpdater.on('update-not-available', () => set({ state: 'latest', version: VERSION }))
  autoUpdater.on('download-progress', (p) => set({ ...state, state: 'downloading', percent: Math.round(p.percent) }))
  autoUpdater.on('update-downloaded', (i) => set({ state: 'ready', version: i.version }))
  autoUpdater.on('error', fail)
  if (!canUpdate()) set({ state: 'dev' })
}

// markGood: this code update has started properly (main.js, once the window
// has loaded): it stays, and older ones go.
function markGood() {
  if (process.env.ERIS_CODE_DIR) code.markGood(codeRoot(), VERSION)
}

module.exports = {
  setup,
  check,
  status: () => state,
  download,
  // Restarted into the new version with nothing to click (DESIGN.md 16.14):
  // a code update by starting again; an installer silently (Windows shows no
  // window) and then started again.
  install: () => {
    if (installed) {
      app.relaunch()
      app.exit(0)
    } else autoUpdater.quitAndInstall(true, true)
  },
  markGood,
}

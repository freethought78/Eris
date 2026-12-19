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
const ffmpeg = require('./ffmpeg.js')
const fs = require('node:fs')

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

// The log gets all of it; the window the first line, cut short (electron-updater
// puts a whole HTTP answer and a stack in its messages).
const fail = (err) => {
  const all = String(err?.message || err)
  console.error(`update: failed: ${all}`)
  const line = all.split('\n')[0].replace(/\s+/g, ' ')
  set({ state: 'error', error: line.length > 160 ? line.slice(0, 157) + '...' : line })
}

async function check() {
  if (!canUpdate()) {
    set({ state: 'dev' })
    return
  }
  if (process.env.ERIS_UPDATE_URL) return autoUpdater.checkForUpdates().catch(fail)
  set({ state: 'checking' })
  try {
    const list = await code.fetchList(code.listURL(TEST ? 'test' : 'stable'))
    if (downloading) return // (one is already on its way)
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

// Every step says what it is and how far along (DESIGN.md 16.40): kind
// 'code' or 'installer', stage, bytes done of total; the window works out the
// speed and the time left.
// One download at a time: the window can ask again before it hears the first
// one started, and a second would delete the first one's files (found testing).
let downloading = null
function download() {
  downloading ||= fetchUpdate().finally(() => (downloading = null))
  return downloading
}

async function fetchUpdate() {
  if (!pending) {
    set({ state: 'downloading', kind: 'installer', stage: 'Eris', version: state.version, percent: 0, done: 0, total: 0 })
    return autoUpdater.downloadUpdate().catch(fail)
  }
  const list = pending
  const step = (stage, done, total) =>
    set({ state: 'downloading', kind: 'code', stage, version: list.version, done, total, percent: total ? Math.round((done / total) * 100) : 0 })
  try {
    step('Eris', 0, 0)
    const dest = await code.install(list, { root: codeRoot(), progress: (d, t) => step('Eris', d, t) })
    // The new version's video tools (Windows), fetched now if it uses other
    // ones, so nobody waits on them after the restart, mid-share.
    if (process.platform === 'win32') {
      let next = null
      try {
        next = JSON.parse(fs.readFileSync(path.join(dest, 'app.asar', 'main', 'ffmpeg.json'), 'utf8'))
      } catch {}
      if (next?.url && next.tag !== ffmpeg.pin.tag) await ffmpeg.fetchPin(next, (d, t) => step('video tools', d, t))
    }
    installed = true
    set({ state: 'ready', kind: 'code', version: list.version })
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
  autoUpdater.on('update-available', (i) => set({ state: 'available', kind: 'installer', version: i.version }))
  autoUpdater.on('update-not-available', () => set({ state: 'latest', version: VERSION }))
  autoUpdater.on('download-progress', (p) => set({ ...state, state: 'downloading', kind: 'installer', stage: 'Eris', percent: Math.round(p.percent), done: p.transferred, total: p.total }))
  autoUpdater.on('update-downloaded', (i) => set({ state: 'ready', kind: 'installer', version: i.version }))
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
  // a code update by starting again; an installer with its own progress
  // window on Windows (never a silent gap, 16.40), then started again.
  install: () => {
    if (installed) {
      // An AppImage runs from a temporary mount that's gone once it exits:
      // start the AppImage file itself again; and let go of the one-copy lock
      // first, or the new copy sees this one and quits (both found testing,
      // 2026-12-15).
      // Electron's own relaunch didn't start an AppImage again (tested), so
      // the new copy is started here, and anything that goes wrong is logged.
      app.releaseSingleInstanceLock()
      const exe = process.env.APPIMAGE || process.execPath
      const args = process.argv.slice(1)
      console.info(`update: restarting into the new version (${exe} ${args.join(' ')})`)
      try {
        require('node:child_process').spawn(exe, args, { detached: true, stdio: 'ignore', env: process.env }).unref()
      } catch (err) {
        console.error(`update: couldn't start Eris again: ${err.message || err}`)
        app.relaunch()
      }
      setTimeout(() => app.exit(0), 300)
    } else autoUpdater.quitAndInstall(process.platform !== 'win32', true)
  },
  markGood,
}

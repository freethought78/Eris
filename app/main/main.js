// Eris app, main process: the window, the saved server list, HTTP calls to
// servers, and the streaming helper (DESIGN.md section 4; the helper is
// helper/, started here and talked to with JSON lines on stdin and stdout).
const { app, BrowserWindow, ipcMain, screen, session, net, shell, dialog, desktopCapturer, powerMonitor, Notification } = require('electron')
const crypto = require('node:crypto')
const path = require('node:path')
const fs = require('node:fs')
const readline = require('node:readline')
const { spawn, execFileSync } = require('node:child_process')
const updater = require('./updater')
const host = require('./host')
const linuxInstall = require('./linux-install')
const contextMenu = require('./contextmenu')
const windowState = require('./windowstate')
const trayIcon = require('./tray')
const linkPreview = require('./preview')
const vpn = require('./vpn')
const ffmpeg = require('./ffmpeg')

// `Eris --server` only starts this PC's server in its own window (host.js)
// and exits: for a desktop shortcut that starts the server without the app.
const serverMode = process.argv.includes('--server')

// Automated tests: Chromium's fake microphone (a tone) and camera (a test
// picture), with no permission prompts, and no sound played on this PC.
// Silent: the tests check that sound arrives, and play nothing out loud.
// Eris Test (DESIGN.md 16.37): the same app installed as the test track, which
// rolls with every release candidate beside the stable Eris (its own name,
// folder and updates). main/boot.js says which track this install is (its
// installer's package.json); this code may be a code update (16.38).
const TEST = process.env.ERIS_TRACK === 'test'
const VERSION = require('../package.json').version // this code's version (a code update's own)

// Windows shows notifications under the app's id (as installed).
if (process.platform === 'win32') app.setAppUserModelId(TEST ? 'net.eris.test' : 'net.eris.app')

if (process.env.ERIS_FAKE_MEDIA) {
  app.commandLine.appendSwitch('use-fake-device-for-media-stream')
  if (!process.env.ERIS_SHOW_PICKER) app.commandLine.appendSwitch('use-fake-ui-for-media-stream') // (it skips the share picker too)
  app.commandLine.appendSwitch('mute-audio')
}

// ERIS_PROFILE=name keeps a separate server list and logs, so two copies can
// run on one PC (for testing).
if (process.env.ERIS_PROFILE) {
  app.setPath('userData', path.join(app.getPath('appData'), 'Eris-' + process.env.ERIS_PROFILE))
}

let win = null
const settingsWins = new Map() // the settings windows open now (windows.js), by name: yours, and one for each server
const isSettings = (name) => name === 'eris-settings' || name.startsWith('eris-server-')
const settingsPlace = (name) => (name === 'eris-settings' ? 'settings-window.json' : 'server-window.json')
const closeSettings = () => [...settingsWins.values()].forEach((w) => !w.isDestroyed() && w.close())
const helpers = {} // role ("host", "player" or "relay") -> child process

function userFile(name) {
  return path.join(app.getPath('userData'), name)
}

// The app's own settings (app.json): closeToTray; introducer, whether Eris
// may use an introducer at all (DESIGN.md 16.51).
const APP_DEFAULTS = { closeToTray: true, introducer: true }
function appSettings() {
  try {
    return { ...APP_DEFAULTS, ...JSON.parse(fs.readFileSync(userFile('app.json'), 'utf8')) }
  } catch {
    return { ...APP_DEFAULTS }
  }
}
function saveAppSettings(s) {
  try {
    fs.writeFileSync(userFile('app.json'), JSON.stringify(s))
  } catch {}
}

// What was chosen on the Windows installer's privacy page (build/installer.nsh)
// becomes the app's setting, once.
try {
  const f = userFile('installer.json')
  if (fs.existsSync(f)) {
    const c = JSON.parse(fs.readFileSync(f, 'utf8'))
    if (typeof c.introducer === 'boolean') saveAppSettings({ ...appSettings(), introducer: c.introducer })
    fs.rmSync(f, { force: true })
  }
} catch (err) {
  console.error("the installer's choices:", err)
}

function showWindow() {
  if (!win || win.isDestroyed()) return createWindow()
  if (win.isMinimized()) win.restore()
  win.show()
  win.focus()
}

function helperExe(name) {
  const exe = process.platform === 'win32' ? name + '.exe' : name
  if (process.env.ERIS_CODE_DIR) return path.join(process.env.ERIS_CODE_DIR, 'helper', exe) // a code update's own (16.38)
  if (app.isPackaged) return path.join(process.resourcesPath, 'helper', exe)
  const dev = process.platform === 'win32' ? ['helper', 'dist', 'windows', exe] : ['helper', 'bin', exe]
  return path.join(__dirname, '..', '..', ...dev)
}

function send(channel, data) {
  if (win && !win.isDestroyed()) win.webContents.send(channel, data)
}

// Push-to-talk: the key reader (helper/cmd/eris-keys) watches one key
// wherever you are and says when it goes down and up. '' stops it.
// If it stops by itself it's started again (it used to stay stopped, and the
// key was dead from then on: DESIGN.md 16.45), up to KEY_TRIES in a row.
const KEY_TRIES = 5
let keys = null
let keyFails = 0 // times in a row it stopped soon after starting
let keyAgain = 0 // the timer to start it again
function pushToTalk(code) {
  clearTimeout(keyAgain)
  keyFails = 0
  if (keys) {
    keys.kill()
    keys = null
  }
  if (code) watchKey(code)
}
function watchKey(code) {
  const exe = helperExe('eris-keys')
  // What the reader says (the key it watches, or why it can't) goes to the
  // window too, so it reaches the diagnostics (Dev Notes #114: F7 failed on
  // a tester's PC and the reason never left it).
  const note = (t) => send('ptt-note', t)
  if (!fs.existsSync(exe)) {
    console.error(`push-to-talk: ${exe} is missing`)
    return note(`the key reader is missing (${exe})`)
  }
  const child = spawn(exe, ['-key', code], { stdio: ['pipe', 'pipe', 'pipe'] })
  keys = child
  const started = Date.now()
  let watching = false // it could watch the key (else it has said why not)
  readline.createInterface({ input: child.stdout }).on('line', (l) => send('ptt', { down: l.trim() === 'down' }))
  readline.createInterface({ input: child.stderr }).on('line', (l) => {
    console.error(`push-to-talk: ${l}`)
    if (l.startsWith('watching ')) watching = true
    note(l)
  })
  const gone = (why) => {
    if (keys !== child) return // we stopped it, or another took over
    keys = null
    send('ptt', { down: false }) // a key held as it stopped counts as let go
    if (!watching) return note(`the key reader stopped (${why}) watching ${code}`)
    if (Date.now() - started > 60000) keyFails = 0
    if (++keyFails > KEY_TRIES) return note(`the key reader keeps stopping (${why}) watching ${code}; given up`)
    note(`the key reader stopped (${why}) watching ${code}; starting it again`)
    keyAgain = setTimeout(() => watchKey(code), 250 * 2 ** keyFails)
  }
  child.on('error', (err) => gone(err.message)) // it couldn't be started
  child.on('exit', (exitCode, signal) => gone(signal || `exit code ${exitCode}`))
}
ipcMain.handle('push-to-talk', (_e, code) => pushToTalk(typeof code === 'string' ? code : ''))

// Link previews: this app reads them itself, never a server (preview.js).
ipcMain.handle('link-preview', (_e, url) => linkPreview.preview(url))

// The controller driver (Windows, Dev Notes #190): games see a controller
// only through a driver, so Eris ships ViGEmBus's own signed installer and
// runs it once, when a host first shares a controller (Windows asks for
// permission). Linux needs nothing (uinput).
function padDriverInstalled() {
  if (process.platform !== 'win32') return true
  try {
    execFileSync('sc.exe', ['query', 'ViGEmBus'], { stdio: 'ignore', windowsHide: true })
    return true
  } catch {
    return false
  }
}
ipcMain.handle('pad-driver', () => ({ needed: process.platform === 'win32', installed: padDriverInstalled() }))
ipcMain.handle('pad-driver-install', async () => {
  if (padDriverInstalled()) return { ok: true }
  const exe = helperExe('ViGEmBus-setup').replace(/\.exe\.exe$/, '.exe')
  if (!fs.existsSync(exe)) return { ok: false, error: `the driver's installer isn't in this copy of Eris (${exe})` }
  // Elevated (Windows asks), quiet, no restart; waits for it to finish.
  const ps = `$p = Start-Process -FilePath '${exe.replace(/'/g, "''")}' -ArgumentList '/exenoui','/qn','/norestart' -Verb RunAs -Wait -PassThru; exit $p.ExitCode`
  const code = await new Promise((res) => {
    const c = spawn('powershell.exe', ['-NoProfile', '-NonInteractive', '-Command', ps], { windowsHide: true })
    c.on('exit', (n) => res(n ?? -1))
    c.on('error', () => res(-1))
  })
  const ok = padDriverInstalled()
  console.info(`controller driver: installer exited ${code}; ${ok ? 'installed' : 'not installed'}`)
  return ok ? { ok: true } : { ok: false, error: code === 1 || code === -1 ? 'Windows was asked for permission and it was refused, or the installer could not start' : `the installer stopped with code ${code}` }
})

// This PC's screen (Dev Notes: the up-front stream settings): its real size
// in pixels and refresh, whatever the window's zoom.
ipcMain.handle('screen-specs', () => {
  const d = win && !win.isDestroyed() ? screen.getDisplayMatching(win.getBounds()) : screen.getPrimaryDisplay()
  return { w: Math.round(d.size.width * d.scaleFactor), h: Math.round(d.size.height * d.scaleFactor), hz: Math.round(d.displayFrequency || 0) }
})

async function startHelper(role, opts) {
  stopHelper(role)
  const name = role === 'player' ? 'ptrecv' : 'ptsend'
  const exe = helperExe(name)
  const run = opts.run || 0 // the window's id for this run, on every message from it
  if (!fs.existsSync(exe)) {
    send('helper', { role, run, msg: { type: 'error', error: `The streaming helper is missing (${exe}).` } })
    return
  }
  // Windows: FFmpeg, downloaded once (ffmpeg.js).
  let ff = ''
  try {
    ff = await ffmpeg.ensure(path.dirname(exe))
  } catch (err) {
    send('helper', { role, run, msg: { type: 'error', error: `Eris couldn't download its video tools (${err.message || err}).` } })
    return
  }
  const args = ['-signal', 'stdio']
  if (role === 'relay') {
    // Passing on a share we watch (DESIGN.md 16.27): a process of its own.
    args.push('-relay', '-relay-kbps', String(opts.kbps || 0), '-relay-up', userFile('upload.json'))
  } else if (role === 'host') {
    // A shared screen is the one picked; Go Live streams the main one.
    const d = (opts.displayId && screen.getAllDisplays().find((x) => String(x.id) === String(opts.displayId))) || screen.getPrimaryDisplay()
    const b = d.bounds
    const s = d.scaleFactor || 1
    const region = `${Math.round(b.width * s)}x${Math.round(b.height * s)}+${Math.round(b.x * s)}+${Math.round(b.y * s)}`
    // Tests (ERIS_PROFILE e2e-...) have their own too, never the real one's.
    const prof = process.env.ERIS_PROFILE || ''
    const udpPort = opts.udpPort || (prof.startsWith('e2e') ? 7421 : 7401)
    args.push('-region', region, '-udp-port', String(udpPort))
    args.push('-lines', userFile('lines.json')) // tested lines, so a viewer known before doesn't wait for a test (DESIGN.md 16.50)
    // Captured as often as this screen refreshes (up to 120 a second): the
    // stream's frame rate is then the lower of this and the watcher's
    // screen (helper/cmd/ptsend/upfront.go).
    const hz = Math.round(d.displayFrequency || 0)
    if (hz >= 30) args.push('-fps', String(Math.min(hz, 120)))
    if (opts.windowId) args.push('-window', String(opts.windowId)) // one window, not the screen
    if (opts.shareOnly) args.push('-players', '0') // a shared screen: nobody plays
    else args.push('-pad')
    if (opts.publicAddr) args.push('-public', opts.publicAddr)
    // Tests never ask this PC's real router to forward anything.
    if (process.env.ERIS_FAKE_MEDIA) args.push('-router=false')
    // The game's sound goes to the player too, without this app's own
    // (the call's voices): Linux with PipeWire for now.
    // (Linux with PipeWire; Windows by its own capture that leaves programs out).
    if ((process.platform === 'linux' || process.platform === 'win32') && !opts.noSound) args.push('-game-sound', '-exclude-pid', String(process.pid))
  } else {
    args.push('-w', String(opts.width || 1280), '-h', String(opts.height || 720))
    if (opts.seconds) args.push('-seconds', String(opts.seconds))
    if (opts.fakeInput) args.push('-fake-input')
  }
  if (opts.extraArgs) args.push(...opts.extraArgs)
  // Tests only: more of the helper's flags (a simulated bad network, say).
  if (process.env.ERIS_FAKE_MEDIA && process.env.ERIS_HELPER_ARGS && role === 'host') args.push(...process.env.ERIS_HELPER_ARGS.split(' ').filter(Boolean))
  const cmd = exe
  fs.mkdirSync(userFile('logs'), { recursive: true })
  const stamp = new Date().toISOString().replace(/[:.]/g, '-')
  const logPath = userFile(path.join('logs', `${role}-${stamp}.log`))
  const log = fs.createWriteStream(logPath)
  // Tests stay silent: the player's sound goes to SDL's "dummy" output.
  const env = ffmpeg.env(process.env.ERIS_FAKE_MEDIA ? { ...process.env, SDL_AUDIODRIVER: 'dummy' } : process.env, ff)
  const child = spawn(cmd, args, { stdio: ['pipe', 'pipe', 'pipe'], env })
  helpers[role] = child
  child.stderr.pipe(log)
  readline.createInterface({ input: child.stdout }).on('line', (line) => {
    try {
      send('helper', { role, run, msg: JSON.parse(line) })
    } catch {
      log.write(line + '\n')
    }
  })
  child.on('exit', (code) => {
    if (helpers[role] === child) delete helpers[role]
    send('helper', { role, run, msg: { type: 'exit', code, log: logPath } })
  })
  child.on('error', (err) => send('helper', { role, run, msg: { type: 'error', error: String(err) } }))
}

function stopHelper(role) {
  const child = helpers[role]
  if (!child) return
  delete helpers[role]
  // Asked to stop, the helper ends its run and sends its summary (a stream
  // test's results); it's killed only if it hasn't gone after 5 s.
  try {
    child.stdin.write(JSON.stringify({ type: 'stop' }) + '\n')
  } catch {}
  setTimeout(() => child.kill(), 5000)
}

// The app's logs (logs/ in its data folder) are kept for 3 days: app.log is
// today's (an older one is renamed app-DAY.log), helper sessions have their
// own files, and anything older than 3 days is deleted at each start. A day's
// app.log stops at 100 MB.
const LOG_DAYS = 3
const LOG_DAY_MAX = 100 * 1024 * 1024

function openAppLog() {
  const dir = userFile('logs')
  fs.mkdirSync(dir, { recursive: true })
  const day = (d) => d.toISOString().slice(0, 10)
  const current = path.join(dir, 'app.log')
  try {
    const st = fs.statSync(current)
    if (day(st.mtime) !== day(new Date())) fs.renameSync(current, path.join(dir, `app-${day(st.mtime)}.log`))
  } catch {}
  const cut = Date.now() - LOG_DAYS * 24 * 3600 * 1000
  for (const f of fs.readdirSync(dir)) {
    try {
      if (fs.statSync(path.join(dir, f)).mtimeMs < cut) fs.rmSync(path.join(dir, f))
    } catch {}
  }
  let size = 0
  try {
    size = fs.statSync(current).size
  } catch {}
  const out = fs.createWriteStream(current, { flags: 'a' })
  let full = false
  return {
    write(text) {
      if (full) return
      if (size + text.length > LOG_DAY_MAX) {
        full = true
        out.write('--- this log reached its size limit for today\n')
        return
      }
      size += text.length
      out.write(text)
    },
  }
}

function createWindow() {
  const state = windowState.load(userFile('window.json'))
  win = new BrowserWindow({
    width: state.width || 1100,
    height: state.height || 720,
    ...(state.x != null ? { x: state.x, y: state.y } : {}),
    show: false,
    backgroundColor: '#1a1a2e',
    title: app.isPackaged ? (TEST ? 'Eris Test' : 'Eris') : 'Eris (dev)',
    icon: path.join(__dirname, '..', 'build', 'icon.png'),
    webPreferences: {
      preload: path.join(__dirname, 'preload.js'),
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
      // Full speed behind other windows or minimised: a call, its meters,
      // and a player's controller (sent every 4 ms) must not slow down.
      backgroundThrottling: false,
    },
  })
  win.setMenuBarVisibility(false)
  if (state.maximized) win.maximize()
  if (state.fullscreen) win.setFullScreen(true)
  win.once('ready-to-show', () => win.show())
  // A code update that got this far, and stays up a while, has started properly (16.38).
  win.webContents.once('did-finish-load', () => setTimeout(() => updater.markGood(), 10000))
  // Closing the window keeps Eris running in the tray (a call goes on);
  // Quit in the tray's menu ends it.
  win.on('close', (e) => {
    if (app.isQuitting || !appSettings().closeToTray || !tray) return
    e.preventDefault()
    closeSettings()
    win.hide()
    if (!toldTray) {
      toldTray = true
      new Notification({ title: 'Eris is still running', body: 'Open it again from its tray icon (or by starting Eris). Quit from the tray icon\'s menu.', silent: true }).show()
    }
  })
  windowState.track(win, userFile('window.json'))
  win.on('closed', closeSettings)
  contextMenu.setup(win, send)
  // The window keeps its own title (the page's would hide "(dev)").
  win.on('page-title-updated', (e) => e.preventDefault())
  // Links in messages open in the browser; the window never goes anywhere
  // else. The one window it opens itself: a video popped out (a blank page
  // the window fills with the video, Chat.svelte).
  win.webContents.setWindowOpenHandler(({ url, frameName }) => {
    if (url === 'about:blank' && frameName.startsWith('eris-pop-')) {
      return {
        action: 'allow',
        overrideBrowserWindowOptions: { width: 960, height: 560, backgroundColor: '#000000', autoHideMenuBar: true, icon: path.join(__dirname, '..', 'build', 'icon.png') },
      }
    }
    // Settings (windows.js), where and how big they were left.
    // Yours, and one for each server.
    if (url === 'about:blank' && isSettings(frameName)) {
      const s = windowState.load(userFile(settingsPlace(frameName)))
      const others = [...settingsWins.keys()].filter((n) => settingsPlace(n) === settingsPlace(frameName)).length
      if (s.x != null) (s.x += 36 * others), (s.y += 36 * others) // (not exactly over the one that's open)
      return {
        action: 'allow',
        overrideBrowserWindowOptions: {
          width: s.width || 980, height: s.height || 720, ...(s.x != null ? { x: s.x, y: s.y } : {}), minWidth: 560, minHeight: 400,
          backgroundColor: '#1a1a2e', autoHideMenuBar: true, title: 'Settings - Eris', icon: path.join(__dirname, '..', 'build', 'icon.png'),
        },
      }
    }
    // The room's table in a window of its own (Table.svelte, TableWindow.svelte):
    // this same app, showing only that table.
    const own = win.webContents.getURL().split('#')[0]
    if (frameName.startsWith('eris-table-') && url.split('#')[0] === own && url.includes('#table?')) {
      return {
        action: 'allow',
        overrideBrowserWindowOptions: {
          width: 1280, height: 860, backgroundColor: '#1e5a3c', autoHideMenuBar: true, title: 'Table - Eris',
          icon: path.join(__dirname, '..', 'build', 'icon.png'),
          webPreferences: { preload: path.join(__dirname, 'preload.js'), contextIsolation: true, nodeIntegration: false, sandbox: true },
        },
      }
    }
    if (/^https?:\/\//.test(url)) shell.openExternal(url)
    return { action: 'deny' }
  })
  // Windows Eris opens itself go nowhere else, and open links in the browser.
  win.webContents.on('did-create-window', (child, { frameName }) => {
    child.setMenuBarVisibility(false)
    if (isSettings(frameName)) {
      settingsWins.set(frameName, child)
      const file = userFile(settingsPlace(frameName))
      if (windowState.load(file).maximized) child.maximize()
      windowState.track(child, file)
      contextMenu.attach(child, send)
      child.on('closed', () => settingsWins.get(frameName) === child && settingsWins.delete(frameName))
    }
    child.webContents.setWindowOpenHandler(({ url }) => {
      if (/^https?:\/\//.test(url)) shell.openExternal(url)
      return { action: 'deny' }
    })
    child.webContents.on('will-navigate', (e, url) => {
      if (!url.startsWith('file://')) {
        e.preventDefault()
        if (/^https?:\/\//.test(url)) shell.openExternal(url)
      }
    })
    child.webContents.on('console-message', (e) => appLog.write(`[${e.level}] (table window) ${e.message}\n`))
    child.webContents.on('render-process-gone', (e, d) => appLog.write(`[main] window's page gone: ${d.reason}\n`))
  })
  win.webContents.on('will-navigate', (e, url) => {
    if (!url.startsWith('file://')) {
      e.preventDefault()
      if (/^https?:\/\//.test(url)) shell.openExternal(url)
    }
  })
  // The window's console goes to logs/app.log, to find problems on a PC we
  // can't see.
  const appLog = openAppLog()
  appLog.write(`--- ${new Date().toISOString()} Eris ${VERSION} on ${process.platform}${process.env.ERIS_CODE_DIR ? ' (code update)' : ''}\n`)
  win.webContents.on('console-message', (e) => appLog.write(`[${e.level}] ${e.message}\n`))
  win.webContents.on('render-process-gone', (_e, d) => appLog.write(`window process gone: ${d.reason}\n`))
  win.loadFile(path.join(__dirname, '..', 'dist', 'index.html'))
}

// For automated tests: --auto='{"join":...}' or ERIS_AUTO='{...}' is handed
// to the window. (On Windows the command line loses JSON's quotes, so tests
// there use the environment.)
function autoConfig() {
  const a = process.argv.find((x) => x.startsWith('--auto='))
  const text = a ? a.slice('--auto='.length) : process.env.ERIS_AUTO
  if (!text) return null
  try {
    return JSON.parse(text)
  } catch {
    return null
  }
}

// Servers' certificates (server/tls.go): each server makes its own, and the
// join link carries its fingerprint. A server's certificate is trusted when
// it matches the one pinned for its host name; a server added before
// encryption is pinned the first time it's seen. Any other certificate is
// refused. Everything else (GitHub, for updates) is checked the usual way.
let knownHosts = new Set() // host names of the saved servers
let pins = {} // host name -> fingerprint (base64url SHA-256 of the certificate)
const refused = new Set() // host names whose certificate didn't match

function hostOf(address) {
  return String(address || '').replace(/^\w+:\/\//, '').replace(/[/#].*$/, '').replace(/:\d+$/, '').replace(/^\[|\]$/g, '')
}

function loadPins() {
  try {
    pins = JSON.parse(fs.readFileSync(userFile('pins.json'), 'utf8'))
  } catch {
    pins = {}
  }
}

function savePins() {
  fs.mkdirSync(app.getPath('userData'), { recursive: true })
  fs.writeFileSync(userFile('pins.json'), JSON.stringify(pins, null, 2), { mode: 0o600 })
}

function noteServers(list) {
  knownHosts = new Set(list.map((s) => hostOf(s.address)))
  let changed = false
  for (const s of list) {
    // A pin from a join link wins (the owner may have made a new certificate).
    if (s.pin && pins[hostOf(s.address)] !== s.pin) {
      pins[hostOf(s.address)] = s.pin
      refused.delete(hostOf(s.address))
      changed = true
    }
  }
  if (changed) savePins()
}

function fingerprint(cert) {
  const der = Buffer.from(String(cert.data).replace(/-----[^-]+-----/g, '').replace(/\s+/g, ''), 'base64')
  return crypto.createHash('sha256').update(der).digest('base64url')
}

function verifyCertificate(req, done) {
  const host = req.hostname
  const pin = pins[host]
  if (!pin && !knownHosts.has(host)) return done(-3) // not one of our servers
  const fp = fingerprint(req.certificate)
  if (pin === fp) return done(0)
  if (!pin) {
    pins[host] = fp // first sight of a server added before encryption
    savePins()
    return done(0)
  }
  if (!refused.has(host)) send('cert-refused', host) // the window says why it can't connect
  refused.add(host)
  done(-2)
}

ipcMain.handle('servers-load', () => {
  let list = []
  try {
    list = JSON.parse(fs.readFileSync(userFile('servers.json'), 'utf8'))
  } catch {}
  noteServers(list)
  return list
})

ipcMain.handle('servers-save', (_e, list) => {
  fs.mkdirSync(app.getPath('userData'), { recursive: true })
  fs.writeFileSync(userFile('servers.json'), JSON.stringify(list, null, 2), { mode: 0o600 })
  noteServers(list)
})

// The member's account key (DESIGN.md 16.36): one file, readable only by this
// user, kept across updates.
// Eris Test with no key yet takes the stable Eris's (read only), so testers
// arrive on the test server as themselves.
ipcMain.handle('identity-load', () => {
  const files = [userFile('identity.json')]
  if (TEST) files.push(path.join(app.getPath('appData'), 'Eris', 'identity.json'))
  for (const f of files) {
    try {
      return JSON.parse(fs.readFileSync(f, 'utf8'))
    } catch {}
  }
  return null
})
ipcMain.handle('identity-save', (_e, id) => {
  if (!id?.pub || !id?.priv) return
  fs.mkdirSync(app.getPath('userData'), { recursive: true })
  fs.writeFileSync(userFile('identity.json'), JSON.stringify({ pub: id.pub, priv: id.priv, old: Array.isArray(id.old) ? id.old : [] }), { mode: 0o600 })
})

// A server that moved to another name (DESIGN.md 16.13): the new name gets
// the old one's pin, so only that same server is accepted there.
ipcMain.handle('pin-move', (_e, { from, to }) => {
  const p = pins[hostOf(from)]
  if (!p || !to) return false
  pins[hostOf(to)] = p
  knownHosts.add(hostOf(to))
  refused.delete(hostOf(to))
  savePins()
  return true
})

// A join link's pin, before the server is saved (joining needs it first).
// Without one (an address typed by hand), the first certificate seen is
// trusted from then on.
// The fingerprint this app holds for a server (what it checks every
// connection against), for signing in by key (DESIGN.md 16.36): never what a
// server says of itself.
ipcMain.handle('pin-of', (_e, address) => pins[hostOf(address)] || '')

ipcMain.handle('pin', (_e, { address, pin }) => {
  const host = hostOf(address)
  knownHosts.add(host)
  if (!pin) return
  pins[host] = pin
  refused.delete(host)
  savePins()
})

function netError(url, err) {
  if (refused.has(hostOf(url))) {
    return "This server's certificate has changed, so it may not be your server. If its owner made a new one, remove the server and join again with the new link."
  }
  return String(err.cause?.code || err.message || err)
}

// Uploading a file for a message: the window hands over the bytes.
ipcMain.handle('upload', async (_e, { id, url, token, type, data }) => {
  try {
    // Sent in pieces, telling the window how far along it is (16.40).
    const buf = Buffer.from(data)
    const PIECE = 256 * 1024
    let sent = 0
    const body = new ReadableStream({
      pull(c) {
        if (sent >= buf.length) return c.close()
        const piece = buf.subarray(sent, sent + PIECE)
        sent += piece.length
        c.enqueue(piece)
        if (id) send('upload-progress', { id, done: sent, total: buf.length })
      },
    })
    const res = await net.fetch(url, {
      method: 'POST',
      headers: { 'Content-Type': type || 'application/octet-stream', Authorization: 'Bearer ' + token },
      body,
      duplex: 'half',
    })
    let json = null
    try {
      json = await res.json()
    } catch {}
    return { status: res.status, json }
  } catch (err) {
    return { status: 0, json: { error: netError(url, err) } }
  }
})

// Saving a file from a message: asks where (the usual save dialog).
// Screenshots for automated checks only (ERIS_SHOTS: the folder they go in).
ipcMain.handle('test-shot', async (_e, name, ofSettings) => {
  const dir = process.env.ERIS_SHOTS
  if (!dir || !process.env.ERIS_FAKE_MEDIA || !win || !/^[a-z0-9-]+$/.test(String(name))) return false
  const img = await ((ofSettings && [...settingsWins.values()].at(-1)) || win).webContents.capturePage()
  fs.writeFileSync(path.join(dir, name + '.png'), img.toPNG())
  return true
})

ipcMain.handle('download', (_e, url) => {
  if (win && !win.isDestroyed() && /^https:\/\//.test(url)) win.webContents.downloadURL(url)
})

// Sharing a screen or window: the window shows its own picker (thumbnails of
// every screen and window); its answer comes back here. Sound with the share
// is Windows only (Chromium's "loopback"). Automated tests pick the first
// screen (ERIS_AUTO_SHARE).
const picks = new Map() // request number -> resolve
let pickCount = 0
// The game share for spectators (Play Together) takes the main screen, the
// one the host helper streams, without asking.
let mainScreenNext = false
ipcMain.handle('share-main-screen-next', () => (mainScreenNext = true))
function shareHandler(_request, callback) {
  // Screens and windows asked for apart: together, one failing (no window
  // list on some desktops) leaves both empty.
  const get = (type) => desktopCapturer.getSources({ types: [type], thumbnailSize: { width: 320, height: 180 }, fetchWindowIcons: false }).catch(() => [])
  Promise.all([get('screen'), get('window')])
    .then(([screens, windows]) => [...screens, ...windows])
    .then(async (sources) => {
      let choice = null
      if (mainScreenNext) {
        mainScreenNext = false
        const id = String(screen.getPrimaryDisplay().id)
        const s = sources.find((s) => s.display_id === id) || sources.find((s) => s.id.startsWith('screen:'))
        // Windows: the PC's sound too (without the call's voices: the page
        // asks for that); Linux gets it from the host helper's device.
        choice = { id: s?.id, audio: process.platform === 'win32' }
      } else if (process.env.ERIS_AUTO_SHARE) {
        choice = { id: sources.find((s) => s.id.startsWith('screen:'))?.id, audio: false }
      } else {
        const n = ++pickCount
        const list = sources
          .filter((s) => !['Eris', 'Eris Test', 'Eris (dev)'].includes(s.name))
          .map((s) => ({ id: s.id, name: s.name, screen: s.id.startsWith('screen:'), display: s.display_id, thumb: s.thumbnail.toDataURL() }))
        send('pick-share', { n, sources: list, canAudio: process.platform === 'win32' })
        choice = await new Promise((resolve) => picks.set(n, resolve))
      }
      const source = choice && sources.find((s) => s.id === choice.id)
      if (!source) return callback({})
      callback({ video: source, ...(choice.audio && process.platform === 'win32' ? { audio: 'loopback' } : {}) })
    })
    .catch(() => callback({}))
}
ipcMain.handle('share-picked', (_e, { n, id, audio }) => {
  picks.get(n)?.(id ? { id, audio } : null)
  picks.delete(n)
})

// HTTP to a server, from here rather than the window (no cross-origin limits).
// Links to servers through an introducer (DESIGN.md 16.23; server/link.go):
// eris-server -link offers the server on a local port, under a name of its
// own (Chromium sends *.localhost to this PC), pinned to the server's
// fingerprint like any server's address.
const links = new Map() // fingerprint -> Promise of {ok, address, server} or {ok: false, error}
const linkChildren = new Set() // the running ones, to end when the introducer is turned off
function linkStart(fp, via) {
  if (!appSettings().introducer) return Promise.resolve({ ok: false, error: 'the introducer is turned off' })
  if (links.has(fp)) return links.get(fp)
  const p = new Promise((resolve) => {
    let exe
    try {
      exe = host.serverProgram()
    } catch (err) {
      return resolve({ ok: false, error: String(err.message || err) })
    }
    const child = spawn(exe, ['-link', fp, '-via', via], { stdio: ['pipe', 'pipe', 'ignore'], windowsHide: true })
    linkChildren.add(child)
    let buf = ''
    let done = false
    const finish = (r) => {
      if (done) return
      done = true
      if (!r.ok) {
        links.delete(fp)
        child.kill()
      }
      resolve(r)
    }
    child.stdout.on('data', (d) => {
      buf += d
      let i
      while ((i = buf.indexOf('\n')) >= 0) {
        const line = buf.slice(0, i)
        buf = buf.slice(i + 1)
        let m
        try {
          m = JSON.parse(line)
        } catch {
          continue
        }
        if (m.type === 'ready') {
          const name = 'l' + fp.slice(0, 16).toLowerCase().replace(/[^a-z0-9]/g, 'x') + '.localhost'
          pins[name] = fp
          knownHosts.add(name)
          refused.delete(name)
          console.info(`link: ${fp.slice(0, 8)}… through ${via}, server at ${m.server}, here on port ${m.port}`)
          finish({ ok: true, address: `${name}:${m.port}`, server: m.server, turn: m.turn })
        } else if (m.type === 'error') {
          console.info(`link: ${fp.slice(0, 8)}…: ${m.error}`)
          finish({ ok: false, error: m.error })
        } else if (m.type === 'lost') console.info(`link: ${fp.slice(0, 8)}… lost; reconnecting`)
      }
    })
    child.on('exit', () => {
      linkChildren.delete(child)
      links.delete(fp)
      finish({ ok: false, error: 'the link stopped' })
    })
    setTimeout(() => finish({ ok: false, error: 'no answer in 30 s' }), 30000)
  })
  links.set(fp, p)
  return p
}
ipcMain.handle('link-start', (_e, { fp, via }) => linkStart(String(fp), String(via)))

ipcMain.handle('api', async (_e, { method, url, token, body, timeout }) => {
  try {
    const res = await net.fetch(url, {
      method,
      headers: {
        'Content-Type': 'application/json',
        ...(token ? { Authorization: 'Bearer ' + token } : {}),
      },
      body: body ? JSON.stringify(body) : undefined,
      signal: AbortSignal.timeout(timeout || 10000),
    })
    let json = null
    try {
      json = await res.json()
    } catch {}
    return { status: res.status, json }
  } catch (err) {
    return { status: 0, json: { error: netError(url, err) } }
  }
})

// The PC's own error log around a problem, for diagnostics (DESIGN.md
// 16.16; temporary, while Eris is being tested): the last few minutes,
// only graphics drivers, crashes and hangs, and sound devices. Windows: the
// System and Application logs (no admin needed). Linux: the kernel's
// messages in the journal (GPU errors and resets).
const SYS_SOURCES = 'nvlddmkm|amdkmdag|amdwddmg|igfx|igdkmd|Display|dxgkrnl|LiveKernelEvent|Application Error|Application Hang|Windows Error Reporting|Audio|WHEA'
ipcMain.handle('system-events', async (_e, minutes) => {
  const m = Math.max(1, Math.min(30, Number(minutes) || 5))
  const run = (cmd, args) =>
    new Promise((resolve) => {
      let out = ''
      let err = ''
      const c = spawn(cmd, args, { windowsHide: true })
      const t = setTimeout(() => c.kill(), 15000)
      c.stdout.on('data', (d) => (out += d))
      c.stderr.on('data', (d) => (err += d))
      c.on('error', (e) => (clearTimeout(t), resolve({ out: '', err: String(e.message || e) })))
      c.on('close', () => (clearTimeout(t), resolve({ out, err })))
    })
  if (process.platform === 'win32') {
    const ps = `$e = Get-WinEvent -FilterHashtable @{LogName='System','Application'; StartTime=(Get-Date).AddMinutes(-${m}); Level=1,2,3} -ErrorAction SilentlyContinue | Where-Object { $_.ProviderName -match '${SYS_SOURCES}' } | Select-Object -First 40; ` +
      `$e | ForEach-Object { '{0:HH:mm:ss} {1} {2} {3}: {4}' -f $_.TimeCreated, $_.LevelDisplayName, $_.ProviderName, $_.Id, (($_.Message -replace '\\s+',' ').Substring(0, [Math]::Min(300, ($_.Message -replace '\\s+',' ').Length))) }`
    const r = await run('powershell.exe', ['-NoProfile', '-NonInteractive', '-Command', ps])
    return { lines: r.out.split(/\r?\n/).filter(Boolean).slice(0, 40), error: r.err.trim().slice(0, 300) || undefined }
  }
  if (process.platform === 'linux') {
    const r = await run('journalctl', ['-k', '--since', `-${m}min`, '-p', 'warning', '-o', 'short-iso', '--no-pager', '-q'])
    const lines = r.out.split('\n').filter((l) => /NVRM|Xid|nvidia|amdgpu|i915|xe |drm|GPU|gpu hang|ring .* timeout|snd|usb .* disconnect/i.test(l)).slice(-40)
    return { lines, error: r.err.trim().slice(0, 300) || undefined }
  }
  return { lines: [], error: 'not on this system' }
})

// The end of a helper's log, for diagnostics (only logs in our own folder).
ipcMain.handle('log-tail', (_e, file) => {
  const dir = userFile('logs') + path.sep
  const p = path.resolve(String(file || ''))
  if (!p.startsWith(dir)) return []
  try {
    const lines = fs.readFileSync(p, 'utf8').split('\n')
    // A crash's reason is at the start of its dump, which a plain tail cut
    // off (Dev Notes: a Windows helper crashed six times, reasons lost):
    // keep the log up to the crash, the reason and the crashing goroutine's
    // first lines, then the end.
    const at = lines.findIndex((l) => /^(panic: |fatal error: |Exception 0x|SIGSEGV|unexpected fault address)/.test(l))
    if (at < 0 || lines.length <= 300) return lines.slice(-300)
    const head = lines.slice(Math.max(0, at - 40), at + 60)
    const tail = lines.slice(Math.max(at + 60, lines.length - 200))
    return [...head, ...(tail.length && at + 60 < lines.length - 200 ? ['... (the rest of the crash dump left out) ...'] : []), ...tail]
  } catch {
    return []
  }
})

ipcMain.on('eris-track', (e) => (e.returnValue = TEST ? 'test' : 'stable'))
ipcMain.handle('update-status', () => updater.status())
ipcMain.handle('update-check', () => updater.check())
ipcMain.handle('update-download', () => updater.download())
ipcMain.handle('update-install', () => updater.install())

ipcMain.handle('helper-start', (_e, { role, opts }) => startHelper(role, opts || {}))
ipcMain.handle('helper-stop', (_e, role) => stopHelper(role))
ipcMain.handle('helper-send', (_e, { role, msg }) => {
  const child = helpers[role]
  if (!child) return
  child.stdin.write(JSON.stringify(msg) + '\n')
})
// The graphics card(s) and driver, for diagnostics: a share's encoder and
// capture depend on them (danny's NVENC wouldn't open; driver crashes).
let gpuText = null
async function gpu() {
  if (gpuText !== null) return gpuText
  try {
    const g = await Promise.race([app.getGPUInfo('basic'), new Promise((r) => setTimeout(() => r(null), 3000))])
    const hex = (n) => '0x' + Number(n || 0).toString(16).padStart(4, '0')
    gpuText = (g?.gpuDevice || []).map((d) => `${hex(d.vendorId)}:${hex(d.deviceId)}${d.driverVersion ? ' driver ' + d.driverVersion : ''}${d.active ? ' (in use)' : ''}`).join(', ')
  } catch {
    gpuText = ''
  }
  return gpuText
}

ipcMain.handle('info', async () => ({
  gpu: await gpu(),
  version: VERSION,
  platform: process.platform,
  canHost: process.platform === 'linux' || process.platform === 'win32', // Go Live (Play Together hosting)
  dev: !app.isPackaged,
  track: TEST ? 'test' : 'stable',
  auto: autoConfig(),
  test: !!process.env.ERIS_FAKE_MEDIA, // automated tests: no desktop notifications
}))

let tray = null
let toldTray = false
ipcMain.handle('voice-state', (_e, s) => trayIcon.voice(win, s || {}))
ipcMain.handle('app-settings', (_e, change) => {
  const s = { ...appSettings(), ...(change || {}) }
  if (change) saveAppSettings(s)
  if (change?.introducer === false) for (const c of linkChildren) c.stdin.end() // (it says goodbye to the server, then ends)
  return s
})

// How long the PC has had no keyboard, mouse or game controller input (for
// "away"): controllers are watched by the key reader (eris-keys -pads).
let lastPad = 0
function watchPads() {
  const exe = helperExe('eris-keys')
  if (!fs.existsSync(exe)) return
  const child = spawn(exe, ['-pads'], { stdio: ['pipe', 'pipe', 'ignore'] })
  readline.createInterface({ input: child.stdout }).on('line', () => (lastPad = Date.now()))
  child.on('error', () => {})
  app.on('will-quit', () => child.kill())
}
// Network changes (DESIGN.md 16.3 B): a VPN switched on or off, Wi-Fi to a
// cable, a new address. Direct connections (cameras, shares) made before it
// go stale, so the window is told and reconnects them. Checked every 3 s by
// the PC's addresses (no outside traffic); said once things have settled.
let netSig = ''
let netTimer = 0
function netSignature() {
  const out = []
  for (const [name, list] of Object.entries(require('node:os').networkInterfaces())) {
    for (const a of list || []) if (!a.internal) out.push(`${name}=${a.address}`)
  }
  return out.sort().join(',')
}
// Windows: FFmpeg comes down once, in the background, soon after start, so
// it's here before the first share (ffmpeg.js).
// Windows: the video tools (FFmpeg) are fetched as soon as Eris starts, not
// when someone first shares, with their progress shown (DESIGN.md 16.40).
ffmpeg.onStatus((s) => send('ffmpeg', s))
ipcMain.handle('ffmpeg-status', () => ffmpeg.status())
app.whenReady().then(() => ffmpeg.ensure(path.dirname(helperExe('ptsend'))).catch((err) => console.info(`ffmpeg: not downloaded yet (${err.message || err})`)))
app.whenReady().then(() => {
  netSig = netSignature()
  // Said twice: at once, so the servers are looked after first (DESIGN.md
  // 16.52), and when it has settled (a VPN takes a second to come up).
  const changed = () => {
    send('net-moved')
    clearTimeout(netTimer)
    netTimer = setTimeout(() => send('net-change'), 2500)
  }
  setInterval(() => {
    const now = netSignature()
    if (now === netSig) return
    netSig = now
    changed()
  }, 1000)
  // Waking up: connections may have died in their sleep, with nothing else changed.
  powerMonitor.on('resume', changed)
})

// Going around a VPN (vpn.js, DESIGN.md 16.19).
function startExcluded() {
  const exe = process.env.APPIMAGE || process.execPath
  // After a moment, so this one has gone and let go of the one-Eris lock.
  const child = spawn('/bin/sh', ['-c', 'sleep 1.5; exec "$0" "$@"', vpn.mullvadExclude(), exe, ...process.argv.slice(1)], {
    detached: true, stdio: 'ignore', cwd: process.cwd(), env: { ...process.env, ERIS_VPN_EXCLUDED: '1' },
  })
  child.unref()
}
ipcMain.handle('vpn-status', async () => ({ ...(await vpn.status(helperExe)), chosen: appSettings().vpnBypass || '' }))
ipcMain.handle('vpn-bypass', async (_e, on) => {
  const st = await vpn.status(helperExe)
  if (!on) {
    saveAppSettings({ ...appSettings(), vpnBypass: '' })
    if (st.id === 'mullvad' && process.platform !== 'linux' && vpn.mullvadCli()) {
      for (const p of st.paths) await vpn.run(vpn.mullvadCli(), ['split-tunnel', 'app', 'remove', p])
    }
    return { ok: true, next: process.platform === 'linux' }
  }
  if (st.id !== 'mullvad' || !st.oneClick) return { ok: false, error: `${st.name || 'This VPN'} can't be set from Eris: follow its steps instead` }
  const r = await vpn.mullvadOn(helperExe)
  if (!r.ok) return r
  saveAppSettings({ ...appSettings(), vpnBypass: 'mullvad' })
  // Starting again makes every connection afresh, outside the tunnel.
  setTimeout(() => {
    app.isQuitting = true
    if (r.relaunch === 'exclude') startExcluded()
    else app.relaunch()
    app.exit(0)
  }, 600)
  return { ok: true, restarting: true }
})

// PC sound into the call (Dev Notes #220): the share helper captures what this
// PC plays, without Eris's own sound (ptsend -pc-sound), as raw 48 kHz stereo
// 16-bit PCM; it goes to the window, which sends it into the call.
let pcSound = null
ipcMain.handle('pc-sound', async (_e, on) => {
  if (pcSound) {
    pcSound.stdin.end()
    const old = pcSound
    setTimeout(() => old.kill(), 2000)
    pcSound = null
  }
  if (!on) return { ok: true }
  const exe = helperExe('ptsend')
  if (!fs.existsSync(exe)) return { ok: false, error: "this PC's Eris has no sound helper" }
  let ff = ''
  try {
    ff = await ffmpeg.ensure(path.dirname(exe)) // Windows: FFmpeg, downloaded once (ffmpeg.js)
  } catch (err) {
    return { ok: false, error: `Eris couldn't download its video tools (${err.message || err})` }
  }
  return new Promise((resolve) => {
    const child = spawn(exe, ['-pc-sound', '-exclude-pid', String(process.pid)], { stdio: ['pipe', 'pipe', 'pipe'], windowsHide: true, env: ffmpeg.env(process.env, ff) })
    pcSound = child
    let err = ''
    let answered = false
    const answer = (v) => !answered && ((answered = true), resolve(v))
    child.stdout.on('data', (b) => {
      answer({ ok: true })
      if (child === pcSound) send('pc-sound', b)
    })
    child.stderr.on('data', (b) => (err = (err + b).slice(-400)))
    child.on('error', (e) => answer({ ok: false, error: String(e.message || e) }))
    child.on('exit', () => {
      answer({ ok: false, error: err.trim().replace(/^pc sound: /, '') || 'the sound capture stopped' })
      if (child === pcSound) {
        pcSound = null
        send('pc-sound-end', err.trim())
      }
    })
    setTimeout(() => answer({ ok: false, error: 'no sound came from the capture in 5 seconds' }), 5000)
  })
})
app.on('will-quit', () => pcSound?.kill())

// The player's controller, read natively while playing through the call
// (eris-keys -padstate; the browser's own reading missed a player's
// controller: Dev Notes #72). Lines go to the window as they come.
let padReader = null
ipcMain.handle('pad-reader', (_e, on) => {
  if (padReader) {
    padReader.kill()
    padReader = null
  }
  if (!on) return false
  const exe = helperExe('eris-keys')
  if (!fs.existsSync(exe)) return false
  const child = spawn(exe, ['-padstate'], { stdio: ['pipe', 'pipe', 'ignore'] })
  padReader = child
  readline.createInterface({ input: child.stdout }).on('line', (line) => send('pad-state', line))
  child.on('error', () => {})
  child.on('exit', () => padReader === child && (padReader = null))
  return true
})
app.on('will-quit', () => padReader?.kill())
ipcMain.handle('idle-seconds', () => Math.min(powerMonitor.getSystemIdleTime(), lastPad ? Math.floor((Date.now() - lastPad) / 1000) : Infinity))

// A notification was clicked: bring the window forward.
ipcMain.handle('focus-window', () => {
  if (!win || win.isDestroyed()) return
  if (win.isMinimized()) win.restore()
  win.show()
  win.focus()
})

// Settings, already open: in front again.
ipcMain.handle('front-settings', (_e, name) => {
  const w = settingsWins.get(String(name || 'eris-settings'))
  if (!w || w.isDestroyed()) return
  if (w.isMinimized()) w.restore()
  w.focus()
})

// Hosting a server on this PC.
ipcMain.handle('host-status', async () => ({
  ...(await host.status()),
  canAddIcon: linuxInstall.canInstall(),
  serverIcon: linuxInstall.hasServerIcon(),
}))
ipcMain.handle('host-add-icon', () => linuxInstall.addServerIcon())
ipcMain.handle('host-start', () => host.start(appSettings()))
ipcMain.handle('host-action', (_e, what) => (['stop', 'restart', 'update'].includes(what) ? host.action(what) : null))
ipcMain.handle('host-log', () => host.log())
ipcMain.handle('host-public', (_e, name) => host.setPublic(name))

if (serverMode) {
  app.whenReady().then(async () => {
    linuxInstall.integrate()
    const r = await host.start(appSettings())
    if (!r.ok) dialog.showErrorBox('Eris server', r.error)
    app.quit()
  })
} else {
  // Going around Mullvad on Linux (vpn.js, DESIGN.md 16.19): its exclusion
  // is by process, so while it's chosen, Eris starts itself again through
  // mullvad-exclude (once: the new start is marked).
  if (process.platform === 'linux' && appSettings().vpnBypass === 'mullvad' && !process.env.ERIS_VPN_EXCLUDED && !process.env.ERIS_FAKE_MEDIA && vpn.mullvadExclude()) {
    startExcluded()
    app.exit(0)
    return // (CommonJS: the rest of this file is skipped; the new start takes over)
  }
  // One Eris at a time (per data folder): starting it again shows the window.
  if (!app.requestSingleInstanceLock()) {
    app.quit()
  } else {
    app.on('second-instance', () => showWindow())
  }
  app.on('before-quit', () => (app.isQuitting = true))
  app.whenReady().then(() => {
    if (!process.env.ERIS_FAKE_MEDIA) tray = trayIcon.setup(showWindow) // (no tray icons from tests)
    loadPins()
    watchPads()
    session.defaultSession.setCertificateVerifyProc(verifyCertificate)
    // YouTube's player (videos played in the chat) won't play without
    // knowing which app embeds it: the app says, by its id, as YouTube
    // asks apps to.
    session.defaultSession.webRequest.onBeforeSendHeaders({ urls: ['https://www.youtube-nocookie.com/*'] }, (d, cb) => {
      if (!d.requestHeaders.Referer) d.requestHeaders.Referer = 'https://net.eris.app/'
      cb({ requestHeaders: d.requestHeaders })
    })
    session.defaultSession.setDisplayMediaRequestHandler(shareHandler)
    linuxInstall.integrate() // app menu and desktop icon, like an installer (AppImage only)
    createWindow()
    updater.setup((s) => send('update', s))
  })
  app.on('window-all-closed', () => {
    pushToTalk('')
    for (const role of Object.keys(helpers)) stopHelper(role)
    app.quit()
  })
}

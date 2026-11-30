// The Arcade (DESIGN.md 13): a window of its own for old console games the
// host owns (EmulatorJS, fetched from its own site) and browser game sites.
// It has its own cookies (a separate session) and no access to Eris's own
// functions; its only bridge (arcade-preload.js) turns controllers into keys.
const { BrowserWindow, ipcMain, shell } = require('electron')
const path = require('node:path')

let win = null
let keysOn = false
const KEY_OK = /^(?:[A-Z]|Up|Down|Left|Right|Space|Enter|Shift|Control|Alt|Escape|Backspace|num[0-9]|numadd|numsub|nummult|numdec)$/

// open shows the Arcade; it says once its page has loaded (and its title).
async function open() {
  if (win && !win.isDestroyed()) {
    win.show()
    win.focus()
    return { ok: true, title: win.getTitle() }
  }
  win = new BrowserWindow({
    width: 1280,
    height: 800,
    backgroundColor: '#14141f',
    title: 'Arcade - Eris',
    autoHideMenuBar: true,
    icon: path.join(__dirname, '..', 'build', 'icon.png'),
    webPreferences: { preload: path.join(__dirname, 'arcade-preload.js'), contextIsolation: true, nodeIntegration: false, sandbox: true, partition: 'persist:arcade' },
  })
  win.setMenuBarVisibility(false)
  const loaded = win.loadFile(path.join(__dirname, '..', 'arcade', 'arcade.html'))
  // Browser game sites open here; their own pop-ups go to the browser.
  win.webContents.setWindowOpenHandler(({ url }) => {
    if (/^https?:\/\//.test(url)) shell.openExternal(url)
    return { action: 'deny' }
  })
  win.webContents.on('will-navigate', (e, url) => {
    if (!/^(https?:|file:)/.test(url)) e.preventDefault()
  })
  win.on('closed', () => (win = null))
  try {
    await loaded
    return { ok: true, title: win.getTitle() }
  } catch (err) {
    return { ok: false, error: String(err.message || err) }
  }
}

function setup() {
  ipcMain.handle('arcade-open', () => open())
  ipcMain.handle('arcade-close', () => win?.close())
  ipcMain.handle('arcade-keys', (e, v) => {
    if (!win || e.sender !== win.webContents) return keysOn
    if (typeof v === 'boolean') keysOn = v
    return keysOn
  })
  ipcMain.on('arcade-key', (e, { key, down } = {}) => {
    if (!win || e.sender !== win.webContents || !keysOn || !KEY_OK.test(String(key))) return
    win.webContents.sendInputEvent({ type: down ? 'keyDown' : 'keyUp', keyCode: key })
  })
}

module.exports = { setup, open }

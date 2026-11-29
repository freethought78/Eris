// The tray icon: closing the window keeps Eris running (in a call too),
// and the icon brings it back or quits. It also shows your voice at a
// glance: a green dot while your voice is going out, a dim one in a call,
// red when muted (on Windows the taskbar button shows the dot too).
// Starting Eris again also brings the window back (main.js), for desktops
// that don't show tray icons.
const { Tray, Menu, nativeImage, app } = require('electron')
const path = require('node:path')

let tray = null
let base = null
const icons = {}

// withDot draws a coloured dot in the bottom-right corner of an icon.
function withDot(img, [r, g, b]) {
  const size = img.getSize()
  const bmp = Buffer.from(img.toBitmap()) // BGRA
  const rad = Math.round(size.width * 0.22)
  const cx = size.width - rad - 1
  const cy = size.height - rad - 1
  for (let y = 0; y < size.height; y++) {
    for (let x = 0; x < size.width; x++) {
      const d = Math.hypot(x - cx, y - cy)
      if (d > rad + 1.5) continue
      const i = (y * size.width + x) * 4
      if (d > rad) bmp.set([20, 20, 30, 255], i) // a dark rim
      else bmp.set([b, g, r, 255], i)
    }
  }
  return nativeImage.createFromBitmap(bmp, size)
}

// dot is a plain coloured dot, for the taskbar button's corner (Windows
// lays it over the app's own icon; a whole small icon there looked like a
// second copy of Eris: Dev Notes #76).
function dot([r, g, b]) {
  const n = 16
  const bmp = Buffer.alloc(n * n * 4) // transparent
  const c = (n - 1) / 2
  for (let y = 0; y < n; y++) {
    for (let x = 0; x < n; x++) {
      const d = Math.hypot(x - c, y - c)
      if (d > 7.5) continue
      const i = (y * n + x) * 4
      if (d > 6) bmp.set([20, 20, 30, 255], i) // a dark rim
      else bmp.set([b, g, r, 255], i)
    }
  }
  return nativeImage.createFromBitmap(bmp, { width: n, height: n })
}

function icon(kind) {
  if (!icons[kind]) {
    icons[kind] =
      kind === 'talking' ? withDot(base, [78, 204, 163]) : kind === 'call' ? withDot(base, [40, 110, 90]) : kind === 'muted' ? withDot(base, [233, 69, 96]) : base
  }
  return icons[kind]
}

function setup(show) {
  base = nativeImage.createFromPath(path.join(__dirname, '..', 'build', 'icon.png')).resize({ width: 32, height: 32 })
  try {
    tray = new Tray(base)
  } catch {
    return null // no tray on this desktop: starting Eris again brings the window back
  }
  tray.setToolTip('Eris')
  tray.setContextMenu(
    Menu.buildFromTemplate([
      { label: 'Show Eris', click: show },
      { type: 'separator' },
      { label: 'Quit Eris', click: () => ((app.isQuitting = true), app.quit()) },
    ]),
  )
  tray.on('click', show)
  return tray
}

// voice shows where your voice is: {inCall, sending, muted}.
function voice(win, s) {
  const kind = !s.inCall ? 'idle' : s.muted ? 'muted' : s.sending ? 'talking' : 'call'
  if (tray) {
    tray.setImage(icon(kind))
    tray.setToolTip(kind === 'idle' ? 'Eris' : kind === 'talking' ? 'Eris: in a call, talking' : kind === 'muted' ? 'Eris: in a call, muted' : 'Eris: in a call')
  }
  if (process.platform === 'win32' && win && !win.isDestroyed()) {
    win.setOverlayIcon(kind === 'idle' ? null : dot(kind === 'talking' ? [78, 204, 163] : kind === 'muted' ? [233, 69, 96] : [40, 110, 90]), kind)
  }
}

module.exports = { setup, voice }

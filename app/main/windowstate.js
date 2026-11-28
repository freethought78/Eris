// The window opens where and how it was left: size, place, maximized or
// fullscreen (kept in window.json in the app's data folder). A place on a
// screen that's no longer there is dropped.
const { screen } = require('electron')
const fs = require('node:fs')

function load(file) {
  try {
    const s = JSON.parse(fs.readFileSync(file, 'utf8'))
    const onScreen = screen.getAllDisplays().some((d) => {
      const a = d.workArea
      return s.x < a.x + a.width - 50 && s.x + s.width > a.x + 50 && s.y < a.y + a.height - 50 && s.y + s.height > a.y
    })
    if (!onScreen) delete s.x, delete s.y
    return s
  } catch {
    return {}
  }
}

// track saves the window's state as it changes.
function track(win, file) {
  let t = 0
  const save = () => {
    clearTimeout(t)
    t = setTimeout(() => {
      if (win.isDestroyed()) return
      const b = win.getNormalBounds()
      try {
        fs.writeFileSync(file, JSON.stringify({ ...b, maximized: win.isMaximized(), fullscreen: win.isFullScreen() }))
      } catch {}
    }, 400)
  }
  for (const ev of ['resize', 'move', 'maximize', 'unmaximize', 'enter-full-screen', 'leave-full-screen']) win.on(ev, save)
  win.on('close', () => {
    clearTimeout(t)
    const b = win.getNormalBounds()
    try {
      fs.writeFileSync(file, JSON.stringify({ ...b, maximized: win.isMaximized(), fullscreen: win.isFullScreen() }))
    } catch {}
  })
}

module.exports = { load, track }

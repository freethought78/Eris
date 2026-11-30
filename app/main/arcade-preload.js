// The Arcade window's only bridge (main/arcade.js): turning controllers into
// key presses, for browser games that only read the keyboard. It reads the
// controllers (players' come in as virtual ones) and asks the main process
// to press keys; nothing else of Eris is reachable from this window.
const { contextBridge, ipcRenderer } = require('electron')

// Each player's keys: directions, then buttons A, B, X, Y (and Start).
const KEYS = [
  { up: 'W', down: 'S', left: 'A', right: 'D', b: ['Space', 'E', 'Q', 'R'], start: 'Escape' },
  { up: 'Up', down: 'Down', left: 'Left', right: 'Right', b: ['Enter', 'Shift', 'Control', 'Alt'], start: 'Backspace' },
  { up: 'I', down: 'K', left: 'J', right: 'L', b: ['O', 'U', 'Y', 'P'], start: 'H' },
  { up: 'num8', down: 'num5', left: 'num4', right: 'num6', b: ['num0', 'numadd', 'numsub', 'nummult'], start: 'numdec' },
]

let on = false
const held = new Map() // "pad:key" -> true

function press(key, down) {
  const k = key
  if (!!held.get(k) === down) return
  held.set(k, down)
  ipcRenderer.send('arcade-key', { key, down })
}

function poll() {
  if (on) {
    const pads = navigator.getGamepads ? [...navigator.getGamepads()].filter(Boolean) : []
    pads.slice(0, 4).forEach((p, i) => {
      const k = KEYS[i]
      const ax = p.axes || []
      const btn = (n) => !!p.buttons?.[n]?.pressed
      press(k.up, btn(12) || (ax[1] ?? 0) < -0.5)
      press(k.down, btn(13) || (ax[1] ?? 0) > 0.5)
      press(k.left, btn(14) || (ax[0] ?? 0) < -0.5)
      press(k.right, btn(15) || (ax[0] ?? 0) > 0.5)
      k.b.forEach((key, n) => press(key, btn(n)))
      press(k.start, btn(9))
    })
  }
  setTimeout(poll, 16)
}

ipcRenderer.invoke('arcade-keys').then((v) => {
  on = !!v
  poll()
})

contextBridge.exposeInMainWorld('arcade', {
  keys: (v) => {
    on = !!v
    ipcRenderer.invoke('arcade-keys', !!v)
  },
})

// The player's controller, sent to the host's helper over the call (playing
// through the call: stream.svelte.js). The same packets as the direct lane's
// player (helper/internal/pad): every packet carries the whole state, so a
// lost one is simply replaced by the next. Read 250 times a second; sent on
// every change, and at least every 100 ms.
import { voice } from './voice.svelte.js'

let timer = 0
let seq = 0
let to = ''
let last = ''
let lastSent = 0
let onSecond = null
let secondAt = 0

// Standard mapping (the browser's) to our button bits (pad.go's order).
const BITS = [
  [0, 1 << 0], // A
  [1, 1 << 1], // B
  [2, 1 << 2], // X
  [3, 1 << 3], // Y
  [4, 1 << 4], // LB
  [5, 1 << 5], // RB
  [8, 1 << 6], // Back
  [9, 1 << 7], // Start
  [16, 1 << 8], // Guide
  [10, 1 << 9], // LS
  [11, 1 << 10], // RS
  [12, 1 << 11], // Up
  [13, 1 << 12], // Down
  [14, 1 << 13], // Left
  [15, 1 << 14], // Right
]

const axis = (v) => Math.max(-32768, Math.min(32767, Math.round((v || 0) * 32767)))
const trig = (b) => Math.max(0, Math.min(255, Math.round((b?.value || 0) * 255)))

// pick: the first real controller (not the host's own virtual one, which a
// player on the same PC would see).
function pick() {
  for (const g of navigator.getGamepads?.() || []) if (g && g.connected && !/Eris Pad/i.test(g.id)) return g
  return null
}

function tick() {
  const now = performance.now()
  if (onSecond && now - secondAt >= 1000) {
    secondAt = now
    onSecond()
  }
  const g = pick()
  let buttons = 0
  let lx = 0, ly = 0, rx = 0, ry = 0, lt = 0, rt = 0
  if (g) {
    for (const [i, bit] of BITS) if (g.buttons[i]?.pressed) buttons |= bit
    lx = axis(g.axes[0])
    ly = axis(g.axes[1])
    rx = axis(g.axes[2])
    ry = axis(g.axes[3])
    lt = trig(g.buttons[6])
    rt = trig(g.buttons[7])
  }
  const key = `${buttons},${lx},${ly},${rx},${ry},${lt},${rt}`
  if (key === last && now - lastSent < 100) return
  last = key
  lastSent = now
  const b = new DataView(new ArrayBuffer(24))
  seq = (seq + 1) >>> 0
  b.setUint32(0, seq, true)
  b.setBigInt64(4, BigInt(Math.round(now * 1e6)), true)
  b.setUint16(12, buttons, true)
  b.setInt16(14, lx, true)
  b.setInt16(16, ly, true)
  b.setInt16(18, rx, true)
  b.setInt16(20, ry, true)
  b.setUint8(22, lt)
  b.setUint8(23, rt)
  voice.sendData(new Uint8Array(b.buffer), to, 'eris-pad')
}

// startPads sends our controller to the host's helper (its identity in the
// call) until stopPads; each second also calls `second` (for the summary).
export function startPads(helperIdentity, second) {
  stopPads()
  to = helperIdentity
  onSecond = second || null
  secondAt = performance.now()
  last = ''
  timer = setInterval(tick, 4)
}

export function stopPads() {
  clearInterval(timer)
  timer = 0
  onSecond = null
}

import { bridge } from './bridge.js'
// The player's controller, sent straight to the host's helper, peer to peer
// (peer.svelte.js, stream.svelte.js). The same packets as the direct lane's
// player (helper/internal/pad): every packet carries the whole state, so a
// lost one is simply replaced by the next. Read 250 times a second; sent on
// every change, twice more on the next two reads (the same packet: the host
// applies a sequence number once), so one lost packet doesn't hold a change
// back until the next; and at least every 100 ms.
//
// Read natively by the helper's key reader (eris-keys -padstate: SDL's game
// controllers on Windows, with its layouts for non-Xbox pads; the joystick
// devices on Linux), since the browser's own reading sent nothing but
// "untouched" for a player (Dev Notes #72). The browser's reading is used
// only for a controller it knows the standard layout of: a raw one puts
// buttons and axes in the wrong places, and one at rest looked in use (a
// trigger resting at -1 read as half in), so it kept taking over from the
// right reading, flashing between the two (a GameSir, 2026-12-16).
import { playingPeer } from './peer.svelte.js'

let timer = 0
let seq = 0
let last = ''
let lastSent = 0
let again = 0 // copies of the latest change still to send
let packet = null
let onSecond = null
let secondAt = 0
let native = null // the native reader's latest: {name, st: [buttons, lx, ly, rx, ry, lt, rt]}
let offNative = null
let source = '' // for the diagnostics: which controller, and how it's read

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
  for (const g of navigator.getGamepads?.() || []) if (g && g.connected && g.mapping === 'standard' && !/Eris Pad/i.test(g.id)) return g
  return null
}

// fromBrowser reads a browser gamepad as [buttons, lx, ly, rx, ry, lt, rt].
function fromBrowser(g) {
  let buttons = 0
  for (const [i, bit] of BITS) if (g.buttons[i]?.pressed) buttons |= bit
  return [buttons, axis(g.axes[0]), axis(g.axes[1]), axis(g.axes[2]), axis(g.axes[3]), trig(g.buttons[6]), trig(g.buttons[7])]
}

// used: a button held, a stick off its middle, or a trigger in.
function used(st) {
  if (!st) return false
  const [b, lx, ly, rx, ry, lt, rt] = st
  return b !== 0 || [lx, ly, rx, ry].some((v) => Math.abs(v) > 8000) || lt > 40 || rt > 40
}

function fromNative(line) {
  if (line.startsWith('name ')) native = { name: line.slice(5), st: native?.st || [0, 0, 0, 0, 0, 0, 0] }
  else if (line.startsWith('pad ')) native = { name: native?.name || 'controller', st: line.slice(4).split(' ').map(Number) }
  else if (line === 'none') native = null
}

function note(s) {
  if (s === source) return
  source = s
  console.info(`controller: ${s}`)
  // The host logs it too ("name ..." on the same channel; a host from before
  // this ignores it: not a controller packet's size), so a wrong reading can
  // be seen from the host's side.
  playingPeer()?.send('eris-pad', new TextEncoder().encode('name ' + s))
}

function tick() {
  const now = performance.now()
  if (onSecond && now - secondAt >= 1000) {
    secondAt = now
    onSecond()
  }
  // The native reading (SDL on Windows, Linux's joystick devices) whenever
  // it has a controller; the browser's only when it has none. Windows shows
  // an Xbox controller twice: through XInput (right) and as a generic HID
  // device, whose triggers share one axis resting in the middle (half a
  // trigger "held" at rest) and whose axes and buttons sit elsewhere; the
  // browser saw that one, and since its rest looked like use it kept taking
  // over from the right reading, flashing between the two (danny's GameSir
  // T7, 2026-12-16). SDL's layouts cover the pads the native reader used to
  // miss, so the browser's reading isn't needed alongside it.
  const nat = native ? native.st : null
  const g = nat ? null : pick()
  const br = g ? fromBrowser(g) : null
  const src = nat ? 'native' : br ? 'browser' : ''
  let [buttons, lx, ly, rx, ry, lt, rt] = src === 'native' ? nat : src === 'browser' ? br : [0, 0, 0, 0, 0, 0, 0]
  if (src === 'native') note(`${native.name} (read natively)`)
  else if (src === 'browser') note(`${g.id} (read by the browser, standard layout)`)
  else note('none found')
  const key = `${buttons},${lx},${ly},${rx},${ry},${lt},${rt}`
  if (key === last && now - lastSent < 100) {
    if (again > 0 && packet) {
      again--
      send(packet)
    }
    return
  }
  again = key === last ? 0 : 2 // a keep-alive isn't repeated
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
  packet = new Uint8Array(b.buffer)
  send(packet)
}

// send: straight to the host's helper (peer to peer), the only way.
function send(p) {
  playingPeer()?.send('eris-pad', p)
}

// startPads sends our controller to the host's helper (its identity in the
// call) until stopPads; each second also calls `second` (for the summary).
export function startPads(second) {
  stopPads()
  native = null
  source = ''
  offNative = bridge.onPadState?.(fromNative) || null
  bridge.padReader?.(true)
  onSecond = second || null
  secondAt = performance.now()
  last = ''
  again = 0
  packet = null
  timer = setInterval(tick, 4)
}

export function stopPads() {
  clearInterval(timer)
  timer = 0
  onSecond = null
  if (offNative) {
    offNative()
    offNative = null
    bridge.padReader?.(false)
  }
  native = null
}

// Eris's sounds, made on the fly (no sound files): one for each event
// (private messages, mentions, calls, streams, tables...) and ringtones for
// calls. tools/sound-preview plays them all side by side. Your own
// ringtone (a sound file you choose) is kept in this PC's browser storage.
// Tests run with all sound muted (main.js), so they never play out loud.

let ctx = null
function ac() {
  if (!ctx || ctx.state === 'closed') ctx = new AudioContext()
  if (ctx.state === 'suspended') ctx.resume().catch(() => {})
  return ctx
}

export const whisper = () => play('dm')
export const chime = () => play('mention')

// --- The event sounds' instrument (2026-12-06: louder, fuller, each with
// its own character) ---
// Everything goes through one bus: a soft limiter (so stacked sounds never
// clip), the volume (Settings), and a little room echo made here from noise.
let bus = null
let out = null
let room = null
let noiseBuf = null
function chain() {
  const c = ac()
  if (bus && bus.context === c) return c
  const lim = c.createDynamicsCompressor()
  lim.threshold.value = -9
  lim.knee.value = 6
  lim.ratio.value = 10
  lim.attack.value = 0.002
  lim.release.value = 0.12
  out = c.createGain()
  out.gain.value = soundVolume()
  bus = c.createGain()
  bus.connect(lim).connect(out).connect(c.destination)
  room = c.createConvolver()
  room.buffer = echo(c, 1.6)
  room.connect(lim)
  noiseBuf = c.createBuffer(1, c.sampleRate, c.sampleRate)
  const d = noiseBuf.getChannelData(0)
  for (let i = 0; i < d.length; i++) d[i] = Math.random() * 2 - 1
  return c
}
// echo: a room's answer, stereo noise dying away over secs.
function echo(c, secs) {
  const n = Math.floor(c.sampleRate * secs)
  const b = c.createBuffer(2, n, c.sampleRate)
  for (let ch = 0; ch < 2; ch++) {
    const d = b.getChannelData(ch)
    for (let i = 0; i < n; i++) d[i] = (Math.random() * 2 - 1) * Math.pow(1 - i / n, 3.2)
  }
  return b
}
// voice: where one layer goes (pan -1 left to 1 right; wet: how much echo).
function voiceOut(c, pan = 0, wet = 0.25, t = 0, panTo = null, len = 0) {
  const p = c.createStereoPanner()
  p.pan.setValueAtTime(pan, t)
  if (panTo !== null) p.pan.linearRampToValueAtTime(panTo, t + len)
  p.connect(bus)
  if (wet > 0) {
    const w = c.createGain()
    w.gain.value = wet
    p.connect(w).connect(room)
  }
  return p
}
function env(c, t, vol, len, attack = 0.004) {
  const g = c.createGain()
  g.gain.setValueAtTime(0.0001, t)
  g.gain.exponentialRampToValueAtTime(vol, t + attack)
  g.gain.exponentialRampToValueAtTime(0.0001, t + len)
  return g
}
const N = (midi) => 440 * Math.pow(2, (midi - 69) / 12)

// bell: an FM bell (ratio 3.5 glassy, 1.4 round), ringing for len.
function bell(f, at, { len = 1.2, vol = 0.4, ratio = 3.5, index = 2.2, pan = 0, wet = 0.35 } = {}) {
  const c = chain()
  const t = c.currentTime + at
  const car = c.createOscillator()
  const mod = c.createOscillator()
  const depth = c.createGain()
  car.frequency.value = f
  mod.frequency.value = f * ratio
  depth.gain.setValueAtTime(f * index, t)
  depth.gain.exponentialRampToValueAtTime(f * 0.03, t + len * 0.7)
  mod.connect(depth).connect(car.frequency)
  car.connect(env(c, t, vol, len)).connect(voiceOut(c, pan, wet, t))
  for (const o of [car, mod]) (o.start(t), o.stop(t + len + 0.05))
}
// pluck: two detuned saws through a filter that closes quickly.
function pluck(f, at, { len = 0.5, vol = 0.35, bright = 8, pan = 0, wet = 0.25, type = 'sawtooth' } = {}) {
  const c = chain()
  const t = c.currentTime + at
  const lp = c.createBiquadFilter()
  lp.type = 'lowpass'
  lp.Q.value = 3
  lp.frequency.setValueAtTime(Math.min(f * bright, 16000), t)
  lp.frequency.exponentialRampToValueAtTime(f * 1.2, t + len * 0.6)
  const g = env(c, t, vol, len, 0.003)
  lp.connect(g).connect(voiceOut(c, pan, wet, t))
  for (const d of [-7, 7]) {
    const o = c.createOscillator()
    o.type = type
    o.frequency.value = f
    o.detune.value = d
    o.connect(lp)
    o.start(t)
    o.stop(t + len + 0.05)
  }
}
// stab: a brassy chord whose filter opens (or, closing, falls away), with
// an optional slide in pitch (2 = up an octave, 0.5 = down one).
function stab(fs, at, { len = 0.6, vol = 0.3, attack = 0.025, open = true, slide = 1, pan = 0, wet = 0.3 } = {}) {
  const c = chain()
  const t = c.currentTime + at
  const lp = c.createBiquadFilter()
  lp.type = 'lowpass'
  lp.Q.value = 4
  lp.frequency.setValueAtTime(open ? 300 : 5000, t)
  lp.frequency.exponentialRampToValueAtTime(open ? 5000 : 250, t + len * 0.8)
  lp.connect(env(c, t, vol, len, attack)).connect(voiceOut(c, pan, wet, t))
  for (const f of fs) {
    for (const d of [-9, 9]) {
      const o = c.createOscillator()
      o.type = 'sawtooth'
      o.frequency.setValueAtTime(f, t)
      if (slide !== 1) o.frequency.exponentialRampToValueAtTime(f * slide, t + len)
      o.detune.value = d
      o.connect(lp)
      o.start(t)
      o.stop(t + len + 0.05)
    }
  }
}
// thump: a short drop in pitch, felt as much as heard (body, presence).
function thump(at, { from = 170, to = 48, len = 0.28, vol = 0.6 } = {}) {
  const c = chain()
  const t = c.currentTime + at
  const o = c.createOscillator()
  o.frequency.setValueAtTime(from, t)
  o.frequency.exponentialRampToValueAtTime(to, t + len * 0.7)
  o.connect(env(c, t, vol, len, 0.002)).connect(voiceOut(c, 0, 0.05, t))
  o.start(t)
  o.stop(t + len + 0.05)
}
// tick: a crisp click of noise.
function tick(at, { vol = 0.35, freq = 2500, len = 0.04, pan = 0 } = {}) {
  const c = chain()
  const t = c.currentTime + at
  const s = c.createBufferSource()
  s.buffer = noiseBuf
  const bp = c.createBiquadFilter()
  bp.type = 'bandpass'
  bp.frequency.value = freq
  bp.Q.value = 1.2
  s.connect(bp).connect(env(c, t, vol, len, 0.001)).connect(voiceOut(c, pan, 0.15, t))
  s.start(t)
  s.stop(t + len + 0.02)
}
// whoosh: filtered noise sweeping from one pitch to another, and across.
function whoosh(at, { from = 300, to = 3000, len = 0.4, vol = 0.3, pan = -0.6, panTo = 0.6 } = {}) {
  const c = chain()
  const t = c.currentTime + at
  const s = c.createBufferSource()
  s.buffer = noiseBuf
  const bp = c.createBiquadFilter()
  bp.type = 'bandpass'
  bp.Q.value = 2.5
  bp.frequency.setValueAtTime(from, t)
  bp.frequency.exponentialRampToValueAtTime(to, t + len)
  const g = c.createGain()
  g.gain.setValueAtTime(0.0001, t)
  g.gain.exponentialRampToValueAtTime(vol, t + len * 0.55)
  g.gain.exponentialRampToValueAtTime(0.0001, t + len)
  s.connect(bp).connect(g).connect(voiceOut(c, pan, 0.3, t, panTo, len))
  s.start(t)
  s.stop(t + len + 0.02)
}
// bloop: a sine bending from one pitch to another (a bubble).
function bloop(at, { from = 400, to = 1000, len = 0.12, vol = 0.35, pan = 0 } = {}) {
  const c = chain()
  const t = c.currentTime + at
  const o = c.createOscillator()
  o.frequency.setValueAtTime(from, t)
  o.frequency.exponentialRampToValueAtTime(to, t + len * 0.8)
  o.connect(env(c, t, vol, len, 0.003)).connect(voiceOut(c, pan, 0.2, t))
  o.start(t)
  o.stop(t + len + 0.05)
}
// mallet: a wooden bar (marimba-like): the note and a quickly dying overtone.
function mallet(f, at, { len = 0.6, vol = 0.45, pan = 0 } = {}) {
  const c = chain()
  const t = c.currentTime + at
  for (const [m, v, l] of [[1, vol, len], [4, vol * 0.35, len * 0.25], [10, vol * 0.08, len * 0.08]]) {
    const o = c.createOscillator()
    o.frequency.value = f * m
    o.connect(env(c, t, v, l, 0.002)).connect(voiceOut(c, pan, 0.3, t))
    o.start(t)
    o.stop(t + l + 0.05)
  }
}
// buzz: a phone-like buzz (a growl through a band, shaking).
function buzz(at, { f = 150, len = 0.2, vol = 1 } = {}) {
  const c = chain()
  const t = c.currentTime + at
  const o = c.createOscillator()
  o.type = 'square'
  o.frequency.value = f
  const bp = c.createBiquadFilter()
  bp.type = 'bandpass'
  bp.frequency.value = 600
  bp.Q.value = 0.7
  const shake = c.createGain()
  const lfo = c.createOscillator()
  const lfoAmt = c.createGain()
  lfo.frequency.value = 32
  lfoAmt.gain.value = 0.5
  shake.gain.value = 0.5
  lfo.connect(lfoAmt).connect(shake.gain)
  o.connect(bp).connect(shake).connect(env(c, t, vol, len, 0.005)).connect(voiceOut(c, 0, 0.1, t))
  for (const x of [o, lfo]) (x.start(t), x.stop(t + len + 0.05))
}

// What each event sounds like: up is the good way round (joining,
// unmuting, coming back), down the other.
const SOUNDS = {
  // A private message: a bubble, then a warm two-note bell.
  dm: () => {
    bloop(0, { from: 500, to: 1200, len: 0.09, vol: 0.3 })
    bell(N(83), 0.05, { len: 0.9, vol: 0.35, ratio: 1.4, index: 1.5 })
    bell(N(88), 0.17, { len: 1.4, vol: 0.4, ratio: 1.4, index: 1.5 })
  },
  // A mention: a quick bright run up with a knock under it: "you!".
  mention: () => {
    thump(0, { from: 220, to: 80, len: 0.18, vol: 0.45 })
    ;[84, 88, 91, 96].forEach((n, i) => bell(N(n), i * 0.065, { len: i === 3 ? 1.3 : 0.5, vol: i === 3 ? 0.42 : 0.3, pan: -0.3 + i * 0.2 }))
    pluck(N(72), 0, { len: 0.35, vol: 0.2 })
  },
  // Someone joins: a door opening left to right and a rising major chord.
  join: () => {
    whoosh(0, { from: 300, to: 2600, len: 0.32, vol: 0.22, pan: -0.7, panTo: 0.5 })
    ;[67, 71, 74].forEach((n, i) => pluck(N(n), 0.1 + i * 0.075, { len: 0.6, vol: 0.32, pan: -0.2 + i * 0.25 }))
  },
  // Someone leaves: the door the other way, falling and darker.
  leave: () => {
    whoosh(0, { from: 2600, to: 300, len: 0.32, vol: 0.2, pan: 0.5, panTo: -0.7 })
    ;[74, 69, 65].forEach((n, i) => pluck(N(n), 0.05 + i * 0.085, { len: 0.55, vol: 0.3, bright: 4, pan: 0.3 - i * 0.25 }))
  },
  // Someone in your call goes live: "on air", a chord opening up with a sparkle.
  live: () => {
    thump(0, { vol: 0.55 })
    stab([N(60), N(64), N(67), N(72)], 0, { len: 0.8, vol: 0.28 })
    bell(N(96), 0.22, { len: 1.1, vol: 0.25 })
    bell(N(100), 0.3, { len: 1.1, vol: 0.2, pan: 0.4 })
  },
  // Someone starts watching your stream: round bells looking up, with a shimmer.
  watch: () => {
    bell(N(79), 0, { len: 0.8, vol: 0.35, ratio: 1.4, index: 3 })
    bell(N(86), 0.11, { len: 1.2, vol: 0.38, ratio: 1.4, index: 3, pan: 0.3 })
    bloop(0.11, { from: 1200, to: 2400, len: 0.15, vol: 0.12 })
  },
  // Someone stops watching: the same bells looking down.
  unwatch: () => {
    bell(N(86), 0, { len: 0.7, vol: 0.3, ratio: 1.4, index: 3, pan: 0.3 })
    bell(N(79), 0.12, { len: 1, vol: 0.3, ratio: 1.4, index: 3 })
  },
  // Someone asks to play your game: a knock-knock, then a question.
  ask: () => {
    for (const t of [0, 0.13]) {
      thump(t, { from: 260, to: 110, len: 0.12, vol: 0.5 })
      tick(t, { freq: 1800, vol: 0.3 })
    }
    pluck(N(76), 0.36, { len: 0.4, vol: 0.32 })
    pluck(N(83), 0.5, { len: 0.8, vol: 0.34 })
  },
  // You're let in to play: a little fanfare.
  play: (up) =>
    up
      ? ([60, 64, 67].forEach((n, i) => stab([N(n)], i * 0.09, { len: 0.18, vol: 0.28, attack: 0.01 })),
        stab([N(72), N(76), N(79)], 0.29, { len: 0.9, vol: 0.32 }),
        thump(0.29, { vol: 0.5 }))
      : // ...or your controller is taken back: a falling "wah-wah".
        (stab([N(67)], 0, { len: 0.3, vol: 0.28, open: false }), stab([N(62)], 0.2, { len: 0.7, vol: 0.28, open: false, slide: 0.94 }), thump(0.2, { vol: 0.4 })),
  // Your mute: a solid low "thock" muting, a bright "pop" unmuting.
  mute: (up) =>
    up
      ? (tick(0, { freq: 4000, vol: 0.45 }), bloop(0, { from: 500, to: 1100, len: 0.1, vol: 0.5 }), pluck(N(79), 0.04, { len: 0.3, vol: 0.4 }))
      : (thump(0, { from: 260, to: 70, len: 0.2, vol: 0.85 }), tick(0, { freq: 1200, vol: 0.45 }), pluck(N(55), 0, { len: 0.25, vol: 0.4, bright: 3 })),
  // The server connection: powering down (dropped), powering up (back).
  connection: (up) =>
    up
      ? (whoosh(0, { from: 200, to: 3000, len: 0.35, vol: 0.2, pan: 0, panTo: 0 }),
        stab([N(57), N(64), N(69)], 0.25, { len: 0.7, vol: 0.3 }),
        bell(N(93), 0.35, { len: 1, vol: 0.25 }))
      : (stab([N(57), N(60)], 0, { len: 0.9, vol: 0.32, open: false, slide: 0.5 }), thump(0, { from: 120, to: 35, len: 0.6, vol: 0.6 })),
  // At a table, your turn: wooden bars going up, "you're up".
  turn: () => [72, 79, 84].forEach((n, i) => mallet(N(n), i * 0.1, { vol: 0.45, pan: -0.3 + i * 0.3 })),
  // At a table, a nudge: a phone's double buzz.
  nudge: () => {
    for (const t of [0, 0.26]) (buzz(t), thump(t, { from: 150, to: 60, len: 0.18, vol: 0.45 }))
  },
}

// The built-in ringtones: one ring each (repeated while ringing), on the
// same instrument as the event sounds (2026-12-06), at their volume.
export const RINGTONES = {
  // A phone's trill: two close notes warbling, twice, with a little body.
  classic: {
    name: 'Classic',
    ring: () => {
      for (const t of [0, 0.5]) {
        for (let i = 0; i < 10; i++) bell(i % 2 ? N(81) : N(84), t + i * 0.035, { len: 0.12, vol: 0.22, ratio: 2, index: 1, wet: 0.15 })
        thump(t, { from: 200, to: 90, len: 0.12, vol: 0.3 })
      }
    },
    every: 2.4,
  },
  // Bells climbing a chord, with a low bell under them.
  chime: {
    name: 'Chime',
    ring: () => {
      bell(N(48), 0, { len: 1.8, vol: 0.3, ratio: 1.4, index: 1.2 })
      ;[72, 76, 79, 84].forEach((n, i) => bell(N(n), i * 0.16, { len: 1.2, vol: 0.32, pan: -0.45 + i * 0.3 }))
    },
    every: 2.4,
  },
  // A heartbeat of plucked notes over a thump.
  pulse: {
    name: 'Pulse',
    ring: () => {
      for (const t of [0, 0.3]) {
        thump(t, { vol: 0.55 })
        pluck(N(76), t, { len: 0.3, vol: 0.32 })
      }
      pluck(N(83), 0.6, { len: 0.5, vol: 0.3 })
    },
    every: 1.8,
  },
  // A chiptune hook.
  retro: {
    name: 'Retro',
    ring: () => [76, 79, 84, 79, 88].forEach((n, i) => pluck(N(n), i * 0.11, { len: 0.16, vol: 0.28, type: 'square', bright: 12 })),
    every: 1.6,
  },
  // Eris's own: a brassy call with a sparkle.
  eris: {
    name: 'Eris',
    ring: () => {
      stab([N(62), N(69)], 0, { len: 0.25, vol: 0.28, attack: 0.01 })
      stab([N(65), N(72)], 0.22, { len: 0.25, vol: 0.28, attack: 0.01 })
      stab([N(69), N(74), N(77)], 0.44, { len: 0.8, vol: 0.32 })
      thump(0.44, { vol: 0.45 })
      bell(N(93), 0.6, { len: 1, vol: 0.2 })
    },
    every: 2.6,
  },
}

// --- Your own ringtone (a sound file, in this PC's browser storage) ---

function db() {
  return new Promise((resolve, reject) => {
    const r = indexedDB.open('eris-sounds', 1)
    r.onupgradeneeded = () => r.result.createObjectStore('files')
    r.onsuccess = () => resolve(r.result)
    r.onerror = () => reject(r.error)
  })
}

export async function saveOwnRingtone(file) {
  const d = await db()
  await new Promise((resolve, reject) => {
    const tx = d.transaction('files', 'readwrite')
    tx.objectStore('files').put(file, 'ringtone')
    tx.oncomplete = resolve
    tx.onerror = () => reject(tx.error)
  })
}

async function ownRingtone() {
  try {
    const d = await db()
    return await new Promise((resolve) => {
      const r = d.transaction('files').objectStore('files').get('ringtone')
      r.onsuccess = () => resolve(r.result || null)
      r.onerror = () => resolve(null)
    })
  } catch {
    return null
  }
}

export const ringtoneChoice = () => localStorage.getItem('eris-ringtone') || 'classic'
export function setRingtoneChoice(v) {
  try {
    localStorage.setItem('eris-ringtone', v)
  } catch {}
}

// ring plays the chosen ringtone until the returned function is called.
export function ring(choice = ringtoneChoice()) {
  let stopped = false
  let timer = 0
  let audio = null
  if (choice === 'own') {
    ownRingtone().then((blob) => {
      if (stopped) return
      if (!blob) return (stop = ring('classic'))
      audio = new Audio(URL.createObjectURL(blob))
      audio.loop = true
      audio.play().catch(() => {})
    })
  } else {
    const r = RINGTONES[choice] || RINGTONES.classic
    const once = () => {
      if (stopped) return
      r.ring()
      timer = setTimeout(once, r.every * 1000)
    }
    once()
  }
  let stop = () => {
    stopped = true
    clearTimeout(timer)
    if (audio) {
      audio.pause()
      URL.revokeObjectURL(audio.src)
    }
  }
  return () => stop()
}

// --- Sounds for events (Dev Notes #123, #125) ---
// Each can be switched off on its own (Settings, Voice & video), and the
// master switch (soundsOn) silences them all. Kept on this PC.
export const EVENTS = [
  ['dm', 'A private message to you'],
  ['mention', 'A mention of you'],
  ['join', 'Someone joins the call you are in'],
  ['leave', 'Someone leaves the call you are in'],
  ['live', 'Someone in your call starts sharing their screen or goes live'],
  ['watch', 'Someone starts watching your stream'],
  ['unwatch', 'Someone stops watching your stream'],
  ['ask', 'Someone asks to play your game'],
  ['play', "You're let in to play, or your controller is taken back"],
  ['mute', 'You mute or unmute yourself'],
  ['connection', 'The connection to a server drops, or comes back'],
  ['turn', "At a table: it's your turn"],
  ['nudge', 'At a table: someone nudges you to take your turn'],
]

let quiet = false // automated tests: never a sound
export function setQuiet(q) {
  quiet = q
}

export const eventOn = (e) => localStorage.getItem('eris-sound-' + e) !== 'off'
export function setEventOn(e, on) {
  try {
    localStorage.setItem('eris-sound-' + e, on ? 'on' : 'off')
  } catch {}
}

// play makes an event's sound (up: the good way round, such as joining
// or unmuting; down: leaving, muting, dropping).
// Do Not Disturb (Dev Notes #151): no notification sounds while it's on.
let dnd = false
export function setDnd(on) {
  dnd = on
}

export function play(e, up = true) {
  if (quiet || dnd || !soundsOn() || !eventOn(e)) return
  hear(e, up)
}

// hear makes an event's sound whatever the settings say (Settings' ▶, the
// sound preview page).
export function hear(e, up = true) {
  try {
    SOUNDS[e]?.(up)
  } catch {}
}

// The event sounds' volume, 0 to 1 (kept on this PC).
export function soundVolume() {
  const v = Number(localStorage.getItem('eris-sound-volume'))
  return Number.isFinite(v) && localStorage.getItem('eris-sound-volume') !== null ? Math.min(1, Math.max(0, v)) : 0.8
}
export function setSoundVolume(v) {
  try {
    localStorage.setItem('eris-sound-volume', String(v))
  } catch {}
  if (out) out.gain.value = v
}

// soundsOn: the master switch for all of these (kept on this PC).
export const soundsOn = () => localStorage.getItem('eris-sounds') !== 'off'
export function setSoundsOn(on) {
  try {
    localStorage.setItem('eris-sounds', on ? 'on' : 'off')
  } catch {}
}

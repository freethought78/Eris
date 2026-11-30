// Eris's sounds, made on the fly (no sound files): a soft whisper for a
// private message, a chime for a mention, and ringtones for calls. Your own
// ringtone (a sound file you choose) is kept in this PC's browser storage.
// Tests run with all sound muted (main.js), so they never play out loud.

let ctx = null
function ac() {
  if (!ctx || ctx.state === 'closed') ctx = new AudioContext()
  if (ctx.state === 'suspended') ctx.resume().catch(() => {})
  return ctx
}

// tone plays one note: frequency, start (s from now), length (s), shape, loudness.
function tone(f, at, len, type = 'sine', vol = 0.18) {
  const c = ac()
  const o = c.createOscillator()
  const g = c.createGain()
  o.type = type
  o.frequency.value = f
  const t = c.currentTime + at
  g.gain.setValueAtTime(0, t)
  g.gain.linearRampToValueAtTime(vol, t + 0.015)
  g.gain.exponentialRampToValueAtTime(0.0001, t + len)
  o.connect(g).connect(c.destination)
  o.start(t)
  o.stop(t + len + 0.05)
}

export function whisper() {
  tone(880, 0, 0.18, 'sine', 0.12)
  tone(1320, 0.11, 0.3, 'sine', 0.1)
}

export function chime() {
  tone(988, 0, 0.25, 'triangle', 0.15)
  tone(1319, 0.12, 0.4, 'triangle', 0.13)
}

// The built-in ringtones: one ring each (repeated while ringing).
export const RINGTONES = {
  classic: { name: 'Classic', ring: () => { for (let i = 0; i < 8; i++) { tone(440, i * 0.06, 0.05, 'sine', 0.16); tone(480, i * 0.06, 0.05, 'sine', 0.16) } }, every: 2.4 },
  chime: { name: 'Chime', ring: () => [523, 659, 784, 1047].forEach((f, i) => tone(f, i * 0.16, 0.5, 'triangle', 0.14)), every: 2.2 },
  pulse: { name: 'Pulse', ring: () => [0, 0.32].forEach((t) => tone(660, t, 0.25, 'sine', 0.18)), every: 1.6 },
  retro: { name: 'Retro', ring: () => [0, 0.12, 0.24].forEach((t, i) => tone([784, 988, 784][i], t, 0.1, 'square', 0.06)), every: 1.4 },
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
  try {
    switch (e) {
      case 'dm':
        return whisper()
      case 'mention':
        return chime()
      case 'join':
      case 'watch':
        tone(660, 0, 0.12, 'sine', 0.1)
        return tone(990, 0.08, 0.18, 'sine', 0.09)
      case 'leave':
      case 'unwatch':
        tone(990, 0, 0.12, 'sine', 0.09)
        return tone(660, 0.08, 0.2, 'sine', 0.08)
      case 'live':
        ;[523, 659, 784].forEach((f, i) => tone(f, i * 0.07, 0.2, 'triangle', 0.08))
        return
      case 'ask':
        tone(784, 0, 0.15, 'triangle', 0.11)
        tone(784, 0.2, 0.15, 'triangle', 0.11)
        return tone(1047, 0.4, 0.3, 'triangle', 0.1)
      case 'play':
        return up ? [523, 784, 1047].forEach((f, i) => tone(f, i * 0.09, 0.25, 'triangle', 0.09)) : [784, 523].forEach((f, i) => tone(f, i * 0.12, 0.25, 'triangle', 0.08))
      case 'mute':
        return up ? tone(880, 0, 0.08, 'sine', 0.07) : tone(440, 0, 0.08, 'sine', 0.07)
      case 'turn':
        return [659, 880].forEach((f, i) => tone(f, i * 0.1, 0.18, 'triangle', 0.09))
      case 'nudge':
        tone(587, 0, 0.1, 'square', 0.05)
        return tone(587, 0.16, 0.1, 'square', 0.05)
      case 'connection':
        return up ? [440, 660].forEach((f, i) => tone(f, i * 0.12, 0.2, 'sine', 0.08)) : [440, 330].forEach((f, i) => tone(f, i * 0.15, 0.25, 'square', 0.04))
    }
  } catch {}
}

// soundsOn: the master switch for all of these (kept on this PC).
export const soundsOn = () => localStorage.getItem('eris-sounds') !== 'off'
export function setSoundsOn(on) {
  try {
    localStorage.setItem('eris-sounds', on ? 'on' : 'off')
  } catch {}
}

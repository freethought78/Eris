import { platform } from './platform.js'
// Diagnostics for server owners (server/diag.go): what helps find problems
// in a test between two homes, sent automatically to the server it concerns.
// The app's log (its console), errors, and while in voice, connection stats
// every 10 s; Play Together sessions' summaries and helper logs. Never
// messages. Settings (About Eris) can turn it off on this PC.
import { voice } from './voice.svelte.js'
import { checkNetwork } from './netcheck.svelte.js'

const KEY = 'eris-diagnostics'

class Diag {
  enabled = $state(true)
  #conns = new Set()
  #buf = new Map() // conn -> entries waiting
  #info = {}

  constructor() {
    try {
      this.enabled = localStorage.getItem(KEY) !== 'off'
    } catch {}
    // The app's console goes along (it's what app.log has).
    for (const level of ['info', 'warn', 'error']) {
      const orig = console[level].bind(console)
      console[level] = (...args) => {
        orig(...args)
        this.add({ kind: 'log', level, text: args.map((a) => (typeof a === 'string' ? a : safe(a))).join(' ').slice(0, 2000) })
      }
    }
    window.addEventListener('error', (e) => this.add({ kind: 'error', text: String(e.message), where: `${e.filename}:${e.lineno}` }))
    window.addEventListener('unhandledrejection', (e) => this.add({ kind: 'error', text: String(e.reason?.stack || e.reason) }))
    setInterval(() => this.#voiceStats(), 10000)
    setInterval(() => this.#connecting(), 4000)
    setInterval(() => this.flush(), 10000)
  }

  setEnabled(on) {
    this.enabled = on
    try {
      localStorage.setItem(KEY, on ? 'on' : 'off')
    } catch {}
    if (!on) this.#buf.clear()
  }

  #netChecked = new WeakSet()

  setInfo(info) {
    this.#info = { version: info.version, platform: info.platform, dev: !!info.dev, gpu: info.gpu || '' }
  }

  // attach: a server connection; on each (re)connection it gets who we are.
  attach(conn) {
    this.#conns.add(conn)
    conn.on('hello', () => {
      this.add({ kind: 'app', ...this.#info, server_version: conn.serverVersion }, conn)
      // What this PC's network is like for direct connections (netcheck),
      // once per server a session, a little after joining.
      if (this.enabled && !this.#netChecked.has(conn)) {
        this.#netChecked.add(conn)
        setTimeout(() => checkNetwork(conn).then((r) => r && this.add({ kind: 'network', ...r }, conn)).catch(() => {}), 8000)
      }
    })
  }

  detach(conn) {
    this.#conns.delete(conn)
    this.#buf.delete(conn)
  }

  // systemEvents: the PC's own error log for the last few minutes (graphics
  // drivers, crashes and hangs, sound), when a share drops or a helper ends
  // badly (DESIGN.md 16.16, temporary). At most once every 2 minutes.
  #sysAt = 0
  async systemEvents(conn, why) {
    if (!this.enabled || !platform.systemEvents || Date.now() - this.#sysAt < 120000) return
    this.#sysAt = Date.now()
    try {
      const r = await platform.systemEvents(5)
      this.add({ kind: 'system-events', why, lines: r.lines || [], error: r.error }, conn)
      if (r.lines?.length) console.info(`diagnostics: ${r.lines.length} system error log lines around "${why}"`)
    } catch {}
  }

  // add an entry for one server (conn), or for all of them.
  add(entry, conn = null) {
    if (!this.enabled) return
    const e = { t: Date.now(), ...entry }
    for (const c of conn ? [conn] : this.#conns) {
      const b = this.#buf.get(c) || []
      b.push(e)
      if (b.length > 1000) b.splice(0, b.length - 1000)
      this.#buf.set(c, b)
    }
  }

  async flush() {
    if (!this.enabled) return
    for (const [conn, entries] of this.#buf) {
      if (!entries.length || conn.status !== 'online') continue
      this.#buf.set(conn, [])
      const r = await platform.api({ method: 'POST', url: conn.diagUrl(), token: conn.entry.token, body: entries })
      if (r.status !== 200 && r.status !== 404) {
        // Try again next time (a server from before diagnostics answers 404: drop).
        this.#buf.set(conn, [...entries, ...(this.#buf.get(conn) || [])].slice(-1000))
      }
    }
  }

  // A call that hasn't connected after a few seconds: what it tried, and
  // why it gave up (the error the voice shows), once.
  #since = 0
  #failed = ''
  async #connecting() {
    if (!this.enabled) return
    if (voice.error && voice.error !== this.#failed && voice.error.startsWith("Couldn't connect to the voice")) {
      this.#failed = voice.error
      this.add({ kind: 'voice-failed', error: voice.error })
    }
    if (voice.state !== 'connecting' || !voice.conn) return (this.#since = 0)
    this.#since ||= Date.now()
    if (Date.now() - this.#since < 4000) return
    try {
      const s = await voice.connecting()
      if (s) this.add({ kind: 'voice-connecting', room: voice.roomId, for_ms: Date.now() - this.#since, pcs: s }, voice.conn)
    } catch {}
  }

  // The call's stats are read every 10 s but kept only once a minute, or at
  // once when something worth seeing changed: sound lost, the quality, the
  // route, who's there, mute or deafen, cameras. Calls were most of the logs.
  #lastVoice = { at: 0, key: '', lost: 0 }
  async #voiceStats() {
    if (!this.enabled || voice.state !== 'connected' || !voice.conn) return
    try {
      const s = await voice.stats()
      if (!s) return
      const lost = (s.tracks || []).reduce((n, t) => n + (t.lost || 0), 0)
      const key = JSON.stringify([s.quality, s.route, s.people, s.muted, s.deafened, s.room, s.cameras?.sending_to, (s.cameras?.receiving || []).map((c) => c.state)])
      const last = this.#lastVoice
      if (Date.now() - last.at < 60000 && key === last.key && lost <= last.lost) return
      this.#lastVoice = { at: Date.now(), key, lost }
      this.add({ kind: 'voice', ...s }, voice.conn)
    } catch {}
  }
}

function safe(v) {
  try {
    return JSON.stringify(v)
  } catch {
    return String(v)
  }
}

export const diag = new Diag()

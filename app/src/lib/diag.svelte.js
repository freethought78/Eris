import { bridge } from './bridge.js'
// Diagnostics for server owners (server/diag.go): what helps find problems
// in a test between two homes, sent automatically to the server it concerns
// and no other (scrub.js; a line that's about none stays on this PC). The
// app's log while in a call there, errors, the call's state when it changes;
// Play Together sessions' summaries and helper logs. Never messages, never
// addresses. Settings (About Eris) can turn it off on this PC. It's to taper
// off to nearly nothing (DESIGN.md 16.55).
import { voice } from './voice.svelte.js'
import { checkNetwork } from './netcheck.svelte.js'
import { netState } from './netstate.svelte.js'
import { scrub, about } from './scrub.js'

const KEY = 'eris-diagnostics'

class Diag {
  enabled = $state(true)
  looking = () => null // the server being looked at (App.svelte): errors with no call go there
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
        this.add({ kind: 'log', level, text: args.map((a) => (typeof a === 'string' ? a : safe(a))).join(' ').slice(0, 8000) })
      }
    }
    window.addEventListener('error', (e) => this.add({ kind: 'error', text: String(e.message), where: `${e.filename}:${e.lineno}`, version: this.#info.version }))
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

  #told = new WeakSet()

  setInfo(info) {
    this.#info = { version: info.version, platform: info.platform, dev: !!info.dev, gpu: info.gpu || '' }
  }

  // attach: a server connection.
  attach(conn) {
    this.#conns.add(conn)
  }

  // #tell: a server we're in a call on gets, once a session, what this PC is
  // (its graphics card matters for shares) and what its network is like for
  // direct connections (netcheck). Servers we only chat on don't.
  #tell(conn) {
    if (this.#told.has(conn)) return
    this.#told.add(conn)
    this.add({ kind: 'app', ...this.#info, server_version: conn.serverVersion }, conn)
    setTimeout(() => this.enabled && checkNetwork(conn).then((r) => r && this.#network(r, conn)).catch(() => {}), 8000)
  }

  // What kind of network this is; not where on the internet.
  #network({ outside, ...r }, conn) {
    this.add({ kind: 'network', ...r, addresses: outside.length, vpn: netState.verdict }, conn)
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
    if (!this.enabled || !bridge.systemEvents || Date.now() - this.#sysAt < 120000) return
    this.#sysAt = Date.now()
    try {
      const r = await bridge.systemEvents(5)
      this.add({ kind: 'system-events', why, lines: r.lines || [], error: r.error }, conn)
      if (r.lines?.length) console.info(`diagnostics: ${r.lines.length} system error log lines around "${why}"`)
    } catch {}
  }

  // add an entry for one server: conn, or whichever it's about.
  add(entry, conn = null) {
    if (!this.enabled) return
    const c = conn || this.#whose(entry)
    if (!c || !this.#conns.has(c)) return
    const vpn = netState.vpn
    const e = { t: Date.now(), ...scrub(entry, [[vpn?.name, 'a VPN'], [vpn?.adapter, 'its adapter']]) }
    const b = this.#buf.get(c) || []
    b.push(e)
    if (b.length > 1000) b.splice(0, b.length - 1000)
    this.#buf.set(c, b)
  }

  #whose(entry) {
    const all = [...this.#conns]
    const call = voice?.conn || (entry.kind === 'error' ? this.looking() : null)
    const address = about(String(entry.text || entry.error || ''), all.map((c) => c.entry.address), call?.entry.address)
    return all.find((c) => c.entry.address === address) || null
  }

  async flush() {
    if (!this.enabled) return
    for (const [conn, entries] of this.#buf) {
      if (!entries.length || conn.status !== 'online') continue
      this.#buf.set(conn, [])
      const r = await bridge.api({ method: 'POST', url: conn.diagUrl(), token: conn.entry.token, body: entries })
      if (r.status !== 200 && r.status !== 404) {
        // Try again next time (a server from before diagnostics answers 404: drop).
        this.#buf.set(conn, [...entries, ...(this.#buf.get(conn) || [])].slice(-1000))
      }
    }
  }

  // A call that hasn't connected after a few seconds: what it tried, and
  // why it gave up (the error the voice shows), once.
  #failed = ''
  async #connecting() {
    if (!this.enabled) return
    if (voice.error && voice.error !== this.#failed && voice.error.startsWith("Couldn't connect to the voice")) {
      this.#failed = voice.error
      this.add({ kind: 'voice-failed', error: voice.error })
    }
  }

  // The call's state goes when something in it changes (who's connected,
  // mute, cameras), and once more when we leave, with how long it was.
  #call = null // {conn, since, key, last}
  async #voiceStats() {
    if (!this.enabled) return
    const c = this.#call
    if (c && (voice.state !== 'connected' || voice.conn !== c.conn)) {
      this.#call = null
      this.add({ kind: 'voice', ended: true, minutes: Math.round((Date.now() - c.since) / 60000), ...c.last }, c.conn)
    }
    if (voice.state !== 'connected' || !voice.conn) return
    try {
      const conn = voice.conn
      this.#tell(conn)
      const s = await voice.stats()
      if (!s) return
      const { mic_lift_db, ...state } = s
      const key = JSON.stringify(state)
      if (this.#call?.conn !== conn) this.#call = { conn, since: Date.now(), key: '', last: null }
      if (key !== this.#call.key) this.add({ kind: 'voice', ...s }, conn)
      Object.assign(this.#call, { key, last: s })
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

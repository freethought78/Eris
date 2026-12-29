import { bridge } from './bridge.js'
import { account } from './account.svelte.js'
// One connection to one server: who's there, who's live, and
// the live WebSocket (DESIGN.md 3.4). Reconnects by itself (the server may
// restart, after an update for example). Before each connection it asks the
// server's version: if the server is newer than this app, it stops there
// ("outdated") and the app updates itself (App.svelte): there's no
// connecting with an older app, so everyone stays on the newest Eris
// (DESIGN.md 16.14). The server turns older apps away too (code 4004).
import { newer } from './version.js'
import { TEST } from './defaults.js'
import { seal as sealFile, open as openFile } from './efile.js'
import { Vault, isLocked } from './vault.mjs'
import { b64, newKey, passwordPerson, invitePerson, unb64 } from './crypt.mjs'

// Link previews, asked once per link for every server.
const previews = new Map()
function linkPreview(url) {
  if (!previews.has(url)) previews.set(url, Promise.resolve(bridge.preview?.(url)).then((p) => (p?.url ? p : null)).catch(() => null))
  return previews.get(url)
}

// httpBase: where a server's API is, reached straight or through the
// introducer's link on this PC. The main process checks its certificate
// against the join link's fingerprint (bridge.pin).
export const httpBase = (entry) => {
  const at = routes.get(entry.address) || entry.address
  return 'https://' + at.replace(/^\w+:\/\//, '').replace(/[/#].*$/, '')
}

// Reaching a server through an introducer (DESIGN.md 16.23): when it
// can't be reached straight, the app asks the introducer the server
// registers with, and a link on this PC (eris-server -link) carries the
// usual connection to it; routes holds where (server address -> a local
// name and port). The server's certificate is checked as always.
const routes = new Map()

// Whether Eris may use an introducer at all (Settings, Network; the Windows
// installer asks: DESIGN.md 16.51). Off: none is asked anything, to reach a
// server or for this PC's outside address; the main process refuses too.
export const introducer = $state({ on: true })
bridge.appSettings?.().then((s) => (introducer.on = s.introducer !== false))
export async function setIntroducer(on) {
  if (!on) routes.clear() // (servers reached that way are tried straight again)
  introducer.on = on
  await bridge.appSettings({ introducer: on })
}

// introducerFor: where an app on this server should ask "what's my outside
// address?" (STUN) for direct connections (cameras, shares, Play Together):
// the introducer's (same port) when the server can't answer that usefully:
// reached through the introducer (its router blocks the question), or at a
// home-network or this-PC address (it would see the home address). Servers
// with a public address answer for their own members: "" (DESIGN.md 16.24).
export function introducerFor(entry) {
  const host = entry.address.replace(/^\w+:\/\//, '').replace(/[/#?].*$/, '').replace(/:\d+$/, '').replace(/^\[|\]$/g, '').toLowerCase()
  const local = host === 'localhost' || host.endsWith('.localhost') || /^(127\.|10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7])\.|169\.254\.)/.test(host) || /^(::1|f[cd]|fe80)/.test(host) || !host.includes('.') && !host.includes(':')
  if (!introducer.on || (!routes.has(entry.address) && !local)) return ''
  return viaOf(entry.address) || VIA_DEFAULT
}

// reach: before a first join, a server that doesn't answer straight is
// tried through its introducer (a friend adding a server at home).
async function reach(entry) {
  if (!introducer.on || routes.has(entry.address) || !entry.pin || !bridge.linkStart || onThisPC(entry.address)) return
  const info = await bridge.api({ method: 'GET', url: httpBase(entry) + '/api/info', timeout: viaOf(entry.address) ? 3000 : undefined })
  if (info.status !== 0) return
  const via = viaOf(entry.address) || VIA_DEFAULT
  const r = await bridge.linkStart(entry.pin, via)
  if (r?.ok) {
    routes.set(entry.address, r.address)
    console.info(`server ${entry.address}: not reachable straight; joining through the introducer ${via} (${r.server})`)
  }
}
const VIA_DEFAULT = 'ft.erischat.net:7300' // Eris's own (server/link.go)

// retryWait: how long before the nth try in a row at a server that's off.
export const retryWait = (n) => (n <= 5 ? 3000 : Math.min(60000, 3000 * 2 ** (n - 5)))

// quietInfo logs a line about a server once, then the same line again at
// most every 10 minutes, with how many times it came meanwhile.
const QUIET = 10 * 60 * 1000
const quiet = new Map() // key -> {text, at, n}
function quietInfo(key, text) {
  const q = quiet.get(key)
  const now = Date.now()
  if (q && q.text === text && now - q.at < QUIET) return void q.n++
  console.info(q?.text === text && q.n ? `${text} (and ${q.n} times more in the last ${Math.round((now - q.at) / 60000)} min)` : text)
  quiet.set(key, { text, at: now, n: 0 })
}
// The introducer a server's link named. Links from before 2026-12-07 name
// Eris's own by its first address, which is gone: the new one stands in.
// onThisPC: a server at this PC's own address: no introducer can help there.
const onThisPC = (address) => /^(\w+:\/\/)?(127\.\d+\.\d+\.\d+|localhost|\[::1\])(:|\/|$)/i.test(address)
const viaOf = (address) => {
  const via = localStorage.getItem('eris-via:' + address) || ''
  return /^ft\.zapto\.org(:|$)/i.test(via) ? VIA_DEFAULT : via
}
// A server last reached through its introducer is reached that way first
// next time (its router still blocks the way in, most likely), instead of
// waiting out two direct tries first (~25 s).
const wentVia = (address) => localStorage.getItem('eris-went-via:' + address) === '1'
function noteVia(address, on) {
  try {
    if (on) localStorage.setItem('eris-went-via:' + address, '1')
    else localStorage.removeItem('eris-went-via:' + address)
  } catch {}
}
function setVia(address, via) {
  try {
    localStorage.setItem('eris-via:' + address, via)
  } catch {}
}

// parseLink splits a join link (eris://host:port#fingerprint, or just
// host[:port]) into the address and the certificate's fingerprint. A
// message's link (eris://host:port/m/room/message#fingerprint) has its room
// and message too.
export function parseLink(text) {
  let t = String(text || '').trim().replace(/^\w+:\/\//, '')
  let pin = '',
    secret = '', // an invite's (vault.mjs): behind the "#", so it's never sent anywhere
    room = 0,
    msg = 0
  const ml = /\/m\/(\d+)\/(\d+)\/?(?=#|$)/.exec(t)
  if (ml) {
    room = Number(ml[1])
    msg = Number(ml[2])
    t = t.slice(0, ml.index) + t.slice(ml.index + ml[0].length)
  }
  const hash = t.indexOf('#')
  if (hash >= 0) {
    pin = t.slice(hash + 1).trim()
    t = t.slice(0, hash)
    const k = /&k=([A-Za-z0-9_-]{43})/.exec(pin)
    if (k) (secret = k[1]), (pin = pin.replace(k[0], ''))
  }
  // ?via=host:port: the introducer to ask when the server can't be reached
  // straight (DESIGN.md 16.23); kept on this PC for the server's address.
  // ?invite=CODE: an invite (server invites.go), for a server that takes new
  // members by invite only.
  const q = t.indexOf('?')
  let via = ''
  let invite = ''
  if (q >= 0) {
    const ps = new URLSearchParams(t.slice(q + 1))
    via = ps.get('via') || ''
    invite = ps.get('invite') || ''
    t = t.slice(0, q)
  }
  t = t.replace(/\/+$/, '')
  if (t && !/:\d+$/.test(t)) t += ':7300'
  if (via && t) setVia(t, via)
  const out = room ? { address: t, pin, room, msg } : { address: t, pin }
  if (invite) out.invite = invite
  if (secret) out.secret = secret
  return out
}

// wsBase: the same server's WebSocket address.
export const wsBase = (entry) => 'wss' + httpBase(entry).slice('https'.length)

export class Conn {
  static appVersion = '0.0.0'
  static unlocked = false // tests with simulated members (helper cmd/crowd), who have no locks: a new server isn't given any

  seenIp = '' // this PC's address as the server sees it
  roles = $state([]) // the server's roles (server/perms.go), everyone's first
  permList = $state([]) // {bit, key, group, name, help}: the permissions there are
  myPerms = $state(0) // what you may do here
  typing = $state({}) // room id -> {member id: until (ms)}: who's typing there (Dev Notes #87)
  #typedAt = 0
  status = $state('connecting') // connecting, online, offline, rejected, outdated
  serverVersion = $state('')
  error = $state('')
  you = $state(null)
  serverName = $state('')
  members = $state([]) // {id, name, role, online}
  live = $state({}) // member id -> {title, since}
  shares = $state({}) // member id -> {member_id, kind, room_id}: who shares what in a call (the picture goes peer to peer)
  homeAddress = $state('') // the address the server gives as its own (DESIGN.md 16.13), or ''
  desktopLink = '' // the server's desktop join link (a web client passes it on with the account: 16.36)
  webName = '' // its name for browsers, with a port when not 443 (the test server)
  keyNote = $state('') // this device's key isn't the account's here (account.svelte.js)
  cameras = $state({}) // member id -> room id: whose camera is on in which call (peer to peer too, DESIGN.md 16.1)
  rooms = $state([]) // {id, name, private, access, last_id, allowed}
  chat = $state({}) // room id -> {messages, loading, done}
  read = $state({}) // room id -> newest message id seen (kept on this PC)
  maxFileMB = $state(100)
  voice = $state({}) // member id -> the room whose voice they're in
  voiceOn = $state(false) // the server runs voice
  icon = $state('') // the server's icon hash ('' = none)
  pinsChanged = $state(0) // goes up when a message is pinned or unpinned
  levels = $state({}) // room id -> 'all', 'mentions' or 'none': when to tell you (kept on this PC; 'mentions' if not set)

  #ws = null
  #retry = null
  #closed = false
  #handlers = { signal: [], invite: [], hello: [], dm: [], notify: [], table: [], shelf: [], call: [], shareOff: [], device: [] }
  mentions = $state({}) // room id -> messages for you there not yet seen (@mentions, direct messages)
  bans = $state(null) // [{ip, member_id, name, at}] once asked for (owner and admins)
  emoji = $state([]) // the server's own emoji: [{name, file, by}]
  modules = $state([]) // what its owner put on besides chat and voice (server/modules.go)
  hasModule = (key) => this.modules.includes(key)
  // shownPerms: a list of permissions without those of modules it hasn't.
  shownPerms = (list) => list.filter((p) => !p.module || this.hasModule(p.module))
  roomPermList = $state([]) // the permissions a room can change (none: a server from before)
  queues = $state({})
  wallet = $state(null) // your server-wide chips: {chips, resets, rules, asks (admins)} // room id -> member ids waiting to speak, the speaker first (rooms whose call takes turns)

  // --- The vault (vault.mjs, DESIGN.md 16.63): what's said here is locked
  // with keys only its members have; the server only keeps it.
  locked = $state(false) // the server takes only locked messages
  vaultState = $state('off') // off, waiting (no key yet), open, or bad
  vaultNote = $state('') // what's wrong, or what we're waiting for
  vaultWarning = $state('') // something odd that doesn't stop us
  leavingOn = $state(0) // the day we leave this server (Unix seconds), 0: we aren't
  gone = $state(false) // we left it, or were let go: it comes off the list
  privateServer = $state(false) // new members only by invite
  vault = new Vault({
    api: async (method, path, body) => bridge.api({ method, url: this.#at(path), token: this.entry.token, body }),
    me: () => account.person(),
    before: () => account.before(),
    you: () => this.you,
    rooms: () => this.rooms,
    members: () => this.members,
    get: (name) => {
      try {
        return JSON.parse(localStorage.getItem(`eris-${name}@${this.entry.address}`))
      } catch {
        return null
      }
    },
    set: (name, v) => {
      try {
        if (v === null) localStorage.removeItem(`eris-${name}@${this.entry.address}`)
        else localStorage.setItem(`eris-${name}@${this.entry.address}`, JSON.stringify(v))
      } catch {}
    },
    everyone: () => {
      const p = this.#powers(this.roles.filter((r) => r.everyone))
      return { ...p, can: p.can.filter((c) => c === 'invite' || c === 'forever') }
    },
    inviteOnly: () => this.#inviteOnly || this.vault.kept('private-first') === true,
    changed: () => this.#vaultChanged(),
    claim: (id) => this.send({ type: 'room-claim', id }),
  })
  #inviteOnly = false
  #settled = false // the vault has been brought up to date on this connection
  #settling = Promise.resolve()
  #line = Promise.resolve() // what comes is opened, and shown, in the order it came
  #out = Promise.resolve() // and what's sent goes in the order it was said
  #keys = new Map() // message id -> the key it's locked with (its reactions are too)

  #vaultChanged() {
    const v = this.vault
    const was = this.vaultState
    this.vaultState = v.state
    this.vaultNote = v.problem
    this.vaultWarning = v.warning
    if (v.state !== 'off') this.locked = true
    this.privateServer = v.private && v.state !== 'off'
    account.person().then((me) => (this.leavingOn = v.community.people[me.pub]?.leaving || 0))
    if (v.state !== was) console.info(`vault: ${this.entry.address}: ${v.state}${v.problem ? ` (${v.problem})` : ''}`)
    this.#reopen()
    for (const fn of this.#handlers.shelf) fn({ keys: true })
  }
  // #reopen: messages that couldn't be opened yet, now that a key came.
  #reopening = false
  async #reopen() {
    if (this.#reopening) return
    this.#reopening = true
    try {
      for (const [id, c] of Object.entries(this.chat)) {
        const room = this.room(Number(id))
        for (const m of c.messages) if (m.sealed && !m.wrong && room) await this.#open(m, room)
      }
    } finally {
      this.#reopening = false
    }
  }

  // #open: a message from the server, opened in place. sealed: it can't be
  // (yet); wrong: and never will, for this reason; plain: nobody locked it,
  // though everything here is; copy: it was shown before.
  async #open(m, room = this.room(m.room_id)) {
    const from = m.raw || m.text
    if (!isLocked(from)) {
      const since = this.vault.community.at
      if (this.locked && since && m.at > since * 1000 + 60000) m.plain = true
      return m
    }
    m.raw = from
    m.kept ||= (m.files || []).map((f) => f.id) // (files go before their messages do: these are still there)
    // (Just connected: the keys come first, so nothing shows as closed for a moment.)
    if (!this.#settled) await Promise.race([this.#settling, new Promise((r) => setTimeout(r, 4000))])
    const o = await this.vault.open(room || { id: m.room_id, private: '' }, from, m.member_id)
    if (!o.ok) {
      Object.assign(m, { text: '', files: [], sealed: true, wrong: o.wrong || '' })
      if (m.poll) (m.votes = m.poll), (m.poll = null) // (put back once it opens)
      return m
    }
    const { what, key } = o
    this.#keys.set(m.id, key)
    m.sealed = false
    m.wrong = ''
    m.text = what.t || ''
    if (!this.vault.fresh(m.room_id, o.mark, m.id)) m.copy = true
    m.files = (what.f || []).filter((f) => m.kept.includes(f.id))
    m.lost = (what.f || []).filter((f) => !m.kept.includes(f.id)).map((f) => f.name) // (their time was up, or who sent them is gone)
    if (m.votes) (m.poll = m.votes), (m.votes = null)
    if (m.poll && what.q) m.poll = this.#pollWords(m.poll, what.q)
    if (m.reply && isLocked(m.reply.text)) {
      const r = await this.vault.open(room, m.reply.text)
      m.reply = { ...m.reply, text: r.ok ? (r.what.t || '').slice(0, 120) + ((r.what.t || '').length > 120 ? '…' : '') : '🔒' }
    }
    if (m.reactions) m.reactions = await this.#openReactions(m.id, m.reactions)
    return m
  }
  #pollWords = (poll, q) => ({ ...poll, words: q, question: q.question, options: poll.options.map((o, i) => ({ ...o, text: q.options[i] ?? '?' })) })
  async #openReactions(id, list) {
    const key = this.#keys.get(id)
    const out = []
    for (const r of list) {
      if (!isLocked(r.emoji)) out.push(r)
      else if (key) out.push({ ...r, emoji: await this.vault.openEmoji(key, id, r.emoji).catch(() => '❔') })
    }
    return out
  }
  // #then: after everything that came before this.
  #then(fn) {
    this.#line = this.#line.then(fn).catch((err) => console.warn(`chat: ${err?.message || err}`))
  }
  #say(fn) {
    this.#out = this.#out.then(fn).catch((err) => (this.error = err?.message || String(err)))
    return this.#out
  }
  // #lock: a message, locked. Just after joining, or connecting again, the
  // key may still be on its way: it waits a little for it.
  async #lock(roomId, what) {
    for (const end = Date.now() + 10000; Date.now() < end && (!this.room(roomId) || (this.vault.state !== 'bad' && this.vault.cantSay(this.room(roomId)))); ) await new Promise((r) => setTimeout(r, 100))
    return this.vault.lock(this.room(roomId), what)
  }
  // cantSay: why nothing can be said in a room just now ('' when it can).
  cantSay(room) {
    return this.locked ? this.vault.cantSay(room) : ''
  }

  constructor(entry) {
    this.entry = entry // {address, token, name, pin}
    try {
      this.read = JSON.parse(localStorage.getItem('eris-read:' + entry.address) || '{}')
      this.levels = JSON.parse(localStorage.getItem('eris-notify:' + entry.address) || '{}')
    } catch {}
    window.addEventListener('online', this.#onOnline)
    this.connect()
  }

  on(kind, fn) {
    this.#handlers[kind].push(fn)
    return () => (this.#handlers[kind] = this.#handlers[kind].filter((f) => f !== fn)) // to stop listening
  }

  identityNote = '' // set when this server's certificate stopped matching (App.svelte)

  async connect() {
    clearTimeout(this.#retry)
    const address = this.entry.address
    if (!routes.has(address) && wentVia(address)) await this.#viaIntroducer(true)
    this.via = routes.has(address)
    this.status = 'connecting'
    // Straight there: a server with an introducer gets 3 s to answer before
    // the introducer is asked (an unreachable address doesn't refuse, it
    // just never answers).
    const quick = !routes.has(address) && !!viaOf(address)
    const info = await bridge.api({ method: 'GET', url: this.#at('/api/info'), timeout: quick ? 3000 : undefined })
    if (this.#closed) return
    if (info.status === 200) this.identityNote = ''
    if (info.status === 200) {
      this.#fails = 0
      this.#offline = 0
      noteVia(address, routes.has(address))
    }
    else if (info.status === 0) {
      this.#fails++
      if (await this.#viaIntroducer()) return this.connect()
    }
    if (info.status === 0 && this.#viaWhy) info.json = { ...(info.json || {}), error: this.#viaWhy }
    if (info.status !== 200) {
      this.status = 'offline'
      this.error = this.identityNote || (info.status === 0
        ? `Can't reach the server (${info.json?.error || 'no answer'}). Trying again...` : '')
      if (info.status === 0) {
        // A server from before encryption answers plain HTTP only.
        const old = await bridge.api({ method: 'GET', url: httpBase(this.entry).replace(/^https/, 'http') + '/api/info' })
        if (old.status === 200 && !old.json?.encrypted && !this.identityNote) {
          this.error = `This server runs Eris ${old.json?.version || '(old)'}, from before encryption. It updates itself within the hour, or its owner can update it now. Trying again...`
        }
      }
      this.#later()
      return
    }
    this.serverVersion = info.json.version || ''
    this.icon = info.json.icon || ''
    // Two tracks (DESIGN.md 16.37): Eris Test joins only the test server
    // (release candidates), and Eris every other.
    if (/-rc\.\d+$/.test(this.serverVersion) !== TEST) {
      this.status = 'offline'
      this.error = TEST
        ? 'Eris Test joins only the Eris test server. Use Eris for this one.'
        : 'This is the Eris test server, for release candidates: join it with Eris Test.'
      return
    }
    if (newer(this.serverVersion, Conn.appVersion)) {
      console.info(`server ${this.entry.address} runs ${this.serverVersion}, newer than this app (${Conn.appVersion}): updating`)
      this.status = 'outdated'
      this.error = ''
      bridge.checkUpdate?.()
      return
    }
    let ws
    try {
      ws = new WebSocket(wsBase(this.entry) + '/api/ws') // its live feed
    } catch (e) {
      this.error = String(e)
      this.#later()
      return
    }
    this.#ws = ws
    ws.onopen = () => ws.send(JSON.stringify({ type: 'auth', token: this.entry.token, version: Conn.appVersion }))
    ws.onmessage = (ev) => {
      if (this.#ws !== ws) return
      this.#heard++
      this.#handle(JSON.parse(ev.data))
    }
    ws.onclose = (ev) => {
      if (this.#ws !== ws) return
      if (this.status === 'online') {
        this.lost = ev.code === 1001 ? 'The server stopped or restarted.' : 'The connection broke off.'
        console.info(`server ${this.entry.address}: connection closed (${ev.code}${ev.reason ? ' ' + ev.reason : ''})`)
      }
      if (ev.code === 4001) {
        this.status = 'rejected'
        // (We left it, from another device or while this one was off.)
        if (this.vault.community.seq) account.person().then((me) => { const on = this.vault.community.people[me.pub]?.leaving; if (on && on * 1000 <= Date.now()) this.gone = true })
        this.error = 'This server no longer knows us (the member token was refused). Remove it and join again.'
        return
      }
      if (ev.code === 4004) {
        // The server is newer than this app (it updated while we were
        // away, or just now): update first (DESIGN.md 16.14).
        this.serverVersion = (ev.reason || '').replace(/^update Eris to /, '') || this.serverVersion
        console.info(`server ${this.entry.address} wants Eris ${this.serverVersion}: updating`)
        this.status = 'outdated'
        this.error = ''
        bridge.checkUpdate?.()
        return
      }
      if (ev.code === 4003) {
        this.status = 'rejected'
        if (ev.reason === 'you left this server') this.gone = true
        this.error = /^you /.test(ev.reason || '') ? ev.reason[0].toUpperCase() + ev.reason.slice(1) + '.' : `You were ${ev.reason || 'removed from this server'}.`
        return
      }
      this.status = 'offline'
      this.#later()
    }
  }

  // #viaIntroducer: after two tries that got no answer, reach the server
  // through its introducer instead (and after three more on that road, try
  // straight again). True when there's a new road to try now.
  #fails = 0
  // #at: the full address of one of this server's API paths.
  #at(path) {
    return httpBase(this.entry) + path
  }
  #viaWhy = '' // why the introducer's road didn't work either, when it's worth saying
  via = $state(false) // connected through an introducer
  voiceMuted = $state({}) // member id -> true: muted in their call (as their app says)
  voiceQuiet = $state({}) // member id -> true: may not speak in the call they're in (the server says)
  async #viaIntroducer(now = false) {
    const address = this.entry.address
    if (routes.has(address)) {
      if (this.#fails < 3) return false
      routes.delete(address)
      this.via = false
      this.#fails = 0
      console.info(`server ${address}: the introducer's road stopped answering; trying straight again`)
      return true
    }
    if (!introducer.on) {
      // Said only of a server known to need it.
      this.#viaWhy = viaOf(address) || wentVia(address) ? "it may need Eris's introducer, which is turned off: Settings, Network" : ''
      return false
    }
    if ((!now && this.#fails < 1) || !this.entry.pin || !bridge.linkStart || onThisPC(address)) return false
    const via = viaOf(address) || VIA_DEFAULT
    const r = await bridge.linkStart(this.entry.pin, via)
    if (!r?.ok) {
      quietInfo(address, `server ${address}: not reachable straight, nor through the introducer ${via} (${r?.error || 'no answer'})`)
      this.#viaWhy = /get through/.test(r?.error || '')
        ? "its home router and yours are both too strict for a direct connection; its owner can forward TCP 7300 to their PC (its settings, On this PC, show how)"
        : ''
      return false
    }
    this.#viaWhy = ''
    routes.set(address, r.address)
    this.via = true
    this.#fails = 0
    console.info(`server ${address}: not reachable straight; through the introducer ${via} (${r.server})`)
    return true
  }

  // #later: try again. A server that's off is tried every 3 s at first (a
  // restart or an update is back in seconds), then less and less often, at
  // most once a minute: a private server switched off for a day was tried
  // every few seconds all day, each try also asking the introducer on Eris's
  // own server (3,167 lines in one app's log, 2026-12-08). Opening the
  // server tries at once and then keeps the pace it had: starting over at 3 s
  // is what people saw whenever they looked (Dev Notes #266). The network
  // coming back does start over.
  #offline = 0 // tries in a row that found the server off
  #later() {
    if (this.#closed) return
    const n = ++this.#offline
    if (this.#parked) return
    this.#retry = setTimeout(() => this.connect(), retryWait(n))
  }

  // park: this PC's own server, and it isn't running (the app knows:
  // App.svelte). Nothing to try until it is; then at once.
  #parked = false
  park(on) {
    if (on === this.#parked) return
    this.#parked = on
    if (on) clearTimeout(this.#retry)
    else this.retryNow(true)
  }

  // retryNow: a try at once. fresh: and quickly again after it, as for a
  // server just lost (the network came back); else the pace stays as it was.
  retryNow(fresh = false) {
    if (this.#closed || this.status === 'online' || this.status === 'connecting' || this.status === 'outdated' || this.status === 'rejected') return
    if (fresh) this.#offline = 0
    this.connect()
  }

  close() {
    this.#closed = true
    this.vault.close()
    clearTimeout(this.#retry)
    window.removeEventListener('online', this.#onOnline)
    this.#ws?.close()
  }
  #onOnline = () => this.retryNow(true)

  // check: is the connection still alive? Asked when this PC's network
  // changed or it woke up (App.svelte). A connection can die without a word:
  // one opened while a VPN is on hangs on the VPN's address even when its
  // traffic goes around the VPN, and the PC takes 7 and a half minutes to give
  // up on it (DESIGN.md 16.52). No answer in 1.5 s: a new one, at once. Resolves
  // when that's settled: online again, or after 10 s at most.
  #heard = 0 // messages that came, ever
  #checking = null
  lost = '' // why the connection was last lost, in plain words (App.svelte)
  check() {
    if (this.#closed || this.#parked) return Promise.resolve()
    if (this.status !== 'online') return Promise.resolve(this.retryNow(true))
    return (this.#checking ||= this.#check().finally(() => (this.#checking = null)))
  }
  async #check() {
    const ws = this.#ws
    const heard = this.#heard
    const until = async (ms, f) => {
      for (const end = Date.now() + ms; Date.now() < end && !f(); ) await new Promise((r) => setTimeout(r, 50))
      return f()
    }
    this.send({ type: 'ping' })
    if (await until(1500, () => this.#heard !== heard || this.#ws !== ws) || this.#closed) return
    console.info(`server ${this.entry.address}: no answer since this PC's network changed; connecting again`)
    this.lost = "This PC's network changed (a VPN switched on or off, another network, or waking up)."
    this.#ws = null // (its end, whenever the PC notices, is no news)
    ws.close()
    this.#offline = 0
    this.connect()
    await until(8000, () => this.status === 'online')
  }

  send(msg) {
    if (this.#ws?.readyState === WebSocket.OPEN) this.#ws.send(JSON.stringify(msg))
  }

  member(id) {
    return this.members.find((m) => m.id === id)
  }

  setLive(on, title = '') {
    this.send({ type: 'live', on, title })
  }

  // signal: what our app tells theirs, to connect the two. Locked for them:
  // whoever runs the server can't read it, nor put themselves in between.
  #signals = new Map() // member id -> what's on its way to, or from, them
  #signalling(id, fn) {
    this.#signals.set(id, (this.#signals.get(id) || Promise.resolve()).then(fn).catch((err) => console.info(`signal: ${err?.message || err}`)))
  }
  signal(to, data) {
    if (!this.locked) return this.send({ type: 'signal', to, data })
    this.#signalling(to, async () => {
      let sealed = await this.vault.lockFor(to, data)
      if (!sealed) await this.vault.sync(), (sealed = await this.vault.lockFor(to, data))
      if (!sealed) throw new Error(`nothing can be locked for member ${to} yet`)
      this.send({ type: 'signal', to, data: sealed })
    })
  }
  #signalled(from, data) {
    const tell = (d) => {
      for (const fn of this.#handlers.signal) fn(from, d)
    }
    if (!this.locked) return tell(data)
    this.#signalling('from ' + from, async () => {
      if (!data?.e1) throw new Error(`something from member ${from} wasn't locked: left alone`)
      const open = () => this.vault.openFor(from, data).catch(() => null)
      let d = await open()
      if (!d) await this.vault.sync(), (d = await open())
      if (!d) throw new Error(`something from member ${from} couldn't be opened`)
      tell(d)
    })
  }

  invite(to, testId, seconds) {
    this.send({ type: 'test-invite', to, test_id: testId, seconds })
  }

  // --- Rooms and chat ---

  room(id) {
    return this.rooms.find((r) => r.id === id)
  }

  unread(room) {
    return room.access && room.last_id > (this.read[room.id] || 0) && this.level(room.id) !== 'none'
  }

  // When a room tells you about new messages: 'all', 'mentions' (@you and
  // @everyone; every message in direct messages) or 'none' (muted).
  level(id) {
    return this.levels[id] || 'mentions'
  }

  setLevel(id, lvl) {
    if (lvl === 'mentions') delete this.levels[id]
    else this.levels[id] = lvl
    if (lvl === 'none') delete this.mentions[id]
    try {
      localStorage.setItem('eris-notify:' + this.entry.address, JSON.stringify(this.levels))
    } catch {}
  }

  // Pins and search (server/find.go).
  pin(id, on) {
    this.send({ type: 'pin', id, on })
  }

  async pins(roomId) {
    return this.#getList(`/api/rooms/${roomId}/pins`)
  }

  // search: here, over what this app can open (the server can't read any of
  // it). The same words as ever: from:, on:, before:, after:, "together".
  #searched = new Map() // room id -> its messages, newest first, as far as searched
  async search(q, roomId = 0) {
    if (this.locked) return this.#searchHere(q, roomId)
    return this.#getList(`/api/search?q=${encodeURIComponent(q)}&room=${roomId || 0}`)
  }

  async #searchHere(q, roomId) {
    const words = []
    const want = { from: [] }
    for (const w of (q.toLowerCase().match(/(?:[^\s"]+|"[^"]*")+/g) || []).map((x) => x.replaceAll('"', ''))) {
      const [, k, v] = /^(from|on|before|after):(.+)$/.exec(w) || []
      const day = k && k !== 'from' ? new Date(v + 'T00:00') : null
      if (k === 'from') want.from.push(v)
      else if (day && !isNaN(day)) want[k] = day.getTime()
      else words.push(w)
    }
    if (!words.length && !want.from.length && !want.on && !want.before && !want.after) return []
    const DAY = 86400000
    const fits = (m) => {
      if (m.sealed || (want.after && m.at < want.after + DAY) || (want.before && m.at >= want.before) || (want.on && (m.at < want.on || m.at >= want.on + DAY))) return false
      const who = (m.member || '').toLowerCase()
      if (want.from.some((f) => !who.startsWith(f))) return false
      const all = `${m.text}\n${who}\n${(m.files || []).map((f) => f.name).join('\n')}\n${(m.poll?.options || []).map((o) => o.text).join('\n')}`.toLowerCase()
      return words.every((w) => all.includes(w))
    }
    const out = []
    for (const r of this.rooms.filter((r) => r.access && (!roomId || r.id === roomId))) {
      // Everything the room keeps, asked for once and then only what's new.
      const have = this.#searched.get(r.id) || []
      const known = new Set(have.map((m) => m.id))
      const more = []
      for (let before = 0; ; ) {
        const page = await bridge.api({ method: 'GET', url: this.#at(`/api/rooms/${r.id}/messages?limit=100&before=${before}`), token: this.entry.token })
        if (page.status !== 200 || !Array.isArray(page.json) || !page.json.length) break
        const fresh = page.json.filter((m) => !known.has(m.id))
        for (const m of fresh) await this.#open(m, r)
        more.push(...fresh.reverse())
        if (fresh.length < page.json.length || page.json.length < 100) break
        before = page.json[page.json.length - 1].id
      }
      const all = [...more, ...have]
      this.#searched.set(r.id, all.filter((m) => !m.sealed)) // (those are tried again next time)
      out.push(...all.filter(fits))
    }
    return out.sort((a, b) => b.id - a.id).slice(0, 50)
  }

  async #getList(path) {
    const r = await bridge.api({ method: 'GET', url: httpBase(this.entry) + path, token: this.entry.token })
    if (r.status === 200 && Array.isArray(r.json)) return Promise.all(r.json.map((m) => this.#open(m)))
    this.error = r.json?.error || `Couldn't ask the server (${r.status}).`
    return []
  }

  // A link's preview: null for none. This app reads it itself, never the
  // server (app/main/preview.js; the browser client: its own local server).
  preview(url) {
    return linkPreview(url)
  }

  // Polls (server/polls.go).
  sendPoll(roomId, poll) {
    if (this.locked) {
      return this.#say(async () => {
        const text = await this.#lock(roomId, { t: poll.question, q: { question: poll.question, options: poll.options } })
        // (The server counts votes for answer 1, 2, 3: what they say is locked.)
        this.send({ type: 'message', room_id: roomId, text, files: [], poll: { ...poll, question: '-', options: poll.options.map((_, i) => String(i + 1)) } })
      })
    }
    this.send({ type: 'message', room_id: roomId, text: poll.question, poll, files: [] })
  }

  vote(id, option, on) {
    this.send({ type: 'poll-vote', id, option, on })
  }

  endPoll(id) {
    this.send({ type: 'poll-end', id })
  }

  // A link to a message: clicking it in Eris goes to it.
  messageLink(roomId, id) {
    return `eris://${this.entry.address}/m/${roomId}/${id}${this.entry.pin ? '#' + this.entry.pin : ''}`
  }

  markRead(id) {
    if (this.mentions[id]) delete this.mentions[id]
    const r = this.room(id)
    if (!r || !r.access || (this.read[id] || 0) >= r.last_id) return
    this.read[id] = r.last_id
    try {
      localStorage.setItem('eris-read:' + this.entry.address, JSON.stringify(this.read))
    } catch {}
  }

  // loadMore loads a room's older messages (the newest first time).
  async loadMore(id) {
    if (!this.chat[id]) this.chat[id] = { messages: [], loading: false, done: false }
    const c = this.chat[id] // the state's own copy (what was assigned is copied into it)
    if (c.loading || c.done) return
    c.loading = true
    const before = c.messages[0]?.id || 0
    const r = await bridge.api({
      method: 'GET',
      url: this.#at(`/api/rooms/${id}/messages?limit=50&before=${before}`),
      token: this.entry.token,
    })
    c.loading = false
    if (r.status !== 200 || !Array.isArray(r.json)) {
      this.error = r.json?.error || `Couldn't load the room's messages (${r.status}).`
      return
    }
    const have = new Set(c.messages.map((m) => m.id))
    for (const m of r.json) await this.#open(m)
    c.messages = [...r.json.filter((m) => !have.has(m.id)), ...c.messages]
    if (r.json.length < 50) c.done = true
  }

  sendMessage(roomId, text, files = [], replyTo = 0) {
    if (this.locked) {
      // (The server can't see it to check.)
      if (/@everyone/i.test(text) && !this.canIn('everyone', this.room(roomId))) return (this.error = "you can't mention @everyone here")
      const f = files.map((id) => this.#sent.get(id)).filter(Boolean)
      return this.#say(async () => this.send({ type: 'message', room_id: roomId, text: await this.#lock(roomId, { t: text.trim(), ...(f.length ? { f } : {}) }), files, reply_to: replyTo || 0 }))
    }
    this.send({ type: 'message', room_id: roomId, text, files, reply_to: replyTo || 0 })
  }

  // react puts your emoji on a message, or takes it off.
  react(id, emoji, on) {
    const key = this.#keys.get(id)
    if (this.locked && key) return this.#say(async () => this.send({ type: 'react', id, emoji: await this.vault.lockEmoji(key, id, emoji), on }))
    this.send({ type: 'react', id, emoji, on })
  }

  // openDM opens (making it the first time) the direct messages with a member;
  // the 'dm' handlers hear which room it is.
  openDM(memberId) {
    this.send({ type: 'dm-open', to: memberId })
  }

  // can says whether you may do something here (a permission's key, as in
  // server/perms.go); the server checks each thing too. A server from
  // before roles: the owner and admins may do everything.
  can(key) {
    if (this.you?.role === 'owner' || this.you?.role === 'admin') return true
    const p = this.permList.find((x) => x.key === key)
    if (!p) return false
    const admin = this.permList.find((x) => x.key === 'admin')
    return (admin && this.myPerms & admin.bit) || (this.myPerms & p.bit) === p.bit ? true : false
  }

  #quiet(m) {
    if (m.quiet) this.voiceQuiet[m.member_id] = true
    else delete this.voiceQuiet[m.member_id]
  }

  // notMine: why a role with these permissions isn't yours to give, take or
  // delete ('' when it is), as the server's mayHandle (perms.go).
  notMine(perms) {
    if (this.can('admin')) return ''
    if (this.permList.some((p) => p.signed && perms & p.bit)) return 'Only administrators decide who may remove, ban or invite people'
    return perms & ~this.myPerms ? 'It allows more than you may do yourself' : ''
  }

  // canIn: the same in one room, after its own permissions (a room from a
  // server before those: as can).
  canIn(key, r) {
    if (r?.my_perms === undefined) return this.can(key)
    if (this.you?.role === 'owner' || this.you?.role === 'admin') return true
    const p = this.permList.find((x) => x.key === key)
    if (!p) return false
    const admin = this.permList.find((x) => x.key === 'admin')
    return (admin && r.my_perms & admin.bit) || (r.my_perms & p.bit) === p.bit ? true : false
  }

  // A member's colour: their highest coloured role's.
  colorOf(m) {
    if (!m?.roles?.length) return ''
    const mine = this.roles.filter((r) => r.color && m.roles.includes(r.id)).sort((a, b) => b.position - a.position)
    return mine[0]?.color || ''
  }

  // How a member's name looks: their own colour or gradient (Settings of
  // their profile), else their highest coloured role's.
  nameStyle(m) {
    const p = m?.profile
    if (p?.name_color && p?.name_color2) return `background: linear-gradient(90deg, ${p.name_color}, ${p.name_color2}); -webkit-background-clip: text; background-clip: text; color: transparent`
    const c = p?.name_color || this.colorOf(m)
    return c ? `color: ${c}` : ''
  }

  // The icon of a member's highest role that has one ('' for none).
  roleIcon(m) {
    if (!m?.roles?.length) return ''
    const r = this.roles.filter((r) => r.icon && m.roles.includes(r.id)).sort((a, b) => b.position - a.position)[0]
    return r ? r.icon : ''
  }
  roleIconTitle(m) {
    const r = this.roles.filter((r) => r.icon && m?.roles?.includes(r.id)).sort((a, b) => b.position - a.position)[0]
    return r?.name || ''
  }

  saveRole(role) {
    this.send({ type: 'role-save', role_data: role })
    const now = () => {
      const r = this.roles.find((r) => r.id === role.id)
      return r?.perms === role.perms && (!(r.perms & this.#bit('invite')) || (r.invite_hours === role.invite_hours && r.invite_uses === role.invite_uses))
    }
    if (role.id) this.#grant(this.roles.find((r) => r.id === role.id)?.everyone ? '*' : this.members.filter((m) => m.roles?.includes(role.id)).map((m) => m.id), now)
  }
  deleteRole(id) {
    const had = this.members.filter((m) => m.roles?.includes(id)).map((m) => m.id)
    this.send({ type: 'role-delete', id })
    if (had.length) this.#grant(had, () => !this.roles.some((r) => r.id === id) && !this.members.some((m) => m.roles?.includes(id))) // (what it gave them ends in the record too)
  }
  setMemberRoles(id, roles) {
    this.send({ type: 'member-roles', id, roles })
    this.#grant([id], () => roles.every((r) => this.member(id)?.roles?.includes(r)) && this.member(id)?.roles?.length === roles.length)
  }

  // sendTyping tells the room we're typing, at most every 3 seconds.
  sendTyping(roomId) {
    const now = Date.now()
    if (now - this.#typedAt < 3000) return
    this.#typedAt = now
    this.send({ type: 'typing', room_id: roomId })
  }

  // closeDM takes a direct messages conversation off your list (on every
  // PC) until a new message comes, or you open it again (Dev Notes #84).
  closeDM(roomId) {
    this.send({ type: 'dm-close', room_id: roomId })
  }

  // The rooms list, and direct messages apart.
  get roomList() {
    return this.rooms.filter((r) => r.private !== 'dm')
  }
  get dms() {
    return this.rooms.filter((r) => r.private === 'dm')
  }

  // roomName: a direct message is named for the other member.
  roomName(r) {
    return r?.private === 'dm' ? this.member(r.with)?.name || 'Direct message' : r?.name || ''
  }

  // forYou: a message that mentions you (@name, or @everyone), or anything
  // someone else writes in your direct messages.
  forYou(msg) {
    if (!this.you || msg.member_id === this.you.id) return false
    if (this.room(msg.room_id)?.private === 'dm') return true
    const t = (msg.text || '').toLowerCase()
    const at = (name) => {
      const i = t.indexOf('@' + name.toLowerCase())
      return i >= 0 && !/[\p{L}\p{N}_]/u.test(t[i + 1 + name.length] || '')
    }
    return at(this.you.name) || (at('everyone') && (msg.everyone ?? this.memberMay(msg.member_id, 'everyone')))
  }

  // nameOf: who wrote a message, also when they aren't here any more.
  nameOf = (id, name) => (this.member(id) || !this.members.length ? name : `${name} (left)`)

  // memberMay: whether a member's roles let them do something (server-wide).
  memberMay(id, key) {
    const m = this.member(id)
    if (!m || m.role === 'owner' || m.role === 'admin') return !!m
    const bit = (k) => this.permList.find((p) => p.key === k)?.bit || 0
    return this.roles.some((r) => (r.everyone || m.roles?.includes(r.id)) && r.perms & (bit(key) | bit('admin')))
  }

  editMessage(id, text) {
    if (this.locked) {
      const m = Object.values(this.chat).flatMap((c) => c.messages).find((x) => x.id === id)
      if (!m) return
      const more = { ...(m.files?.length ? { f: $state.snapshot(m.files) } : {}), ...(m.poll?.words ? { q: $state.snapshot(m.poll.words) } : {}) }
      return this.#say(async () => this.send({ type: 'edit', id, text: await this.#lock(m.room_id, { t: text.trim(), ...more }) }))
    }
    this.send({ type: 'edit', id, text })
  }

  deleteMessage(id) {
    this.send({ type: 'delete', id })
  }

  // #comeAndGone: rooms we may go in now and couldn't before: who is in their
  // calls? (We weren't told.) And what we knew of those we can't any more goes.
  #comeAndGone(rooms) {
    const open = new Set(rooms.filter((r) => r.access).map((r) => r.id))
    const had = new Set(this.rooms.filter((r) => r.access).map((r) => r.id))
    for (const [id, room] of Object.entries(this.voice)) if (!open.has(room)) for (const x of [this.voice, this.voiceMuted, this.voiceQuiet]) delete x[id]
    for (const [id, room] of Object.entries(this.cameras)) if (!open.has(room)) delete this.cameras[id]
    for (const [id, s] of Object.entries(this.shares)) if (!open.has(s.room_id)) delete this.shares[id]
    for (const id of Object.keys(this.queues)) if (!open.has(Number(id))) delete this.queues[id]
    for (const id of open) if (!had.has(id)) this.send({ type: 'room-calls', id })
  }

  // keepsRoom: whether we say who's in a room, and its password: only whoever
  // made it (nobody in particular: the server's owner), as on the server.
  keepsRoom(r) {
    return !r || (r.owner ? r.owner === this.you?.id : this.you?.role === 'owner')
  }

  // unlock: a room's password is tried here, on what the room shows of it
  // (its door); the server only hears that we have it.
  async unlock(id, password) {
    const door = this.room(id)?.door
    if (door) {
      const p = await passwordPerson(password, door.salt)
      if (p.pub !== door.pub) return (this.error = 'wrong room password')
      this.vault.knocked(id, p)
      const c = await bridge.api({ method: 'GET', url: this.#at('/api/key/challenge') })
      if (!c.json?.challenge) return (this.error = "The server didn't answer.")
      const me = await account.person()
      return this.send({ type: 'room-knock', id, title: c.json.challenge, text: await p.sign(`eris-knock-v1|${id}|${me.pub}|${c.json.challenge}`) })
    }
    this.send({ type: 'room-unlock', id, password })
  }

  // createRoom: a new room; with a table, it's put in as soon as the server
  // says the room is made (Dev Notes #165).
  #tableForNew = false
  #filesForNew = false
  createRoom(room, { table = false, files = false } = {}) {
    this.#tableForNew = table
    this.#filesForNew = files
    if (!this.locked || !room.private) return this.send({ type: 'room-create', room })
    this.#say(async () => {
      const [sent, made] = await this.#roomLock(room)
      this.#making = made
      this.send({ type: 'room-create', room: sent })
    })
  }
  #making = null // the private room being made: who it's for, or its door
  // #roomLock: a private room's settings as the server gets them (a door for
  // its password, never the password), and what our vault needs.
  async #roomLock(room) {
    if (room.private !== 'password') return [room, { allowed: room.allowed }]
    if (!room.password) return [room, null]
    const door = await this.vault.door(room.password)
    return [{ ...room, password: '', door: { salt: door.salt, pub: door.pub, box: door.box } }, { door }]
  }

  updateRoom(id, room) {
    const was = this.room(id)
    if (!this.locked || !this.keepsRoom(was) || (!room.private && !was?.private)) return this.send({ type: 'room-update', id, room })
    this.#say(async () => {
      const [sent, made] = await this.#roomLock(room)
      if (was?.private !== room.private && (!room.private || !was?.private)) await this.vault.opened(id, !room.private)
      this.send({ type: 'room-update', id, room: sent })
      if (!room.private) return
      if (!this.vault.room(id).seq) return this.vault.made(id, made || { allowed: room.allowed })
      if (room.private === 'list') {
        if (was?.private === 'password') await this.vault.newDoor(id, null)
        await this.vault.roomPeople(id, room.allowed)
      } else if (made) await this.vault.newDoor(id, made.door)
    })
  }

  // --- Public or private, and invites ---

  // setPrivate: only by invite from now on, or open to anyone with the link.
  setPrivate(on) {
    return this.#say(() => this.vault.setMode(on ? 'private' : 'public'))
  }
  // inviteRule: how far our invites may go, by our roles (as the server's
  // inviteRule, invites.go): {any, forever, hours, uses}; 0: no limit.
  get inviteRule() {
    if (this.can('admin')) return { any: true, forever: true, hours: 0, uses: 0 }
    const { can, inv } = this.#powers(this.roles.filter((r) => r.everyone || this.member(this.you?.id)?.roles?.includes(r.id)))
    return { any: can.includes('invite') || can.includes('forever'), forever: can.includes('forever'), hours: inv.hours, uses: inv.uses }
  }
  // links: this server's own link for the app and for browsers, with an
  // invite's secret behind the "#" (which is never sent anywhere).
  links(secret, code = '') {
    const base = this.desktopLink || `eris://${this.homeAddress || this.entry.address}${this.entry.pin ? '#' + this.entry.pin : ''}`
    const [head, pin = this.entry.pin || ''] = base.split('#')
    return {
      app: `${head}#${pin}&k=${secret}`,
      web: this.webName ? `https://${TEST ? 'test-app' : 'app'}.erischat.net/?server=${encodeURIComponent(this.webName)}#k=${secret}` : '',
      code,
    }
  }
  // publicLink: the link anyone may join by (null on a private server).
  async publicLink() {
    const l = await this.vault.link().catch(() => null)
    return l && this.links(l.secret, l.code)
  }
  // makeInvite: the server looks first whether we may, so nothing goes in the
  // record (for good) that it then refuses.
  async makeInvite(hours, uses) {
    if (!(await this.vault.may('invite')) && !(await this.vault.may('forever'))) throw new Error("An administrator has to confirm that you may make invites: ask one to give you the role again.")
    const until = hours ? Math.floor(Date.now() / 1000) + hours * 3600 : 0
    const inv = await this.vault.newInvite()
    const r = await bridge.api({ method: 'POST', url: this.#at('/api/invites'), token: this.entry.token, body: { code: inv.code, hours, uses } })
    if (r.status !== 200) throw new Error(r.json?.error || `the server answered ${r.status}`)
    try {
      await this.vault.invite(uses, until, inv)
    } catch (err) {
      await bridge.api({ method: 'DELETE', url: this.#at('/api/invites/' + encodeURIComponent(inv.code)), token: this.entry.token })
      throw err
    }
    return this.links(inv.secret, inv.code)
  }
  async invites() {
    const r = await bridge.api({ method: 'GET', url: this.#at('/api/invites'), token: this.entry.token })
    return Array.isArray(r.json) ? r.json : []
  }
  async revokeInvite(code) {
    await bridge.api({ method: 'DELETE', url: this.#at('/api/invites/' + encodeURIComponent(code)), token: this.entry.token })
    await this.vault.uninvite(code)
  }

  // #grant: powers that count in the record too (vault.mjs): signed by us,
  // as we give them, once the server has them.
  #grant(ids, ready) {
    if (!this.locked || !this.can('admin')) return // (the record takes them from administrators only; others' changes hold none of these)
    this.#say(async () => {
      for (const end = Date.now() + 5000; Date.now() < end && !ready(); ) await new Promise((r) => setTimeout(r, 100))
      if (!ready()) return
      if (ids === '*') {
        const p = this.#powers(this.roles.filter((r) => r.everyone))
        return this.vault.grant('*', p.can.filter((c) => c === 'invite' || c === 'forever'), p.inv)
      }
      for (const id of ids) {
        const m = this.member(id)
        const pub = m && this.vault.keyOf(id)
        if (!pub || m.role === 'owner' || (this.you?.role !== 'owner' && m.role === 'admin')) continue
        const { can, inv } = this.#powers(this.roles.filter((r) => m.roles?.includes(r.id)))
        if (m.role === 'admin' && !can.includes('admin')) can.push('admin')
        // (Another administrator may do it anyway, and only the owner signs for them.)
        if (this.you?.role !== 'owner' && (can.includes('admin') || this.vault.community.people[pub]?.can.includes('admin'))) continue
        await this.vault.grant(pub, can, inv)
      }
    })
  }
  #bit = (key) => this.permList.find((p) => p.key === key)?.bit || 0
  // #powers: what these roles give that counts in the record: {can, inv: how
  // far temporary invites go, the widest of them}.
  #powers(roles) {
    const has = (key) => roles.some((r) => r.perms & this.#bit(key))
    const widest = (key) => {
      const all = roles.filter((r) => r.perms & this.#bit('invite')).map((r) => r[key] || 0)
      return all.includes(0) ? 0 : Math.max(0, ...all)
    }
    return {
      can: [has('admin') && 'admin', has('invite') && 'invite', has('forever') && 'forever', (has('remove') || has('ban')) && 'remove'].filter(Boolean),
      inv: { hours: widest('invite_hours'), uses: widest('invite_uses') },
    }
  }

  // --- Leaving, and handing the server over (DESIGN.md 16.31) ---

  // leave: in 7 days, unless we stay after all (on any of our devices). The
  // record says it, and the server reads it there.
  // (A server from before 0.26 couldn't read it.)
  mayLeave = () => this.status === 'online' && this.vaultState === 'open' && !!this.#bit('forever')
  leave() {
    return this.#say(() => this.vault.leaving(7))
  }
  stay() {
    return this.#say(() => this.vault.staying())
  }
  // mayHandOver: only to someone who's in the record by their own key.
  mayHandOver = (id) => this.you?.role === 'owner' && this.mayLeave() && !!this.vault.community.people[this.vault.keyOf(id)]
  handOver(id) {
    return this.#say(() => this.vault.handOver(this.vault.keyOf(id)))
  }
  // #clearOut: members long gone, who the server says are due (leave.go): out
  // of the record, then out of the server. Done by itself, by whichever
  // administrator's Eris is here.
  #clearOut(ids) {
    if (!this.can('admin')) return
    return this.#say(async () => {
      if (this.vaultState !== 'open') return
      const pubs = ids.map((id) => this.vault.keyOf(id)).filter((p) => this.vault.community.people[p])
      if (pubs.length) await this.vault.remove(pubs)
      this.send({ type: 'member-clear', ids })
    })
  }

  // kept: how many files kept in it go too, as whoever deletes it was shown
  // (removeroom.svelte.js).
  deleteRoom(id, kept = 0) {
    this.send({ type: 'room-delete', id, kept })
  }

  diagUrl() {
    return this.#at(`/api/diag`)
  }

  iconUrl() {
    return this.icon ? this.#at(`/api/icon?v=${this.icon}`) : ''
  }

  fileUrl(id) {
    return this.#at(`/api/files/${id}`)
  }

  // Files come encrypted (f.key; efile.js), wherever the server keeps them:
  // fetched with a member's link, decrypted here, shown from this PC.
  #fileBlobs = new Map() // id -> Promise<Blob>
  #fileSrcs = new Map() // id -> Promise<object URL>
  // progress(done, total) as it comes, for whoever asks first.
  // (A server without outside storage gives the locked file itself.)
  fileBlob(f, progress) {
    let p = this.#fileBlobs.get(f.id)
    if (!p) {
      p = (async () => {
        const r = await bridge.api({ method: 'GET', url: this.#at(`/api/files/${f.id}/link`), token: this.entry.token })
        if (r.status !== 200 && r.status !== 404) throw new Error(r.json?.error || `couldn't get the file (${r.status})`)
        let res
        try {
          res = await fetch(r.status === 200 ? r.json.url : this.fileUrl(f.id))
        } catch (err) {
          throw new Error(`the file storage couldn't be reached (${err.message || err})`)
        }
        if (res.status === 404) throw new Error('this file is gone (files are kept for a while, then removed)')
        if (!res.ok) throw new Error(`the file storage answered ${res.status}`)
        return openFile(res, f.key, f.size, /^(image|audio|video)\//.test(f.type) ? f.type : 'application/octet-stream', progress && ((part) => progress(part * f.size, f.size)))
      })()
      p.catch(() => (this.#fileBlobs.delete(f.id), this.#fileSrcs.delete(f.id)))
      this.#fileBlobs.set(f.id, p)
    }
    return p
  }
  // fileSrc: a file to show (pictures, sound, video): its address on this PC.
  fileSrc(f) {
    if (!f.key) return Promise.resolve(this.fileUrl(f.id))
    let p = this.#fileSrcs.get(f.id)
    if (!p) {
      p = this.fileBlob(f).then((b) => URL.createObjectURL(b))
      this.#fileSrcs.set(f.id, p)
    }
    return p
  }
  // saveFile: the usual save, under the file's own name.
  async saveFile(f) {
    if (!f.key) return bridge.download(this.fileUrl(f.id))
    const a = document.createElement('a')
    a.href = await this.fileSrc(f)
    a.download = f.name
    a.click()
  }

  // --- Profiles and moderation ---

  avatarUrl(m) {
    return m?.avatar ? this.#at(`/api/avatar/${m.id}?v=${m.avatar}`) : ''
  }

  bannerUrl(m) {
    return m?.banner ? this.#at(`/api/banner/${m.id}?v=${m.banner}`) : ''
  }

  // Your About me and colours (server/profile.go).
  setProfile(profile) {
    this.send({ type: 'profile', profile })
  }

  // setBanner sends your banner picture (the server cuts it to shape), or
  // removes it (null).
  async setBanner(file) {
    if (file && file.size > 100 * 1024 * 1024) throw new Error('That picture is over 100 MB.')
    const r = await bridge.upload({
      url: this.#at(`/api/banner`),
      token: this.entry.token,
      type: file?.type || '',
      data: file ? await file.arrayBuffer() : new ArrayBuffer(0),
    })
    if (r.status !== 200) throw new Error(r.json?.error || `Couldn't change your banner (${r.status}).`)
  }

  // setAvatar sends a picture (a File) with the square to keep ({x, y, side}
  // in its pixels), or removes it (null); memberId for the owner or an admin
  // changing someone else's. The server cuts and shrinks it.
  async setAvatar(file, crop = null, memberId = 0) {
    if (file && file.size > 100 * 1024 * 1024) throw new Error('That picture is over 100 MB.')
    const q = new URLSearchParams()
    if (crop) for (const k of ['x', 'y', 'side']) q.set(k, String(Math.max(0, Math.round(crop[k] || 0))))
    if (memberId) q.set('member', String(memberId))
    const r = await bridge.upload({
      url: this.#at(`/api/avatar?${q}`),
      token: this.entry.token,
      type: file?.type || '',
      data: file ? await file.arrayBuffer() : new ArrayBuffer(0),
    })
    if (r.status !== 200) throw new Error(r.json?.error || `Couldn't change your picture (${r.status}).`)
  }

  // --- A room's files (server/shelf.go, FilesTab.svelte). Both answer
  // {error} when it can't be done. 'shelf' handlers hear when someone changes
  // something ({room_id, folders}), and when we're back after a drop.

  // Names, kinds and keys of what's kept are locked: {n, t, s, k}.
  #shelved = new Map() // entry id -> what its name holds
  #names = new Map() // folder's room and id -> the names in it
  async shelf(roomId, folder = 0) {
    const r = await bridge.api({ method: 'GET', url: this.#at(`/api/shelf/${roomId}?folder=${folder}`), token: this.entry.token })
    if (r.status === 200) {
      const room = this.room(roomId)
      for (const it of [...(r.json.items || []), ...(r.json.path || [])]) {
        if (!isLocked(it.name)) continue
        const what = await this.vault.openName(room, it.name).catch(() => null)
        it.name = what?.n || "🔒 can't be opened here yet"
        if (!what) r.json.shut = true // (read again once a key has come)
        if (what) this.#shelved.set(it.id, what)
        if (it.file) it.file = { ...it.file, name: it.name, type: what?.t || 'application/octet-stream', size: what?.s ?? it.file.size, key: what?.k || '' }
      }
      this.#names.set(roomId + '/' + folder, new Map((r.json.items || []).map((it) => [it.name.toLowerCase(), it.id])))
    }
    return r.status === 200 ? r.json : { error: r.json?.error || `The server couldn't be asked (${r.status}).` }
  }

  // keptIn: what a room keeps, with the folders' names before each file's:
  // {count, bytes, files: [{path, size}], or null when it isn't ours to see}.
  async keptIn(roomId) {
    const r = await bridge.api({ method: 'GET', url: this.#at(`/api/shelf/${roomId}/kept`), token: this.entry.token })
    if (r.status === 404) return { count: 0 } // (a server from before: it refuses by itself)
    if (r.status !== 200) return { error: r.json?.error || `The server couldn't be asked (${r.status}).` }
    if (!r.json.entries) return { ...r.json, files: null }
    const room = this.room(roomId)
    const by = new Map()
    for (const e of r.json.entries) {
      const what = isLocked(e.name) ? await this.vault.openName(room, e.name).catch(() => null) : { n: e.name }
      by.set(e.id, { ...e, name: what?.n || "🔒 can't be opened here", size: what?.s ?? e.size })
    }
    const path = (e) => (by.has(e.parent) ? path(by.get(e.parent)) + ' / ' : '') + e.name
    const files = [...by.values()].filter((e) => !e.folder).map((e) => ({ path: path(e), size: e.size }))
    return { ...r.json, files: files.sort((a, b) => a.path.localeCompare(b.path, undefined, { numeric: true, sensitivity: 'base' })) }
  }

  // freeName: name, or "name (2)" when the folder has one already.
  #freeName(roomId, folder, name, but = 0) {
    const names = this.#names.get(roomId + '/' + folder) || new Map()
    const dot = name.lastIndexOf('.')
    const [base, ext] = dot > 0 ? [name.slice(0, dot), name.slice(dot)] : [name, '']
    let to = name
    for (let i = 2; names.has(to.toLowerCase()) && names.get(to.toLowerCase()) !== but; i++) to = `${base} (${i})${ext}`
    names.set(to.toLowerCase(), but)
    return to
  }

  async shelfDo(roomId, body) {
    if (this.locked && body.op === 'move' && this.#shelved.has(body.id)) {
      // Two of the same name: only we can read them, so we number this one.
      const was = this.#shelved.get(body.id)
      await this.shelf(roomId, body.folder)
      const n = this.#freeName(roomId, body.folder, was.n, body.id)
      if (n !== was.n) body = { ...body, name: await this.vault.lockName(this.room(roomId), { ...was, n }) }
    }
    if (this.locked && (body.op === 'folder' || body.op === 'rename')) {
      const name = body.name.replace(/[\p{Cc}/\\]/gu, '').trim().slice(0, 200)
      if (!name) return { error: 'a name is 1 to 200 characters' }
      const was = body.op === 'rename' ? this.#shelved.get(body.id) || {} : {}
      const n = this.#freeName(roomId, body.in ?? body.folder ?? 0, name, body.id)
      try {
        body = { ...body, name: await this.vault.lockName(this.room(roomId), { ...was, n }) }
      } catch (err) {
        return { error: err.message }
      }
    }
    const r = await bridge.api({ method: 'POST', url: this.#at(`/api/shelf/${roomId}`), token: this.entry.token, body })
    return r.status === 200 ? r.json || {} : { ...r.json, error: r.json?.error || `The server couldn't be asked (${r.status}).` }
  }

  // --- Tables (DESIGN.md 12): the room's table; 'table' handlers get the
  // server's table messages (table, table-update, table-players, table-pointer).

  openTable(roomId) {
    this.send({ type: 'table-open', room_id: roomId })
  }

  closeTable(roomId) {
    this.send({ type: 'table-close', room_id: roomId })
  }

  tableOp(roomId, op) {
    this.send({ type: 'table-op', room_id: roomId, data: op })
  }

  tablePointer(roomId, x, y) {
    this.send({ type: 'table-pointer', room_id: roomId, data: { x, y } })
  }

  // Calls and whispers (the 'call' handlers hear call-started, call-incoming
  // and call-declined).
  call(memberId) {
    this.send({ type: 'call', to: memberId })
  }

  // The mic queue: raise or lower your hand, pass on (the speaker, or
  // someone who runs the room), take someone out of the line.
  raiseHand(roomId) {
    this.send({ type: 'queue-raise', room_id: roomId })
  }
  lowerHand(roomId) {
    this.send({ type: 'queue-lower', room_id: roomId })
  }
  queueNext(roomId) {
    this.send({ type: 'queue-next', room_id: roomId })
  }
  queueRemove(roomId, memberId) {
    this.send({ type: 'queue-remove', room_id: roomId, id: memberId })
  }
  queue(roomId) {
    return this.queues[roomId] || []
  }
  // Whether we run a room: change it, or move people in it (they speak
  // whenever they like in a room that takes turns, and pass the turn on).
  runsRoom(r) {
    return !!r && (this.can('rooms') || r.owner === this.you?.id || this.canIn('move', r))
  }

  // Moving someone in a call to another room's call (Move members).
  moveMember(memberId, roomId) {
    this.send({ type: 'voice-move', id: memberId, room_id: roomId })
  }

  declineCall(roomId, from) {
    this.send({ type: 'call-decline', to: from, room_id: roomId })
  }

  whisper(memberId, text) {
    if (this.locked) {
      // (Locked for their conversation, which has to be there first.)
      return this.#say(async () => {
        const dm = () => this.rooms.find((r) => r.private === 'dm' && r.with === memberId)
        if (!dm()) this.openDM(memberId)
        for (const end = Date.now() + 5000; Date.now() < end && !dm(); ) await new Promise((r) => setTimeout(r, 50))
        if (dm()) this.send({ type: 'whisper', to: memberId, text: await this.#lock(dm().id, { t: text.trim() }) })
      })
    }
    this.send({ type: 'whisper', to: memberId, text })
  }

  // Custom emoji (:name:): their pictures, adding and removing.
  emojiUrl(name) {
    const e = this.emoji.find((x) => x.name === name)
    return e ? this.#at(`/api/emoji/${name}?v=${e.file}`) : ''
  }

  async addEmoji(name, file) {
    const r = await bridge.upload({
      url: this.#at(`/api/emoji?name=${encodeURIComponent(name)}`),
      token: this.entry.token,
      type: file.type,
      data: await file.arrayBuffer(),
    })
    if (r.status !== 200) throw new Error(r.json?.error || `Couldn't add the emoji (${r.status}).`)
  }

  removeEmoji(name) {
    this.send({ type: 'emoji-delete', text: name })
  }

  // sayIdle: whether anyone is using this device, said when it changes. The
  // server shows us as Away while all of ours are idle (App.svelte checks).
  #saidIdle = false
  sayIdle(on) {
    if (this.status !== 'online' || on === this.#saidIdle) return
    this.#saidIdle = on
    this.send({ type: 'idle', on })
  }

  setStatus(status) {
    this.send({ type: 'status', text: status })
  }

  setRole(id, role) {
    this.send({ type: 'member-role', id, text: role })
    this.#grant([id], () => this.member(id)?.role === role)
  }

  removeMember(id, ban = false) {
    const pub = this.locked ? this.vault.keyOf(id) : ''
    if (pub && this.vault.community.people[pub]) {
      return this.#say(async () => {
        if (!(await this.vault.may('remove'))) throw new Error('An administrator has to confirm that you may remove people: ask one to give you the role again.')
        this.send({ type: 'member-remove', id, on: ban })
        await this.vault.remove(pub)
      })
    }
    this.send({ type: 'member-remove', id, on: ban })
  }

  loadBans() {
    this.send({ type: 'bans' })
  }

  unban(ip) {
    this.send({ type: 'unban', text: ip })
  }

  // upload sends a file for a message; it gives back its info. A server
  // with outside storage gives a place there and a key: the file goes
  // there encrypted, never through the server (DESIGN.md 16.28).
  // progress(step, done, total): 'encrypting' or 'sending', in bytes, so the
  // message box can say how far along it is (never a silent wait: 16.40).
  // shelf: {room, folder}: for a room's files (its name goes locked with it).
  #sent = new Map() // file id -> {id, name, type, size, key}: what the message it goes with says of it
  // upload: a file for a room's chat, or for its Files (shelf: {room, folder}).
  async upload(file, progress = () => {}, shelf = null, room = shelf?.room || 0) {
    if (this.locked) return this.#uploadLocked(file, progress, shelf, room)
    if (file.size > this.maxFileMB * 1024 * 1024) throw new Error(`${file.name} is over this server's ${this.maxFileMB} MB limit.`)
    const base = httpBase(this.entry)
    const slot = await bridge.api({ method: 'POST', url: `${base}/api/files/new`, token: this.entry.token, body: { name: file.name, type: file.type, size: file.size, room } })
    if (slot.status === 200) {
      const body = await sealFile(file, slot.json.file.key, (f) => progress('encrypting', f * file.size, file.size))
      // (XMLHttpRequest: fetch can't tell how much of an upload has gone)
      const status = await new Promise((resolve, reject) => {
        const x = new XMLHttpRequest()
        x.open('PUT', slot.json.url)
        x.upload.onprogress = (e) => progress('sending', e.loaded, e.total || body.size)
        x.onload = () => resolve(x.status)
        x.onerror = () => reject(new Error("The upload couldn't reach the file storage."))
        x.send(body)
      })
      if (status < 200 || status >= 300) throw new Error(`The file storage refused the upload (${status}).`)
      const done = await bridge.api({ method: 'POST', url: `${base}/api/files/${slot.json.file.id}/done`, token: this.entry.token })
      if (done.status !== 200) throw new Error(done.json?.error || `The upload failed (${done.status}).`)
      return done.json
    }
    // (404: the server keeps files itself; 405: one from before this.)
    if (slot.status !== 404 && slot.status !== 405) throw new Error(slot.json?.error || `The upload failed (${slot.status}).`)
    const id = Math.random().toString(36).slice(2)
    const off = bridge.onUploadProgress?.((p) => p.id === id && progress('sending', p.done, p.total))
    const r = await bridge.upload({
      id,
      url: this.#at(`/api/files?name=${encodeURIComponent(file.name)}&room=${room}`),
      token: this.entry.token,
      type: file.type,
      data: await file.arrayBuffer(),
    }).finally(() => off?.())
    if (r.status !== 200) throw new Error(r.json?.error || `The upload failed (${r.status}).`)
    return r.json
  }

  // #uploadLocked: the key is made here and stays with the members; the
  // server gets a locked file with no name, wherever it keeps it.
  async #uploadLocked(file, progress, shelf, room) {
    if (file.size > this.maxFileMB * 1024 * 1024) throw new Error(`${file.name} is over this server's ${this.maxFileMB} MB limit.`)
    const key = b64(newKey())
    const what = { name: file.name, type: file.type || 'application/octet-stream', size: file.size, key }
    const name = shelf ? await this.vault.lockName(this.room(shelf.room), { n: this.#freeName(shelf.room, shelf.folder, file.name.slice(0, 200)), t: what.type, s: what.size, k: key }) : 'file'
    const slot = await bridge.api({ method: 'POST', url: this.#at('/api/files/new'), token: this.entry.token, body: { name, type: '', size: file.size, room } })
    if (slot.status !== 200 && slot.status !== 404) throw new Error(slot.json?.error || `The upload failed (${slot.status}).`)
    const body = await sealFile(file, key, (f) => progress('encrypting', f * file.size, file.size))
    let id
    if (slot.status === 200) {
      id = slot.json.file.id
      const status = await new Promise((resolve, reject) => {
        const x = new XMLHttpRequest()
        x.open('PUT', slot.json.url)
        x.upload.onprogress = (e) => progress('sending', e.loaded, e.total || body.size)
        x.onload = () => resolve(x.status)
        x.onerror = () => reject(new Error("The upload couldn't reach the file storage."))
        x.send(body)
      })
      if (status < 200 || status >= 300) throw new Error(`The file storage refused the upload (${status}).`)
      const done = await bridge.api({ method: 'POST', url: this.#at(`/api/files/${id}/done`), token: this.entry.token })
      if (done.status !== 200) throw new Error(done.json?.error || `The upload failed (${done.status}).`)
    } else {
      const upId = Math.random().toString(36).slice(2)
      const off = bridge.onUploadProgress?.((p) => p.id === upId && progress('sending', p.done, p.total))
      const r = await bridge.upload({ id: upId, url: this.#at(`/api/files?name=${encodeURIComponent(name)}&room=${room}`), token: this.entry.token, type: 'application/octet-stream', data: await body.arrayBuffer() }).finally(() => off?.())
      if (r.status !== 200) throw new Error(r.json?.error || `The upload failed (${r.status}).`)
      id = r.json.id
    }
    const info = { id, ...what }
    this.#sent.set(id, info)
    return info
  }

  async postResult(testId, side, summary) {
    return bridge.api({
      method: 'POST',
      url: this.#at('/api/tests'),
      token: this.entry.token,
      body: { test_id: testId, side, summary },
    })
  }

  // What has words in it, or belongs to something that has, waits its turn
  // to be opened, so everything still comes in order.
  #handle(m) {
    if (!['message', 'message-edit', 'message-delete', 'reactions', 'poll', 'pin'].includes(m.type)) return this.#handled(m)
    this.#then(async () => {
      if (m.message) await this.#open(m.message)
      if (m.type === 'reactions') m.reactions = await this.#openReactions(m.id, m.reactions)
      if (m.type === 'poll') {
        const words = this.chat[m.room_id]?.messages.find((x) => x.id === m.id)?.poll?.words
        if (words) m.poll = this.#pollWords(m.poll, words)
      }
      this.#handled(m)
    })
  }

  #handled(m) {
    switch (m.type) {
      case 'vault': // something new in a record, or keys (vault.mjs)
        if (m.started) this.locked = true
        this.vault.sync()
        break
      case 'address': // where the server sees us from (Go Live offers it to players)
        this.seenIp = m.ip || ''
        break
      case 'hello':
        this.status = 'online'
        this.#saidIdle = false // (a new connection: nothing said on it yet)
        this.error = ''
        this.serverVersion = m.server?.version || this.serverVersion
        this.homeAddress = m.server?.address || ''
        this.desktopLink = m.server?.link || ''
        this.webName = m.server?.web || ''
        // Locked once is locked for good: a server that says otherwise isn't
        // believed, nor for one whose link came with a secret.
        this.locked = !!m.server?.locked || !!this.vault.community.seq || !!this.vault.kept('invite')
        this.#inviteOnly = !!m.server?.invite_only
        this.#settled = false
        this.#settling = account.sync(this, m.your_key || '')
          .catch((err) => console.info(`account: ${err.message || err}`))
          .then(() => this.keyNote || (Conn.unlocked && !m.server?.locked) || this.vault.sync(this.locked))
          .then(() => (this.#settled = true))
        if (m.server?.via) setVia(this.entry.address, m.server.via) // its introducer, for when it can't be reached straight
        this.you = m.you
        this.serverName = m.server?.name || ''
        this.members = m.members
        this.emoji = m.emoji || []
        this.roles = m.roles || []
        this.permList = m.perm_list || []
        this.roomPermList = m.room_perm_list || []
        this.modules = m.server?.modules || ['table'] // (a server from before had the table)
        this.myPerms = m.my_perms ?? 0
        this.live = Object.fromEntries((m.live || []).map((l) => [l.member_id, l]))
        this.shares = Object.fromEntries((m.shares || []).map((sh) => [sh.member_id, sh]))
        this.cameras = Object.fromEntries((m.cameras || []).map((c) => [c.member_id, c.room_id]))
        this.maxFileMB = m.server?.max_file_mb || 100
        this.rooms = m.rooms || []
        this.chat = {} // reloaded when shown: messages may have come and gone while away
        this.voice = Object.fromEntries((m.voice || []).map((v) => [v.member_id, v.room_id]))
        this.voiceMuted = Object.fromEntries((m.voice || []).filter((v) => v.muted).map((v) => [v.member_id, true]))
        this.voiceQuiet = Object.fromEntries((m.voice || []).filter((v) => v.quiet).map((v) => [v.member_id, true]))
        this.voiceOn = !!m.server?.voice
        this.queues = m.queues || {}
        this.icon = m.server?.icon || ''
        for (const fn of this.#handlers.hello) fn()
        for (const fn of this.#handlers.shelf) fn({ hello: true })
        break
      case 'device': // the account signed in on another device (server/keys.go)
        for (const fn of this.#handlers.device) fn(m)
        break
      case 'server':
        this.icon = m.server?.icon || ''
        if (m.server?.name) this.serverName = m.server.name
        if (m.server?.max_file_mb) this.maxFileMB = m.server.max_file_mb
        if (m.server?.modules) this.modules = m.server.modules

        break
      case 'voice':
        if (m.room_id) this.voice[m.member_id] = m.room_id
        else delete this.voice[m.member_id]
        delete this.voiceMuted[m.member_id]
        this.#quiet(m)
        break
      case 'voice-quiet': // whether they may speak changed during the call
        this.#quiet(m)
        break
      case 'voice-mute': // someone's mute in a call (shown in direct-voice calls, which have no LiveKit)
        if (m.muted) this.voiceMuted[m.member_id] = true
        else delete this.voiceMuted[m.member_id]
        break
      case 'rooms':
        this.#comeAndGone(m.rooms)
        this.rooms = m.rooms
        if (this.locked) this.vault.sync()
        for (const r of m.rooms) if (!r.access) delete this.chat[r.id]
        break
      case 'wallet':
        this.wallet = m
        break
      case 'wallet-asked': // someone asked for a refill (admins)
      case 'wallet-refilled':
        this.send({ type: 'wallet-get' })
        break
      case 'queue':
        this.queues[m.room_id] = m.queue || []
        break
      case 'roles':
        this.roles = m.roles || []
        this.myPerms = m.my_perms ?? this.myPerms
        break
      case 'typing':
        if (m.member_id !== this.you?.id) this.typing[m.room_id] = { ...(this.typing[m.room_id] || {}), [m.member_id]: Date.now() + 6000 }
        break
      case 'message': {
        if (this.typing[m.message.room_id]?.[m.message.member_id]) {
          const t = { ...this.typing[m.message.room_id] }
          delete t[m.message.member_id]
          this.typing[m.message.room_id] = t
        }
        const r = this.room(m.message.room_id)
        if (r && m.message.id > r.last_id) r.last_id = m.message.id
        const c = this.chat[m.message.room_id]
        // (One that came with the room's messages as they loaded is there already.
        // Not stored ones have no number: always new.)
        if (c && !(m.message.id && c.messages.some((x) => x.id === m.message.id))) c.messages.push(m.message)
        const lvl = this.level(m.message.room_id)
        const forYou = this.forYou(m.message)
        if (lvl !== 'none' && forYou) this.mentions[m.message.room_id] = (this.mentions[m.message.room_id] || 0) + 1
        if (lvl !== 'none' && (forYou || (lvl === 'all' && m.message.member_id !== this.you?.id))) {
          for (const fn of this.#handlers.notify) fn(m.message)
        }
        break
      }
      case 'reactions': {
        const c = this.chat[m.room_id]
        const msg = c?.messages.find((x) => x.id === m.id)
        if (msg) msg.reactions = m.reactions
        break
      }
      case 'table':
      case 'table-update':
      case 'table-players':
      case 'table-pointer':
      case 'table-pack':
      case 'table-peek': // a card only we looked at (DESIGN.md 12.9)
      case 'table-nudge': // it's our turn, someone reminds us (was never passed on)
        for (const fn of this.#handlers.table) fn(m)
        break
      case 'shelf-changed':
        for (const fn of this.#handlers.shelf) fn(m)
        break
      case 'call-started':
        if (this.locked) this.vault.made(m.room_id, { allowed: [m.to] })
        for (const fn of this.#handlers.call) fn(m)
        break
      case 'call-incoming':
      case 'call-declined':
      case 'voice-moved': // someone moved us to another room's call
      case 'voice-out': // we can't be in that call (any more)
        for (const fn of this.#handlers.call) fn(m)
        break
      case 'room-created': // ours: show it
        if (this.#making) this.vault.made(m.id, this.#making), (this.#making = null)
        if (this.#tableForNew) this.send({ type: 'table-add', room_id: m.id })
        if (this.#filesForNew) this.send({ type: 'room-files', room_id: m.id, on: true })
        this.#tableForNew = this.#filesForNew = false
        for (const fn of this.#handlers.dm) fn(m.id)
        break
      case 'dm-opened':
        for (const fn of this.#handlers.dm) fn(m.room_id)
        break
      case 'poll': {
        const msg = this.chat[m.room_id]?.messages.find((x) => x.id === m.id)
        if (msg) msg.poll = m.poll
        break
      }
      case 'pin': {
        const msg = this.chat[m.room_id]?.messages.find((x) => x.id === m.id)
        if (msg) msg.pinned = m.pinned
        this.pinsChanged++
        break
      }
      case 'message-edit': {
        const c = this.chat[m.message.room_id]
        const i = c ? c.messages.findIndex((x) => x.id === m.message.id) : -1
        if (i >= 0) c.messages[i] = m.message
        break
      }
      case 'message-delete': {
        const c = this.chat[m.room_id]
        if (c) c.messages = c.messages.filter((x) => x.id !== m.id)
        break
      }
      case 'presence': {
        const i = this.members.findIndex((x) => x.id === m.member.id)
        const entry = { ...m.member, online: m.online, idle: m.idle }
        if (i >= 0) this.members[i] = entry
        else this.members.push(entry)
        if (this.you && m.member.id === this.you.id) this.you = { ...this.you, ...m.member, idle: m.idle } // our role, status, picture
        break
      }
      case 'member-removed':
        this.members = this.members.filter((x) => x.id !== m.id)
        delete this.live[m.id]
        delete this.shares[m.id]
        delete this.cameras[m.id]
        delete this.voice[m.id]
        if (this.locked) this.vault.sync()
        break
      case 'clear':
        this.#settling.then(() => this.#clearOut(m.ids || []))
        break
      case 'bans':
        this.bans = m.bans
        break
      case 'emoji':
        this.emoji = m.emoji || []
        break
      case 'live':
        if (m.on) this.live[m.member_id] = { member_id: m.member_id, title: m.title }
        else delete this.live[m.member_id]
        break
      case 'share': // someone shares in a call, or stopped (DESIGN.md 15.6)
        if (m.on) this.shares[m.member_id] = { member_id: m.member_id, kind: m.kind, room_id: m.room_id, title: m.title }
        else {
          delete this.shares[m.member_id]
          for (const fn of this.#handlers.shareOff) fn(m.member_id)
        }
        break
      case 'camera': // someone's camera in a call, on or off (DESIGN.md 16.1)
        if (m.on) this.cameras[m.member_id] = m.room_id
        else delete this.cameras[m.member_id]
        break
      case 'signal':
        this.#signalled(m.from, m.data)
        break
      case 'test-invite':
        for (const fn of this.#handlers.invite) fn(m.from, m.test_id, m.seconds)
        break
      case 'error':
        this.error = m.error
        break
    }
  }
}

// webLink: a server's name for the web client, from whatever was typed or
// pasted (its name, an https address, or a desktop join link: the name is
// kept, its port and fingerprint left, as browsers reach it on 443). A port
// given with the name itself (not in a desktop link) is kept: the test
// server answers browsers on 8443 (DESIGN.md 16.37).
export function webLink(text, invite = '') {
  const t = String(text || '').trim()
  const m = t.match(/^(?:([a-z]+):\/\/)?([^/:#?\s]+)(:\d+)?/i)
  const k = (t.match(/[#&]k=([A-Za-z0-9_-]{43})/) || [])[1] || ''
  const inv = (t.match(/[?&]invite=([A-Za-z0-9_-]+)/) || [])[1] || invite || ''
  const port = m && m[3] && (m[1] || 'https').toLowerCase() !== 'eris' && m[3] !== ':443' ? m[3] : ''
  return { address: m ? m[2].toLowerCase() + port : '', pin: '', invite: inv, ...(k ? { secret: k } : {}) }
}

// startPrivate: a new server of ours starts as private (its record is
// started by our app, the first time it's in: vault.mjs).
export function startPrivate(address, on) {
  try {
    localStorage.setItem(`eris-private-first@${address}`, JSON.stringify(on))
  } catch {}
}

// join: a new member's token from the server named by the join link, with
// the name others will see and the password, owner code or invite if any.
export async function join(link, name, password, ownerCode) {
  await reach(link)
  // With the account's key: a server where it's already a member signs it
  // in instead of making a second member (DESIGN.md 16.36).
  const proof = await account.proof(link).catch(() => null)
  // An invite is known to the server by its public half; its secret stays
  // here, for the vault to get in with (vault.mjs).
  const invite = link.secret ? (await invitePerson(unb64(link.secret))).pub : link.invite || ''
  const body = { name, password, owner_code: ownerCode, invite, ...(proof || {}) }
  const r = await bridge.api({ method: 'POST', url: `${httpBase(link)}/api/join`, body })
  if (r.status !== 200) throw new Error(r.json?.error || `the server answered ${r.status}`)
  if (link.secret) {
    try {
      localStorage.setItem(`eris-invite@${link.address}`, JSON.stringify(link.secret))
    } catch {}
  }
  return r.json // {token, member}
}

import { bridge } from './bridge.js'
import { account } from './account.svelte.js'
// One connection to one server: who's there, who's live, test results, and
// the live WebSocket (DESIGN.md 3.4). Reconnects by itself (the server may
// restart, after an update for example). Before each connection it asks the
// server's version: if the server is newer than this app, it stops there
// ("outdated") and the app updates itself (App.svelte): there's no
// connecting with an older app, so everyone stays on the newest Eris
// (DESIGN.md 16.14). The server turns older apps away too (code 4004).
import { newer } from './version.js'
import { TEST } from './defaults.js'
import { seal as sealFile, open as openFile } from './efile.js'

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
  return out
}

// wsBase: the same server's WebSocket address.
export const wsBase = (entry) => 'wss' + httpBase(entry).slice('https'.length)

export class Conn {
  static appVersion = '0.0.0'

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
  results = $state([]) // newest first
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
        this.error = `You were ${ev.reason || 'removed from this server'}.`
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
        ? "its home router and yours are both too strict for a direct connection; its owner can forward TCP 7300 to their PC (Settings, Your server shows how)"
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

  signal(to, data) {
    this.send({ type: 'signal', to, data })
  }

  invite(to, testId, seconds) {
    this.send({ type: 'test-invite', to, test_id: testId, seconds })
  }

  async loadResults() {
    const r = await bridge.api({ method: 'GET', url: this.#at('/api/tests?limit=100'), token: this.entry.token })
    if (r.status === 200 && Array.isArray(r.json)) this.results = r.json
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

  async search(q, roomId = 0) {
    return this.#getList(`/api/search?q=${encodeURIComponent(q)}&room=${roomId || 0}`)
  }

  async #getList(path) {
    const r = await bridge.api({ method: 'GET', url: httpBase(this.entry) + path, token: this.entry.token })
    if (r.status === 200 && Array.isArray(r.json)) return r.json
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
    c.messages = [...r.json.filter((m) => !have.has(m.id)), ...c.messages]
    if (r.json.length < 50) c.done = true
  }

  sendMessage(roomId, text, files = [], replyTo = 0) {
    this.send({ type: 'message', room_id: roomId, text, files, reply_to: replyTo || 0 })
  }

  // react puts your emoji on a message, or takes it off.
  react(id, emoji, on) {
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
  }
  deleteRole(id) {
    this.send({ type: 'role-delete', id })
  }
  setMemberRoles(id, roles) {
    this.send({ type: 'member-roles', id, roles })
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
    return at(this.you.name) || at('everyone')
  }

  editMessage(id, text) {
    this.send({ type: 'edit', id, text })
  }

  deleteMessage(id) {
    this.send({ type: 'delete', id })
  }

  unlock(id, password) {
    this.send({ type: 'room-unlock', id, password })
  }

  // createRoom: a new room; with a table, it's put in as soon as the server
  // says the room is made (Dev Notes #165).
  #tableForNew = false
  #filesForNew = false
  createRoom(room, { table = false, files = false } = {}) {
    this.#tableForNew = table
    this.#filesForNew = files
    this.send({ type: 'room-create', room })
  }

  updateRoom(id, room) {
    this.send({ type: 'room-update', id, room })
  }

  deleteRoom(id) {
    this.send({ type: 'room-delete', id })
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

  // Files in a server's outside storage come encrypted (f.key; efile.js):
  // fetched with a member's link, decrypted here, shown from this PC.
  #fileBlobs = new Map() // id -> Promise<Blob>
  #fileSrcs = new Map() // id -> Promise<object URL>
  // progress(done, total) as it comes, for whoever asks first.
  fileBlob(f, progress) {
    let p = this.#fileBlobs.get(f.id)
    if (!p) {
      p = (async () => {
        const r = await bridge.api({ method: 'GET', url: this.#at(`/api/files/${f.id}/link`), token: this.entry.token })
        if (r.status !== 200) throw new Error(r.json?.error || `couldn't get the file (${r.status})`)
        let res
        try {
          res = await fetch(r.json.url)
        } catch (err) {
          throw new Error(`the file storage couldn't be reached (${err.message || err})`)
        }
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

  async shelf(roomId, folder = 0) {
    const r = await bridge.api({ method: 'GET', url: this.#at(`/api/shelf/${roomId}?folder=${folder}`), token: this.entry.token })
    return r.status === 200 ? r.json : { error: r.json?.error || `The server couldn't be asked (${r.status}).` }
  }

  async shelfDo(roomId, body) {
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
  }

  removeMember(id, ban = false) {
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
  async upload(file, progress = () => {}) {
    if (file.size > this.maxFileMB * 1024 * 1024) throw new Error(`${file.name} is over this server's ${this.maxFileMB} MB limit.`)
    const base = httpBase(this.entry)
    const slot = await bridge.api({ method: 'POST', url: `${base}/api/files/new`, token: this.entry.token, body: { name: file.name, type: file.type, size: file.size } })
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
      url: this.#at(`/api/files?name=${encodeURIComponent(file.name)}`),
      token: this.entry.token,
      type: file.type,
      data: await file.arrayBuffer(),
    }).finally(() => off?.())
    if (r.status !== 200) throw new Error(r.json?.error || `The upload failed (${r.status}).`)
    return r.json
  }

  async postResult(testId, side, summary) {
    return bridge.api({
      method: 'POST',
      url: this.#at('/api/tests'),
      token: this.entry.token,
      body: { test_id: testId, side, summary },
    })
  }

  #handle(m) {
    switch (m.type) {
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
        account.sync(this, m.your_key || '').catch((err) => console.info(`account: ${err.message || err}`))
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
        this.voiceOn = !!m.server?.voice
        this.queues = m.queues || {}
        this.icon = m.server?.icon || ''
        this.loadResults()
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
        break
      case 'voice-mute': // someone's mute in a call (shown in direct-voice calls, which have no LiveKit)
        if (m.muted) this.voiceMuted[m.member_id] = true
        else delete this.voiceMuted[m.member_id]
        break
      case 'rooms':
        this.rooms = m.rooms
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
      case 'call-incoming':
      case 'call-declined':
      case 'voice-moved': // someone moved us to another room's call
        for (const fn of this.#handlers.call) fn(m)
        break
      case 'room-created': // ours: show it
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
        for (const fn of this.#handlers.signal) fn(m.from, m.data)
        break
      case 'test-invite':
        for (const fn of this.#handlers.invite) fn(m.from, m.test_id, m.seconds)
        break
      case 'test-result':
        this.results = [m.result, ...this.results]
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
  const inv = (t.match(/[?&]invite=([A-Za-z0-9_-]+)/) || [])[1] || invite || ''
  const port = m && m[3] && (m[1] || 'https').toLowerCase() !== 'eris' && m[3] !== ':443' ? m[3] : ''
  return { address: m ? m[2].toLowerCase() + port : '', pin: '', invite: inv }
}

// join: a new member's token from the server named by the join link, with
// the name others will see and the password, owner code or invite if any.
export async function join(link, name, password, ownerCode) {
  await reach(link)
  // With the account's key: a server where it's already a member signs it
  // in instead of making a second member (DESIGN.md 16.36).
  const proof = await account.proof(link).catch(() => null)
  const body = { name, password, owner_code: ownerCode, invite: link.invite || '', ...(proof || {}) }
  const r = await bridge.api({ method: 'POST', url: `${httpBase(link)}/api/join`, body })
  if (r.status !== 200) throw new Error(r.json?.error || `the server answered ${r.status}`)
  return r.json // {token, member}
}

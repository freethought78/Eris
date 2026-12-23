import { bridge } from './bridge.js'
// Going live and joining someone's stream, with the streaming helper doing
// the work (helper/). Connection setup between the two helpers goes through
// the server's live connection: our helper's offer becomes a "signal" to the
// host's app, which hands it to its helper and sends the answer back.
//
// A stream test is a join with a time limit and a test id: when it ends,
// both helpers' summaries are posted to the server, which keeps them.
//
// Playing needs the host's yes (DESIGN.md 5.4): a player's request waits
// on the host's screen until they let them in or decline; up to 3 players
// (players 2 to 4) each get their own stream and controller, and the host
// can take a controller back at any time. A stream test the host started
// needs no yes.
//
// Each helper run has its own number, on every message from it: a run that's
// being replaced (a stream test starting while we already watch, say) still
// reports to the test it belonged to, and its ending can't touch the new run.

import { diag } from './diag.svelte.js'
import { voice } from './voice.svelte.js'
import { startPads, stopPads } from './pads.js'
import { watchers, playingPeer } from './peer.svelte.js'
import { play } from './sounds.js'
import { notes } from './notes.svelte.js'
import { introducerFor } from './conn.svelte.js'
import { relay } from './relay.svelte.js'

// How a player gets the host's game: through the call (LiveKit), watching
// the helper's picture with no smoothing wait and sending the controller
// over the call. The older direct lane (the helpers connected to each
// other, the game in its own window) is only for stream tests now: Dev
// Notes #174 put everyone on the call, so its Settings choice is gone.
try {
  localStorage.removeItem('eris-play-mode')
} catch {}

// Your stream's picture, set by hand or automatic (0) each (Dev Notes #175):
// lines high, bitrate in kbps, frames a second. Kept on this PC and sent
// to the helper before it starts publishing and whenever it changes; each
// change goes into the stream's summary for the server's diagnostics.
function loadQuality() {
  try {
    const q = JSON.parse(localStorage.getItem('eris-stream-quality') || '{}')
    return { height: q.height | 0, kbps: q.kbps | 0, fps: q.fps | 0 }
  } catch {
    return { height: 0, kbps: 0, fps: 0 }
  }
}
export const quality = $state(loadQuality())
export function setQuality(change) {
  Object.assign(quality, change)
  try {
    localStorage.setItem('eris-stream-quality', JSON.stringify(quality))
  } catch {}
  const say = (v, unit) => (v ? `${v}${unit}` : 'auto')
  console.info(`stream quality: resolution ${say(quality.height, 'p')}, bitrate ${say(quality.kbps, ' kbps')}, frame rate ${say(quality.fps, ' fps')}`)
  sendQuality()
}
export function sendQuality() {
  bridge.sendHelper?.('host', { type: 'quality', height: quality.height, kbps: quality.kbps, fps: quality.fps })?.catch?.(() => {})
}

// stunFor: the Eris server's own STUN answer (server/stun.go), at its
// address on UDP, for hole punching between two PCs. Its port is the
// server's own (TCP) port; the web client reaches the server on 443, so
// it takes the port from the address the server gives (hello).
export function stunFor(conn) {
  const hp = introducerFor(conn.entry) || conn.entry.address.replace(/^\w+:\/\//, '').replace(/[/#?].*$/, '')
  const m = /^(\[[^\]]+\]|[^:]+)(?::(\d+))?$/.exec(hp)
  const announced = /:(\d+)$/.exec(conn.homeAddress || '')?.[1]
  return m ? `stun:${m[1]}:${m[2] || announced || 7300}` : ''
}

// A helper's session goes to the server's diagnostics: its summary, and the
// end of its log.
async function sendSession(conn, side, msg) {
  if (!conn) return
  if (msg.type === 'summary') diag.add({ kind: 'stream-summary', side, summary: msg.summary }, conn)
  if (msg.type === 'exit' && msg.log) {
    const lines = await bridge.logTail(msg.log)
    diag.add({ kind: 'stream-log', side, code: msg.code, lines }, conn)
  }
  if (msg.type === 'exit' && msg.code) diag.systemEvents(conn, `the ${side} helper ended with ${msg.code}`)
}

function newTestId() {
  const d = new Date()
  const p = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}${p(d.getMonth() + 1)}${p(d.getDate())}-${p(d.getHours())}${p(d.getMinutes())}${p(d.getSeconds())}`
}

let runs = 0

class Stream {
  hosting = $state(false) // our helper is streaming our screen (Go Live)
  sharingScreen = $state(false) // our helper is sharing a screen into the call (started with the share button)
  // Controllers on: people can ask to play (Dev Notes #134). A screen share
  // can have them switched on and off without stopping; Go Live (🎮) is a
  // share that starts with them on.
  controllers = $state(false)
  #title = '' // what we stream, for the live card
  encoder = $state(null) // our helper's encoder: {name, gpu}
  settled = $state(null) // our share's settings, worked out up front: {w, h, fps, kbps, line}

  #shareWait = null // {resolve, reject} until the share's helper is ready
  #playSamples = [] // the call's picture as it arrived, while playing through the call
  live = $state(false) // ...and it's ready: we're live
  hostConn = $state(null) // the server we're live on
  hostRun = 0 // our host helper's run
  playing = $state(null) // {conn, hostId, testId, seconds, state, run}
  #playerRuns = new Map() // run -> {conn, hostId, testId}, until it exits
  #invited = new Map() // member id -> the test id we invited them to
  requests = $state([]) // {conn, id, name, sdp}: members asking to play, waiting for our yes
  players = $state([]) // {conn, id, name}: members playing on our stream, in the order they came
  autoAllow = false // automated tests: let everyone in
  offered = $state([]) // member ids we offered our controller to, waiting for their yes (Dev Notes #188)
  notice = $state('') // the latest thing worth saying
  lastSummary = $state(null) // {side, summary}

  constructor() {
    bridge.onHelper?.(({ role, run, msg }) => (role === 'relay' ? relay.fromHelper(run, msg) : role === 'host' ? this.#fromHost(run, msg) : this.#fromPlayer(run, msg)))
  }

  // A connection's signals and invitations come here.
  attach(conn) {
    conn.on('signal', (from, data) => this.#signal(conn, from, data))
    // A share we watch ended: stop watching it (nothing went wrong).
    conn.on('shareOff', (id) => voice.conn === conn && voice.isWatching(id) && voice.unwatch(id))
    conn.on('invite', (from, testId, seconds) => {
      const who = conn.member(from)?.name || 'someone'
      this.notice = `${who} started a ${seconds} s stream test with you.`
      this.join(conn, from, { testId, seconds })
    })
  }

  // Go Live: stream our main monitor on conn.
  async goLive(conn, opts = {}) {
    if (this.controllers) return
    // Already sharing (either way): controllers on, the share goes on.
    if (this.sharingScreen || this.hosting) return this.controllersOn()
    this.hostConn = conn
    this.hosting = true
    this.controllers = true
    this.notice = 'Starting the stream...'
    // The internet address players reach us at. The server sees ours: when
    // it's a private one we're on the server's PC or network, and share its
    // internet address (its name), unless that's private too. A player on
    // the same network reaches us directly either way.
    const priv = (h) => /^(localhost|::1|127\.|10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|f[cd]|fe80)/i.test(h)
    const host = conn.entry.address.replace(/^.*:\/\//, '').replace(/:\d+$/, '')
    const seen = (conn.seenIp || '').replace(/^::ffff:/, '')
    const publicAddr = seen && !priv(seen) ? seen : priv(host) ? '' : host
    this.hostRun = ++runs
    await bridge.startHelper('host', { publicAddr, ...opts, run: this.hostRun })
  }

  stopLive() {
    if (!this.hosting) return
    this.encoder = null
    this.settled = null
    this.#dropPlayers('stopped streaming')
    bridge.stopHelper('host')
    this.hosting = false
    this.live = false
    this.notice = 'Stream stopped.'
  }

  // #helperShares: whether a member's helper shows their picture in our call
  // (a game, or a screen shared with controllers on: Dev Notes #134), from
  // the call's own list of shares.
  #helperShares(id) {
    return voice.shares.some((s) => s.id === String(id) && s.helper)
  }

  // controllersOn: people may ask to play the stream we're sharing.
  controllersOn(quiet = false) {
    const conn = this.hostConn
    if (!conn || this.controllers || !(this.hosting || this.sharingScreen)) return
    bridge.sendHelper('host', { type: 'players', on: true })
    this.controllers = true
    conn.setLive(true, this.#title || '')
    if (!quiet) this.notice = 'Controllers are on: people in the call can ask to play.'
  }

  // controllersOff: players' controllers unplug; the stream goes on.
  controllersOff() {
    if (!this.controllers) return
    bridge.sendHelper('host', { type: 'players', on: false })
    this.#dropPlayers('turned controllers off')
    this.notice = 'Your controller is taken back; your share goes on.'
  }

  // offerController (Dev Notes #188): the host right-clicks someone in
  // their call, Share controller; it's then theirs to accept or decline.
  // Our share must be our helper's (a whole screen or a game).
  async offerController(conn, id) {
    const name = conn.member(id)?.name || 'them'
    if (conn !== this.hostConn || !(this.sharingScreen || this.hosting)) return notes.say('Share your whole screen first: the controller plays what you share.')
    if (this.players.some((p) => p.id === id)) return notes.say(`${name} has your controller already.`)
    if (this.players.length >= 3) return notes.say('All 3 player places are taken: take a controller back first.')
    if (!(await this.ensurePadDriver())) return
    if (!this.controllers) this.controllersOn(true)
    if (!this.offered.includes(id)) this.offered = [...this.offered, id]
    conn.signal(id, { kind: 'controller-offer' })
    notes.say(`You offered ${name} your controller.`)
  }

  // ensurePadDriver: Windows needs the controller driver Eris ships (Dev
  // Notes #190), installed once; Windows asks for permission.
  async ensurePadDriver() {
    const d = await bridge.padDriver?.().catch(() => null)
    if (!d?.needed || d.installed) return true
    notes.say("Installing Eris's controller driver: Windows asks for your permission once.")
    const r = await bridge.installPadDriver().catch((e) => ({ ok: false, error: e?.message || String(e) }))
    if (r.ok) {
      notes.say('The controller driver is installed.')
      return true
    }
    notes.post(`Controllers can't work on this PC yet: Eris's controller driver isn't installed (${r.error}). It's installed once, with Windows' permission; after that, sharing your controller just works.`, {
      key: 'pad-driver',
      actions: [{ label: 'Install the driver', primary: true, run: async () => ((await this.ensurePadDriver()) ? 'Installed' : 'Not installed') }],
    })
    return false
  }

  #dropPlayers(why) {
    for (const id of this.offered) this.hostConn?.signal(id, { kind: 'controller-withdrawn' })
    this.offered = []
    for (const r of this.requests) r.conn.signal(r.id, { kind: 'refused', error: why })
    for (const p of this.players) p.conn.signal(p.id, { kind: 'ended' })
    this.requests = []
    this.players = []
    if (this.controllers) this.hostConn?.setLive(false)
    this.controllers = false
  }

  // startShare starts the helper sharing a screen (displayId) into the call,
  // without players; it resolves once the helper is ready (voice.svelte.js).
  startShare(conn, { displayId, windowId, noSound } = {}) {
    if (this.hosting) return Promise.reject(new Error('you are live already'))
    this.hostConn = conn
    this.sharingScreen = true
    this.hostRun = ++runs
    const run = this.hostRun
    return new Promise((resolve, reject) => {
      this.#shareWait = { resolve, reject }
      bridge.startHelper('host', { displayId, windowId, noSound, shareOnly: true, run })
    })
  }

  stopShare() {
    if (!this.sharingScreen) return
    this.encoder = null
    this.settled = null
    this.#dropPlayers('stopped sharing')
    this.sharingScreen = false
    this.#shareWait?.reject(new Error('stopped'))
    this.#shareWait = null
    bridge.stopHelper('host')
  }

  // Join hostId's stream; with testId and seconds it's a stream test.
  async join(conn, hostId, { testId = '', seconds = 0, extraArgs } = {}) {
    if (!testId && !extraArgs) {
      if (voice.conn === conn && this.#helperShares(hostId)) return this.#joinCall(conn, hostId)
      const name = conn.member(hostId)?.name || 'them'
      this.notice = voice.conn === conn && voice.roomId === conn.voice[hostId]
        ? `${name}'s game isn't in the call yet: try again in a moment.`
        : `Join ${name}'s call to play: Play Together goes through the call.`
      return
    }
    if (this.playing?.lk) this.leave() // from playing through the call to the direct lane (a stream test)
    if (this.playing) bridge.stopHelper('player') // it still reports to its own test
    const run = ++runs
    this.#playerRuns.set(run, { conn, hostId, testId })
    this.playing = { conn, hostId, testId, seconds, state: 'starting', run }
    this.notice = testId ? `Stream test ${testId} starting...` : 'Joining the stream...'
    await bridge.startHelper('player', { seconds, width: 1280, height: 720, extraArgs, run })
  }

  // Start a stream test with a player: they join with a time limit.
  testWith(conn, memberId, seconds = 60) {
    const testId = newTestId()
    this.#invited.set(memberId, testId)
    conn.invite(memberId, testId, seconds)
    this.notice = `Stream test ${testId} started with ${conn.member(memberId)?.name || 'them'}.`
    return testId
  }

  // #joinCall: play through the call. The host's yes plugs in our
  // controller on their helper; the picture is their share, watched with no
  // smoothing wait (voice.svelte.js), in the game view (GameView.svelte).
  #joinCall(conn, hostId) {
    if (this.playing) this.leave()
    this.playing = { conn, hostId, testId: '', seconds: 0, state: 'asking', run: 0, lk: true }
    conn.signal(hostId, { kind: 'offer', lk: true })
    this.notice = `Asking ${conn.member(hostId)?.name || 'the host'} to let you play...`
  }

  // #startCallPlay: we're let in. The picture is their share, watched peer
  // to peer (straight from their helper); our controller, reports and pings
  // go back the same way.
  #startCallPlay(p) {
    p.state = 'playing'
    p.since = performance.now()
    this.#playSamples = []
    if (!voice.isWatching(p.hostId)) voice.watch(String(p.hostId))
    const peer = watchers.get(String(p.hostId))
    if (peer) peer.playing = true
    voice.straight(p.hostId) // not through anyone who passes it on
    startPads(() => {
      const st = playingPeer()?.stats
      if (st) this.#playSamples.push(st)
    })
  }

  // #callSummary: how the picture arrived while playing through the call,
  // for the diagnostics (as the direct lane's player summary).
  #callSummary(p) {
    const xs = this.#playSamples
    this.#playSamples = []
    if (!xs.length) return
    const med = (k) => {
      const v = xs.map((x) => x[k] || 0).sort((a, b) => a - b)
      return Math.round(v[Math.floor(v.length / 2)] * 10) / 10
    }
    const p95 = (k) => {
      const v = xs.map((x) => x[k] || 0).sort((a, b) => a - b)
      return Math.round(v[Math.min(v.length - 1, Math.floor(v.length * 0.95))] * 10) / 10
    }
    const last = xs[xs.length - 1]
    const summary = {
      mode: 'p2p', seconds: Math.round((performance.now() - (p.since || 0)) / 100) / 10,
      shown_fps: med('fps'), video_mbps: Math.round(med('kbps') / 100) / 10, lost_pct: [med('lost'), p95('lost')],
      round_trip: [med('rtt'), p95('rtt')], input_to_screen: [med('rt'), p95('rt'), Math.max(...xs.map((x) => x.rt || 0))], ping: [med('ping'), p95('ping')], smoothing_wait: [med('jb'), p95('jb')], arrive_to_decoded: [med('processing'), p95('processing')],
      decode: [med('decode'), p95('decode')], freezes: xs.reduce((a, x) => a + (x.freeze || 0), 0),
      picture: `${last.w}x${last.h}`, codec: last.codec, decoder: last.decoder, gpu_decode: last.hw, route: watchers.get(String(p.hostId))?.route || '',
    }
    sendSession(p.conn, 'player', { type: 'summary', summary })
    this.lastSummary = { side: 'player', summary }
  }

  leave() {
    const p = this.playing
    if (p?.lk) {
      const peer = watchers.get(String(p.hostId))
      if (peer) peer.playing = false
      if (p.state === 'asking') p.conn.signal(p.hostId, { kind: 'cancel' })
      else {
        p.conn.signal(p.hostId, { kind: 'left' })
        this.#callSummary(p)
      }
      stopPads()
      this.playing = null
      return
    }
    if (p && p.state === 'asking') p.conn.signal(p.hostId, { kind: 'cancel' })
    bridge.stopHelper('player')
    this.playing = null
  }

  // The host's side of asking: let a member play, or not.
  allow(id) {
    const r = this.requests.find((r) => r.id === id)
    if (!r) return
    this.requests = this.requests.filter((x) => x !== r)
    if (r.lk) return this.#allowCall(r.conn, r.id)
    bridge.sendHelper('host', { type: 'offer', peer: r.id, sdp: r.sdp, test_id: '' })
  }

  // #allowCall lets a member in the call play: their controller goes to our
  // helper over the call.
  #allowCall(conn, id) {
    bridge.sendHelper('host', { type: 'allow', peer: id })
    conn.signal(id, { kind: 'answer', lk: true })
    if (!this.players.some((p) => p.id === id)) this.players = [...this.players, { conn, id, name: conn.member(id)?.name || '?', lk: true }]
  }

  decline(id) {
    const r = this.requests.find((r) => r.id === id)
    if (!r) return
    this.requests = this.requests.filter((x) => x !== r)
    r.conn.signal(r.id, { kind: 'refused', error: "didn't let you play this time" })
  }

  // takeBack ends a player's session: their controller unplugs and their
  // game window closes (they can still watch in the call, or ask again).
  takeBack(id) {
    const p = this.players.find((p) => p.id === id)
    if (!p) return
    p.conn.signal(id, { kind: 'ended' })
    bridge.sendHelper('host', { type: 'end', peer: id })
    this.players = this.players.filter((x) => x !== p)
  }

  #signal(conn, from, data) {
    switch (data?.kind) {
      case 'offer': // a player wants our stream
        if (!this.controllers || conn !== this.hostConn) {
          conn.signal(from, { kind: 'refused', error: "isn't streaming right now" })
          return
        }
        {
          // An older player app may not pass the test id on; we know whom we invited.
          if (data.lk && !voice.isIn(conn, voice.roomId)) {
            conn.signal(from, { kind: 'refused', error: "isn't in a call to play through" })
            return
          }
          const testId = data.test_id || this.#invited.get(from) || ''
          this.#invited.delete(from)
          // A stream test we started, someone already playing (their player
          // restarted), or a test run: no need to ask.
          const wasOffered = this.offered.includes(from)
          if (wasOffered) this.offered = this.offered.filter((x) => x !== from)
          if (testId || this.autoAllow || wasOffered || this.players.some((p) => p.id === from)) {
            if (this.autoAllow && !testId) console.info(`auto test: let ${conn.member(from)?.name} play`)
            if (data.lk) this.#allowCall(conn, from)
            else bridge.sendHelper('host', { type: 'offer', peer: from, sdp: data.sdp, test_id: testId })
            break
          }
          const name = conn.member(from)?.name || 'Someone'
          this.requests = [...this.requests.filter((r) => r.id !== from), { conn, id: from, name, sdp: data.sdp, lk: !!data.lk }]
          this.notice = `${name} wants to play.`
          play('ask')
        }
        break
      case 'watch-offer': // someone in our call wants to watch our share (peer to peer)
        if (conn === voice.conn) voice.shareOffer(from, data)
        else conn.signal(from, { kind: 'watch-answer', error: "isn't sharing in your call" })
        break
      case 'watch-answer': // the sharer answered our watch offer
        if (conn === voice.conn) voice.peerAnswer(from, data.sdp, data.error)
        break
      case 'relay-offer': // someone in our call asks us for a share we watch (relay.svelte.js)
        if (conn === voice.conn && voice.isIn(conn, conn.voice[from])) relay.offer(conn, from, data)
        else conn.signal(from, { kind: 'relay-answer', of: data.of, error: "isn't in your call" })
        break
      case 'relay-for': // the sharer sends someone to us for their share, or has them elsewhere now
        relay.let(conn, from, data.id)
        break
      case 'relay-not':
        relay.refuse(conn, from, data.id)
        break
      case 'watch-on': // someone's getting our share, from whom
        if (conn === voice.conn) voice.feeds.got(from, data)
        break
      case 'watch-how': // how it comes from whoever passes it on
        if (conn === voice.conn) voice.feeds.how(from, data.how)
        break
      case 'relay-room': // someone who passes ours on, about their upload
        if (conn === voice.conn) voice.feeds.room(from, data)
        break
      case 'watch-from': // where we get a share we asked for (feeds.js)
      case 'watch-wait':
      case 'watch-move':
      case 'relay-answer':
      case 'relay-full':
        if (conn === voice.conn) voice.feedSignal(from, data)
        break
      case 'watch-end': // they stopped watching ours
        if (conn === voice.conn) voice.shareEnded(from, data.how)
        break
      case 'cam-offer': // someone in our call connects to our camera (peer to peer, DESIGN.md 16.1)
        if (conn === voice.conn) voice.camOffer(from, data.sdp)
        else conn.signal(from, { kind: 'cam-answer', error: "isn't in your call" })
        break
      case 'dv-offer': // direct voice (directvoice.svelte.js): a link from someone in our small call
      case 'dv-answer':
      case 'dv-no':
      case 'dv-pcsound':
        if (conn === voice.conn) voice.dvSignal(from, data)
        else if (data.kind === 'dv-offer') conn.signal(from, { kind: 'dv-no', error: "isn't in your call" })
        break
      case 'cam-answer': // a camera's owner answered ours
        if (conn === voice.conn) voice.camAnswer(from, data.sdp, data.error)
        break
      case 'net-change': // their network changed: our direct connections to them are stale (DESIGN.md 16.3 B)
        if (conn === voice.conn) voice.theirNetChanged(from)
        break
      case 'cam-end': // they stopped receiving our camera
        if (conn === voice.conn) voice.camEnded(from)
        break
      case 'controller-offer': // a host in our call offers us their controller (Dev Notes #188)
        if (conn === voice.conn && voice.privateMode) {
          // Playing is a direct connection: private mode declines it (DESIGN.md 16.10).
          conn.signal(from, { kind: 'controller-declined' })
          notes.say(`${conn.member(from)?.name || 'Someone'} offered you their controller: declined, as private mode is on.`)
          break
        }
        if (conn === voice.conn) {
          const host = conn.member(from)?.name || 'Someone'
          play('ask')
          notes.post(`🎮 ${host} offers you their controller: you play what they share, from your own controller.`, {
            key: `pad-offer-${from}`,
            server: conn.entry.address,
            actions: [
              { label: 'Accept', primary: true, run: () => (this.join(conn, from), 'Accepted') },
              { label: 'Decline', run: () => (conn.signal(from, { kind: 'controller-declined' }), 'Declined') },
            ],
          })
          if (this.autoAllow) this.join(conn, from) // tests
        }
        break
      case 'controller-withdrawn': // ...and took the offer back before we answered
        notes.over(`pad-offer-${from}`, `${conn.member(from)?.name || 'They'} took the offer back`)
        break
      case 'controller-declined': // they said no to ours
        if (this.offered.includes(from)) {
          this.offered = this.offered.filter((x) => x !== from)
          notes.say(`${conn.member(from)?.name || 'They'} declined your controller.`)
        }
        break
      case 'cancel': // they stopped asking
        this.requests = this.requests.filter((r) => !(r.conn === conn && r.id === from))
        break
      case 'left': // a player through the call stopped playing
        if (this.players.some((p) => p.id === from && p.lk)) {
          bridge.sendHelper('host', { type: 'end', peer: from })
          this.players = this.players.filter((p) => p.id !== from)
        }
        break
      case 'ended': // the host took our controller back
        if (this.playing && this.playing.hostId === from) {
          this.notice = `${conn.member(from)?.name || 'The host'} took the controller back.`
          play('play', false)
          this.leave()
        }
        break
      case 'answer': // the host's helper answered ours
        if (this.playing?.lk && this.playing.hostId === from) {
          this.notice = "You're in: your controller plays."
          play('play', true)
          this.#startCallPlay(this.playing)
          break
        }
        if (this.playing && this.playing.hostId === from) {
          bridge.sendHelper('player', { type: 'answer', sdp: data.sdp, width: data.width, height: data.height, fps: data.fps })
          if (this.playing.state === 'asking') {
            this.notice = "You're in: your controller plays."
            play('play', true)
          }
          this.playing.state = 'connecting'
        }
        break
      case 'refused':
        if (this.playing && this.playing.hostId === from) {
          this.notice = `${conn.member(from)?.name || 'The host'} ${data.error}.`
          this.leave()
        }
        break
    }
  }

  #fromHost(run, msg) {
    const conn = this.hostConn
    sendSession(conn, 'host', msg)
    if (msg.type === 'summary') {
      // A player's session ended.
      if (run === this.hostRun) this.players = this.players.filter((p) => p.id !== msg.peer)
      this.lastSummary = { side: 'host', summary: msg.summary }
      if (msg.test_id && conn) this.#post(conn, msg.test_id, 'host', msg.summary)
      return
    }
    if (run !== this.hostRun) return // an earlier run, already replaced
    // Our helper's answer to a watcher (or to our own preview), peer to peer.
    if (msg.type === 'direct-answer') {
      const c = voice.conn
      if (msg.peer === c?.you?.id) voice.peerAnswer(msg.peer, msg.sdp, msg.error)
      else c?.signal(msg.peer, { kind: 'watch-answer', sdp: msg.sdp, error: msg.error })
      return
    }
    if (msg.type === 'encoder') {
      this.encoder = { name: msg.name, gpu: !!msg.on }
      console.info(`stream encoder: ${msg.name} (${msg.on ? 'graphics card' : 'processor'})`)
      return
    }
    if (msg.type === 'settled') {
      // Worked out up front for the first watcher, and held (upfront.go).
      voice.feeds.settled(msg.kbps, msg.line || 0)
      this.settled = { w: msg.width, h: msg.height, fps: msg.fps, kbps: msg.kbps, line: msg.line || 0 }
      console.info(`stream settings, held for the stream: ${msg.width}x${msg.height} at ${msg.fps} fps, ${(msg.kbps / 1000).toFixed(1)} Mbps (line ${((msg.line || 0) / 1000).toFixed(1)} Mbps)`)
      return
    }
    if (msg.type === 'p2p-on') return
    // A shared window that stopped drawing, or that Windows can't capture
    // on its own (helper stream.go): offer the whole screen instead.
    if (msg.type === 'window-stalled' || msg.type === 'window-failed') {
      const why = msg.type === 'window-failed'
        ? `Windows couldn't capture that window on its own (${msg.error}). Some games and protected windows can only be shared as part of the whole screen.`
        : "Your shared window hasn't changed for 20 seconds while people watch. If it should be moving, Windows may not be able to capture it on its own (a minimised window, or a game in fullscreen)."
      notes.post(why, { key: 'window-stalled', server: voice.conn?.entry.address || '', actions: [{ label: 'Share the whole screen instead', primary: true, run: () => voice.windowToScreen() }, { label: 'Keep the window', run: () => {} }] })
      if (msg.type === 'window-stalled') return
    }
    if (msg.type === 'window-drawing') return notes.over('window-stalled', 'it draws again')
    if (msg.type === 'watcher') return // (who watches: voice.svelte.js feeds, as not everyone gets it from us)
    if (this.sharingScreen) {
      // A shared screen: players only once controllers are switched on.
      if (msg.type === 'ready') {
        this.#title = `${msg.width}x${msg.height} at ${msg.fps} fps`
        this.#shareWait?.resolve()
        this.#shareWait = null
        return
      }
      if (msg.type === 'error' || msg.type === 'exit' || msg.type === 'stream-error') {
        const why = msg.error || `the helper exited with ${msg.code}`
        this.#shareWait?.reject(new Error(why))
        this.#shareWait = null
        if (msg.type !== 'stream-error') {
          this.#dropPlayers('stopped sharing')
          this.sharingScreen = false
        }
        voice.helperStopped(why)
        return
      }
      if (!this.controllers) return
    }
    switch (msg.type) {
      case 'stream-error': // the stream couldn't start (its encoder, say)
        this.notice = `Your stream couldn't start (${msg.error}).`
        voice.helperStopped(msg.error)
        break
      case 'ready':
        this.#title = `${msg.width}x${msg.height} at ${msg.fps} fps`
        if (this.controllers) conn?.setLive(true, this.#title)
        this.live = true
        this.notice = 'You are live.'
        break
      case 'notice': // something the host should know (no controller driver, say)
        if (msg.error === 'no-pad-driver') {
          this.#dropPlayers('controller driver missing')
          this.ensurePadDriver()
        } else notes.post(msg.error, { key: 'helper-notice' })
        break
      case 'answer':
        conn?.signal(msg.peer, { kind: 'answer', sdp: msg.sdp, width: msg.width, height: msg.height, fps: msg.fps })
        if (conn && !this.players.some((p) => p.id === msg.peer)) {
          this.players = [...this.players, { conn, id: msg.peer, name: conn.member(msg.peer)?.name || '?' }]
        }
        break
      case 'refused':
        conn?.signal(msg.peer, { kind: 'refused', error: msg.error })
        break
      case 'error':
        this.notice = msg.error
        this.hosting = false
        this.live = false
        break
      case 'exit':
        if (this.hosting) {
          this.#dropPlayers('stopped streaming')
          this.hosting = false
          this.live = false
          this.notice = `The stream stopped (helper exited with ${msg.code}; its log: ${msg.log}).`
        }
        break
    }
  }

  #fromPlayer(run, msg) {
    const ctx = this.#playerRuns.get(run)
    sendSession(ctx?.conn, 'player', msg)
    if (msg.type === 'summary') {
      this.lastSummary = { side: 'player', summary: msg.summary }
      if (ctx?.testId) {
        this.#post(ctx.conn, ctx.testId, 'player', msg.summary)
        this.notice = `Stream test ${ctx.testId} finished; sending the results.`
      }
      return
    }
    if (msg.type === 'exit') this.#playerRuns.delete(run)
    const p = this.playing
    if (!p || p.run !== run) return // an earlier run, already replaced
    switch (msg.type) {
      case 'offer':
        p.conn.signal(p.hostId, { kind: 'offer', sdp: msg.sdp, test_id: p.testId })
        if (!p.testId) {
          p.state = 'asking'
          this.notice = `Asking ${p.conn.member(p.hostId)?.name || 'the host'} to let you play...`
        }
        break
      case 'error':
        this.notice = msg.error
        this.playing = null
        break
      case 'exit':
        if (!p.testId && msg.code) this.notice = `The game window closed (code ${msg.code}; its log: ${msg.log}).`
        this.playing = null
        break
    }
  }

  // #post sends one side's results; a failure is said, and goes in app.log.
  async #post(conn, testId, side, summary) {
    const r = await conn.postResult(testId, side, summary)
    if (r.status === 200) {
      console.info(`stream test ${testId}: ${side} results stored`)
      if (side === 'player') this.notice = `Stream test ${testId} finished; results sent.`
      return
    }
    const why = r.json?.error || `the server answered ${r.status}`
    console.error(`stream test ${testId}: couldn't store the ${side} results: ${why}`)
    this.notice = `Stream test ${testId}: the ${side} results weren't saved (${why}).`
  }
}

export const stream = new Stream()

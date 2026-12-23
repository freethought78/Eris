// Sharing peer to peer (DESIGN.md 15.6): every share goes straight from the
// sharer's PC to each watcher, never through the call's server, which only
// introduces them (signals) and says who shares what. Cameras go the same
// way (CamSend, DESIGN.md 16.1); only voices go through the call.
//
// Peer is one watcher's connection to a sharer: their streaming helper
// (a whole screen, a window or their game, encoded on the graphics card),
// or, from the browser client, their app itself (AppShare). It receives the
// picture and sound, and sends back over its data channels what the helper
// uses: the player's controller (eris-pad), how the picture arrives
// (eris-stats, once a second, which sets the quality) and pings (eris-ping,
// for the round trip). There's no other way round: when it can't connect,
// or drops, it says so.
import { measure, parsePong, pingBytes } from './playstats.js'
import { LineTest } from './upfront.js'

// addresses: until a connection has the addresses worth offering. The other
// side can't start before it hears them, so it doesn't wait for every last
// one: the browser calls it complete only once each network card has had its
// answer or given up, which took seconds with a VPN's in the way (DESIGN.md
// 16.50). The address the outside sees is the one that matters: a moment
// after it (a second card's may be close behind), or 1.5 s without one.
function addresses(pc) {
  return new Promise((res) => {
    if (pc.iceGatheringState === 'complete') return res()
    let soon = 0
    const most = setTimeout(() => done(), 1500)
    const done = () => (clearTimeout(soon), clearTimeout(most), res())
    pc.addEventListener('icegatheringstatechange', () => pc.iceGatheringState === 'complete' && done())
    pc.addEventListener('icecandidate', (e) => {
      if (e.candidate?.type === 'srflx') soon ||= setTimeout(done, 200)
    })
  })
}
import { SvelteMap } from 'svelte/reactivity'

const HAND = 2000 // ms kept in hand of a share another member passes on to us
const OPEN = { ordered: false, maxRetransmits: 0 } // a newer packet replaces a lost one
const mine = new WeakMap() // MediaStreamTrack -> its RTCPeerConnection (for Media info)

// statsFor: a peer-to-peer track's figures (mediainfo.js).
export function statsFor(track) {
  const pc = mine.get(track)
  return pc ? pc.getStats(track) : null
}

export class Peer {
  state = $state('') // '', 'connecting', 'on', 'failed'
  track = $state(null) // the picture, while on
  stats = $state(null) // how it arrives (as the game bar shows it)
  route = $state('') // how it connects, for the bar and the diagnostics
  error = $state('')
  note = $state('') // what it waits for, when that isn't the sharer's PC itself
  // Who gives us the share: the sharer (0), or a member passing it on
  // (DESIGN.md 16.27; voice.svelte.js sets it before their answer).
  via = 0
  starved = false // nothing comes any more
  front = 0 // it comes in through our relaying helper (relay.svelte.js): its number there
  offer = null // what the sharer was asked with
  how = { s: 0, bad: 0, fps: 0, lost: 0 } // how it came, for the sharer: seconds, those with trouble, frames a second and % lost on average

  #pc = null
  #deadline = 0
  #gone = null
  #dry = 0 // seconds in a row that nothing came, or too little of it
  #t0 = 0 // when this connection was first tried
  #dc = {}
  #audio = null
  #video = null
  #timer = 0
  #last = null
  #pong = null
  #onState = null
  #onBad = null
  #reports = false
  #volume = 1
  #play = null // (track) => {setVolume, setEven, stop}: the app's own audio engine plays the sound
  #out = null

  // start offers a connection; signal(sdp) delivers the offer (through the
  // server to the sharer's app, or straight to our own helper). onState
  // hears 'on' and 'off' (dropped). reports: send eris-stats and pings (a
  // helper's picture). channels: the data channels at all (not for a
  // camera, which takes nothing back).
  // play: the app's audio engine for the sound (volume above 100%,
  // evening out, a limiter: voice.svelte.js), instead of a plain audio
  // element, which can't go above 100%. The sound still comes straight
  // from the sharer's PC; only how it's played here differs.
  async start(signal, { stun = [], volume = 1, reports = true, sound = true, channels = true, play = null, onState = null, onBad = null, gone = null } = {}) {
    this.stop()
    this.#onState = onState
    this.#play = play
    this.#volume = volume
    this.#reports = reports
    this.#gone = gone
    this.#onBad = onBad
    this.state = 'connecting'
    this.error = ''
    const pc = new RTCPeerConnection({ iceServers: stun.length ? [{ urls: stun }] : [] })
    this.#pc = pc
    pc.addTransceiver('video', { direction: 'recvonly' })
    if (sound) pc.addTransceiver('audio', { direction: 'recvonly' })
    if (channels) {
      for (const topic of ['eris-pad', 'eris-stats', 'eris-ping']) this.#dc[topic] = pc.createDataChannel(topic, OPEN)
      this.#dc['eris-ping'].onmessage = (e) => (this.#pong = parsePong(e.data) || this.#pong)
    }
    if (reports) {
      // The helper's one line test, before the picture (upfront.js).
      const dc = pc.createDataChannel('eris-probe', OPEN)
      dc.binaryType = 'arraybuffer'
      const test = new LineTest((b) => dc.readyState === 'open' && dc.send(b))
      dc.onmessage = (e) => test.take(e.data)
    }
    pc.ontrack = (e) => {
      // No smoothing wait beyond what arrival needs: it's live. Passed on by
      // another member it's only watched: a little is kept in hand, so that
      // their line's bad moments, or changing to someone else, aren't seen.
      if ('jitterBufferTarget' in e.receiver) e.receiver.jitterBufferTarget = this.via ? HAND : 0
      if (e.track.kind === 'video') {
        this.#video = e.track
        mine.set(e.track, pc)
      } else if (e.track.kind === 'audio') {
        this.#out = this.#play?.(e.track) || null
        if (!this.#out) {
          this.#audio = new Audio()
          this.#audio.srcObject = new MediaStream([e.track])
          this.#audio.volume = Math.min(1, this.#volume)
          this.#audio.play().catch(() => {})
        }
      }
    }
    pc.onconnectionstatechange = () => {
      const st = pc.connectionState
      if (pc !== this.#pc) return
      if (st === 'connected') this.#connected()
      else if (st === 'failed' || st === 'closed') this.#fail(st === 'failed' ? "the two PCs couldn't reach each other" : 'closed')
      else if (st === 'disconnected') setTimeout(() => pc === this.#pc && pc.connectionState === 'disconnected' && this.#fail('the connection dropped'), 3000)
    }
    this.#t0 = performance.now()
    this.extend()
    await pc.setLocalDescription(await pc.createOffer())
    await addresses(pc)
    if (pc !== this.#pc) return
    signal(pc.localDescription.sdp)
  }

  // extend: 15 more seconds to get connected (at the start, and each time we
  // hear whom to get it from, or that we have to wait).
  extend() {
    const pc = this.#pc
    clearTimeout(this.#deadline)
    this.#deadline = setTimeout(() => pc === this.#pc && this.state === 'connecting' && pc.connectionState !== 'connected' && this.#fail("the two PCs couldn't reach each other in 15 seconds"), 15000)
  }

  async answer(sdp, error) {
    const pc = this.#pc
    if (!pc) return
    if (error || !sdp) return this.#fail(error || 'refused')
    try {
      await pc.setRemoteDescription({ type: 'answer', sdp })
    } catch (err) {
      this.#fail(String(err?.message || err))
    }
  }

  async #connected() {
    const pc = this.#pc
    // The first watcher waits for the line test and the settings (~2 s);
    // someone fed by another member until it's clear their upload takes it
    // (about 4 s each, one after the other: relay.go), or they say it's full.
    let frames = 0
    for (let i = 0; i < (this.via ? 400 : 100) && pc === this.#pc; i++) {
      const rep = await pc.getStats()
      rep.forEach((x) => x.type === 'inbound-rtp' && x.kind === 'video' && (frames = x.framesDecoded || 0))
      if (frames > 0) break
      await new Promise((r) => setTimeout(r, 100))
    }
    if (pc !== this.#pc) return
    if (!this.#video || (this.via && !frames)) return this.#fail('no picture came')
    this.route = await routeOf(pc)
    this.track = this.#video
    this.state = 'on'
    console.info(`peer to peer: on (${this.route}) after ${((performance.now() - this.#t0) / 1000).toFixed(1)} s`)
    this.#timer = setInterval(() => this.#report(), 1000)
    this.#onState?.('on')
  }

  #fail(why) {
    const was = this.state
    console.info(`peer to peer: ${was === 'on' ? 'dropped' : 'no connection'} (${why}) after ${((performance.now() - this.#t0) / 1000).toFixed(1)} s`)
    const cb = this.#onState
    this.#close()
    this.state = 'failed'
    this.error = why
    cb?.(was === 'on' ? 'off' : 'failed', why)
  }

  // stopped: what carried it is gone.
  stopped(why) {
    if (this.#pc) this.#fail(why)
  }

  // send: bytes on one of the data channels; false when it isn't open.
  send(topic, bytes) {
    const dc = this.#dc[topic]
    if (this.state !== 'on' || dc?.readyState !== 'open') return false
    try {
      dc.send(bytes)
      return true
    } catch {
      return false
    }
  }

  get hasSound() {
    return !!(this.#audio || this.#out)
  }

  setVolume(v) {
    this.#volume = v
    this.#out?.setVolume(v)
    if (this.#audio) this.#audio.volume = Math.min(1, v)
  }

  setEven(on) {
    this.#out?.setEven(on)
  }

  // playing: a player's app also pings (the round trip shown in the bar).
  playing = false

  async #report() {
    const pc = this.#pc
    if (!pc || this.state !== 'on') return
    if (this.playing && this.#reports) this.send('eris-ping', pingBytes())
    const pong = this.playing && this.#pong && performance.now() - this.#pong.at < 5000 ? this.#pong : null
    const m = measure(await pc.getStats(), this.#last, pong, this.playing)
    this.#last = m.last
    if (!m.out) return
    this.#tally(m.out)
    if (this.via) this.#watchFeed(m.out)
    if (this.#reports) this.send('eris-stats', new TextEncoder().encode(JSON.stringify(m.out)))
    this.stats = { ...m.view, route: this.route }
  }

  #best = 0
  #tally(m) {
    const h = this.how
    this.#best = Math.max(this.#best, m.fps || 0)
    h.fps = (h.fps * h.s + (m.fps || 0)) / (h.s + 1)
    h.lost = (h.lost * h.s + (m.lost || 0)) / (h.s + 1)
    h.s++
    if (m.lost > 2 || m.fps < 0.7 * this.#best) h.bad++
  }

  // #watchFeed: a member passing the share on to us whose line has gone bad is
  // left for another at once: nothing for 2 s, or a tenth of it lost for 5.
  #watchFeed(m) {
    this.#dry = m.kbps < 20 ? this.#dry + 2.5 : m.lost > 10 ? this.#dry + 1 : 0
    if (this.#dry < 5 || this.starved) return
    this.starved = true
    this.#onBad?.()
  }

  #close() {
    clearTimeout(this.#deadline)
    this.#gone?.()
    this.#gone = this.#onBad = null
    this.#dry = 0
    clearInterval(this.#timer)
    this.#timer = 0
    this.#pc?.close()
    this.#pc = null
    this.#dc = {}
    if (this.#audio) {
      this.#audio.pause()
      this.#audio.srcObject = null
      this.#audio = null
    }
    this.#out?.stop()
    this.#out = null
    this.#video = null
    this.#last = null
    this.#pong = null
    this.#onState = null
    this.track = null
    this.stats = null
  }

  stop() {
    this.#close()
    this.state = ''
    this.route = ''
    this.playing = false
  }
}

// AppShare: the browser client's own share (it has no helper), sent by the
// app itself straight to each watcher (Chromium encodes it, once per
// watcher). The desktop app always shares through its helper.
export class AppShare {
  #stream
  #peers = new Map() // member id -> RTCPeerConnection

  constructor(stream) {
    this.#stream = stream
    for (const t of stream.getVideoTracks()) t.contentHint = 'detail'
  }

  get track() {
    return this.#stream.getVideoTracks()[0] || null
  }

  // offer answers a watcher's offer; resolves the answer's SDP.
  async offer(from, sdp, stun) {
    this.end(from)
    const pc = new RTCPeerConnection({ iceServers: stun ? [{ urls: [stun] }] : [] })
    this.#peers.set(from, pc)
    await pc.setRemoteDescription({ type: 'offer', sdp })
    for (const t of this.#stream.getTracks()) {
      const tr = pc.getTransceivers().find((x) => x.receiver.track.kind === t.kind && !x.sender.track)
      if (tr) {
        tr.direction = 'sendonly'
        await tr.sender.replaceTrack(t)
        if (t.kind === 'video') {
          const p = tr.sender.getParameters()
          p.encodings = [{ ...(p.encodings?.[0] || {}), maxBitrate: 6_000_000, maxFramerate: 30 }]
          await tr.sender.setParameters(p).catch(() => {})
        }
      }
    }
    await pc.setLocalDescription(await pc.createAnswer())
    await addresses(pc)
    pc.onconnectionstatechange = () => ['failed', 'closed'].includes(pc.connectionState) && this.end(from)
    return pc.localDescription.sdp
  }

  end(from) {
    this.#peers.get(from)?.close()
    this.#peers.delete(from)
  }

  stop() {
    for (const id of [...this.#peers.keys()]) this.end(id)
    for (const t of this.#stream.getTracks()) t.stop()
  }
}

// CamSend: our camera, sent by the app itself straight to each person in
// the call (DESIGN.md 16.1): one connection and one encode per viewer, the
// picture set by how many there are, and set again whenever one comes or
// goes. Between those moments the connection's own congestion control may
// lower it if the line can't carry it (watch-only pictures may adapt, 16.2).
export const CAM_PLAN = [
  // [up to this many viewers, picture height, most kbps per viewer]
  [2, 720, 1500],
  [4, 540, 900],
  [8, 360, 500],
  [Infinity, 270, 300],
]
export function camPlan(viewers) {
  const [, h, kbps] = CAM_PLAN.find(([n]) => viewers <= n)
  return { h, kbps }
}

export class CamSend {
  #stream
  #peers = new Map() // member id -> RTCPeerConnection

  constructor(stream) {
    this.#stream = stream
  }

  get track() {
    return this.#stream.getVideoTracks()[0] || null
  }

  get viewers() {
    return this.#peers.size
  }

  get ids() {
    return [...this.#peers.keys()]
  }

  // offer answers a viewer's offer; resolves the answer's SDP.
  async offer(from, sdp, stun) {
    this.end(from, true)
    const pc = new RTCPeerConnection({ iceServers: stun ? [{ urls: [stun] }] : [] })
    this.#peers.set(from, pc)
    await pc.setRemoteDescription({ type: 'offer', sdp })
    const tr = pc.getTransceivers().find((x) => x.receiver.track.kind === 'video')
    if (!tr) throw new Error('no picture asked for')
    tr.direction = 'sendonly'
    await tr.sender.replaceTrack(this.track)
    await pc.setLocalDescription(await pc.createAnswer())
    await addresses(pc)
    pc.onconnectionstatechange = () => ['failed', 'closed'].includes(pc.connectionState) && this.#peers.get(from) === pc && this.end(from)
    this.#plan()
    return pc.localDescription.sdp
  }

  // replace: another camera (Settings), on every connection.
  async replace(stream) {
    const old = this.#stream
    this.#stream = stream
    for (const pc of this.#peers.values()) {
      const tr = pc.getTransceivers().find((x) => x.sender.track?.kind === 'video' || x.receiver.track.kind === 'video')
      await tr?.sender.replaceTrack(this.track).catch(() => {})
    }
    for (const t of old.getTracks()) t.stop()
    this.#plan()
  }

  end(from, quiet = false) {
    const pc = this.#peers.get(from)
    if (!pc) return
    this.#peers.delete(from)
    pc.close()
    if (!quiet) this.#plan()
  }

  // #plan sets every connection's picture for the number of viewers now.
  #plan() {
    const { h, kbps } = camPlan(this.#peers.size)
    const src = this.track?.getSettings?.().height || 720
    const scale = Math.max(1, src / h)
    for (const pc of this.#peers.values()) {
      for (const sender of pc.getSenders()) {
        if (sender.track?.kind !== 'video') continue
        const p = sender.getParameters()
        p.encodings = [{ ...(p.encodings?.[0] || {}), maxBitrate: kbps * 1000, maxFramerate: 30, scaleResolutionDownBy: scale }]
        sender.setParameters(p).catch(() => {})
      }
    }
    if (this.#peers.size) console.info(`camera: ${this.#peers.size} viewer${this.#peers.size === 1 ? '' : 's'}, ${h}p, up to ${kbps} kbps each`)
  }

  stop() {
    for (const id of [...this.#peers.keys()]) this.end(id, true)
    for (const t of this.#stream.getTracks()) t.stop()
  }
}

// routeOf: the addresses a connection uses ("host": straight there on the
// network; "srflx"/"prflx": through a router's opening).
async function routeOf(pc) {
  try {
    const rep = await pc.getStats()
    let pair = null
    rep.forEach((x) => x.type === 'candidate-pair' && x.nominated && x.state === 'succeeded' && (pair = x))
    if (!pair) return '?'
    const l = rep.get(pair.localCandidateId)
    const r = rep.get(pair.remoteCandidateId)
    return `${l?.candidateType} <-> ${r?.candidateType}, ${Math.round((pair.currentRoundTripTime || 0) * 1000)} ms round trip`
  } catch {
    return '?'
  }
}

// The share we watch (and play on), and our own share's preview.
// watchers: the shares we watch, several at once (Dev Notes #189): the
// sharer's member id -> their Peer.
export const watchers = new SvelteMap()

// playingPeer: the share whose game we play (our controller goes on it).
export function playingPeer() {
  for (const p of watchers.values()) if (p.playing) return p
  return null
}
export const preview = new Peer()

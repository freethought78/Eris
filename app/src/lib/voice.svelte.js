import { bridge } from './bridge.js'
// Voice and cameras in a room (DESIGN.md 4.4). Voices go straight between the
// members' PCs (directvoice.svelte.js, DESIGN.md 16.25); the server only says
// who is in which call and passes on how to connect. One room's voice at a
// time, across all servers.
//
// Reading a room and being in its voice are separate: joining is deliberate
// (double-click the room, or the phone button under the rooms).
//
// Only voices go through the call. Cameras go peer to peer (DESIGN.md
// 16.1): the server says whose camera is on, and each app connects straight
// to each camera in its call (CamSend sends ours, a Peer receives each).
// Nothing is received automatically except voices and cameras. Shares
// (a screen, a window, a game) don't go through the call at all: each goes
// peer to peer, straight from the sharer's PC to those who press Watch
// (peer.svelte.js, DESIGN.md 15.6); the server only says who shares what.
import { Mic } from './mic.js' // our microphone (no LiveKit library any more: DESIGN.md 16.41)
import { PcSound } from './pcsound.js'
import { netState } from './netstate.svelte.js'
import { httpBase, wsBase } from './conn.svelte.js'
import { MicProcessor } from './noise.js'
import { stream, sendQuality, stunFor } from './stream.svelte.js'
import { relay } from './relay.svelte.js'
import { Feeds } from './feeds.js'
import { play } from './sounds.js'
import { watchers, playingPeer, preview, Peer, AppShare, CamSend } from './peer.svelte.js'
import { SvelteMap } from 'svelte/reactivity'
import { untrack } from 'svelte'
import { viewerSpecs } from './upfront.js'
import { diag } from './diag.svelte.js'
import { DirectVoice } from './directvoice.svelte.js'

// A member's streaming helper in a call (Go Live, and whole-screen shares)
// is its own participant, "<id>~live" (server/voice.go): the picture,
// encoded on the graphics card. It's shown as that member's share, never as
// a person; the sound comes from the member's own app, as before.
// Voice bitrates (Opus): speech, and music while PC sound is mixed in.
const SPEECH_BPS = 24_000
const MUSIC_BPS = 48_000

const store = {
  get(key, fallback) {
    try {
      const v = localStorage.getItem('eris-voice:' + key)
      return v === null ? fallback : JSON.parse(v)
    } catch {
      return fallback
    }
  },
  set(key, value) {
    try {
      localStorage.setItem('eris-voice:' + key, JSON.stringify(value))
    } catch {}
  },
}

// Direct connections that fail or drop are tried again while they're still
// wanted, sooner at first, then every 30 s, for about 10 minutes (DESIGN.md
// 16.3 B); a network change tries again at once.
const RETRY_S = [2, 5, 10, 20, 30]
const RETRY_MAX = 24
const retryDelay = (tries) => (RETRY_S[tries] ?? 30) * 1000

const rounded = (h) => ({ s: h.s, bad: h.bad, fps: Math.round(h.fps), lost: Math.round(h.lost * 10) / 10 })

class Voice {
  conn = $state(null) // the server we're in voice on
  roomId = $state(0)
  showShare = $state('') // a share to bring to the front of the call's videos (Chat.svelte), asked from elsewhere
  state = $state('') // '', connecting, connected, reconnecting
  muted = $state(store.get('muted', false))
  deafened = $state(false)
  camera = $state(false)
  people = $state([]) // {id, name, speaking, muted, camera, local}
  // Cameras (DESIGN.md 16.1): ours going out, and each one coming to us.
  #cam = null // CamSend
  #camTrack = $state(null) // our camera's picture, for our own tile
  cams = new SvelteMap() // member id -> Peer: cameras coming to us, straight from their PCs
  // Private mode (DESIGN.md 16.10): no direct connections from this PC at
  // all (no camera, share, Watch or play), so nobody learns its address.
  // Chat and voice go only to the server, as always.
  privateMode = $state(store.get('private', false))
  game = $state(false) // our share is our game, for spectators (Play Together)
  #kind = $state('') // what we share: 'screen', 'window', 'game' (our helper) or 'app' (the browser client's own)
  #appShare = $state(null) // the browser client's own share (AppShare)
  error = $state('')
  // PC sound (Dev Notes #220): what this PC plays, mixed into our voice, in
  // rooms that allow it (pcsound.js).
  pcSound = $state(false)
  #pcs = null
  hearing = $state(0) // others' audio tracks being played
  volumes = $state(store.get('volumes', {})) // member id -> 0..1
  // audioinput, audiooutput, videoinput -> device id. The speakers are kept on
  // their own: a choice saved before 0.20.3 had done nothing since 0.18.0, and
  // bringing it back to life could move someone's sound without their asking.
  devices = $state({ ...store.get('devices', {}), audiooutput: store.get('speakers', undefined) })
  // Noise reduction on our microphone: 'off', 'standard' (the browser
  // engine's own, the lightest) or 'strong' (RNNoise, noise.js).
  noise = $state(store.get('noise', 'strong'))
  // Even out voices (Dev Notes #89): quiet and loud people come out about
  // as loud, before each person's own volume (up to 300%).
  evenOut = $state(store.get('evenOut', true))
  // Each stream's sound (a share's or a game's), by its member (Dev Notes
  // #119): its own volume, up to 300%, and evening-out, off unless asked
  // (it flattens a game's or music's loud and quiet moments).
  streamVolumes = $state(store.get('streamVolumes', {}))
  streamEven = $state(store.get('streamEven', {}))
  #pcSoundFrom = new Set() // identities sending PC sound now: their voice isn't levelled (Dev Notes #239)
  // Direct voice (directvoice.svelte.js, DESIGN.md 16.25): every voice comes
  // straight from each PC.
  #dv = new DirectVoice({
    signal: (to, data) => this.conn?.signal(to, data),
    onChange: (id) => (this.#replanVoice(id), this.#pcs && this.#dv.on(id) && this.#tellPcSound(id)),
    onTrack: (id, track) => this.#directTrack(id, track),
    accepts: (id) => this.#directWanted().includes(String(id)),
  })
  #direct = new Map() // member id -> {stop, setVolume, setEven}: voices playing straight from their PC
  #directMode = false // this call's voices go only straight between PCs: no LiveKit at all (DESIGN.md 16.25)
  #mic = null // our microphone (mic.js)

  // #micTrack: our microphone.
  #micTrack() {
    return this.#mic
  }

  // #tellMute: the others in our call see whether we're muted (direct calls
  // have no LiveKit to show it; it's said through the server).
  #tellMute() {
    const muted = this.muted || this.deafened || this.held || (this.inputMode === 'ptm' && this.pttDown)
    if (this.state === 'connected' && muted !== this.#saidMuted) {
      this.#saidMuted = muted
      this.conn?.send({ type: 'voice-mute', on: muted })
    }
  }
  #saidMuted = null
  // How your voice goes out: 'voice' (whenever you speak, above
  // `sensitivity` dB) or 'ptt' (push-to-talk: while `pttKey` is held).
  inputMode = $state(store.get('inputMode', 'voice'))
  sensitivity = $state(store.get('sensitivity', -50))
  pttKey = $state(store.get('pttKey', 'Backquote')) // a KeyboardEvent.code
  pttDown = $state(false) // the key's effect is on: talking (ptt) or muted (ptm)
  keyWatched = $state(false) // the key reader watches the key (it works outside Eris)
  keyProblem = $state('') // why it can't, for Settings
  // 'hold': the key works while held; 'toggle': each press turns it on or off.
  keyStyle = $state(store.get('keyStyle', 'hold'))
  micLevel = $state(-100) // dB, for the meter in Settings
  sending = $state(false) // the gate is open: your voice is going out

  // Who's speaking, measured here from each voice's own sound (see #meter).
  #meterCtx = null
  #meters = new Map() // track sid -> {id, an, buf, src, last}
  #meterTimer = 0
  #talking = new Set() // identities lit now
  #gameWanted = false // we're live for Play Together in this call
  #gameDeclined = false // ...but its share was stopped by hand
  ownPreview = $state(false) // we receive our own helper's picture, to see it
  #ctx = null // the call's audio engine: volumes above 100%, with a limiter

  // shares: who shares what in our call (the server says; the pictures go
  // peer to peer): {id, name, local, game, helper, kind}.
  get shares() {
    const c = this.conn
    if (!c || !this.roomId || !this.state) return []
    return Object.values(c.shares || {})
      .filter((s) => s.room_id === this.roomId && c.voice[s.member_id] === this.roomId)
      .map((s) => ({ id: String(s.member_id), name: c.member(s.member_id)?.name || '?', local: s.member_id === c.you?.id, game: s.kind === 'game', helper: s.kind !== 'app', kind: s.kind }))
  }

  // Whose shares we receive (peer to peer): several at once (Dev Notes #189).
  isWatching(id) {
    return watchers.has(String(id))
  }

  // stages: the shares we watch whose pictures have arrived.
  get stages() {
    const out = []
    for (const [id, p] of watchers) {
      const s = p.track && this.shares.find((x) => x.id === id)
      if (s) out.push({ id, name: s.name, track: p.track, game: s.game, helper: s.helper })
    }
    return out
  }

  stageOf(id) {
    return this.stages.find((s) => s.id === String(id)) || null
  }

  get sharing() {
    return !!this.#kind
  }

  // myShare: our own share, for its preview (a helper's: on request).
  get myShare() {
    if (!this.#kind) return null
    return { track: this.#appShare ? this.#appShare.track : preview.track, helper: !this.#appShare }
  }

  get playStats() {
    return playingPeer()?.stats || null
  }

  constructor() {
    // Receive every camera in our call, straight from its PC, and stop
    // sending ours to those who left the call.
    $effect.root(() => {
      $effect(() => {
        const want = this.#camsWanted()
        untrack(() => this.#syncCams(want))
      })
      $effect(() => {
        const ids = this.#directWanted()
        const me = this.conn?.you?.id
        for (const id in this.conn?.voiceMuted || {}) this.conn.voiceMuted[id] // (shown in direct calls)
        for (const id in this.conn?.voiceQuiet || {}) this.conn.voiceQuiet[id]
        untrack(() => {
          for (const [id, play] of this.#direct) play.setVolume(this.#loud(id))
          if (me) this.#dv.want(me, ids, this.conn ? stunFor(this.conn) : '')
          this.#directOut()
          if (this.#directMode) this.#refresh()
        })
      })
      // A permission taken away during the call ends what it was for.
      $effect(() => {
        const cam = this.mayNot('video')
        const share = this.mayNot('share')
        untrack(() => {
          const over = []
          if (cam && this.camera) (this.#camOff(), over.push('your camera is off'))
          if (share && this.sharing) {
            if (stream.hosting) stream.stopLive()
            this.stopGame()
            over.push('your share has ended')
          }
          if (over.length) this.error = `${this.#cap(over.join(' and '))}: your roles here don't allow it any more.`
        })
      })
    })
    // Push-to-talk: the key reader (anywhere) and this window's own keys.
    bridge.onPtt?.((down) => this.setPtt(down))
    // (The server first: it passes on what the others need to hear.)
    bridge.onNetChange?.(async () => {
      await this.conn?.check()
      this.netChanged()
    })
    // The key reader's own words (which key codes it watches, or why it
    // can't), for the diagnostics, and for Settings: a key it can't watch
    // works only while Eris has focus, and Settings says so.
    bridge.onPttNote?.((t) => {
      console.info(`push-to-talk: ${t}`)
      if (/^watching /.test(t)) {
        this.keyWatched = true
        this.keyProblem = ''
      } else if (/keeps stopping/.test(t)) {
        // Started again several times and it won't stay up (main.js).
        this.keyWatched = false
        this.keyProblem = 'This key works only while Eris has focus now: the part that watches it keeps stopping. Restart Eris to try again'
        this.error = `${this.keyProblem}.`
      } else if (/unknown key|can't watch|missing|stopped|no X11|can't be watched|has no key/.test(t)) {
        this.keyWatched = false
        // The first reason wins (an unknown key is followed by "stopped").
        if (!this.keyProblem) {
          this.keyProblem = /unknown key/.test(t)
            ? "Eris can't watch this key outside its window yet: pick another"
            : `This key works only while Eris has focus (${t})`
        }
      }
    })
    // This window's own keys, while the reader isn't watching the key (when
    // it is, it sees these presses too: a toggle would switch twice).
    const key = (down) => (e) => {
      if (this.#keyed() && e.code === this.pttKey && !e.repeat && !this.keyWatched) this.setPtt(down)
    }
    this.hearKeys = (w) => { // (Settings' own window too: App.svelte)
      w.addEventListener('keydown', key(true))
      w.addEventListener('keyup', key(false))
      w.addEventListener('blur', () => this.#keyed() && this.keyStyle === 'hold' && !this.keyWatched && this.setPtt(false))
    }
    this.hearKeys(window)
    if (this.#keyed()) bridge.pushToTalk?.(this.pttKey)
  }

  // mayNot: why we can't do something in the call we're in: 'speak', 'video'
  // or 'share' ('' when we can, or are in none).
  mayNot(key) {
    const c = this.conn
    if (!c || !this.roomId || !this.state || c.canIn(key, c.room(this.roomId))) return ''
    return { speak: "you can't speak in this room, only listen", video: "you can't use your camera in this room", share: "you can't share your screen in this room" }[key] + ": your roles here don't allow it."
  }

  // micOpen: whether our microphone goes into the call now (tests).
  micOpen() {
    return !!this.#mic && !this.#mic.isMuted
  }

  // #inCall: we're in a call (connected).
  #inCall() {
    return this.#directMode && this.state === 'connected'
  }

  isIn(conn, roomId) {
    return this.conn === conn && this.roomId === roomId && !!this.state
  }

  async join(conn, roomId) {
    if (this.#lost?.conn !== conn || this.#lost?.roomId !== roomId) this.#lost = null
    await this.stopMicTest() // the call has the microphone now
    if (this.isIn(conn, roomId)) return
    if (!conn.canIn('connect', conn.room(roomId))) return void (this.error = "You can't join calls in this room: your roles here don't allow it.")
    if (this.state) await this.leave()
    this.error = ''
    this.conn = conn
    this.roomId = roomId
    this.state = 'connecting'
    // Calls go straight between the PCs in them (DESIGN.md 16.25, 16.34), so
    // private mode (no direct connections) means no voice.
    if (this.privateMode) {
      this.#reset()
      return this.#privateNote('voice in this server (its calls go straight between PCs)')
    }
    this.#ctx = new AudioContext()
    this.#useSpeakers()
    return this.#joinDirect(conn, roomId)
  }

  #cap = (s) => s[0].toUpperCase() + s.slice(1)
  #lost = null // a call that dropped by itself: {conn, roomId, at}

  // #joinDirect: a call whose voices go only straight between the PCs in it
  // (DESIGN.md 16.25): our own microphone (the same processing as with
  // LiveKit: noise reduction, the gate, PC sound), the server told we're in
  // the call, and a direct link to each person in it (#dv, kept in step by
  // the effect in the constructor). No LiveKit, and nothing through any server.
  async #joinDirect(conn, roomId) {
    this.#directMode = true
    try {
      this.#mic = await Mic.open({ ...this.#capture(), deviceId: this.devices.audioinput || undefined })
    } catch (err) {
      this.error = `Your microphone couldn't be used (${err.message || err}); you can still listen.`
    }
    if (this.conn !== conn || this.roomId !== roomId || this.state !== 'connecting') return this.#mic?.stop() // left meanwhile
    this.#applyDeafen() // deafened before joining: nothing is heard, as the button says
    this.state = 'connected'
    conn.send({ type: 'voice', room_id: roomId })
    if (this.camera) conn.send({ type: 'camera', on: true, room_id: roomId })
    console.info(`voice: joined room ${roomId} on ${conn.entry.address} (direct: straight between PCs, no LiveKit)`)
    this.#saidMuted = null
    await this.#applyMic()
    this.#refresh()
  }

  async leave() {
    this.#lost = null
    const conn = this.conn
    this.#reset()
    conn?.send({ type: 'voice', room_id: 0 })
  }

  // After the server connection comes back (its restart, say): say again
  // which voice we're in.
  rejoined(conn) {
    const lost = this.#lost
    if (lost && lost.conn === conn && !this.state && Date.now() - lost.at < 10 * 60 * 1000) {
      this.#lost = null
      console.info(`voice: the server is back: rejoining room ${lost.roomId}`)
      return this.join(conn, lost.roomId)
    }
    if (this.conn !== conn || !this.state) return
    conn.send({ type: 'voice', room_id: this.roomId })
    this.#saidMuted = null
    this.#tellMute()
    if (this.camera) conn.send({ type: 'camera', on: true, room_id: this.roomId })
  }

  async toggleMute() {
    this.muted = !this.muted
    store.set('muted', this.muted)
    if (this.deafened && !this.muted) this.deafened = false
    await this.#applyMic()
    this.#applyDeafen()
  }

  // The mic queue (a room whose call takes turns, Dev Notes #60): while it
  // isn't your turn, your microphone stays closed, whatever your mute says.
  // App.svelte sets it. It's applied only once the call is connected, the
  // way the mute button is, and never while joining (so it can't get in the
  // way of a call connecting).
  held = $state(false)
  async setHeld(on) {
    if (this.held === on) return
    this.held = on
    if (on) this.sending = false // the light goes off at once, not at the next level check
    if (this.state === 'connected') await this.#applyMic()
    this.#directOut() // (direct calls: no server to take the microphone away)
    this.#tellMute()
  }

  async toggleDeafen() {
    this.deafened = !this.deafened
    this.#applyDeafen()
    await this.#applyMic()
  }

  async setPrivate(on) {
    this.privateMode = on
    store.set('private', on)
    console.info(`private mode: ${on ? 'on' : 'off'}`)
    if (!on) return
    if (this.camera) this.#camOff()
    if (this.#kind) await this.#stopGame()
    this.unwatchAll() // and the cameras coming to us stop (#camsWanted)
  }

  #privateNote(what) {
    this.error = `Private mode is on: no ${what}, so nobody learns your address. It's in Settings, Voice & video.`
  }

  // Our camera goes straight to each person in the call (DESIGN.md 16.1):
  // never through the server.
  async toggleCamera() {
    // Pressed while the call is still connecting: it comes on as soon as the
    // call has (it used to do nothing, silently).
    for (let t = 0; this.state === 'connecting' && !this.#inCall() && t < 150; t++) await new Promise((r) => setTimeout(r, 100))
    if (!this.#inCall()) return
    if (this.camera) return this.#camOff()
    if (this.privateMode) return this.#privateNote('camera')
    if (this.mayNot('video')) return void (this.error = this.#cap(this.mayNot('video')))
    try {
      const media = await this.#openCamera()
      if (!this.#inCall()) return media.getTracks().forEach((t) => t.stop())
      this.#cam?.stop()
      this.#cam = new CamSend(media)
      this.#camTrack = this.#cam.track
      this.camera = true
      this.conn?.send({ type: 'camera', on: true, room_id: this.roomId })
      const st = this.#camTrack?.getSettings?.() || {}
      console.info(`camera: on (${st.width}x${st.height} at ${Math.round(st.frameRate || 0)} fps, peer to peer)`)
    } catch (err) {
      console.error(`camera: couldn't be used: ${err.message || err}`)
      this.error = `Your camera couldn't be used (${err.message || err}).`
    }
    this.#refresh()
  }

  #openCamera() {
    const id = this.devices.videoinput
    return navigator.mediaDevices.getUserMedia({
      audio: false,
      video: { width: { ideal: 1280 }, height: { ideal: 720 }, frameRate: { ideal: 30 }, ...(id && id !== 'default' ? { deviceId: { ideal: id } } : {}) },
    })
  }

  #camOff(tell = true) {
    if (tell && this.camera) this.conn?.send({ type: 'camera', on: false, room_id: this.roomId })
    this.#cam?.stop()
    this.#cam = null
    this.#camTrack = null
    if (this.camera) console.info('camera: off')
    this.camera = false
    this.#refresh()
  }

  // A viewer's offer for our camera (stream.svelte.js passes it on).
  async camOffer(from, sdp) {
    const conn = this.conn
    if (!this.#cam || this.privateMode || conn?.voice[from] !== this.roomId) return conn?.signal(from, { kind: 'cam-answer', error: "doesn't have a camera on in your call" })
    try {
      conn.signal(from, { kind: 'cam-answer', sdp: await this.#cam.offer(from, sdp, stunFor(conn)) })
    } catch (err) {
      conn.signal(from, { kind: 'cam-answer', error: String(err?.message || err) })
    }
  }

  camAnswer(from, sdp, error) {
    this.cams.get(String(from))?.answer(sdp, error)
  }

  camEnded(from) {
    this.#cam?.end(from)
  }

  // #vpnHint: when our VPN carries Eris's traffic, it's the likely reason a
  // direct connection fails (DESIGN.md 16.19).
  #vpnHint() {
    return netState.verdict === 'through' ? ` Your VPN (${netState.vpn?.name || 'VPN'}) carries Eris's traffic: Settings, Network shows how to leave Eris outside it.` : ''
  }

  // camNote: why someone's camera isn't showing for us, if it should be.
  camNote(id) {
    const p = this.cams.get(String(id))
    return p?.state === 'failed' ? `Their camera can't reach you directly (${p.error})${p.retrying ? '; trying again' : ''}.${this.#vpnHint()}` : ''
  }

  // #camsWanted: whose cameras we should be receiving now.
  #camsWanted() {
    const conn = this.conn
    const want = []
    if (!conn || this.state !== 'connected' || !this.roomId || this.privateMode) return want
    for (const [id, room] of Object.entries(conn.cameras)) {
      if (room === this.roomId && Number(id) !== conn.you?.id && conn.voice[id] === this.roomId) want.push(id)
    }
    // (Read so we hear about people leaving the call: see #syncCams.)
    for (const id in conn.voice) conn.voice[id]
    return want
  }

  #syncCams(want) {
    const conn = this.conn
    for (const [id, p] of [...this.cams]) {
      if (want.includes(id)) continue
      this.cams.delete(id)
      p.stop()
      conn?.signal(Number(id), { kind: 'cam-end' })
    }
    for (const id of want) if (!this.cams.has(id)) this.#receiveCam(id)
    // Ours: only to those still in our call.
    if (this.#cam && conn) for (const id of this.#cam.ids) if (conn.voice[id] !== this.roomId) this.#cam.end(id)
  }

  // #receiveCam connects straight to someone's camera; when that fails or
  // drops, it tries again while their camera is on (retryDelay), and their
  // tile says why meanwhile.
  #receiveCam(id, tries = 0) {
    const conn = this.conn
    const peer = new Peer()
    this.cams.set(id, peer)
    const name = () => conn.member(Number(id))?.name || 'Someone'
    peer.start((sdp) => conn.signal(Number(id), { kind: 'cam-offer', sdp }), {
      stun: [stunFor(conn)].filter(Boolean),
      reports: false,
      sound: false,
      channels: false,
      onState: (st, why) => {
        if (st === 'on') {
          tries = -1 // a drop after this starts the waits again from the shortest
          return console.info(`camera: receiving ${name()}'s (${peer.route})`)
        }
        if (this.cams.get(id) !== peer) return
        console.info(`camera: ${name()}'s ${st === 'off' ? 'dropped' : "couldn't connect"} (${why})${tries + 1 < RETRY_MAX ? `; trying again in ${retryDelay(tries + 1) / 1000} s` : ''}`)
        if (tries + 1 >= RETRY_MAX) return
        peer.retrying = true
        setTimeout(() => {
          if (this.cams.get(id) !== peer || conn.cameras[id] !== this.roomId || this.conn !== conn) return
          this.cams.delete(id)
          this.#receiveCam(id, tries + 1)
        }, retryDelay(tries + 1))
      },
    })
  }

  // Sharing (DESIGN.md 15.6): the share button shows the picker (main/main.js
  // asks it, SharePicker.svelte answers); a whole screen or one window goes
  // to our streaming helper (graphics card), which sends it peer to peer to
  // each watcher, with this PC's sound. The browser client, which has no
  // helper, sends a share from the app itself, also peer to peer.
  async toggleShare() {
    if (!this.#inCall()) return
    if (this.#kind && this.#kind !== 'game') return this.#stopGame()
    if (this.privateMode) return this.#privateNote('sharing')
    if (this.mayNot('share')) return void (this.error = this.#cap(this.mayNot('share')))
    if (this.game) {
      await this.#stopGame()
      this.#gameDeclined = true
    }
    let media = null
    try {
      // The desktop app's picker hands the choice to the helper and cancels
      // this (the app's own capture); only the browser client gets it.
      media = await navigator.mediaDevices.getDisplayMedia({
        video: { frameRate: 30, width: 1920, height: 1080 },
        audio: { restrictOwnAudio: true, echoCancellation: false, noiseSuppression: false, autoGainControl: false },
      })
    } catch (err) {
      if (!stream.sharingScreen && !this.#kind && !/denied|cancel|abort|permission/i.test(String(err.message || err))) this.error = `Couldn't share your screen (${err.message || err}).`
      return
    }
    if (!media || !this.#inCall() || this.#kind) return media?.getTracks().forEach((t) => t.stop())
    this.#appShare = new AppShare(media)
    media.getVideoTracks()[0]?.addEventListener('ended', () => this.#kind === 'app' && this.#stopGame())
    this.#kind = 'app'
    this.conn.send({ type: 'share', on: true, kind: 'app', room_id: this.roomId })
    console.info('share (app): peer to peer')
  }

  // While we're live for Play Together and in a voice room on that server,
  // the game is our share, for spectators (peer to peer, as any share).
  // App.svelte calls this whenever that changes.
  async setGameShare(on) {
    this.#gameWanted = on
    if (!on) {
      this.#gameDeclined = false
      if (this.#kind === 'game') await this.#stopGame()
      return
    }
    if (!this.#inCall() || this.#kind || this.#gameDeclined || !stream.hosting || this.privateMode) return
    this.game = true
    await this.#p2pStart('game')
  }

  // shareScreen / shareWindow: SharePicker's choice, to the helper.
  shareScreen(displayId) {
    return this.#helperShareStart('screen', { displayId })
  }

  shareWindow(windowId, sound) {
    return this.#helperShareStart('window', { windowId, noSound: !sound })
  }

  // windowToScreen: a shared window Windows can't capture (or that stopped
  // drawing) becomes a share of the whole (main) screen, at the sharer's
  // word (helper stream.go: never by itself).
  async windowToScreen() {
    if (this.#kind !== 'window') return
    await this.#stopGame()
    await this.shareScreen(undefined)
  }

  async #helperShareStart(kind, opts) {
    const call = `${this.conn?.entry.address}#${this.roomId}`
    if (!this.#inCall() || stream.hosting || this.#kind) return
    if (this.privateMode) return this.#privateNote('sharing')
    try {
      await stream.startShare(this.conn, opts)
      if (`${this.conn?.entry.address}#${this.roomId}` !== call || !this.#inCall()) return stream.stopShare()
      await this.#p2pStart(kind)
    } catch (err) {
      this.error = `Couldn't share your ${kind === 'window' ? 'window' : 'screen'} (${err.message || err}).`
      await this.#stopGame()
    }
  }

  // #p2pStart: our helper streams with no call, straight to each watcher,
  // and the room is told we share.
  async #p2pStart(kind) {
    this.#kind = kind
    sendQuality() // the picture you've set (Dev Notes #175), before it starts
    await bridge.sendHelper('host', { type: 'p2p-start', name: kind })
    this.conn?.send({ type: 'share', on: true, kind, room_id: this.roomId })
    console.info(`share (${kind}): peer to peer`)
  }

  // stopGame ends the game share (by hand: until we go live again).
  async stopGame() {
    await this.#stopGame()
    this.#gameDeclined = true
  }

  async #stopGame() {
    const kind = this.#kind
    this.#kind = ''
    this.game = false
    preview.stop()
    this.ownPreview = false
    if (!kind) return
    this.conn?.send({ type: 'share', on: false, room_id: this.roomId })
    this.feeds.clear()
    if (this.#appShare) {
      this.#appShare.stop()
      this.#appShare = null
    } else bridge.sendHelper('host', { type: 'p2p-stop' })
    if (kind === 'screen' || kind === 'window') stream.stopShare()
    console.info(`share (${kind}): off`)
  }

  // A watcher's offer for our share (stream.svelte.js passes it on): our
  // helper answers (through stream.svelte.js), or the app itself.
  #shareWatchers = new Set() // who watches our share (told when our network changes)
  // Who gets our helper's share from whom (feeds.js, DESIGN.md 16.27).
  feeds = new Feeds({
    send: (id, data) => this.conn?.signal(id, data),
    direct: (id, { sdp, specs }) => bridge.sendHelper('host', { type: 'direct-offer', peer: id, sdp, url: stunFor(this.conn), specs: specs || null }),
    end: (id) => this.#kind && bridge.sendHelper('host', { type: 'direct-end', peer: id }),
    players: () => new Set(stream.players.map((p) => p.id)),
    here: (id) => this.conn?.voice[id] === this.roomId,
    changed: (id, on) => play(on ? 'watch' : 'unwatch'),
    log: (s) => console.info(`share: ${s}`),
    report: (r) => console.info(`share report: ${JSON.stringify(r)}`),
  })
  #unload = window.addEventListener('beforeunload', () => this.feeds.clear()) // (its report, if a group watched)
  #feedTimer = setInterval(() => this.feeds.size && this.feeds.arrange(), 1000)

  async shareOffer(from, { sdp, specs, can, able, lost }) {
    const conn = this.conn
    if (!this.#kind || conn?.voice[from] !== this.roomId) return conn?.signal(from, { kind: 'watch-answer', error: "isn't sharing in your call" })
    this.#shareWatchers.add(String(from))
    if (this.#appShare) {
      try {
        conn.signal(from, { kind: 'watch-answer', sdp: await this.#appShare.offer(from, sdp, stunFor(conn)) })
      } catch (err) {
        conn.signal(from, { kind: 'watch-answer', error: String(err?.message || err) })
      }
      return
    }
    this.feeds.ask(from, { sdp, specs, can, able, lost })
  }

  shareEnded(from, how) {
    this.#shareWatchers.delete(String(from))
    if (this.#appShare) this.#appShare.end(from)
    else this.feeds.gone(from, how)
  }

  // watch receives a share, beside any others we watch: straight from the
  // sharer's PC, or from a member who passes it on (DESIGN.md 16.27); the
  // sharer's app says which (feeds.js). If the two PCs can't reach each
  // other, it says so.
  #watchWanted = new Set() // shares we chose to watch (until Unwatch): tried again when they drop
  #next = new Map() // share id -> the connection about to take over from the one we have
  watch(id, tries = 0) {
    if (this.privateMode) return this.#privateNote('watching')
    const s = this.shares.find((x) => x.id === String(id))
    if (!this.#inCall() || !this.conn || !s || s.local || watchers.has(s.id)) return
    this.#watchWanted.add(s.id)
    this.#ask(s, { tries })
  }

  // #ask asks the sharer for their share. beside: we have it already, and
  // that goes on until the new picture is there. lost: the member who can't
  // give it to us (any more). front: it's to come in the way that lets us
  // pass it on.
  #ask(s, { tries = 0, beside = false, lost = 0, front = false } = {}) {
    const conn = this.conn
    const id = s.id
    const to = Number(id)
    const peer = new Peer()
    this.#next.get(id)?.stop()
    this.#next.delete(id)
    if (beside) this.#next.set(id, peer)
    else {
      watchers.get(id)?.stop()
      watchers.set(id, peer)
    }
    // This PC's specs go with the offer: the sharer's helper works out the
    // stream's settings from them and a line test (upfront.js).
    // With the shares we already watch, so it leaves room for them.
    let busy = 0
    for (const [o, p] of watchers) if (o !== id) busy += p.stats?.kbps || 0
    const specs = s.helper ? viewerSpecs(busy).catch(() => null) : Promise.resolve(null)
    // With only the two of us in the call there's nobody to pass it on to: it
    // comes in as directly as can be. If someone joins, the sharer's app asks.
    const able = s.helper && relay.can(id)
    const people = Object.values(conn.voice).filter((r) => r === this.roomId).length
    const through = able && (front || people > 2)
    const ask = async (sdp) => {
      // Kept: whoever we end up getting it from can answer the same offer.
      peer.offer = { kind: 'watch-offer', sdp, specs: await specs, can: through, able }
      conn.signal(to, { ...peer.offer, lost })
    }
    const now = () => (this.#next.get(id) === peer ? 'next' : watchers.get(id) === peer ? 'on' : '')
    const options = {
      stun: [stunFor(conn)].filter(Boolean),
      volume: this.streamOut(id),
      play: (t) => this.#shareSound(t, id),
      reports: s.helper,
      gone: () => peer.front && relay.drop(peer.front),
      onBad: () => {
        if (now() !== 'on' || this.#next.has(id)) return
        console.info(`watch: ${s.name}'s share stopped coming from ${conn.member(peer.via)?.name}: asking for it elsewhere`)
        this.#ask(s, { beside: true, lost: peer.via })
      },
      onState: (st, why) => {
        const role = now()
        if (!role) return
        if (st === 'on') {
          tries = -1 // a drop after this starts the waits again from the shortest
          if (role === 'next') this.#takeOver(id, peer)
          if (peer.front) relay.keep(peer.front)
          if (peer.via) console.info(`watch: ${s.name}'s share comes from ${conn.member(peer.via)?.name}, who passes it on`)
          if (s.helper) conn.signal(to, { kind: 'watch-on', from: peer.via })
          // The sharer hears once a minute how it comes from whoever passes it
          // on (straight ones say so all the time), for the share's report.
          if (peer.via && s.helper) {
            const say = setInterval(() => {
              if (now() !== 'on' || !peer.via) return clearInterval(say)
              conn.signal(to, { kind: 'watch-how', how: rounded(peer.how) })
            }, 60_000)
          }
          return
        }
        if (role === 'next') return this.#nextFailed(s, peer, why)
        const next = this.#next.get(id)
        if (next) {
          // The one we had is gone; the next is on its way already.
          this.#next.delete(id)
          watchers.set(id, next)
          return
        }
        if (peer.via) {
          // Whoever passed it on to us has gone: someone else, at once.
          console.info(`watch: ${s.name}'s share no longer comes from ${conn.member(peer.via)?.name} (${why}): asking for it elsewhere`)
          return this.#ask(s, { tries, lost: peer.via })
        }
        watchers.delete(id)
        if (st === 'off') diag.systemEvents(conn, `${s.name}'s share dropped (${why})`)
        const again = tries + 1 < RETRY_MAX
        console.info(`watch: ${s.name}'s share ${st === 'off' ? 'dropped' : "couldn't connect"} (${why})${again ? `; trying again in ${retryDelay(tries + 1) / 1000} s` : ''}`)
        // Said only if their share goes on (when it ended, that's why), and
        // only the first time, not at every try.
        if (tries <= 0) {
          setTimeout(() => {
            if (this.shares.some((x) => x.id === id)) this.error = (st === 'off' ? `The connection to ${s.name}'s PC dropped (${why})` : `Couldn't connect straight to ${s.name}'s PC (${why})`) + (again ? '; trying again.' : '.') + this.#vpnHint()
          }, 1500)
        }
        if (!again) return
        setTimeout(() => {
          if (!this.#watchWanted.has(id) || watchers.has(id) || this.conn !== conn) return
          if (this.shares.some((x) => x.id === id)) this.watch(id, tries + 1)
        }, retryDelay(tries + 1))
      },
    }
    if (through) {
      peer.start((sdp) => {
        peer.front = relay.through(conn, id, sdp, { up: ask, answer: (a, err) => peer.answer(a, err), lost: () => peer.stopped('passing it on stopped') })
      }, options)
    } else peer.start(ask, options)
    peer.playing = !beside && !!stream.playing?.lk && String(stream.playing.hostId) === id
  }

  // #takeOver: the new connection's picture is there: it's the one shown now.
  #takeOver(id, peer) {
    const old = watchers.get(id)
    this.#next.delete(id)
    peer.playing = !!stream.playing?.lk && String(stream.playing.hostId) === id
    peer.setVolume(this.streamOut(id))
    watchers.set(id, peer)
    old?.stop()
  }

  // #nextFailed: it came to nothing. What we have goes on, and the sharer's
  // app hears who couldn't; without anything we ask again.
  #nextFailed(s, peer, why) {
    this.#next.delete(s.id)
    peer.stop()
    const cur = watchers.get(s.id)
    console.info(`watch: ${s.name}'s share couldn't be had from ${this.conn?.member(peer.via)?.name || 'them'} (${why || 'no room'})`)
    if (cur?.state === 'on' && !cur.starved) return this.conn?.signal(Number(s.id), { kind: 'watch-on', from: cur.via, lost: peer.via })
    this.#ask(s, { beside: !!cur, lost: peer.via })
  }

  // #asking: the connection to a share that's being set up.
  #asking(id) {
    const p = this.#next.get(String(id)) || watchers.get(String(id))
    return p?.state === 'connecting' ? p : null
  }

  // What the sharer's app says about where we get its share (feeds.js), and
  // members who pass it on.
  feedSignal(from, data) {
    const conn = this.conn
    const s = this.shares.find((x) => x.id === String(data.of || from))
    switch (data.kind) {
      case 'watch-from': { // get it from this member
        const p = this.#asking(from)
        if (!p?.offer) return
        p.via = data.from
        p.note = `Getting ${s?.name || 'their'}'s share from ${conn.member(data.from)?.name || 'someone'}`
        p.extend()
        return conn.signal(data.from, { kind: 'relay-offer', of: from, sdp: p.offer.sdp })
      }
      case 'relay-answer': {
        const p = this.#asking(data.of)
        if (!s || p?.via !== from) return
        if (data.error || !data.sdp) return this.#relayFull(s, from)
        return this.#answer(p, data.sdp)
      }
      case 'relay-full': // no room for us there (any more)
        return s && this.#relayFull(s, from)
      case 'watch-wait': { // nobody has room now: we hear when that changes, and ask now and then ourselves
        const cur = watchers.get(String(from))
        const next = this.#next.get(String(from))
        if (next && cur?.state === 'on' && !cur.starved && !data.stopped) {
          this.#next.delete(String(from))
          return next.stop()
        }
        if (data.stopped && cur?.state === 'on') return s && this.#ask(s) // (it no longer comes: the tile says why)
        const p = this.#asking(from)
        if (!p) return
        p.note = data.test ? `Testing ${s?.name || 'their'}'s line` : data.plays ? 'Whoever plays comes first: waiting for someone who can pass the picture on' : 'Waiting for someone who can pass the picture on'
        p.extend()
        setTimeout(() => {
          if (this.#asking(from) !== p || p.via) return
          conn.signal(from, p.offer)
        }, 10_000)
        return
      }
      case 'watch-move': { // ask again: someone else is to give it to us, or we're to pass it on
        const cur = watchers.get(String(from))
        if (!s || !cur) return
        // Still waiting for our first: the same offer will do.
        const p = this.#asking(from)
        if (p && !p.via && p.offer && !data.front) return conn.signal(from, p.offer)
        return this.#ask(s, { beside: cur.state === 'on', lost: data.lost || 0, front: !!data.front })
      }
    }
  }

  // #relayFull: that member can't give it to us (any more).
  #relayFull(s, from) {
    const next = this.#next.get(s.id)
    if (next?.via === from) return this.#nextFailed(s, next)
    const cur = watchers.get(s.id)
    if (cur?.via !== from) return
    cur.starved = true
    if (!next) this.#ask(s, { beside: cur.state === 'on', lost: from })
  }

  #answer(peer, sdp, error) {
    if (peer.front && !error) relay.upAnswer(peer.front, sdp)
    else peer.answer(sdp, error)
  }

  // straight: we have their controller now: their share comes straight from
  // them, if it doesn't yet.
  straight(id) {
    const s = this.shares.find((x) => x.id === String(id))
    const cur = watchers.get(String(id))
    if (s && cur?.via && !this.#next.has(s.id)) this.#ask(s, { beside: true })
  }

  unwatch(id) {
    id = String(id)
    this.#watchWanted.delete(id)
    this.#next.get(id)?.stop()
    this.#next.delete(id)
    const peer = watchers.get(id)
    if (!peer) return
    watchers.delete(id)
    const how = peer.via ? rounded(peer.how) : undefined
    peer.stop()
    this.conn?.signal(Number(id), { kind: 'watch-end', how })
  }

  // #rewatch: connect to a share we watch again (a network changed).
  #rewatch(id) {
    const peer = watchers.get(id)
    if (!peer) return
    this.#next.get(id)?.stop()
    this.#next.delete(id)
    watchers.delete(id)
    peer.stop()
    this.conn?.signal(Number(id), { kind: 'watch-end' })
    this.watch(id)
  }

  // Network changes (DESIGN.md 16.3 B): ours (the app's main process says,
  // a VPN switched on or off, say) or theirs (they tell us). Direct
  // connections made before it are stale: each is made again at once, on
  // both sides, voices too.
  netChanged() {
    const conn = this.conn
    if (!conn || this.state !== 'connected') return
    if (this.#directMode) this.#dv.relink() // direct voices: new links at once
    console.info(`network changed: reconnecting ${this.cams.size} camera(s), ${watchers.size} share(s); telling ${new Set([...(this.#cam?.ids || []), ...this.#shareWatchers]).size} other(s)`)
    for (const [id, p] of [...this.cams]) {
      this.cams.delete(id)
      p.stop()
      conn.signal(Number(id), { kind: 'cam-end' })
      this.#receiveCam(id)
    }
    for (const id of [...watchers.keys()]) this.#rewatch(id)
    for (const id of new Set([...(this.#cam?.ids || []).map(String), ...this.#shareWatchers, ...this.#directWanted()])) conn.signal(Number(id), { kind: 'net-change' })
  }

  // theirNetChanged: someone we connect to directly changed network.
  theirNetChanged(from) {
    from = String(from)
    if (this.#directMode) this.#dv.relink(from)
    const p = this.cams.get(from)
    if (p) {
      this.cams.delete(from)
      p.stop()
      this.#receiveCam(from)
    }
    if (watchers.has(from)) this.#rewatch(from)
  }

  unwatchAll() {
    for (const id of [...watchers.keys()]) this.unwatch(id)
  }

  // peerAnswer: the sharer's answer to our watch offer.
  peerAnswer(from, sdp, error) {
    const peer = this.#next.get(String(from)) || watchers.get(String(from))
    if (peer) {
      peer.via = 0
      this.#answer(peer, sdp, error)
    } else if (String(from) === String(this.conn?.you?.id)) preview.answer(sdp, error)
  }

  // helperStopped: our helper stopped (or couldn't stream).
  async helperStopped(why) {
    if (!this.#kind || this.#appShare) return
    console.error(`helper share stopped: ${why}`)
    if (!/exited/.test(String(why))) this.error = `Your ${this.#kind === 'game' ? 'game' : 'share'} stopped (${why}).`
    const kind = this.#kind
    await this.#stopGame()
    this.#gameDeclined = kind === 'game'
  }

  // previewOwn: our own helper's picture, to see what others see (straight
  // from our helper; off by default: it costs the graphics card's time).
  previewOwn(on) {
    this.ownPreview = on
    if (!on || this.#appShare || !this.#kind) return preview.stop()
    const me = this.conn?.you?.id
    preview.start((sdp) => bridge.sendHelper('host', { type: 'direct-offer', peer: me, sdp, url: '' }), { reports: false, sound: false })
  }

  // PC sound (#220): on or off, mixed into our microphone (pcsound.js).
  async setPcSound(on) {
    if (on === this.pcSound) return
    this.pcSound = on
    if (!on) return this.#pcSoundStop()
    this.#pcs = new PcSound()
    try {
      await this.#pcs.start((why) => {
        console.info(`pc sound: stopped (${why})`)
        this.error = `Your PC's sound stopped (${why}).`
        this.#pcSoundStop()
      })
      console.info('pc sound: mixed into the microphone')
      this.#musicQuality(true)
      this.#tellPcSound()
    } catch (err) {
      console.info(`pc sound: couldn't start (${err.message || err})`)
      this.#pcs = null
      this.pcSound = false
      this.error = `Your PC's sound couldn't be sent (${err.message || err}).`
    }
  }

  #pcSoundStop() {
    this.#pcs?.stop()
    this.#pcs = null
    this.pcSound = false
    this.#musicQuality(false)
    this.#tellPcSound()
  }

  // #musicQuality: the microphone's bitrate, music quality (48 kbps) while
  // PC sound is mixed in, speech quality (24 kbps) otherwise.
  async #musicQuality(on) {
    this.#dv.setBitrate(on ? MUSIC_BPS : SPEECH_BPS) // (each direct link's sender)
    console.info(`voice: ${on ? 'music' : 'speech'} quality (${(on ? MUSIC_BPS : SPEECH_BPS) / 1000} kbps)`)
  }

  // #directWanted: the others in our call to link with directly: when the
  // server allows direct voice, the call is small enough (its limit, us
  // included), and we aren't in private mode (which never connects
  // directly: everyone's voice comes to us through the server).
  #directWanted() {
    const conn = this.conn
    if (!conn || !this.#directMode || this.state !== 'connected' || !this.roomId) return []
    return Object.entries(conn.voice).filter(([id, room]) => room === this.roomId && id !== String(conn.you?.id)).map(([id]) => id)
  }

  // #replanVoice: someone's direct link changed.
  #replanVoice() {
    this.#refresh()
  }

  // #directOut: what our direct links send: our processed microphone, while
  // we're sending at all (not muted, deafened or waiting our turn).
  #directOut() {
    const track = this.#micTrack()
    const t = track?.getProcessor?.()?.processedTrack || track?.mediaStreamTrack
    if (t) this.#dv.setOut(t, !this.muted && !this.deafened && !this.held)
  }

  // #directTrack: someone's voice straight from their PC (or gone): played
  // through the same engine as a share's sound (volume, evening out, a
  // limiter), and measured for their speaking light.
  #directTrack(id, track) {
    id = String(id)
    this.#direct.get(id)?.stop()
    this.#direct.delete(id)
    this.#unmeter('dv:' + id)
    if (track && this.#ctx) {
      const play = this.#playSound(track, this.#loud(id), this.#levelVoice(id))
      this.#direct.set(id, play)
      this.#meter('dv:' + id, id, track)
    }
    this.hearing = this.#direct.size
    this.#refresh()
  }

  // routes: how the voices we hear come (tests, diagnostics): straight from
  // their PCs, or through the server.
  routes() {
    return { direct: this.#direct.size, server: 0 }
  }

  // #refreshDirect: who's in a direct call, from the server's list (there's
  // no LiveKit): their mute as their apps say it, their speaking lights from
  // our own meters, and whether our direct link with them works.
  #refreshDirect() {
    const conn = this.conn
    if (!conn || !this.roomId) return (this.people = [])
    const me = String(conn.you?.id || '')
    const ids = Object.entries(conn.voice).filter(([, room]) => room === this.roomId).map(([id]) => String(id))
    if (this.state === 'connected' && !ids.includes(me)) ids.push(me)
    this.people = ids.map((id) => {
      const local = id === me
      const link = local ? null : this.#dv.links.get(id)
      return {
        id,
        name: conn.member(Number(id))?.name || id,
        speaking: this.#talking.has(id),
        muted: !!conn.voiceQuiet[id] || (local ? this.muted || this.deafened : !!conn.voiceMuted[id]),
        quiet: !!conn.voiceQuiet[id], // may not speak here
        camera: conn.cameras[id] === this.roomId,
        sharing: !!conn.shares?.[id],
        local,
        // The owner's rule (2026-12-06): VPNs go around (split tunnelling),
        // difficult routers through the introducer; past those, a network is
        // too strict for Eris.
        voiceNote: link?.state === 'failed' ? "You can't hear each other: Eris can't connect your PCs straight. If either of you uses a VPN, leave Eris outside it (Settings, Network). If not, one of your networks is too strict for Eris (some workplaces, schools and mobile networks). Trying again every 30 seconds." : '',
      }
    })
  }

  // dvSignal: a direct-voice link's signal from someone (stream.svelte.js),
  // or whether their voice carries PC sound (direct calls have no LiveKit
  // data to say it).
  dvSignal(from, data) {
    if (data.kind === 'dv-pcsound') return this.#pcSoundHeard(String(from), !!data.on)
    this.#dv.signal(from, data)
  }

  // stats: the call's connection, for diagnostics (diag.svelte.js): round
  // trip and route, and for each track coming and going: loss, jitter,
  // picture size and frame rate, bytes, and what limits our sending.
  async stats() {
    if (!this.#directMode || !this.state) return null
    return {
      room: this.roomId, people: this.people.length, mode: 'direct', muted: this.muted, deafened: this.deafened, noise: this.noise, direct: this.#dv.counts(), tracks: [],
      cameras: {
        sending_to: this.#cam?.viewers || 0,
        receiving: [...this.cams].map(([id, p]) => ({ from: this.conn?.member(Number(id))?.name || id, state: p.state, route: p.route || undefined, error: p.error || undefined })),
      },
      mic_lift_db: this.#mic?.getProcessor?.()?.levelDb,
    }
  }

  // receivingShare: whether someone's share is coming to us (tests: it
  // mustn't before Watch).
  receivingShare(id) {
    return !!watchers.get(String(id))?.state
  }

  // shareSound: whether someone's share's sound is coming to us (tests).
  shareSound(id) {
    return !!watchers.get(String(id))?.hasSound
  }

  setVolume(id, v) {
    this.volumes[id] = v
    store.set('volumes', $state.snapshot(this.volumes))
    this.#direct.get(String(id))?.setVolume(this.#loud(id))
  }

  // #loud: how loud someone's voice is played: not at all when they may not
  // speak here, whatever their own Eris does.
  #loud(id) {
    return this.conn?.voiceQuiet[id] ? 0 : this.volume(id)
  }

  volume(id) {
    return this.volumes[id] ?? 1
  }

  // listDevices: the system's default first, then every device once. The
  // default and a named device are different choices even when they're the
  // same device now: the default follows whatever the system is set to,
  // the named one stays put (Chunkatuff, Dev Notes). So the default says
  // which device it uses now, and that device is listed too. What's left
  // out: Windows' "Communications - X" entries, the same device listed under
  // several profiles with one name (PipeWire), and the USB codes like
  // "(1852:5110)" that Chromium adds to names.
  // What went wrong, if the devices couldn't be listed, is in `failed`.
  async listDevices() {
    const md = navigator.mediaDevices
    let all = []
    let failed = ''
    try {
      all = await md.enumerateDevices()
      // A browser names devices only once it may use them: asked for then (the
      // desktop app always may, so nothing is opened there).
      for (const [ask, kind] of [[{ audio: true }, 'audioinput'], [{ video: true }, 'videoinput']]) {
        if (!all.some((d) => d.kind === kind && !d.label)) continue
        const s = await md.getUserMedia(ask).catch(() => null) // refused: listed without names
        if (!s) continue
        all = await md.enumerateDevices()
        for (const t of s.getTracks()) t.stop()
      }
    } catch (err) {
      failed = String(err?.message || err)
      console.warn(`voice: couldn't list this device's microphones, speakers and cameras: ${failed}`)
    }
    const tidy = (l) => l.replace(/\s*\([0-9a-f]{4}:[0-9a-f]{4}\)\s*$/i, '').trim()
    const out = { failed }
    for (const kind of ['audioinput', 'audiooutput', 'videoinput']) {
      const list = all.filter((d) => d.kind === kind && !d.label.startsWith('Eris-game-sound')) // (not Eris's own, which catches a share's sound)
      out[kind] = []
      const def = list.find((d) => d.deviceId === 'default')
      if (def) {
        const now = tidy(def.label.replace(/^Default\s*-\s*/i, ''))
        out[kind].push({ deviceId: 'default', label: now && now !== tidy(def.label) ? `System default (now: ${now})` : 'System default' })
      }
      const seen = new Set()
      for (const d of list) {
        if (d.deviceId === 'default' || d.deviceId === 'communications') continue
        const name = tidy(d.label)
        if (seen.has(name)) continue
        seen.add(name)
        out[kind].push({ deviceId: d.deviceId, label: name })
      }
    }
    return out
  }

  async setDevice(kind, id) {
    this.devices[kind] = id
    store.set('devices', $state.snapshot(this.devices))
    if (kind === 'audiooutput') {
      store.set('speakers', id)
      return this.#useSpeakers()
    }
    if (kind === 'videoinput') {
      // Our camera isn't in the call: switch it on every connection.
      if (!this.#cam) return
      try {
        await this.#cam.replace(await this.#openCamera())
        this.#camTrack = this.#cam.track
      } catch (err) {
        this.error = `Couldn't switch to that camera (${err.message || err}).`
      }
      return
    }
    if (kind === 'audioinput' && !this.#mic) return this.#retest()
    if (kind === 'audioinput' && this.#mic) {
      try {
        await this.#mic.restartTrack({ ...this.#capture(), deviceId: id || undefined })
        await this.#applyNoise()
      } catch (err) {
        this.error = `Couldn't switch to that device (${err.message || err}).`
      }
    }
  }

  // #useSpeakers: calls and shares play through the speakers picked in
  // Settings. Nothing picked: the system's default, and nothing is touched.
  // Picked ones that aren't there (unplugged): the default until they're back.
  async #useSpeakers() {
    const ctx = this.#ctx
    if (!ctx?.setSinkId) return
    const id = this.devices.audiooutput
    const want = id && id !== 'default' ? id : ''
    if (ctx.sinkId === want) return
    try {
      const there = !want || (await navigator.mediaDevices.enumerateDevices()).some((d) => d.kind === 'audiooutput' && d.deviceId === want)
      await ctx.setSinkId(there ? want : '')
    } catch (err) {
      if (ctx.state === 'closed') return // the call ended meanwhile
      console.warn(`voice: couldn't use the speakers picked: ${err.message || err}`)
      await ctx.setSinkId('').catch(() => {})
    }
  }
  // speakersInUse: where this call's sound goes ('' is the system's default).
  get speakersInUse() {
    return this.#ctx?.sinkId ?? ''
  }

  // #capture: how the microphone is opened. The browser engine's noise
  // suppression only for 'standard' (RNNoise does it for 'strong', and two
  // filters in a row chop speech); echo cancellation always, first, as it
  // needs the microphone's sound as it is. Its automatic gain is off: it
  // raised the background in every pause (Dev Notes, 2026-12-01); our
  // leveller, after noise reduction, evens out loudness instead (noise.js).
  // One channel asked for: a voice needs no more, and a two-channel
  // microphone could go out in the left ear only (noise.js mixes down too).
  #capture() {
    return { echoCancellation: true, noiseSuppression: this.noise === 'standard', autoGainControl: false, channelCount: { ideal: 1 }, deviceId: this.devices.audioinput }
  }

  // #applyNoise puts our microphone processor on (noise.js): RNNoise for
  // 'strong', and always the gate (sensitivity or push-to-talk).
  #gate() {
    return { mode: this.inputMode, threshold: this.sensitivity, down: this.pttDown }
  }

  async #applyNoise() {
    const track = this.#micTrack()
    if (!track) return
    const p = track.getProcessor()
    const want = this.noise === 'strong'
    try {
      if (p?.name !== 'eris-mic' || p.rnnoise !== want) {
        if (p) await track.stopProcessor()
        await track.setProcessor(new MicProcessor({ rnnoise: want, gate: this.#gate() }))
        console.info(`microphone: noise reduction ${this.noise}, ${this.inputMode === 'ptt' ? `push-to-talk (${this.keyStyle})` : `voice above ${this.sensitivity} dB${this.inputMode === 'ptm' ? `, push-to-mute (${this.keyStyle})` : ''}`}`)
      } else {
        p.setGate(this.#gate())
      }
    } catch (err) {
      console.error(`microphone processing: ${err.message || err}`)
      this.error = `Your microphone's processing couldn't start (${err.message || err}); sending it as it is.`
    }
    this.#meterMic()
    this.#watchMic()
    this.#keyMute()
  }

  // The level meter and "sending" light follow the processor.
  #micTimer = 0
  #watchMic() {
    if (this.#micTimer) return
    this.#micTimer = setInterval(() => {
      const p = this.#micTrack()?.getProcessor()
      if (!p || p.name !== 'eris-mic') return
      this.micLevel = Math.round(p.level)
      this.sending = p.open && !this.muted && !this.deafened && !this.held
    }, 100)
  }

  // Test my microphone (Settings, outside a call): the same processing as
  // in a call, shown on the level bar; nothing is sent anywhere.
  testing = $state(false)
  #test = null // {stream, proc, timer}

  async startMicTest() {
    if (this.#test || this.state) return
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: { ...this.#capture(), deviceId: this.devices.audioinput ? { exact: this.devices.audioinput } : undefined } })
      const proc = new MicProcessor({ rnnoise: this.noise === 'strong', gate: this.#gate() })
      await proc.init({ track: stream.getAudioTracks()[0] })
      const timer = setInterval(() => {
        proc.setGate(this.#gate())
        this.micLevel = Math.round(proc.level)
        this.sending = proc.open
      }, 100)
      this.#test = { stream, proc, timer }
      this.testing = true
    } catch (err) {
      this.error = `Your microphone couldn't be tested (${err.message || err}).`
    }
  }

  // ownSound: our voice exactly as it goes out: in a call the very sound
  // others get, else that of the test (hearself.svelte.js).
  ownSound() {
    return (this.#micTrack()?.getProcessor?.() || this.#test?.proc)?.processedTrack || null
  }

  // #retest: a setting changed during a test: it starts again with it.
  async #retest() {
    if (!this.#test) return
    await this.stopMicTest()
    await this.startMicTest()
  }

  async stopMicTest() {
    const t = this.#test
    if (!t) return
    this.#test = null
    clearInterval(t.timer)
    await t.proc.destroy()
    for (const tr of t.stream.getTracks()) tr.stop()
    this.testing = false
    this.sending = false
    this.micLevel = -100
  }

  // #keyed: a key works the microphone (push to talk, or push to mute).
  #keyed() {
    return this.inputMode === 'ptt' || this.inputMode === 'ptm'
  }

  setInputMode(mode) {
    this.inputMode = mode
    store.set('inputMode', mode)
    this.pttDown = false
    this.keyWatched = false
    this.keyProblem = ''
    this.#applyNoise()
    this.#keyMute()
    bridge.pushToTalk?.(this.#keyed() ? this.pttKey : '')
  }

  setKeyStyle(style) {
    this.keyStyle = style
    store.set('keyStyle', style)
    this.pttDown = false
    this.#applyNoise()
    this.#keyMute()
  }

  setSensitivity(db) {
    this.sensitivity = db
    store.set('sensitivity', db)
    this.#applyNoise()
  }

  setPttKey(code) {
    this.pttKey = code
    store.set('pttKey', code)
    this.keyWatched = false
    this.keyProblem = ''
    if (this.#keyed()) bridge.pushToTalk?.(code)
  }

  // setPtt: the push-to-talk key went down or up (the key reader, or this
  // window's own keys).
  setPtt(down) {
    // Push-to-mute as a toggle is the Mute button on a key: one mute,
    // whichever way it's pressed, so the key unmutes what the button muted
    // and the other way round. (Held, it mutes only while held.)
    if (this.inputMode === 'ptm' && this.keyStyle === 'toggle') {
      if (down) this.toggleMute()
      return
    }
    if (this.keyStyle === 'toggle') {
      if (!down) return
      this.pttDown = !this.pttDown
    } else {
      if (this.pttDown === down) return
      this.pttDown = down
    }
    const p = this.#micTrack()?.getProcessor()
    if (p?.name === 'eris-mic') p.setGate(this.#gate())
    this.#keyMute()
  }

  // #keyMute shows the room you're muted while your push-to-mute key has
  // you muted (Dev Notes #167), as the Mute button does: the microphone
  // track itself is muted, which everyone's member list shows. The gate has
  // already silenced it; this is the sign. Push-to-talk at rest isn't muting.
  #keyMute() {
    const track = this.#micTrack()
    if (!track) return
    const keyMuted = this.inputMode === 'ptm' && this.pttDown
    const open = !this.muted && !this.deafened && !this.held
    const done = () => this.#refresh()
    if (keyMuted && !track.isMuted) track.mute().then(done, () => {})
    else if (!keyMuted && open && track.isMuted) track.unmute().then(done, () => {})
    this.#tellMute()
  }

  async setNoise(mode) {
    this.noise = mode
    store.set('noise', mode)
    const track = this.#micTrack()
    if (!track) return this.#retest()
    try {
      await track.restartTrack(this.#capture()) // the browser engine's suppression on or off
    } catch (err) {
      console.error(`noise reduction: ${err.message || err}`)
    }
    await this.#applyNoise()
  }

  async #applyMic() {
    const want = () => !this.muted && !this.deafened && !this.held
    // When a call that takes turns gives you the floor, the server hands
    // your microphone back at the same moment: if it hasn't yet, try again
    // for a few seconds before saying anything.
    for (let tries = 0; ; tries++) {
      try {
        if (this.#mic) await (want() ? this.#mic.unmute() : this.#mic.mute())
        await this.#applyNoise()
        this.#keyMute()
        this.#tellMute()
        break
      } catch (err) {
        if (want() && tries < 8 && /permission/i.test(String(err?.message || err))) {
          await new Promise((r) => setTimeout(r, 500))
          continue
        }
        this.error = `Your microphone couldn't be used (${err.message || err}).`
        break
      }
    }
    this.#refresh()
  }

  #applyDeafen() {
    if (this.#ctx) (this.deafened ? this.#ctx.suspend() : this.#ctx.resume()).catch(() => {})
  }

  // #levelVoice: whether someone's voice gets the leveller: when Even out
  // voices is on, and they aren't sending their PC's sound (music isn't
  // squashed; they tell us: eris-pcsound).
  #levelVoice(identity) {
    return this.evenOut && !this.#pcSoundFrom.has(identity)
  }

  #pcSoundHeard(identity, on) {
    if (on === this.#pcSoundFrom.has(identity)) return
    if (on) this.#pcSoundFrom.add(identity)
    else this.#pcSoundFrom.delete(identity)
    console.info(`voice: ${identity} ${on ? 'sends PC sound: their voice is left unlevelled' : 'stopped sending PC sound'}`)
    this.#direct.get(String(identity))?.setEven(this.#levelVoice(identity))
  }

  // #tellPcSound: everyone in the call (or one newcomer) learns whether our
  // voice carries PC sound.
  #tellPcSound(to) {
    if (this.#directMode) {
      for (const id of to ? [String(to)] : this.#directWanted()) this.conn?.signal(Number(id), { kind: 'dv-pcsound', on: !!this.#pcs })
    }
  }

  // #evenNodes: a slow, gentle compressor brings loud sound down, then a
  // fixed lift brings quiet sound up: speech ends up near the same loudness.
  #evenNodes() {
    const lev = this.#ctx.createDynamicsCompressor()
    lev.threshold.value = -36
    lev.knee.value = 12
    lev.ratio.value = 4
    lev.attack.value = 0.02
    lev.release.value = 0.4
    const lift = this.#ctx.createGain()
    lift.gain.value = 2.5 // about +8 dB
    lev.connect(lift)
    return [lev, lift]
  }

  // #limiter leaves normal sound alone and holds peaks below clipping.
  #limiter() {
    const lim = this.#ctx.createDynamicsCompressor()
    lim.threshold.value = -3
    lim.knee.value = 0
    lim.ratio.value = 20
    lim.attack.value = 0.002
    lim.release.value = 0.15
    return lim
  }

  // #shareSound plays a share's sound (it comes peer to peer: Peer) through
  // the call's audio engine, like the voices: its own volume up to 300%
  // (Dev Notes #206, #208: a plain audio element stopped at 100%, so the
  // slider did nothing above it), evening out when asked, and a limiter.
  // Deafening silences it with the voices.
  #shareSound(track, id) {
    return this.#playSound(track, this.streamOut(id), !!this.streamEven[id])
  }

  // #playSound: a sound that came straight from someone's PC (a share's, or
  // a direct voice), through the call's audio engine: its volume, evening
  // out when asked, and a limiter. Deafening silences it with the voices.
  #playSound(track, volume, even) {
    const ctx = this.#ctx
    if (!ctx) return null
    // Chromium only lets a received track's sound into an audio engine
    // while it's also playing in an element (muted here).
    const el = new Audio()
    el.muted = true
    el.srcObject = new MediaStream([track])
    el.play().catch(() => {})
    const src = ctx.createMediaStreamSource(new MediaStream([track]))
    const vol = ctx.createGain()
    vol.gain.value = volume
    const lim = this.#limiter()
    vol.connect(lim)
    lim.connect(ctx.destination)
    let mid = []
    const wire = (even) => {
      src.disconnect()
      for (const n of mid) n.disconnect()
      mid = even ? this.#evenNodes() : []
      if (mid.length) {
        src.connect(mid[0])
        mid[mid.length - 1].connect(vol)
      } else src.connect(vol)
    }
    wire(even)
    return {
      setVolume: (v) => vol.gain.setTargetAtTime(v, ctx.currentTime, 0.02),
      setEven: wire,
      stop: () => {
        src.disconnect()
        for (const n of mid) n.disconnect()
        vol.disconnect()
        lim.disconnect()
        el.pause()
        el.srcObject = null
      },
    }
  }

  setEvenOut(on) {
    this.evenOut = on
    store.set('evenOut', on)
    for (const [id, d] of this.#direct) d.setEven(this.#levelVoice(id))
  }

  streamVolume(id) {
    return this.streamVolumes[id] ?? 1
  }

  // setStreamVolume: a member's stream's sound, 0 to 3 (300%), whichever of
  // their participants sends it (the app, or their helper on Windows).
  setStreamVolume(id, v) {
    this.streamVolumes[id] = v
    delete this.streamMuted[id] // (moving it means wanting to hear it)
    watchers.get(String(id))?.setVolume(v) // their share's sound, peer to peer
    store.set('streamVolumes', $state.snapshot(this.streamVolumes))
  }

  // Mute for one stream (Dev Notes #327): a press silences it, another brings
  // back the volume it had. Not kept: next time you hear it.
  streamMuted = $state({})
  muteStream(id) {
    if (this.streamMuted[id]) delete this.streamMuted[id]
    else this.streamMuted[id] = true
    watchers.get(String(id))?.setVolume(this.streamOut(id))
  }

  // streamOut: what comes out of the speakers of it.
  streamOut(id) {
    return this.streamMuted[id] ? 0 : this.streamVolume(id)
  }

  setStreamEven(id, on) {
    this.streamEven[id] = on
    store.set('streamEven', $state.snapshot(this.streamEven))
    watchers.get(String(id))?.setEven(on) // their share's sound, peer to peer
  }

  // The green light: LiveKit's detection (when calls used it) lagged, dropped
  // between words and missed quiet speech (Dev Notes). Instead each
  // voice (ours too) is measured here, 20 times a second: lit above -50 dB
  // and for 300 ms after, so it doesn't flicker between words. Only
  // microphones count, not a share's sound; a muted mic is silent.
  #meter(sid, id, mst) {
    if (!mst) return
    this.#unmeter(sid)
    try {
      if (!this.#meterCtx) this.#meterCtx = new AudioContext()
      const src = this.#meterCtx.createMediaStreamSource(new MediaStream([mst]))
      const an = this.#meterCtx.createAnalyser()
      an.fftSize = 1024
      src.connect(an)
      this.#meters.set(sid, { id, an, src, mst, buf: new Float32Array(an.fftSize), last: 0 })
    } catch (err) {
      console.error(`speaking light: ${err.message || err}`)
      return
    }
    if (!this.#meterTimer) this.#meterTimer = setInterval(() => this.#measure(), 50)
  }

  // #meterMic measures our own microphone's current track, if any.
  #meterMic() {
    const me = String(this.conn?.you?.id || '')
    const track = this.#micTrack()
    const t = track?.getProcessor()?.processedTrack || track?.mediaStreamTrack // what others hear
    const m = this.#meters.get('mic')
    if (m?.mst === t) return
    if (t) this.#meter('mic', me, t)
    else this.#unmeter('mic')
  }

  #unmeter(sid) {
    const m = this.#meters.get(sid)
    if (!m) return
    m.src.disconnect()
    this.#meters.delete(sid)
  }

  #measure() {
    const now = performance.now()
    const lit = new Set()
    for (const m of this.#meters.values()) {
      m.an.getFloatTimeDomainData(m.buf)
      let sum = 0
      for (const v of m.buf) sum += v * v
      m.rms = Math.sqrt(sum / m.buf.length)
      if (m.rms > 0.00316) m.last = now // -50 dBFS
      if (now - m.last < 300 && !this.conn?.voiceQuiet[m.id]) lit.add(m.id)
    }
    if (lit.size === this.#talking.size && [...lit].every((id) => this.#talking.has(id))) return
    this.#talking = lit
    this.people = this.people.map((p) => ({ ...p, speaking: lit.has(p.id) }))
  }

  // #refresh copies the call's state into what the window shows.
  #refresh() {
    this.#directOut()
    if (this.#directMode) this.#refreshDirect()
  }

  // tiles: the cameras to show, ours and each one coming to us (peer to
  // peer): {id, name, track, local}.
  get tiles() {
    const conn = this.conn
    const out = []
    if (this.#camTrack && conn?.you) out.push({ id: String(conn.you.id), name: conn.you.name, track: this.#camTrack, local: true })
    for (const [id, p] of this.cams) if (p.track) out.push({ id, name: conn?.member(Number(id))?.name || '?', track: p.track, local: false })
    return out
  }

  #reset() {
    this.#dv.stop() // direct voice links end with the call
    this.#mic?.stop()
    this.#mic = null
    this.#directMode = false
    for (const id of [...this.#direct.keys()]) this.#directTrack(id, null)
    if (this.#kind) this.#stopGame() // a share ends with leaving its call
    if (this.#pcs) this.#pcSoundStop() // so does PC sound
    this.#camOff(false) // so does a camera (the server knows: we left the call)
    for (const [id, p] of [...this.cams]) {
      p.stop()
      this.conn?.signal(Number(id), { kind: 'cam-end' })
    }
    this.cams.clear()
    this.unwatchAll()
    this.#watchWanted.clear()
    this.#shareWatchers.clear()
    this.ownPreview = false
    clearInterval(this.#micTimer)
    this.#micTimer = 0
    this.sending = false
    clearInterval(this.#meterTimer)
    this.#meterTimer = 0
    for (const sid of [...this.#meters.keys()]) this.#unmeter(sid)
    this.#meterCtx?.close().catch(() => {})
    this.#meterCtx = null
    this.#talking = new Set()
    this.#pcSoundFrom.clear()
    this.#ctx?.close().catch(() => {})
    this.#ctx = null
    this.hearing = 0
    this.conn = null
    this.roomId = 0
    this.state = ''
    this.camera = false
    this.deafened = false
    this.people = []
    this.game = false
    this.#gameDeclined = false
  }
}

export const voice = new Voice()

// attach is a Svelte action that shows a video track in an element. The
// element gets an "erislive" event when the first picture is on screen, and
// "eriswait" when a new track starts over (Chat.svelte says what it waits for).
export function attach(node, track) {
  const watch = (v) => {
    const live = () => v.videoWidth > 0 && node.dispatchEvent(new CustomEvent('erislive'))
    v.addEventListener('loadeddata', live)
    v.addEventListener('resize', live)
    v.addEventListener('playing', live)
    return v
  }
  // (every video is a plain track now: cameras and shares, peer to peer)
  const put = (t) => {
    const v = document.createElement('video')
    v.autoplay = true
    v.playsInline = true
    v.muted = true // a share's sound plays on its own (peer.svelte.js)
    v.srcObject = new MediaStream([t])
    return watch(v)
  }
  const take = (_t, el) => (el.srcObject = null)
  let el = put(track)
  node.appendChild(el)
  return {
    update(t) {
      // The video list is rebuilt on every change in the call (someone
      // speaking, muting...): re-attaching the same video made it blink.
      if (t === track) return
      take(track, el)
      el.remove()
      track = t
      node.dispatchEvent(new CustomEvent('eriswait'))
      el = put(track)
      node.appendChild(el)
    },
    destroy() {
      take(track, el)
      el.remove()
    },
  }
}

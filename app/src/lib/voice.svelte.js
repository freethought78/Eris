import { platform, isBrowser } from './platform.js'
// Voice and cameras in a room (DESIGN.md 4.4). Voices go through LiveKit:
// the server gives
// a token for the room's voice (server/voice.go), and LiveKit's signalling
// goes through the server's own port, encrypted and pinned like everything
// else. One room's voice at a time, across all servers.
//
// Reading a room and being in its voice are separate: joining is deliberate
// (double-click the room, or Join voice).
//
// Only voices go through the call. Cameras go peer to peer (DESIGN.md
// 16.1): the server says whose camera is on, and each app connects straight
// to each camera in its call (CamSend sends ours, a Peer receives each).
// Nothing is received automatically except voices and cameras. Shares
// (a screen, a window, a game) don't go through the call at all: each goes
// peer to peer, straight from the sharer's PC to those who press Watch
// (peer.svelte.js, DESIGN.md 15.6); the server only says who shares what.
import { Room, RoomEvent, Track, AudioPresets, createLocalAudioTrack } from 'livekit-client'
import { PcSound } from './pcsound.js'
import { netState } from './netstate.svelte.js'
import { httpBase, wsBase, relayFor } from './conn.svelte.js'
import { MicProcessor } from './noise.js'
import { stream, sendQuality, stunFor } from './stream.svelte.js'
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
export const LIVE = '~live'
const baseOf = (id) => (id.endsWith(LIVE) ? id.slice(0, -LIVE.length) : id)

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

class Voice {
  conn = $state(null) // the server we're in voice on
  roomId = $state(0)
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
  devices = $state(store.get('devices', {})) // audioinput, audiooutput, videoinput -> device id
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
  #streamTracks = new Map() // track sid -> {track, owner}: streams' sound, to re-plug
  #voiceTracks = new Map() // track sid -> track: voices, to re-plug when evenOut changes
  #voiceOwner = new Map() // track sid -> its participant's identity
  #pcSoundFrom = new Set() // identities sending PC sound now: their voice isn't levelled (Dev Notes #239)
  // Direct voice (Option B, directvoice.svelte.js, DESIGN.md 16.25): in a
  // small call, voices come straight from each PC; LiveKit forwards a voice
  // only while its direct link isn't carrying it.
  #dv = new DirectVoice({
    signal: (to, data) => this.conn?.signal(to, data),
    onChange: (id) => (this.#replanVoice(id), this.#pcs && this.#dv.on(id) && this.#tellPcSound(id)),
    onTrack: (id, track) => this.#directTrack(id, track),
    accepts: (id) => this.#directWanted().includes(String(id)),
  })
  #direct = new Map() // member id -> {stop, setVolume, setEven}: voices playing straight from their PC
  #directMode = false // this call's voices go only straight between PCs: no LiveKit at all (DESIGN.md 16.25)
  #mic = null // our microphone, made by us when there's no LiveKit (direct calls)

  // #micTrack: our microphone, wherever it is (LiveKit's, or our own).
  #micTrack() {
    return this.#room?.localParticipant.getTrackPublication(Track.Source.Microphone)?.track || this.#mic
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

  #room = null
  // Who's speaking, measured here from each voice's own sound (see #meter).
  #meterCtx = null
  #meters = new Map() // track sid -> {id, an, buf, src, last}
  #meterTimer = 0
  #talking = new Set() // identities lit now
  #gameWanted = false // we're live for Play Together in this call
  #gameDeclined = false // ...but its share was stopped by hand
  ownPreview = $state(false) // we receive our own helper's picture, to see it
  #ctx = null // the call's audio engine: volumes above 100%, with a limiter
  #audio = new Map() // track sid -> element
  #box = null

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
        untrack(() => {
          if (me) this.#dv.want(me, ids, this.conn ? stunFor(this.conn) : '')
          this.#directOut()
          if (this.#directMode) this.#refresh()
        })
      })
    })
    // Push-to-talk: the key reader (anywhere) and this window's own keys.
    platform.onPtt?.((down) => this.setPtt(down))
    platform.onNetChange?.(() => this.netChanged())
    // The key reader's own words (which key codes it watches, or why it
    // can't), for the diagnostics, and for Settings: a key it can't watch
    // works only while Eris has focus, and Settings says so.
    platform.onPttNote?.((t) => {
      console.info(`push-to-talk: ${t}`)
      if (/^watching /.test(t)) {
        this.keyWatched = true
        this.keyProblem = ''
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
    window.addEventListener('keydown', key(true))
    window.addEventListener('keyup', key(false))
    window.addEventListener('blur', () => this.#keyed() && this.keyStyle === 'hold' && !this.keyWatched && this.setPtt(false))
    if (this.#keyed()) platform.pushToTalk?.(this.pttKey)
  }

  // micOpen: whether our microphone goes into the call now (tests).
  micOpen() {
    if (this.#directMode) return !!this.#mic && !this.#mic.isMuted
    return !!this.#room?.localParticipant.isMicrophoneEnabled
  }

  // #inCall: we're in a call (with LiveKit, or a direct one: no LiveKit).
  #inCall() {
    return !!this.#room || (this.#directMode && this.state === 'connected')
  }

  isIn(conn, roomId) {
    return this.conn === conn && this.roomId === roomId && !!this.state
  }

  async join(conn, roomId) {
    if (this.#lost?.conn !== conn || this.#lost?.roomId !== roomId) this.#lost = null
    await this.stopMicTest() // the call has the microphone now
    if (this.isIn(conn, roomId)) return
    if (this.state) await this.leave()
    this.error = ''
    this.conn = conn
    this.roomId = roomId
    this.state = 'connecting'
    if (conn.voiceMode === 'direct') {
      // Direct voice: straight to the others' PCs, so private mode (no direct
      // connections) means no voice here.
      if (this.privateMode) {
        this.#reset()
        return this.#privateNote('voice in this server (its calls go straight between PCs)')
      }
      this.#ctx = new AudioContext()
      return this.#joinDirect(conn, roomId)
    }
    const r = await platform.api({ method: 'POST', url: `${httpBase(conn.entry)}/api/rooms/${roomId}/voice`, token: conn.entry.token })
    if (r.status !== 200) {
      this.error = r.json?.error || `Couldn't join the voice (${r.status}).`
      this.#reset()
      return
    }
    // Voices play through an audio engine of ours, so a person's volume can
    // go up to 300%, with a limiter on each so loud moments don't crackle.
    this.#ctx = new AudioContext()
    const room = new Room({
      // Voice at speech quality (24 kbps), sent once: Opus's own loss
      // protection (in-band FEC) instead of sending every packet twice
      // (RED). About a quarter of LiveKit's music defaults on the wire,
      // sounding the same for voice; music quality while PC sound is on
      // (#musicQuality). DESIGN.md 16.24, audit 1.
      publishDefaults: { audioPreset: AudioPresets.speech, red: false, dtx: true },
      webAudioMix: { audioContext: this.#ctx },
      adaptiveStream: true,
      dynacast: true,
      audioCaptureDefaults: this.#capture(),
      audioOutput: { deviceId: this.devices.audiooutput },
    })
    this.#room = room
    room
      .on(RoomEvent.TrackPublished, (pub, p) => (this.#policy(pub, p), this.#refresh()))
      .on(RoomEvent.TrackUnpublished, () => this.#refresh())
      .on(RoomEvent.TrackSubscribed, (track, pub, p) => this.#subscribed(track, pub, p))
      .on(RoomEvent.TrackUnsubscribed, (track) => this.#unsubscribed(track))
      .on(RoomEvent.ParticipantConnected, (p) => (this.#refresh(), this.#pcs && this.#tellPcSound(p.identity)))
      .on(RoomEvent.DataReceived, (data, p, _kind, topic) => {
        if (topic !== 'eris-pcsound' || !p) return
        try {
          this.#pcSoundHeard(p.identity, !!JSON.parse(new TextDecoder().decode(data)).on)
        } catch {}
      })
      .on(RoomEvent.ParticipantDisconnected, () => this.#refresh())
      .on(RoomEvent.TrackMuted, () => this.#refresh())
      .on(RoomEvent.TrackUnmuted, () => (this.#meterMic(), this.#refresh()))
      .on(RoomEvent.LocalTrackPublished, () => (this.#meterMic(), this.#refresh()))
      .on(RoomEvent.LocalTrackUnpublished, () => (this.#meterMic(), this.#refresh()))
      // Unmuting or another microphone can mean a new track to measure.
      .on(RoomEvent.ActiveDeviceChanged, () => this.#meterMic())
      .on(RoomEvent.Reconnecting, () => (this.state = 'reconnecting'))
      .on(RoomEvent.Reconnected, () => {
        // Back after a drop (the server restarted, say): our microphone again,
        // as it was (it came back unheard otherwise: Dev Notes #246).
        this.state = 'connected'
        this.#afterReconnect(room)
      })
      .on(RoomEvent.Disconnected, () => {
        if (this.#room === room) {
          // Not by our leaving: the call went with the server (a restart or an
          // update). Rejoin it once the server is back (rejoined).
          this.#lost = { conn: this.conn, roomId: this.roomId, at: Date.now() }
          console.info(`voice: the call dropped (room ${this.roomId}); rejoining when the server is back`)
          this.conn?.send({ type: 'voice', room_id: 0 })
          this.#reset()
        }
      })
    try {
      // Reached through an introducer: the call goes through the server's
      // own relay, over the same tunnel (server/turn.go), as its UDP port is
      // behind a router that turns us away.
      const relay = relayFor(conn.entry)
      const rtcConfig = relay && r.json.turn
        ? { iceServers: [{ urls: `turn:127.0.0.1:${relay}?transport=tcp`, username: r.json.turn.username, credential: r.json.turn.credential }], iceTransportPolicy: 'relay' }
        : undefined
      if (rtcConfig) console.info('voice: through the introducer\'s tunnel (the server\'s relay)')
      await room.connect(wsBase(conn.entry), r.json.token, { autoSubscribe: false, ...(rtcConfig ? { rtcConfig } : {}) })
      for (const p of room.remoteParticipants.values()) for (const pub of p.trackPublications.values()) this.#policy(pub, p)
    } catch (err) {
      this.error = `Couldn't connect to the voice: ${err.message || err}`
      this.#reset()
      return
    }
    if (this.#room !== room) return // left while connecting
    this.#ctx?.resume().catch(() => {})
    this.state = 'connected'
    conn.send({ type: 'voice', room_id: roomId })
    // A camera turned on while the call was still connecting was announced
    // before the server knew we were in the call (it ignores those): again.
    if (this.camera) conn.send({ type: 'camera', on: true, room_id: roomId })
    console.info(`voice: joined room ${roomId} on ${conn.entry.address}`)
    try {
      await room.localParticipant.setMicrophoneEnabled(!this.muted && !this.deafened)
      await this.#applyNoise()
    } catch (err) {
      this.error = `Your microphone couldn't be used (${err.message || err}); you can still listen.`
    }
    this.#refresh()
  }

  #lost = null // a call that dropped by itself: {conn, roomId, at}

  async #afterReconnect(room) {
    if (this.#room !== room) return
    try {
      await room.localParticipant.setMicrophoneEnabled(!this.muted && !this.deafened)
      await this.#applyNoise()
      await this.#applyMic()
    } catch (err) {
      console.info(`voice: microphone after reconnecting: ${err.message || err}`)
    }
    console.info('voice: back in the call')
    this.#refresh()
  }

  // #joinDirect: a call whose voices go only straight between the PCs in it
  // (DESIGN.md 16.25): our own microphone (the same processing as with
  // LiveKit: noise reduction, the gate, PC sound), the server told we're in
  // the call, and a direct link to each person in it (#dv, kept in step by
  // the effect in the constructor). No LiveKit, and nothing through any server.
  async #joinDirect(conn, roomId) {
    this.#directMode = true
    try {
      const mic = await createLocalAudioTrack({ ...this.#capture(), deviceId: this.devices.audioinput || undefined })
      mic.setAudioContext?.(this.#ctx)
      this.#mic = mic
    } catch (err) {
      this.error = `Your microphone couldn't be used (${err.message || err}); you can still listen.`
    }
    if (this.conn !== conn || this.roomId !== roomId || this.state !== 'connecting') return this.#mic?.stop() // left meanwhile
    this.#ctx?.resume().catch(() => {})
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
    const room = this.#room
    const conn = this.conn
    this.#reset()
    conn?.send({ type: 'voice', room_id: 0 })
    if (room) await room.disconnect()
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
    if (!this.#inCall()) return
    if (this.camera) return this.#camOff()
    if (this.privateMode) return this.#privateNote('camera')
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
  // word (helper livekit.go: never by itself).
  async windowToScreen() {
    if (this.#kind !== 'window') return
    await this.#stopGame()
    await this.shareScreen(undefined)
  }

  async #helperShareStart(kind, opts) {
    const room = this.#room
    const call = `${this.conn?.entry.address}#${this.roomId}`
    if (!this.#inCall() || stream.hosting || this.#kind) return
    if (this.privateMode) return this.#privateNote('sharing')
    try {
      await stream.startShare(this.conn, opts)
      if (this.#room !== room || `${this.conn?.entry.address}#${this.roomId}` !== call || !this.#inCall()) return stream.stopShare()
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
    await platform.sendHelper('host', { type: 'p2p-start', name: kind })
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
    if (this.#appShare) {
      this.#appShare.stop()
      this.#appShare = null
    } else platform.sendHelper('host', { type: 'p2p-stop' })
    if (kind === 'screen' || kind === 'window') stream.stopShare()
    console.info(`share (${kind}): off`)
  }

  // A watcher's offer for our share (stream.svelte.js passes it on): our
  // helper answers (through stream.svelte.js), or the app itself.
  #shareWatchers = new Set() // who watches our share (told when our network changes)
  async shareOffer(from, sdp, specs) {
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
    platform.sendHelper('host', { type: 'direct-offer', peer: from, sdp, url: stunFor(conn), specs: specs || null })
  }

  shareEnded(from) {
    this.#shareWatchers.delete(String(from))
    if (this.#appShare) this.#appShare.end(from)
    else if (this.#kind) platform.sendHelper('host', { type: 'direct-end', peer: from })
  }

  // watch receives a share, straight from the sharer's PC, beside any
  // others we watch. No other way: if the two PCs can't reach each other, it
  // says so.
  #watchWanted = new Set() // shares we chose to watch (until Unwatch): tried again when they drop
  watch(id, tries = 0) {
    if (this.privateMode) return this.#privateNote('watching')
    const conn = this.conn
    const s = this.shares.find((x) => x.id === String(id))
    if (!this.#inCall() || !conn || !s || s.local || watchers.has(s.id)) return
    this.#watchWanted.add(s.id)
    const peer = new Peer()
    watchers.set(s.id, peer)
    // This PC's specs go with the offer: the sharer's helper works out the
    // stream's settings from them and a line test (upfront.js).
    // With the shares we already watch, so it leaves room for them.
    let busy = 0
    for (const [id, p] of watchers) if (id !== s.id) busy += p.stats?.kbps || 0
    const specs = s.helper ? viewerSpecs(busy).catch(() => null) : Promise.resolve(null)
    peer.start(async (sdp) => conn.signal(Number(s.id), { kind: 'watch-offer', sdp, specs: await specs }), {
      stun: [stunFor(conn)].filter(Boolean),
      volume: this.streamVolume(s.id),
      play: (t) => this.#shareSound(t, s.id),
      reports: s.helper,
      onState: (st, why) => {
        if (st === 'on') {
          tries = -1 // a drop after this starts the waits again from the shortest
          return
        }
        if (watchers.get(s.id) !== peer) return
        watchers.delete(s.id)
        if (st === 'off') diag.systemEvents(conn, `${s.name}'s share dropped (${why})`)
        const again = tries + 1 < RETRY_MAX
        console.info(`watch: ${s.name}'s share ${st === 'off' ? 'dropped' : "couldn't connect"} (${why})${again ? `; trying again in ${retryDelay(tries + 1) / 1000} s` : ''}`)
        // Said only if their share goes on (when it ended, that's why), and
        // only the first time, not at every try.
        if (tries <= 0) {
          setTimeout(() => {
            if (this.shares.some((x) => x.id === s.id)) this.error = (st === 'off' ? `The connection to ${s.name}'s PC dropped (${why})` : `Couldn't connect straight to ${s.name}'s PC (${why})`) + (again ? '; trying again.' : '.') + this.#vpnHint()
          }, 1500)
        }
        if (!again) return
        setTimeout(() => {
          if (!this.#watchWanted.has(s.id) || watchers.has(s.id) || this.conn !== conn) return
          if (this.shares.some((x) => x.id === s.id)) this.watch(s.id, tries + 1)
        }, retryDelay(tries + 1))
      },
    })
    peer.playing = !!stream.playing?.lk && String(stream.playing.hostId) === s.id
  }

  unwatch(id) {
    id = String(id)
    this.#watchWanted.delete(id)
    const peer = watchers.get(id)
    if (!peer) return
    watchers.delete(id)
    peer.stop()
    this.conn?.signal(Number(id), { kind: 'watch-end' })
  }

  // #rewatch: connect to a share we watch again (a network changed).
  #rewatch(id) {
    const peer = watchers.get(id)
    if (!peer) return
    watchers.delete(id)
    peer.stop()
    this.conn?.signal(Number(id), { kind: 'watch-end' })
    this.watch(id)
  }

  // Network changes (DESIGN.md 16.3 B): ours (the app's main process says,
  // a VPN switched on or off, say) or theirs (they tell us). Direct
  // connections made before it are stale: each is made again at once, on
  // both sides; the voice reconnects by itself (LiveKit).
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
    const peer = watchers.get(String(from))
    if (peer) peer.answer(sdp, error)
    else if (String(from) === String(this.conn?.you?.id)) preview.answer(sdp, error)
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
    preview.start((sdp) => platform.sendHelper('host', { type: 'direct-offer', peer: me, sdp, url: '' }), { reports: false, sound: false })
  }

  // sendData sends bytes to one participant over the call (a controller, to
  // the host's helper): unreliable, as a newer packet replaces a lost one.
  sendData(bytes, to, topic) {
    this.#room?.localParticipant.publishData(bytes, { reliable: false, destinationIdentities: [to], topic }).catch(() => {})
  }

  // #policy: only voices come through the call. Cameras and shares go peer
  // to peer (the server refuses them in the call anyway, DESIGN.md 16.1).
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
    this.#dv.setBitrate(on ? AudioPresets.music.maxBitrate : AudioPresets.speech.maxBitrate)
    const sender = this.#micTrack()?.sender
    if (!sender) return
    try {
      const p = sender.getParameters()
      if (!p.encodings?.length) p.encodings = [{}]
      p.encodings[0].maxBitrate = on ? AudioPresets.music.maxBitrate : AudioPresets.speech.maxBitrate
      await sender.setParameters(p)
      console.info(`voice: ${on ? 'music' : 'speech'} quality (${p.encodings[0].maxBitrate / 1000} kbps)`)
    } catch (err) {
      console.info(`voice: couldn't change the bitrate (${err.message || err})`)
    }
  }

  #policy(pub, p) {
    if (!pub.setSubscribed) return // our own
    // A voice through LiveKit unless it comes to us straight (direct voice).
    pub.setSubscribed(pub.source === Track.Source.Microphone && !(p && this.#dv.on(p.identity)))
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

  // #replanVoice: whether LiveKit sends us someone's voice, after their
  // direct link changed.
  #replanVoice(id) {
    const p = this.#room?.remoteParticipants.get(String(id))
    if (p) for (const pub of p.trackPublications.values()) if (pub.source === Track.Source.Microphone) this.#policy(pub, p)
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
      const play = this.#playSound(track, this.volume(id), this.#levelVoice(id))
      this.#direct.set(id, play)
      this.#meter('dv:' + id, id, track)
    }
    this.hearing = this.#audio.size + this.#direct.size
    this.#refresh()
  }

  // routes: how the voices we hear come (tests, diagnostics): straight from
  // their PCs, or through the server.
  routes() {
    return { direct: this.#direct.size, server: this.#voiceTracks.size }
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
        muted: local ? this.muted || this.deafened : !!conn.voiceMuted[id],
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
    const room = this.#room
    if (!room && this.#directMode) {
      return {
        room: this.roomId, people: this.people.length, mode: 'direct', muted: this.muted, deafened: this.deafened, noise: this.noise, direct: this.#dv.counts(), tracks: [],
        cameras: {
          sending_to: this.#cam?.viewers || 0,
          receiving: [...this.cams].map(([id, p]) => ({ from: this.conn?.member(Number(id))?.name || id, state: p.state, route: p.route || undefined, error: p.error || undefined })),
        },
        mic_lift_db: this.#mic?.getProcessor?.()?.levelDb,
      }
    }
    if (!room) return null
    const out = { room: this.roomId, people: room.numParticipants, quality: room.localParticipant.connectionQuality, muted: this.muted, deafened: this.deafened, noise: this.noise, direct: this.#dv.counts(), tracks: [] }
    const read = async (track, from, source, dir) => {
      if (!track?.getRTCStatsReport) return
      const rep = await track.getRTCStatsReport()
      if (!rep) return
      rep.forEach((s) => {
        if (s.type === 'media-source' && s.kind === 'audio' && dir === 'out') {
          // Our microphone's loudness, as sent (0..1; ~0.1 is quiet speech).
          out.mic_level = level(s)
        }
        if (s.type === 'inbound-rtp' || s.type === 'outbound-rtp') {
          const codec = rep.get(s.codecId)
          out.tracks.push({
            level: s.kind === 'audio' && s.type === 'inbound-rtp' ? this.#levelOf(track.sid, s) : undefined,
            dir, from, source, kind: s.kind,
            lost: s.packetsLost, packets: s.packetsReceived ?? s.packetsSent, jitter_ms: s.jitter != null ? Math.round(s.jitter * 1000) : undefined,
            fps: s.framesPerSecond, w: s.frameWidth, h: s.frameHeight, bytes: s.bytesReceived ?? s.bytesSent,
            limited_by: s.qualityLimitationReason, codec: codec?.mimeType,
            // Opus as agreed (stereo=1 means two channels: a voice sent so
            // could play in one ear, Dev Notes #159).
            fmtp: s.kind === 'audio' ? codec?.sdpFmtpLine : undefined,
          })
        } else if (s.type === 'candidate-pair' && s.nominated && s.state === 'succeeded' && out.rtt_ms == null) {
          out.rtt_ms = Math.round((s.currentRoundTripTime || 0) * 1000)
          const l = rep.get(s.localCandidateId)
          const r = rep.get(s.remoteCandidateId)
          out.route = `${l?.candidateType}/${l?.protocol} -> ${r?.candidateType}`
        }
      })
    }
    // Loudness: the average over the call (root of energy per second), and now.
    const level = (s) => ({
      avg: s.totalSamplesDuration > 0 ? Math.round(Math.sqrt(s.totalAudioEnergy / s.totalSamplesDuration) * 1000) / 1000 : undefined,
      now: s.audioLevel != null ? Math.round(s.audioLevel * 1000) / 1000 : undefined,
    })
    for (const p of room.remoteParticipants.values()) {
      for (const pub of p.trackPublications.values()) await read(pub.track, p.name || p.identity, pub.source, 'in')
    }
    for (const pub of room.localParticipant.trackPublications.values()) await read(pub.track, 'me', pub.source, 'out')
    // Cameras, peer to peer: how many receive ours, and each one coming to us.
    out.cameras = {
      sending_to: this.#cam?.viewers || 0,
      receiving: [...this.cams].map(([id, p]) => ({ from: this.conn?.member(Number(id))?.name || id, state: p.state, route: p.route || undefined, error: p.error || undefined })),
    }
    // How many channels the microphone opened with, and what goes out.
    const mic = room.localParticipant.getTrackPublication(Track.Source.Microphone)?.track
    if (mic) {
      out.mic_channels = mic['_mediaStreamTrack']?.getSettings?.().channelCount
      out.mic_channels_sent = mic.mediaStreamTrack?.getSettings?.().channelCount // after our processing
      out.mic_lift_db = mic.getProcessor?.()?.levelDb // the leveller's lift now (noise.js)
    }
    return out
  }

  // connecting: while a call is still connecting, what its connections have
  // tried (diag.svelte.js, read from a timer, never from the join itself):
  // each route's state, the checks sent and answered, and the public
  // addresses involved (home-network and hidden ones left out).
  async connecting() {
    const pcm = this.#room?.engine?.pcManager
    if (!pcm) return null
    const pub = (c) => {
      const a = c?.address || c?.ip || ''
      if (!a || a.endsWith('.local') || /^(10\.|127\.|169\.254\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|fc|fd|fe80|::1)/i.test(a)) return `${c?.candidateType || '?'}/${c?.protocol || '?'}`
      return `${c.candidateType}/${c.protocol} ${a}:${c.port}`
    }
    const read = async (name, t) => {
      const rep = await t?.getStats?.()
      if (!rep) return null
      const out = { pc: name, pairs: [] }
      rep.forEach((s) => {
        if (s.type === 'transport') Object.assign(out, { ice: s.iceState, dtls: s.dtlsState })
        if (s.type === 'candidate-pair') out.pairs.push({ state: s.state, sent: s.requestsSent, answered: s.responsesReceived, local: pub(rep.get(s.localCandidateId)), remote: pub(rep.get(s.remoteCandidateId)) })
      })
      out.pairs = out.pairs.slice(0, 12)
      return out
    }
    return (await Promise.all([read('publisher', pcm.publisher), read('subscriber', pcm.subscriber)])).filter(Boolean)
  }

  // callAddresses: the addresses the call's server offers us for its
  // media. Tests check none is a container bridge's: calls from outside
  // broke twice when LiveKit served callers from Docker's (DESIGN.md 16.15).
  async callAddresses() {
    const pcm = this.#room?.engine?.pcManager
    const out = new Set()
    for (const t of [pcm?.publisher, pcm?.subscriber]) {
      const rep = await t?.getStats?.()
      rep?.forEach((s) => s.type === 'remote-candidate' && (s.address || s.ip) && out.add(s.address || s.ip))
    }
    return [...out]
  }

  // #levelOf: a voice's loudness. The engine's own figures stay at 0 here
  // (our voices play through our audio engine, not the browser's), so the
  // speaking light's measure is used: now, and the loudest since last time.
  #levelOf(sid, s) {
    const m = this.#meters.get(sid)
    if (!m) return { avg: undefined, now: s.audioLevel || undefined }
    const v = Math.round((m.rms || 0) * 1000) / 1000
    return { now: v, db: m.rms > 0 ? Math.round(20 * Math.log10(m.rms)) : -100 }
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
    const p = this.#room?.remoteParticipants.get(String(id))
    p?.setVolume(v)
    this.#direct.get(String(id))?.setVolume(v)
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
  async listDevices() {
    const tidy = (l) => l.replace(/\s*\([0-9a-f]{4}:[0-9a-f]{4}\)\s*$/i, '').trim()
    const out = {}
    for (const kind of ['audioinput', 'audiooutput', 'videoinput']) {
      let list = []
      try {
        list = await Room.getLocalDevices(kind, true)
      } catch {}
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
    if (this.#room) {
      try {
        await this.#room.switchActiveDevice(kind, id)
      } catch (err) {
        this.error = `Couldn't switch to that device (${err.message || err}).`
      }
    }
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
    platform.pushToTalk?.(this.#keyed() ? this.pttKey : '')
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
    if (this.#keyed()) platform.pushToTalk?.(code)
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
    if (this.#room) this.#room.options.audioCaptureDefaults = { ...this.#room.options.audioCaptureDefaults, ...this.#capture() }
    const track = this.#micTrack()
    if (!track) return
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
        if (this.#room) await this.#room.localParticipant.setMicrophoneEnabled(want())
        else if (this.#mic) await (want() ? this.#mic.unmute() : this.#mic.mute())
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

  // micAllowed: whether the server lets us send our microphone in this call
  // (a call that takes turns takes it away until we're up). For tests.
  micAllowed() {
    const p = this.#room?.localParticipant.permissions
    if (!p) return true
    return p.canPublish !== false && (!p.canPublishSources?.length || p.canPublishSources.includes(2)) // 2: the microphone
  }

  #applyDeafen() {
    for (const el of this.#audio.values()) el.muted = this.deafened
    if (this.#ctx) (this.deafened ? this.#ctx.suspend() : this.#ctx.resume()).catch(() => {})
  }

  #subscribed(track, pub, p) {
    if (track.kind === Track.Kind.Audio && pub.source === Track.Source.Microphone) this.#meter(track.sid, p.identity, track.mediaStreamTrack)
    if (track.kind === Track.Kind.Audio) {
      const isVoice = pub.source === Track.Source.Microphone
      const owner = baseOf(p.identity)
      if (isVoice) this.#voiceTracks.set(track.sid, track), this.#voiceOwner.set(track.sid, p.identity)
      else this.#streamTracks.set(track.sid, { track, owner })
      this.#plug(track, isVoice ? this.#levelVoice(p.identity) : !!this.streamEven[owner])
      const el = track.attach()
      el.muted = this.deafened
      this.#container().appendChild(el)
      this.#audio.set(track.sid, el)
      this.hearing = this.#audio.size + this.#direct.size
      if (isVoice) p.setVolume(this.volume(p.identity))
      else p.setVolume(this.streamVolume(owner), Track.Source.ScreenShareAudio)
    }
    this.#refresh()
  }

  // #plug sets a received sound's chain, before its person's volume: voices
  // are evened out (when on), and everything gets a limiter, which leaves
  // normal sound alone and holds peaks below clipping.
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
    for (const [sid, t] of this.#voiceTracks) if (this.#voiceOwner.get(sid) === identity) this.#plug(t, this.#levelVoice(identity))
    this.#direct.get(String(identity))?.setEven(this.#levelVoice(identity))
  }

  // #tellPcSound: everyone in the call (or one newcomer) learns whether our
  // voice carries PC sound.
  #tellPcSound(to) {
    if (this.#directMode) {
      for (const id of to ? [String(to)] : this.#directWanted()) this.conn?.signal(Number(id), { kind: 'dv-pcsound', on: !!this.#pcs })
      return
    }
    const room = this.#room
    if (!room || this.state !== 'connected') return
    const bytes = new TextEncoder().encode(JSON.stringify({ on: !!this.#pcs }))
    room.localParticipant.publishData(bytes, { reliable: true, topic: 'eris-pcsound', ...(to ? { destinationIdentities: [to] } : {}) }).catch(() => {})
  }

  #plug(track, level) {
    if (!this.#ctx || !track.setWebAudioPlugins) return
    track.setWebAudioPlugins([...(level ? this.#evenNodes() : []), this.#limiter()])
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
    return this.#playSound(track, this.streamVolume(id), !!this.streamEven[id])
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
    for (const [sid, t] of this.#voiceTracks) this.#plug(t, this.#levelVoice(this.#voiceOwner.get(sid)))
    for (const [id, d] of this.#direct) d.setEven(this.#levelVoice(id))
  }

  streamVolume(id) {
    return this.streamVolumes[id] ?? 1
  }

  // setStreamVolume: a member's stream's sound, 0 to 3 (300%), whichever of
  // their participants sends it (the app, or their helper on Windows).
  setStreamVolume(id, v) {
    this.streamVolumes[id] = v
    watchers.get(String(id))?.setVolume(v) // their share's sound, peer to peer
    store.set('streamVolumes', $state.snapshot(this.streamVolumes))
    for (const key of [String(id), String(id) + LIVE]) this.#room?.remoteParticipants.get(key)?.setVolume(v, Track.Source.ScreenShareAudio)
  }

  setStreamEven(id, on) {
    this.streamEven[id] = on
    store.set('streamEven', $state.snapshot(this.streamEven))
    watchers.get(String(id))?.setEven(on) // their share's sound, peer to peer
    for (const x of this.#streamTracks.values()) if (x.owner === String(id)) this.#plug(x.track, on)
  }

  #unsubscribed(track) {
    this.#voiceTracks.delete(track.sid)
    this.#voiceOwner.delete(track.sid)
    this.#streamTracks.delete(track.sid)
    this.#unmeter(track.sid)
    const el = this.#audio.get(track.sid)
    if (el) {
      track.detach(el)
      el.remove()
      this.#audio.delete(track.sid)
      this.hearing = this.#audio.size + this.#direct.size
    }
    this.#refresh()
  }

  // The green light: LiveKit's own detection runs on the server, from levels
  // the apps report, about twice a second and smoothed, so the light lagged,
  // dropped between words and missed quiet speech (Dev Notes). Instead each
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
    const me = this.#room?.localParticipant.identity || String(this.conn?.you?.id || '')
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
      if (now - m.last < 300) lit.add(m.id)
    }
    if (lit.size === this.#talking.size && [...lit].every((id) => this.#talking.has(id))) return
    this.#talking = lit
    this.people = this.people.map((p) => ({ ...p, speaking: lit.has(p.id) }))
  }

  #container() {
    if (!this.#box) {
      this.#box = document.createElement('div')
      this.#box.style.display = 'none'
      document.body.appendChild(this.#box)
    }
    return this.#box
  }

  // #refresh copies the room's state into what the window shows.
  #refresh() {
    const room = this.#room
    this.#directOut()
    if (this.#directMode) return this.#refreshDirect()
    if (!room) return
    const me = room.localParticipant.identity
    const all = [room.localParticipant, ...room.remoteParticipants.values()]
    const persons = all.filter((p) => !p.identity.endsWith(LIVE))
    this.people = persons.map((p) => ({
      id: p.identity,
      name: p.name || p.identity,
      speaking: this.#meters.size ? this.#talking.has(p.identity) : p.isSpeaking,
      muted: !p.isMicrophoneEnabled,
      camera: this.conn?.cameras[p.identity] === this.roomId,
      sharing: !!this.conn?.shares?.[p.identity],
      local: p === room.localParticipant,
    }))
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
    for (const el of this.#audio.values()) el.remove()
    this.#audio.clear()
    this.#voiceTracks.clear()
    this.#voiceOwner.clear()
    this.#pcSoundFrom.clear()
    this.#streamTracks.clear()
    this.#ctx?.close().catch(() => {})
    this.#ctx = null
    this.hearing = 0
    this.#room = null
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

// attach is a Svelte action that shows a video track in an element.
export function attach(node, track) {
  // A call's track (LiveKit) or a plain one (a share, peer to peer).
  const put = (t) => {
    if (!(t instanceof MediaStreamTrack)) return t.attach()
    const v = document.createElement('video')
    v.autoplay = true
    v.playsInline = true
    v.muted = true // a share's sound plays on its own (peer.svelte.js)
    v.srcObject = new MediaStream([t])
    return v
  }
  const take = (t, el) => (t instanceof MediaStreamTrack ? (el.srcObject = null) : t.detach(el))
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
      el = put(track)
      node.appendChild(el)
    },
    destroy() {
      take(track, el)
      el.remove()
    },
  }
}

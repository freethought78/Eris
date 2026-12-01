import { platform } from './platform.js'
// Voice and cameras in a room (DESIGN.md 4.4), with LiveKit: the server gives
// a token for the room's voice (server/voice.go), and LiveKit's signalling
// goes through the server's own port, encrypted and pinned like everything
// else. One room's voice at a time, across all servers.
//
// Reading a room and being in its voice are separate: joining is deliberate
// (double-click the room, or Join voice).
//
// Nothing is received automatically except voices and cameras: a screen
// share is only sent to those who press Watch (LiveKit then sends it only
// while someone watches), to keep traffic down.
import { AudioPresets, Room, RoomEvent, Track, VideoPresets, createLocalScreenTracks } from 'livekit-client'
import { httpBase, wsBase } from './conn.svelte.js'
import { MicProcessor } from './noise.js'
import { stream, sendQuality } from './stream.svelte.js'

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

class Voice {
  conn = $state(null) // the server we're in voice on
  roomId = $state(0)
  state = $state('') // '', connecting, connected, reconnecting
  muted = $state(store.get('muted', false))
  deafened = $state(false)
  camera = $state(false)
  people = $state([]) // {id, name, speaking, muted, camera, local}
  tiles = $state([]) // {id, name, track, local}: cameras on
  shares = $state([]) // {id, name, local}: screens being shared
  watching = $state('') // whose share we receive
  stage = $state(null) // {id, name, track}: the share being watched
  myShare = $state(null) // {track}: our own share, for its preview
  sharing = $state(false) // we share our screen
  game = $state(false) // our share is our game, for spectators (Play Together)
  error = $state('')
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
  #gameTracks = [] // the game share's video and sound
  #helperShare = '' // what our helper publishes in this call: '', 'game' or 'screen'
  ownPreview = $state(false) // we receive our own helper's picture, to see it
  #statsTimer = 0
  #last = null // the watched share's previous stats, for the reports
  // A player's round trip (Dev Notes #176): we ping the helper we play on
  // over the call's data channel and it answers at once, with how long it
  // takes to encode a frame.
  #dataRoom = null
  #pong = null // {ping (ms there and back), enc, fps, at}
  #onData = (payload, _p, _kind, topic) => {
    if (topic !== 'eris-pong') return
    try {
      const m = JSON.parse(new TextDecoder().decode(payload))
      this.#pong = { ping: performance.now() - m.t, enc: m.enc || 0, fps: m.fps || 60, at: performance.now() }
    } catch {}
  }
  playStats = $state(null) // the watched helper share, as it arrives (game window)
  #ctx = null // the call's audio engine: volumes above 100%, with a limiter
  #audio = new Map() // track sid -> element
  #box = null

  constructor() {
    // Push-to-talk: the key reader (anywhere) and this window's own keys.
    platform.onPtt?.((down) => this.setPtt(down))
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
    return !!this.#room?.localParticipant.isMicrophoneEnabled
  }

  isIn(conn, roomId) {
    return this.conn === conn && this.roomId === roomId && !!this.state
  }

  async join(conn, roomId) {
    await this.stopMicTest() // the call has the microphone now
    if (this.isIn(conn, roomId)) return
    if (this.state) await this.leave()
    this.error = ''
    this.conn = conn
    this.roomId = roomId
    this.state = 'connecting'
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
      webAudioMix: { audioContext: this.#ctx },
      adaptiveStream: true,
      dynacast: true,
      audioCaptureDefaults: this.#capture(),
      videoCaptureDefaults: { resolution: VideoPresets.h540.resolution, deviceId: this.devices.videoinput },
      audioOutput: { deviceId: this.devices.audiooutput },
    })
    this.#room = room
    room
      .on(RoomEvent.TrackPublished, (pub) => (this.#policy(pub), this.#refresh()))
      .on(RoomEvent.TrackUnpublished, () => this.#refresh())
      .on(RoomEvent.TrackSubscribed, (track, pub, p) => this.#subscribed(track, pub, p))
      .on(RoomEvent.TrackUnsubscribed, (track) => this.#unsubscribed(track))
      .on(RoomEvent.ParticipantConnected, () => this.#refresh())
      .on(RoomEvent.ParticipantDisconnected, () => this.#refresh())
      .on(RoomEvent.TrackMuted, () => this.#refresh())
      .on(RoomEvent.TrackUnmuted, () => (this.#meterMic(), this.#refresh()))
      .on(RoomEvent.LocalTrackPublished, () => (this.#meterMic(), this.#refresh()))
      .on(RoomEvent.LocalTrackUnpublished, () => (this.#meterMic(), this.#refresh()))
      // Unmuting or another microphone can mean a new track to measure.
      .on(RoomEvent.ActiveDeviceChanged, () => this.#meterMic())
      .on(RoomEvent.Reconnecting, () => (this.state = 'reconnecting'))
      .on(RoomEvent.Reconnected, () => ((this.state = 'connected'), this.#refresh()))
      .on(RoomEvent.Disconnected, () => {
        if (this.#room === room) {
          this.conn?.send({ type: 'voice', room_id: 0 })
          this.#reset()
        }
      })
    try {
      await room.connect(wsBase(conn.entry), r.json.token, { autoSubscribe: false })
      for (const p of room.remoteParticipants.values()) for (const pub of p.trackPublications.values()) this.#policy(pub)
    } catch (err) {
      this.error = `Couldn't connect to the voice: ${err.message || err}`
      this.#reset()
      return
    }
    if (this.#room !== room) return // left while connecting
    this.#ctx?.resume().catch(() => {})
    this.state = 'connected'
    conn.send({ type: 'voice', room_id: roomId })
    console.info(`voice: joined room ${roomId} on ${conn.entry.address}`)
    try {
      await room.localParticipant.setMicrophoneEnabled(!this.muted && !this.deafened)
      await this.#applyNoise()
    } catch (err) {
      this.error = `Your microphone couldn't be used (${err.message || err}); you can still listen.`
    }
    this.#refresh()
  }

  async leave() {
    const room = this.#room
    const conn = this.conn
    this.#reset()
    conn?.send({ type: 'voice', room_id: 0 })
    if (room) await room.disconnect()
  }

  // After the server connection comes back (its restart, say): say again
  // which voice we're in.
  rejoined(conn) {
    if (this.conn === conn && this.state) conn.send({ type: 'voice', room_id: this.roomId })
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
  }

  async toggleDeafen() {
    this.deafened = !this.deafened
    this.#applyDeafen()
    await this.#applyMic()
  }

  async toggleCamera() {
    if (!this.#room) return
    try {
      await this.#room.localParticipant.setCameraEnabled(!this.camera)
      this.camera = !this.camera
    } catch (err) {
      this.error = `Your camera couldn't be used (${err.message || err}).`
    }
    this.#refresh()
  }

  // Screen sharing: the window shows a picker (main/main.js asks it).
  async toggleShare() {
    if (!this.#room) return
    if (this.#helperShare === 'screen') return this.#stopGame()
    if (this.game) {
      // Sharing by hand instead of the game.
      await this.#stopGame()
      this.#gameDeclined = true
    }
    try {
      await this.#room.localParticipant.setScreenShareEnabled(
        !this.sharing,
        {
          // The share's sound (Windows): the system's sound minus Eris's own
          // (the call's voices), so nobody hears themselves; and none of the
          // voice processing that cuts music and game sound in and out.
          audio: { restrictOwnAudio: true, echoCancellation: false, noiseSuppression: false, autoGainControl: false },
          contentHint: 'detail',
          resolution: { width: 1920, height: 1080, frameRate: 30 },
        },
        { videoEncoding: { maxBitrate: 4_000_000, maxFramerate: 30 } },
      )
      // Whether the engine left our own sound out (for the diagnostics: it
      // can only be checked on Windows, in a real share).
      const audio = this.#room.localParticipant.getTrackPublication(Track.Source.ScreenShareAudio)?.track
      if (audio) console.info(`share sound: ${JSON.stringify(audio.mediaStreamTrack.getSettings())}`)
    } catch (err) {
      // A whole screen picked goes to the helper (SharePicker): the app's own
      // capture is cancelled on purpose then, which isn't an error (Dev Notes #75).
      if (!stream.sharingScreen && !this.#helperShare && !/denied|cancel|abort/i.test(String(err.message || err))) this.error = `Couldn't share your screen (${err.message || err}).`
    }
    this.#refresh()
    // No share by hand now, while live for Play Together: the game again.
    if (!this.sharing && this.#gameWanted) {
      this.#gameDeclined = false
      this.setGameShare(true)
    }
  }

  // While we're live for Play Together and in a voice room on that server,
  // the game also goes to the call, as our share, with the game's sound
  // (without the call's voices: the host helper's "Eris-game-sound"
  // device). Spectators press Watch as for any share, and nothing is sent
  // until someone does. The player gets the low-latency stream from the
  // helper instead. App.svelte calls this whenever that changes.
  async setGameShare(on) {
    this.#gameWanted = on
    if (!on) {
      this.#gameDeclined = false
      await this.#stopGame()
      return
    }
    const room = this.#room
    if (!room || this.game || this.sharing || this.#gameDeclined || !stream.hosting) return
    this.game = true
    try {
      await this.#helperJoin('game')
      const sound = await this.#shareSound(room)
      console.info(`game share: on, ${sound ? 'with' : 'without'} its sound`)
    } catch (err) {
      console.error(`game share: ${err.message || err}`)
      this.error = `Your game couldn't go to the call (${err.message || err}).`
      await this.#stopGame()
    }
    this.#refresh()
  }

  // shareScreen shares a whole screen through the streaming helper (graphics
  // card, full frame rate) with this PC's sound; SharePicker calls it when a
  // screen is picked. Windows are shared by the app itself.
  async shareScreen(displayId) {
    const room = this.#room
    if (!room || stream.hosting || this.#helperShare) return
    try {
      await stream.startShare(this.conn, displayId)
      if (this.#room !== room) return stream.stopShare()
      await this.#helperJoin('screen')
      const sound = await this.#shareSound(room)
      console.info(`screen share (helper): on, ${sound ? 'with' : 'without'} its sound`)
    } catch (err) {
      this.error = `Couldn't share your screen (${err.message || err}).`
      await this.#stopGame()
    }
    this.#refresh()
  }

  // #helperJoin sends our streaming helper into this call, to publish the
  // picture (helper/cmd/ptsend/livekit.go).
  async #helperJoin(kind) {
    const conn = this.conn
    const r = await platform.api({ method: 'POST', url: `${httpBase(conn.entry)}/api/rooms/${this.roomId}/voice?live=1`, token: conn.entry.token })
    if (r.status !== 200) throw new Error(r.json?.error || `the server answered ${r.status}`)
    this.#helperShare = kind
    stream.callSound = ''
    sendQuality() // the picture you've set (Dev Notes #175), before it starts
    await platform.sendHelper('host', { type: 'livekit', name: kind, url: wsBase(conn.entry), token: r.json.token })
  }

  // #shareSound publishes the PC's sound next to the helper's picture,
  // without the call's voices: on Windows the screen capture's own sound
  // (its picture is dropped), on Linux the helper's "Eris-game-sound" device.
  async #shareSound(room) {
    let sound = null
    if (navigator.userAgent.includes('Windows')) {
      // The helper sends it itself when Windows' capture without Eris works
      // (Dev Notes #71); it says so once it's in the call.
      for (let i = 0; i < 80 && !stream.callSound && this.#helperShare; i++) await new Promise((r) => setTimeout(r, 100))
      if (stream.callSound === 'helper') {
        console.info('share sound: from the helper, Eris left out by Windows')
        return 'helper'
      }
      await platform.shareMainScreenNext()
      const audio = { restrictOwnAudio: true, echoCancellation: false, noiseSuppression: false, autoGainControl: false }
      const tracks = await createLocalScreenTracks({ audio, resolution: { width: 640, height: 360, frameRate: 5 } })
      for (const t of tracks) if (t.kind === Track.Kind.Video) t.stop()
      sound = tracks.find((t) => t.kind === Track.Kind.Audio)?.mediaStreamTrack || null
      // Whether Windows really leaves Eris (the call's voices) out of it, for
      // the diagnostics: the engine says so in the track's settings.
      if (sound) {
        const st = sound.getSettings()
        console.info(`share sound: Eris left out: ${st.restrictOwnAudio === true ? 'yes' : st.restrictOwnAudio === false ? 'NO' : 'unknown (not reported)'}; ${JSON.stringify(st)}`)
      }
    } else {
      sound = await this.#gameSound()
    }
    if (!sound) return null
    if (this.#room !== room || !this.#helperShare) {
      sound.stop()
      return null
    }
    this.#gameTracks.push(sound)
    await room.localParticipant.publishTrack(sound, {
      source: Track.Source.ScreenShareAudio, name: 'game-sound', dtx: false, red: false, forceStereo: true, audioPreset: AudioPresets.musicHighQualityStereo,
    })
    return sound
  }

  // The game's sound: the host helper's capture device (Linux), found by
  // name; it can take a moment to appear after going live.
  async #gameSound() {
    for (let i = 0; i < 10; i++) {
      const devs = await navigator.mediaDevices.enumerateDevices().catch(() => [])
      const d = devs.find((d) => d.kind === 'audioinput' && /Eris-game-sound/i.test(d.label))
      if (d) {
        const s = await navigator.mediaDevices.getUserMedia({
          audio: { deviceId: { exact: d.deviceId }, echoCancellation: false, noiseSuppression: false, autoGainControl: false, channelCount: 2 },
        })
        return s.getAudioTracks()[0]
      }
      await new Promise((r) => setTimeout(r, 300))
    }
    return null
  }

  // stopGame ends the game share (by hand: until we go live again).
  async stopGame() {
    await this.#stopGame()
    this.#gameDeclined = true
  }

  async #stopGame() {
    const tracks = this.#gameTracks
    this.#gameTracks = []
    const was = this.game || !!this.#helperShare
    this.game = false
    const helper = this.#helperShare
    this.#helperShare = ''
    if (helper) platform.sendHelper('host', { type: 'livekit-off' })
    if (helper === 'screen') stream.stopShare()
    for (const t of tracks) {
      try {
        await this.#room?.localParticipant.unpublishTrack(t, true)
      } catch {}
      t.stop()
    }
    if (was) {
      console.info('game share: off')
      this.#refresh()
    }
  }

  // watch receives one share (and stops receiving the one watched before).
  watch(id) {
    const room = this.#room
    if (!room) return
    if (this.watching && this.watching !== id) this.#subscribeShare(this.watching, false)
    this.watching = id
    this.#subscribeShare(id, true)
    this.#refresh()
  }

  unwatch() {
    if (this.watching) this.#subscribeShare(this.watching, false)
    this.watching = ''
    this.#refresh()
  }

  #subscribeShare(id, on) {
    for (const key of [String(id), String(id) + LIVE]) {
      const p = this.#room?.remoteParticipants.get(key)
      if (!p) continue
      for (const pub of p.trackPublications.values()) {
        if (pub.source === Track.Source.ScreenShare || pub.source === Track.Source.ScreenShareAudio) pub.setSubscribed(on)
      }
    }
  }

  // hasLive: whether a member's helper shows their game in this call.
  hasLive(id) {
    const p = this.#room?.remoteParticipants.get(String(id) + LIVE)
    return p?.getTrackPublication(Track.Source.ScreenShare)?.trackName === 'game'
  }

  // helperStopped: our helper can't publish any more (it stopped, or
  // couldn't join): drop the sound that went with its picture.
  async helperStopped(why) {
    const kind = this.#helperShare
    if (!kind) return
    console.error(`helper share stopped: ${why}`)
    if (!/exited/.test(String(why))) this.error = `Your ${kind === 'game' ? 'game' : 'screen'} couldn't go to the call (${why}).`
    await this.#stopGame()
    this.#gameDeclined = kind === 'game'
  }

  // previewOwn: receive our own helper's picture, to see what others see
  // (off by default: it costs download and the graphics card's time).
  previewOwn(on) {
    this.ownPreview = on
    const p = this.#room?.remoteParticipants.get(this.#room.localParticipant.identity + LIVE)
    p?.getTrackPublication(Track.Source.ScreenShare)?.setSubscribed(on)
  }

  // sendData sends bytes to one participant over the call (a controller, to
  // the host's helper): unreliable, as a newer packet replaces a lost one.
  sendData(bytes, to, topic) {
    this.#room?.localParticipant.publishData(bytes, { reliable: false, destinationIdentities: [to], topic }).catch(() => {})
  }

  // #policy: voices and cameras come automatically; screen shares only when watched.
  #policy(pub) {
    if (!pub.setSubscribed) return // our own
    if (pub.source === Track.Source.ScreenShare || pub.source === Track.Source.ScreenShareAudio) {
      const owner = this.#ownerOf(pub)
      if (owner === this.#room.localParticipant.identity + LIVE) pub.setSubscribed(this.ownPreview)
      else pub.setSubscribed(!!this.watching && this.watching === baseOf(owner))
    } else {
      pub.setSubscribed(true)
    }
  }

  #ownerOf(pub) {
    for (const p of this.#room?.remoteParticipants.values() || []) if (p.trackPublications.get(pub.trackSid) === pub) return p.identity
    return ''
  }

  // stats: the call's connection, for diagnostics (diag.svelte.js): round
  // trip and route, and for each track coming and going: loss, jitter,
  // picture size and frame rate, bytes, and what limits our sending.
  async stats() {
    const room = this.#room
    if (!room) return null
    const out = { room: this.roomId, people: room.numParticipants, quality: room.localParticipant.connectionQuality, muted: this.muted, deafened: this.deafened, noise: this.noise, tracks: [] }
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
    // How many channels the microphone opened with, and what goes out.
    const mic = room.localParticipant.getTrackPublication(Track.Source.Microphone)?.track
    if (mic) {
      out.mic_channels = mic['_mediaStreamTrack']?.getSettings?.().channelCount
      out.mic_channels_sent = mic.mediaStreamTrack?.getSettings?.().channelCount // after our processing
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

  // #levelOf: a voice's loudness. The engine's own figures stay at 0 here
  // (our voices play through our audio engine, not the browser's), so the
  // speaking light's measure is used: now, and the loudest since last time.
  #levelOf(sid, s) {
    const m = this.#meters.get(sid)
    if (!m) return { avg: undefined, now: s.audioLevel || undefined }
    const v = Math.round((m.rms || 0) * 1000) / 1000
    return { now: v, db: m.rms > 0 ? Math.round(20 * Math.log10(m.rms)) : -100 }
  }

  // receivingShare: whether someone's screen share is coming to us (tests:
  // it mustn't before Watch).
  receivingShare(id) {
    const p = this.#room?.remoteParticipants.get(String(id))
    const pub = p?.getTrackPublication(Track.Source.ScreenShare)
    return !!pub?.isSubscribed
  }

  // shareSound: whether someone's share's sound is coming to us (tests).
  shareSound(id) {
    const p = this.#room?.remoteParticipants.get(String(id))
    return !!p?.getTrackPublication(Track.Source.ScreenShareAudio)?.track
  }

  setVolume(id, v) {
    this.volumes[id] = v
    store.set('volumes', $state.snapshot(this.volumes))
    const p = this.#room?.remoteParticipants.get(String(id))
    p?.setVolume(v)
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
  // filters in a row chop speech); echo cancellation and loudness always.
  // One channel asked for: a voice needs no more, and a two-channel
  // microphone could go out in the left ear only (noise.js mixes down too).
  #capture() {
    return { echoCancellation: true, noiseSuppression: this.noise === 'standard', autoGainControl: true, channelCount: { ideal: 1 }, deviceId: this.devices.audioinput }
  }

  // #applyNoise puts our microphone processor on (noise.js): RNNoise for
  // 'strong', and always the gate (sensitivity or push-to-talk).
  #gate() {
    return { mode: this.inputMode, threshold: this.sensitivity, down: this.pttDown }
  }

  async #applyNoise() {
    const track = this.#room?.localParticipant.getTrackPublication(Track.Source.Microphone)?.track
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
      const p = this.#room?.localParticipant.getTrackPublication(Track.Source.Microphone)?.track?.getProcessor()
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
    if (this.keyStyle === 'toggle') {
      if (!down) return
      this.pttDown = !this.pttDown
    } else {
      if (this.pttDown === down) return
      this.pttDown = down
    }
    const p = this.#room?.localParticipant.getTrackPublication(Track.Source.Microphone)?.track?.getProcessor()
    if (p?.name === 'eris-mic') p.setGate(this.#gate())
    this.#keyMute()
  }

  // #keyMute shows the room you're muted while your push-to-mute key has
  // you muted (Dev Notes #167), as the Mute button does: the microphone
  // track itself is muted, which everyone's member list shows. The gate has
  // already silenced it; this is the sign. Push-to-talk at rest isn't muting.
  #keyMute() {
    const track = this.#room?.localParticipant.getTrackPublication(Track.Source.Microphone)?.track
    if (!track) return
    const keyMuted = this.inputMode === 'ptm' && this.pttDown
    const open = !this.muted && !this.deafened && !this.held
    const done = () => this.#refresh()
    if (keyMuted && !track.isMuted) track.mute().then(done, () => {})
    else if (!keyMuted && open && track.isMuted) track.unmute().then(done, () => {})
  }

  async setNoise(mode) {
    this.noise = mode
    store.set('noise', mode)
    if (this.#room) this.#room.options.audioCaptureDefaults = { ...this.#room.options.audioCaptureDefaults, ...this.#capture() }
    const track = this.#room?.localParticipant.getTrackPublication(Track.Source.Microphone)?.track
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
        await this.#room?.localParticipant.setMicrophoneEnabled(want())
        await this.#applyNoise()
        this.#keyMute()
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
      if (isVoice) this.#voiceTracks.set(track.sid, track)
      else this.#streamTracks.set(track.sid, { track, owner })
      this.#plug(track, isVoice ? this.evenOut : !!this.streamEven[owner])
      const el = track.attach()
      el.muted = this.deafened
      this.#container().appendChild(el)
      this.#audio.set(track.sid, el)
      this.hearing = this.#audio.size
      if (isVoice) p.setVolume(this.volume(p.identity))
      else p.setVolume(this.streamVolume(owner), Track.Source.ScreenShareAudio)
    }
    this.#refresh()
  }

  // #plug sets a received sound's chain, before its person's volume: voices
  // are evened out (when on), and everything gets a limiter, which leaves
  // normal sound alone and holds peaks below clipping.
  #plug(track, level) {
    if (!this.#ctx || !track.setWebAudioPlugins) return
    const nodes = []
    if (level) {
      // A slow, gentle compressor brings loud voices down, then a fixed lift
      // brings quiet ones up: speech ends up near the same loudness.
      const lev = this.#ctx.createDynamicsCompressor()
      lev.threshold.value = -36
      lev.knee.value = 12
      lev.ratio.value = 4
      lev.attack.value = 0.02
      lev.release.value = 0.4
      const lift = this.#ctx.createGain()
      lift.gain.value = 2.5 // about +8 dB
      nodes.push(lev, lift)
    }
    const lim = this.#ctx.createDynamicsCompressor()
    lim.threshold.value = -3
    lim.knee.value = 0
    lim.ratio.value = 20
    lim.attack.value = 0.002
    lim.release.value = 0.15
    nodes.push(lim)
    track.setWebAudioPlugins(nodes)
  }

  setEvenOut(on) {
    this.evenOut = on
    store.set('evenOut', on)
    for (const t of this.#voiceTracks.values()) this.#plug(t, on)
  }

  streamVolume(id) {
    return this.streamVolumes[id] ?? 1
  }

  // setStreamVolume: a member's stream's sound, 0 to 3 (300%), whichever of
  // their participants sends it (the app, or their helper on Windows).
  setStreamVolume(id, v) {
    this.streamVolumes[id] = v
    store.set('streamVolumes', $state.snapshot(this.streamVolumes))
    for (const key of [String(id), String(id) + LIVE]) this.#room?.remoteParticipants.get(key)?.setVolume(v, Track.Source.ScreenShareAudio)
  }

  setStreamEven(id, on) {
    this.streamEven[id] = on
    store.set('streamEven', $state.snapshot(this.streamEven))
    for (const x of this.#streamTracks.values()) if (x.owner === String(id)) this.#plug(x.track, on)
  }

  #unsubscribed(track) {
    this.#voiceTracks.delete(track.sid)
    this.#streamTracks.delete(track.sid)
    this.#unmeter(track.sid)
    const el = this.#audio.get(track.sid)
    if (el) {
      track.detach(el)
      el.remove()
      this.#audio.delete(track.sid)
      this.hearing = this.#audio.size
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
    const lp = this.#room?.localParticipant
    const track = lp?.getTrackPublication(Track.Source.Microphone)?.track
    const t = track?.getProcessor()?.processedTrack || track?.mediaStreamTrack // what others hear
    const m = this.#meters.get('mic')
    if (m?.mst === t) return
    if (t) this.#meter('mic', lp.identity, t)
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
    if (!room) return
    const me = room.localParticipant.identity
    const all = [room.localParticipant, ...room.remoteParticipants.values()]
    const persons = all.filter((p) => !p.identity.endsWith(LIVE))
    const lives = new Map(all.filter((p) => p.identity.endsWith(LIVE)).map((p) => [baseOf(p.identity), p]))
    this.people = persons.map((p) => ({
      id: p.identity,
      name: p.name || p.identity,
      speaking: this.#meters.size ? this.#talking.has(p.identity) : p.isSpeaking,
      muted: !p.isMicrophoneEnabled,
      camera: p.isCameraEnabled,
      sharing: p.isScreenShareEnabled || !!lives.get(p.identity)?.isScreenShareEnabled,
      local: p === room.localParticipant,
    }))
    const tiles = []
    const shares = []
    let stage = null
    for (const p of persons) {
      const local = p === room.localParticipant
      const name = p.name || p.identity
      const pub = p.getTrackPublication(Track.Source.Camera)
      if (pub?.track && !pub.isMuted) tiles.push({ id: p.identity, name, track: pub.track, local })
      // The helper's picture wins over the app's own share (they don't run together).
      const live = lives.get(p.identity)
      const lsh = live?.getTrackPublication(Track.Source.ScreenShare)
      const sh = lsh || p.getTrackPublication(Track.Source.ScreenShare)
      if (sh) {
        const game = sh.trackName === 'game'
        shares.push({ id: p.identity, name, local, game, helper: !!lsh })
        if (!local && this.watching === p.identity && sh.track) stage = { id: p.identity, name, track: sh.track, game, helper: !!lsh, live: live?.identity }
      }
    }
    if (this.watching && !shares.some((s) => s.id === this.watching)) this.watching = '' // they stopped
    this.tiles = tiles
    this.shares = shares
    this.stage = stage
    const ownLive = lives.get(me)?.getTrackPublication(Track.Source.ScreenShare)
    const mine = ownLive || room.localParticipant.getTrackPublication(Track.Source.ScreenShare)
    this.sharing = !!mine
    this.myShare = mine ? { track: mine.track || null, helper: !!ownLive } : null
    // Reports to the helper whose picture we watch (it sets the quality from them).
    if (stage?.helper && this.#dataRoom !== room) {
      this.#dataRoom?.off(RoomEvent.DataReceived, this.#onData)
      room.on(RoomEvent.DataReceived, this.#onData)
      this.#dataRoom = room
    }
    if (stage?.helper && !this.#statsTimer) this.#statsTimer = setInterval(() => this.#report(), 1000)
    if (!stage?.helper && this.#statsTimer) {
      clearInterval(this.#statsTimer)
      this.#statsTimer = 0
      this.#last = null
      this.playStats = null
    }
  }

  // #report tells the helper we watch how its picture arrives, once a
  // second: loss, frames shown, bitrate, how long frames wait to smooth out
  // arrival, and freezes. A player's app also asks for no waiting at all.
  async #report() {
    const st = this.stage
    if (!st?.helper || !st.track) return
    const playing = !!stream.playing?.lk && String(stream.playing.hostId) === st.id
    const recv = st.track.receiver
    if (recv && 'jitterBufferTarget' in recv) {
      const want = playing ? 0 : null
      if (recv.jitterBufferTarget !== want) recv.jitterBufferTarget = want
    }
    const rep = await st.track.getRTCStatsReport?.()
    if (!rep) return
    let v = null
    let rtt = 0
    rep.forEach((x) => {
      if (x.type === 'inbound-rtp' && x.kind === 'video') v = x
      if (x.type === 'candidate-pair' && x.nominated && x.state === 'succeeded') rtt = (x.currentRoundTripTime || 0) * 1000
    })
    if (!v) return
    const prev = this.#last
    this.#last = { ...v, at: performance.now() }
    if (!prev) return
    const secs = (performance.now() - prev.at) / 1000
    const d = (k) => (v[k] || 0) - (prev[k] || 0)
    const got = d('packetsReceived')
    const lost = Math.max(0, d('packetsLost'))
    const emitted = d('jitterBufferEmittedCount')
    const decoded = d('framesDecoded')
    // Your input back on your screen: there and back over the call (the
    // ping), the host waiting for its next frame (half a frame on average)
    // and encoding it, then here everything from its first packet to its
    // decoding. Not counted: the game's own reaction and the screen's.
    if (playing) this.sendData(new TextEncoder().encode(JSON.stringify({ t: performance.now() })), st.live, 'eris-ping')
    const pong = playing && this.#pong && performance.now() - this.#pong.at < 5000 ? this.#pong : null
    const processing = decoded > 0 ? (1000 * d('totalProcessingDelay')) / decoded : 0
    const rt = pong ? pong.ping + 500 / pong.fps + pong.enc + processing : 0
    const out = {
      rt: Math.round(rt),
      lost: got + lost > 0 ? (100 * lost) / (got + lost) : 0,
      fps: v.framesPerSecond || d('framesDecoded') / secs,
      kbps: (d('bytesReceived') * 8) / secs / 1000,
      jb: emitted > 0 ? (1000 * d('jitterBufferDelay')) / emitted : 0,
      freeze: d('freezeCount'),
      player: playing,
    }
    platform && this.sendData(new TextEncoder().encode(JSON.stringify(out)), st.live, 'eris-stats')
    this.playStats = {
      ...out,
      rtt,
      decode: decoded > 0 ? (1000 * d('totalDecodeTime')) / decoded : 0,
      // From a frame's first packet arriving to it being decoded: waiting
      // for the rest of it, the smoothing wait, and decoding.
      processing,
      ping: pong ? Math.round(pong.ping) : 0,
      enc: pong?.enc || 0,
      w: v.frameWidth,
      h: v.frameHeight,
      codec: rep.get(v.codecId)?.mimeType,
      decoder: v.decoderImplementation,
      hw: v.powerEfficientDecoder,
    }
  }

  #reset() {
    if (this.#helperShare) {
      platform.sendHelper('host', { type: 'livekit-off' })
      if (this.#helperShare === 'screen') stream.stopShare()
      this.#helperShare = ''
    }
    clearInterval(this.#statsTimer)
    this.#statsTimer = 0
    this.#last = null
    this.#pong = null
    this.#dataRoom?.off(RoomEvent.DataReceived, this.#onData)
    this.#dataRoom = null
    this.playStats = null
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
    this.tiles = []
    this.shares = []
    this.watching = ''
    this.stage = null
    this.myShare = null
    this.sharing = false
    this.game = false
    for (const t of this.#gameTracks) t.stop()
    this.#gameTracks = []
    this.#gameDeclined = false
  }
}

export const voice = new Voice()

// attach is a Svelte action that shows a video track in an element.
export function attach(node, track) {
  let el = track.attach()
  node.appendChild(el)
  return {
    update(t) {
      // The video list is rebuilt on every change in the call (someone
      // speaking, muting...): re-attaching the same video made it blink.
      if (t === track) return
      track.detach(el)
      el.remove()
      track = t
      el = track.attach()
      node.appendChild(el)
    },
    destroy() {
      track.detach(el)
      el.remove()
    },
  }
}

// Strong noise reduction for the microphone: RNNoise (Xiph's small neural
// network for speech), run in an AudioWorklet on this PC, through
// @sapphi-red/web-noise-suppressor. It plugs into LiveKit as the microphone
// track's processor: what's sent is the cleaned sound.
//
// The filter and its WebAssembly are part of the app's code (the window is a
// local file, where fetching more files can be refused): the worklet is
// shipped next to it, the WebAssembly inlined as base64 (vite.config.js).
// It runs in its own 48 kHz audio engine, the rate RNNoise works at, so
// deafening (which pauses the call's engine) doesn't touch it. About 10 ms
// of delay.
import { RnnoiseWorkletNode } from '@sapphi-red/web-noise-suppressor'
import workletUrl from '@sapphi-red/web-noise-suppressor/rnnoiseWorklet.js?url'
import plainWasm from '@sapphi-red/web-noise-suppressor/rnnoise.wasm?base64'
import simdWasm from '@sapphi-red/web-noise-suppressor/rnnoise_simd.wasm?base64'

// A tiny module that uses SIMD: if it validates, the faster build runs.
const SIMD_TEST = new Uint8Array([0, 97, 115, 109, 1, 0, 0, 0, 1, 5, 1, 96, 0, 1, 123, 3, 2, 1, 0, 10, 10, 1, 8, 0, 65, 0, 253, 15, 253, 98, 11])

let wasm = null
function wasmBinary() {
  if (!wasm) {
    const bin = atob(WebAssembly.validate(SIMD_TEST) ? simdWasm : plainWasm)
    const bytes = new Uint8Array(bin.length)
    for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i)
    wasm = bytes.buffer
  }
  return wasm
}

let ctx = null
let ready = null
export async function engine() {
  if (!ctx || ctx.state === 'closed') {
    ctx = new AudioContext({ sampleRate: 48000, latencyHint: 'interactive' })
    ready = ctx.audioWorklet.addModule(workletUrl)
  }
  await ready
  if (ctx.state === 'suspended') await ctx.resume().catch(() => {})
  return ctx
}

// The leveller's aim and bounds (see #level): speech is brought to about
// TARGET dB (RMS, full scale = 0), never more than MAX_DB louder or MIN_DB
// quieter than the microphone gives it.
const TARGET = -24
const MAX_DB = 18
const MIN_DB = -8
let lastLevelDb = 0 // carried over when the processor restarts (a setting changed)

// MicProcessor is the microphone's LiveKit processor (track.setProcessor):
// Strong noise reduction (RNNoise) when asked, then the leveller, which
// evens out your loudness (Chromium's own automatic gain is off: it kept
// adjusting in the pauses and turned the background up whenever you
// stopped talking), then a gate that lets your
// voice through only while you speak (above the sensitivity) or, with
// push-to-talk, while your key is down; with push-to-mute, while you speak
// and your key isn't down. The gate opens at once and closes
// 300 ms after the last loud moment, so words aren't cut between them.
// PC sound (Dev Notes #220, pcsound.js) mixed into the microphone's track:
// after the noise reduction and the gate, so neither touches the music and
// it doesn't cut out between words. One mix for every live processor (a
// new one is made when the noise setting changes).
let mixNode = null
const live = new Set()
export function setMicMix(node) {
  for (const p of live) p.mix(node)
  mixNode = node
}

export class MicProcessor {
  name = 'eris-mic'
  processedTrack = undefined
  level = -100 // dB, what the microphone hears now (after noise reduction)
  open = true // whether your voice is going out now
  #rnnoise
  #gate // {mode: 'voice' | 'ptt' | 'ptm', threshold: dB, down: bool}
  #src = null
  #mono = null
  #node = null
  #an = null
  #gain = null
  #lvl = null // the leveller's gain
  #lvlDb = lastLevelDb
  #lim = null // a limiter after it: the lift never clips
  #dest = null
  #timer = 0
  #last = 0

  constructor({ rnnoise = false, gate = { mode: 'voice', threshold: -50, down: false } } = {}) {
    this.#rnnoise = rnnoise
    this.#gate = { ...gate }
  }

  get rnnoise() {
    return this.#rnnoise
  }

  // setGate changes the mode, sensitivity or push-to-talk key state at once.
  setGate(g) {
    Object.assign(this.#gate, g)
    this.#tick()
  }

  async init({ track }) {
    const c = await engine()
    this.#src = c.createMediaStreamSource(new MediaStream([track]))
    // One channel from here on. A microphone can open as two (some USB mics
    // and sound cards, some browsers after a back-and-forward): RNNoise
    // cleans only the first, so the second went out silent and everyone
    // heard that person in the left ear only (Dev Notes #159). Mixed down
    // here, and sent as one channel, which plays in both ears.
    this.#mono = c.createGain()
    this.#mono.channelCount = 1
    this.#mono.channelCountMode = 'explicit'
    this.#mono.channelInterpretation = 'speakers'
    this.#src.connect(this.#mono)
    let from = this.#mono
    if (this.#rnnoise) {
      this.#node = new RnnoiseWorkletNode(c, { maxChannels: 1, wasmBinary: wasmBinary() })
      from.connect(this.#node)
      from = this.#node
    }
    this.#an = c.createAnalyser()
    this.#an.fftSize = 1024
    this.#gain = c.createGain()
    this.#lvl = c.createGain()
    this.#lvl.gain.value = 10 ** (this.#lvlDb / 20)
    this.#lim = c.createDynamicsCompressor()
    this.#lim.threshold.value = -3
    this.#lim.knee.value = 0
    this.#lim.ratio.value = 20
    this.#lim.attack.value = 0.002
    this.#lim.release.value = 0.15
    this.#dest = c.createMediaStreamDestination()
    this.#dest.channelCount = 1
    // The meter and the gate read the sound before the leveller, so the
    // sensitivity you set means the same whatever it does.
    from.connect(this.#an)
    from.connect(this.#lvl)
    this.#lvl.connect(this.#lim)
    this.#lim.connect(this.#gain)
    this.#gain.connect(this.#dest)
    live.add(this)
    this.mix(mixNode)
    this.processedTrack = this.#dest.stream.getAudioTracks()[0]
    const buf = new Float32Array(this.#an.fftSize)
    this.#buf = buf
    this.#timer = setInterval(() => this.#tick(), 20)
    this.#tick()
  }

  #buf = null

  #tick() {
    if (!this.#an || !this.#gain) return
    this.#an.getFloatTimeDomainData(this.#buf)
    let sum = 0
    for (const v of this.#buf) sum += v * v
    this.level = 20 * Math.log10(Math.sqrt(sum / this.#buf.length) + 1e-9)
    const now = performance.now()
    let open
    if (this.#gate.mode === 'ptt') open = !!this.#gate.down
    else {
      if (this.level > this.#gate.threshold) this.#last = now
      open = now - this.#last < 300
      if (this.#gate.mode === 'ptm' && this.#gate.down) open = false // push to mute
    }
    this.#level()
    if (open !== this.open) {
      this.open = open
      this.#gain.gain.setTargetAtTime(open ? 1 : 0, this.#gain.context.currentTime, open ? 0.003 : 0.02)
    }
  }

  // #level: the leveller. It moves only while you speak (above your
  // sensitivity, or clearly above silence with push-to-talk), so pauses
  // and background are never turned up. Up slowly (at most 6 dB a
  // second), down quickly (a sudden shout is brought down within a
  // fraction of a second), within MIN_DB..MAX_DB.
  #level() {
    if (!this.#lvl) return
    const floor = this.#gate.mode === 'ptt' ? -50 : Math.max(this.#gate.threshold, -60)
    if (this.level <= floor) return
    const err = TARGET - (this.level + this.#lvlDb)
    const step = Math.max(-1, Math.min(0.12, err * 0.05))
    this.#lvlDb = Math.max(MIN_DB, Math.min(MAX_DB, this.#lvlDb + step))
    lastLevelDb = this.#lvlDb
    this.#lvl.gain.setTargetAtTime(10 ** (this.#lvlDb / 20), this.#lvl.context.currentTime, 0.05)
  }

  // levelDb: the leveller's lift now (dB), for diagnostics.
  get levelDb() {
    return Math.round(this.#lvlDb * 10) / 10
  }

  async restart(opts) {
    await this.destroy()
    await this.init(opts)
  }

  #mixed = null
  mix(node) {
    if (this.#mixed && this.#dest) this.#mixed.disconnect(this.#dest)
    this.#mixed = node && this.#dest ? node : null
    this.#mixed?.connect(this.#dest)
  }

  async destroy() {
    this.mix(null)
    live.delete(this)
    clearInterval(this.#timer)
    this.#timer = 0
    this.#src?.disconnect()
    this.#mono?.disconnect()
    this.#node?.disconnect()
    this.#node?.destroy?.()
    this.#gain?.disconnect()
    this.#lvl?.disconnect()
    this.#lim?.disconnect()
    this.processedTrack?.stop()
    this.#src = this.#mono = this.#node = this.#an = this.#gain = this.#lvl = this.#lim = this.#dest = null
    this.processedTrack = undefined
  }
}

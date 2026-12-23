// Hear how you sound to others (Settings, Voice & video; Dev Notes #327,
// DESIGN.md 16.54): your voice after everything a call does to it (noise
// reduction, the sensitivity gate, levelling), live or recorded and played
// back. In a call it's the very sound the others get; outside one the
// microphone test's. The recording is packed as a call packs it (Opus at a
// call's bitrate), stays in memory and goes when it has played.
import { voice } from './voice.svelte.js'

export const SECONDS = 10
const BPS = 24000 // as in a call (directvoice.svelte.js)

class HearSelf {
  state = $state('') // '', 'live', 'recording' or 'playing'
  left = $state(0) // seconds of recording left
  error = $state('')
  #ours = false // the microphone was opened for this
  #el = null
  #timer = 0
  #rec = null

  async #open() {
    this.error = ''
    this.#ours = !voice.ownSound()
    if (this.#ours) await voice.startMicTest()
    if (voice.ownSound()) return true
    this.error = voice.error || "Your microphone couldn't be opened."
    return false
  }

  #player() {
    this.#el = new Audio()
    const id = voice.devices.audiooutput
    if (id && id !== 'default') this.#el.setSinkId?.(id).catch(() => {})
    return this.#el
  }

  async live() {
    await this.stop()
    if (!(await this.#open())) return
    this.state = 'live'
    const el = this.#player()
    let track = null
    const follow = () => {
      const t = voice.ownSound() // another one when a setting changes, or a call begins
      if (t === track || !t) return
      track = t
      el.srcObject = new MediaStream([t])
      el.play().catch((err) => this.state === 'live' && (this.error = `It couldn't be played (${err.message || err}).`))
    }
    follow()
    this.#timer = setInterval(follow, 300)
  }

  async record() {
    await this.stop()
    if (!(await this.#open())) return
    const parts = []
    const rec = new MediaRecorder(new MediaStream([voice.ownSound()]), { mimeType: 'audio/webm;codecs=opus', audioBitsPerSecond: BPS })
    this.#rec = rec
    rec.ondataavailable = (e) => e.data.size && parts.push(e.data)
    rec.onstop = () => this.#rec === rec && this.#play(new Blob(parts, { type: rec.mimeType }))
    rec.start(250)
    this.state = 'recording'
    this.left = SECONDS
    this.#timer = setInterval(() => --this.left <= 0 && this.played(), 1000)
  }

  // played: enough recorded, let's hear it.
  played() {
    clearInterval(this.#timer)
    if (this.#rec?.state === 'recording') this.#rec.stop()
  }

  async #play(blob) {
    this.#rec = null
    await this.#close() // (the microphone's off while it plays: no echo)
    const url = URL.createObjectURL(blob)
    const el = this.#player()
    const over = () => {
      URL.revokeObjectURL(url)
      if (this.#el === el) (this.#el = null), (this.state = '')
    }
    el.onended = over
    el.onpause = over
    el.onerror = () => ((this.error = "The recording couldn't be played."), over())
    el.src = url
    this.state = 'playing'
    el.play().catch((err) => ((this.error = `It couldn't be played (${err.message || err}).`), over()))
  }

  async #close() {
    if (this.#ours) await voice.stopMicTest()
    this.#ours = false
  }

  async stop() {
    clearInterval(this.#timer)
    const rec = this.#rec
    this.#rec = null
    if (rec?.state === 'recording') rec.stop()
    const el = this.#el
    this.#el = null
    if (el) {
      el.pause()
      el.srcObject = null
    }
    await this.#close()
    this.state = ''
  }
}

export const hearSelf = new HearSelf()

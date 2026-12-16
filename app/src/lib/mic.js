// Our microphone (DESIGN.md 16.41): the browser's own track, with what Eris
// needs on top, in place of LiveKit's (whose library came in only for this).
// The processor is ours too (noise.js, MicProcessor: noise reduction, the
// gate, the leveller, PC sound mixed in); its result is what the call sends.
export class Mic {
  mediaStreamTrack = null
  #processor = undefined

  // open: a microphone with these constraints (getUserMedia's audio ones).
  static async open(constraints) {
    const m = new Mic()
    m.mediaStreamTrack = await Mic.#take(constraints)
    return m
  }

  static async #take(constraints) {
    const s = await navigator.mediaDevices.getUserMedia({ audio: constraints })
    return s.getAudioTracks()[0]
  }

  // Muting switches the microphone's track off: nothing reaches the processor.
  get isMuted() {
    return !!this.mediaStreamTrack && !this.mediaStreamTrack.enabled
  }
  async mute() {
    if (this.mediaStreamTrack) this.mediaStreamTrack.enabled = false
  }
  async unmute() {
    if (this.mediaStreamTrack) this.mediaStreamTrack.enabled = true
  }

  // restartTrack: the microphone opened again (another device, or the
  // browser's own noise suppression on or off), muted as before, with the
  // processor moved over to it.
  async restartTrack(constraints) {
    const muted = this.isMuted
    const next = await Mic.#take(constraints)
    this.mediaStreamTrack?.stop()
    this.mediaStreamTrack = next
    next.enabled = !muted
    if (this.#processor) await this.#processor.restart({ track: next })
  }

  getProcessor() {
    return this.#processor
  }
  async setProcessor(p) {
    await p.init({ track: this.mediaStreamTrack })
    this.#processor = p
  }
  async stopProcessor() {
    const p = this.#processor
    this.#processor = undefined
    await p?.destroy()
  }

  stop() {
    this.#processor?.destroy()
    this.#processor = undefined
    this.mediaStreamTrack?.stop()
  }
}

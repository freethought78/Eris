// PC sound into the call (Dev Notes #220): what this PC plays, mixed into
// our microphone's track (noise.js, setMicMix), in rooms that allow it. It
// goes when our voice goes: muting, deafening or a call that takes turns
// stop both.
//
// The sound comes from the share helper (ptsend -pc-sound), which captures
// everything the PC plays except the Eris app's own sound, so nobody hears
// the call back, as raw 48 kHz stereo 16-bit PCM through the main process.
// A small AudioWorklet turns that PCM into sound in the microphone's audio
// engine (the browser has no way to open the helper's capture directly).
import { platform } from './platform.js'
import { engine, setMicMix } from './noise.js'
// Shipped next to the app's code, like the noise filter's worklet (the
// window is a local file: a module from a data: or blob: URL is refused).
import workletUrl from './pcsound-worklet.js?url'

let loaded = null

export class PcSound {
  #off = null
  #node = null

  // start: the capture, mixed into the microphone; throws with a reason.
  async start(onEnd) {
    if (!platform.pcSound) throw new Error("the browser version can't send your PC's sound")
    const ctx = await engine()
    if (loaded?.ctx !== ctx) loaded = { ctx, p: ctx.audioWorklet.addModule(workletUrl) }
    await loaded.p
    const node = new AudioWorkletNode(ctx, 'pc-sound-feed', { numberOfInputs: 0, outputChannelCount: [2] })
    this.#node = node
    this.#off = platform.onPcSound(
      (b) => {
        const u = b instanceof Uint8Array ? b : new Uint8Array(b)
        node.port.postMessage(u.buffer.slice(u.byteOffset, u.byteOffset + (u.byteLength & ~1)))
      },
      (why) => {
        this.stop()
        onEnd?.(why || 'the sound capture stopped')
      },
    )
    const r = await platform.pcSound(true)
    if (!r?.ok) {
      this.stop()
      throw new Error(r?.error || "your PC's sound couldn't be captured")
    }
    setMicMix(node)
  }

  stop() {
    this.#off?.()
    this.#off = null
    platform.pcSound?.(false)
    if (this.#node) setMicMix(null)
    this.#node?.disconnect()
    this.#node = null
  }
}

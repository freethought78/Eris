// The AudioWorklet for PC sound (pcsound.js): raw PCM in, a track's sound out.
class PcSoundFeed extends AudioWorkletProcessor {
  constructor() {
    super()
    this.buf = new Float32Array(48000 * 2) // 1 s, interleaved stereo
    this.r = 0; this.w = 0; this.n = 0
    this.port.onmessage = (e) => {
      const s = new Int16Array(e.data)
      for (let i = 0; i < s.length; i++) {
        this.buf[this.w] = s[i] / 32768
        this.w = (this.w + 1) % this.buf.length
        if (this.n < this.buf.length) this.n++
        else this.r = (this.r + 1) % this.buf.length // full: drop the oldest
      }
      // Never more than ~200 ms behind: catch up by dropping.
      while (this.n > 48000 * 2 * 0.2) { this.r = (this.r + 2) % this.buf.length; this.n -= 2 }
    }
  }
  process(_in, out) {
    const L = out[0][0], R = out[0][1] || out[0][0]
    for (let i = 0; i < L.length; i++) {
      if (this.n >= 2) {
        L[i] = this.buf[this.r]; R[i] = this.buf[(this.r + 1) % this.buf.length]
        this.r = (this.r + 2) % this.buf.length; this.n -= 2
      } else { L[i] = 0; R[i] = 0 }
    }
    return true
  }
}
registerProcessor('pc-sound-feed', PcSoundFeed)

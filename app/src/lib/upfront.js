import { bridge } from './bridge.js'

// Settings worked out up front (DESIGN.md 15.7): a watcher's app tells the
// sharer's helper about this PC with its offer (viewerSpecs), and answers
// the helper's one line test (LineTest) when it connects; the helper works
// out the stream's settings from both and holds them for the stream.

// viewerSpecs: this PC's screen (device pixels), its refresh, and whether
// its graphics card decodes the stream's H.264.
// busy: what this PC already receives from other shares it watches (kbps).
export async function viewerSpecs(busy = 0) {
  // The desktop app asks Electron for the screen's real pixels (the
  // window's zoom is in devicePixelRatio: a 2560x1440 screen at 97.5% came
  // out as 2496x1404); the browser client works it out.
  const real = await bridge.screenSpecs?.().catch(() => null)
  const dpr = window.devicePixelRatio || 1
  const w = real?.w || Math.round(screen.width * dpr)
  const h = real?.h || Math.round(screen.height * dpr)
  // Measured once for each screen, then remembered (it takes 0.4 s, and the
  // sharer waits for it); measured again meanwhile, for the next time.
  const key = `eris-screen-hz:${w}x${h}`
  const kept = Number(localStorage.getItem(key)) || 0
  const measured = refreshRate().then((r) => {
    if (r) localStorage.setItem(key, String(r))
    return r
  })
  const hz = kept || (await measured) || real?.hz || 0
  const dec = await decoding(Math.min(w, 1920), Math.min(h, 1080), hz || 60)
  const specs = { w, h, hz, hw: dec ? !!dec.powerEfficient : null, cores: navigator.hardwareConcurrency || 0, busy: Math.round(busy) }
  console.info(`stream: this PC: ${w}x${h} at ${hz || '?'} Hz, H.264 decoded on ${specs.hw === null ? '?' : specs.hw ? 'the graphics card' : 'the processor'}, ${specs.cores} cores${busy ? `, already receiving ${(busy / 1000).toFixed(1)} Mbps from other shares` : ''}`)
  return specs
}

const RATES = [24, 30, 48, 50, 60, 72, 75, 85, 90, 100, 120, 144, 165, 170, 180, 200, 240]

// refreshRate: the screen's refresh, from the browser's frame timing (0
// when the window isn't drawn, e.g. minimised).
function refreshRate() {
  return new Promise((res) => {
    const t = []
    const done = setTimeout(() => res(fromTimes(t)), 600)
    const tick = (now) => {
      t.push(now)
      if (t.length >= 25) {
        clearTimeout(done)
        return res(fromTimes(t))
      }
      requestAnimationFrame(tick)
    }
    requestAnimationFrame(tick)
  })
}

function fromTimes(t) {
  if (t.length < 6) return 0
  const d = t.slice(1).map((x, i) => x - t[i]).sort((a, b) => a - b)
  const hz = 1000 / d[Math.floor(d.length / 2)]
  const near = RATES.reduce((a, b) => (Math.abs(b - hz) < Math.abs(a - hz) ? b : a))
  return Math.abs(near - hz) / hz < 0.06 ? near : Math.round(hz)
}

async function decoding(width, height, framerate) {
  const mc = navigator.mediaCapabilities
  if (!mc?.decodingInfo) return null
  const ask = (cfg) => Promise.race([mc.decodingInfo(cfg), new Promise((r) => setTimeout(() => r(null), 800))]).catch(() => null)
  const video = { width, height, bitrate: 12_000_000, framerate }
  return (
    (await ask({ type: 'webrtc', video: { ...video, contentType: 'video/h264;profile-level-id=42e01f;packetization-mode=1' } })) ||
    (await ask({ type: 'media-source', video: { ...video, contentType: 'video/mp4; codecs="avc1.42E01F"' } }))
  )
}

// LineTest receives the helper's line test on the eris-probe channel and
// answers how it arrived: the fastest 200 ms (what the line carries), the
// average, and what was lost.
export class LineTest {
  #send
  #t0 = 0
  #last = 0
  #bytes = 0
  #n = 0
  #top = -1
  #bins = []
  #done = false
  #quiet = 0

  constructor(send) {
    this.#send = send
  }

  take(data) {
    if (this.#done || !(data instanceof ArrayBuffer) || data.byteLength < 5) return
    const b = new DataView(data)
    const now = performance.now()
    if (b.getUint8(0) === 2) return this.#finish()
    if (b.getUint8(0) !== 1 || data.byteLength < 13) return
    if (!this.#n) this.#t0 = now
    this.#n++
    this.#bytes += data.byteLength
    this.#last = now
    this.#top = Math.max(this.#top, b.getUint32(1))
    const i = Math.floor((now - this.#t0) / 50)
    this.#bins[i] = (this.#bins[i] || 0) + data.byteLength
    clearTimeout(this.#quiet)
    this.#quiet = setTimeout(() => this.#finish(), 700)
  }

  #finish() {
    if (this.#done || !this.#n) return
    this.#done = true
    clearTimeout(this.#quiet)
    let peak = 0
    for (let i = 0; i + 4 <= this.#bins.length; i++) {
      let s = 0
      for (let j = i; j < i + 4; j++) s += this.#bins[j] || 0
      peak = Math.max(peak, s)
    }
    const ms = this.#last - this.#t0
    const avg = ms > 0 ? (this.#bytes * 8) / ms : 0 // bits a ms = kbps
    const res = {
      kbps: Math.round(peak ? (peak * 8) / 200 : avg),
      avg: Math.round(avg),
      lost: Math.max(0, 1 - this.#n / (this.#top + 1)),
      n: this.#n,
      ms: Math.round(ms),
    }
    console.info(`stream: line test: ${(res.kbps / 1000).toFixed(1)} Mbps (${(res.avg / 1000).toFixed(1)} on average), ${(100 * res.lost).toFixed(1)}% lost`)
    const out = new TextEncoder().encode(JSON.stringify(res))
    for (let k = 0; k < 3; k++) setTimeout(() => this.#send(out), 30 * k)
  }
}

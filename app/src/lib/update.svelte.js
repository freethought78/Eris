import { bridge } from './bridge.js'

// Speed and time left from byte counts as they arrive (smoothed), for every
// download Eris shows (DESIGN.md 16.40: never silent, always how far and how long).
export class Rate {
  speed = $state(0) // bytes a second
  #t = 0
  #d = 0
  sample(done) {
    const now = performance.now()
    if (!this.#t || done < this.#d) {
      this.#t = now
      this.#d = done
      this.speed = 0
      return
    }
    const dt = (now - this.#t) / 1000
    if (dt < 0.5) return
    const s = (done - this.#d) / dt
    this.speed = this.speed ? this.speed * 0.7 + s * 0.3 : s
    this.#t = now
    this.#d = done
  }
  reset() {
    this.#t = 0
    this.speed = 0
  }
}

// The app's own updates, as the main process reports them (main/updater.js).
class Update {
  state = $state('idle') // idle, dev, checking, latest, available, downloading, ready, error
  version = $state('')
  percent = $state(0)
  error = $state('')
  kind = $state('') // 'code' (a few MB) or 'installer' (a new Electron)
  stage = $state('') // what's downloading: 'Eris' or 'video tools'
  done = $state(0)
  total = $state(0)
  rate = new Rate()

  constructor() {
    bridge.onUpdate?.((s) => this.#set(s))
    bridge.updateStatus?.().then((s) => this.#set(s))
  }

  #set(s) {
    if (s.state !== this.state) console.info(`update: ${s.state}${s.version ? ' ' + s.version : ''}${s.error ? ' (' + s.error + ')' : ''}`)
    if (s.stage !== this.stage) this.rate.reset()
    this.state = s.state
    this.version = s.version || ''
    this.percent = s.percent || 0
    this.error = s.error || ''
    this.kind = s.kind || ''
    this.stage = s.stage || ''
    this.done = s.done || 0
    this.total = s.total || 0
    if (s.state === 'downloading') this.rate.sample(this.done)
  }

  check() {
    bridge.checkUpdate()
  }
  download() {
    bridge.downloadUpdate()
  }
  install() {
    bridge.installUpdate()
  }
}

export const update = new Update()

// The video tools (FFmpeg, Windows only), downloaded once (main/ffmpeg.js).
class VideoTools {
  state = $state('idle') // idle, downloading, unpacking, ready, error
  done = $state(0)
  total = $state(0)
  error = $state('')
  rate = new Rate()
  constructor() {
    bridge.onFfmpeg?.((s) => this.#set(s))
    bridge.ffmpegStatus?.().then((s) => s && this.#set(s))
  }
  #set(s) {
    this.state = s.state
    this.done = s.done || 0
    this.total = s.total || 0
    this.error = s.error || ''
    if (s.state === 'downloading') this.rate.sample(this.done)
  }
}

export const videoTools = new VideoTools()

// For showing them: "12.3 of 80.4 MB · 2.1 MB/s · about 30 s left".
export function howFar(done, total, speed) {
  const mb = (b) => (b / 1e6).toFixed(b < 10e6 ? 1 : 0)
  const parts = [total ? `${mb(done)} of ${mb(total)} MB` : `${mb(done)} MB`]
  if (speed > 0) {
    parts.push(`${mb(speed)} MB/s`)
    if (total > done) {
      const s = Math.max(1, Math.round((total - done) / speed))
      parts.push(s < 60 ? `about ${s} s left` : `about ${Math.round(s / 60)} min left`)
    }
  }
  return parts.join(' · ')
}

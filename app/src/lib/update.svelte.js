import { platform } from './platform.js'
// The app's own updates, as the main process reports them (main/updater.js).
class Update {
  state = $state('idle') // idle, dev, checking, latest, available, downloading, ready, error
  version = $state('')
  percent = $state(0)
  error = $state('')

  constructor() {
    platform.onUpdate?.((s) => this.#set(s))
    platform.updateStatus?.().then((s) => this.#set(s))
  }

  #set(s) {
    if (s.state !== this.state) console.info(`update: ${s.state}${s.version ? ' ' + s.version : ''}${s.error ? ' (' + s.error + ')' : ''}`)
    this.state = s.state
    this.version = s.version || ''
    this.percent = s.percent || 0
    this.error = s.error || ''
  }

  check() {
    platform.checkUpdate()
  }
  download() {
    platform.downloadUpdate()
  }
  install() {
    platform.installUpdate()
  }
}

export const update = new Update()

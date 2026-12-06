// Whether Eris goes around this PC's VPN (DESIGN.md 16.19), worked out the
// same way whatever the VPN: Eris notes the internet address it comes out
// from while no VPN carries the PC's traffic (its home address, kept on this
// PC only), and with a VPN on compares. Coming out from home with a VPN on
// means Eris goes around it; from anywhere else, through it. Checked once a
// session, whenever the network changes, and on request (Settings).
import { platform, isBrowser } from './platform.js'
import { checkNetwork } from './netcheck.svelte.js'

const HOME = 'eris-home-address'

class NetState {
  vpn = $state(null) // main/vpn.js status
  outside = $state('') // the address Eris comes out from now
  mapping = $state('') // easy, strict, unknown (netcheck)
  home = $state(localStorage.getItem(HOME) || '')
  at = $state(0)
  checking = $state(false)
  #conn = null

  // verdict: 'none' (no VPN carries the traffic), 'around' (Eris goes
  // around it), 'through', or 'unknown' (no home address learnt yet).
  get verdict() {
    if (!this.vpn?.active) return 'none'
    if (!this.outside || !this.home) return 'unknown'
    return this.outside === this.home ? 'around' : 'through'
  }

  // watch: called each time a server connection is made (its hello), so
  // the check runs as soon as there's a server to ask, and again after each
  // reconnection (a network change usually causes one).
  watch(conn) {
    if (isBrowser || !platform.vpnStatus) return
    const first = !this.#conn
    this.#conn = conn
    if (first) platform.onNetChange?.(() => this.refresh())
    this.refresh()
  }

  async refresh() {
    if (this.checking || !this.#conn || !platform.vpnStatus) return
    this.checking = true
    try {
      this.vpn = await platform.vpnStatus()
      const r = await checkNetwork(this.#conn).catch(() => null)
      this.outside = r?.outside?.[0] || ''
      this.mapping = r?.mapping || ''
      if (this.vpn && !this.vpn.active && this.outside) {
        this.home = this.outside
        localStorage.setItem(HOME, this.outside)
      }
      this.at = Date.now()
      console.info(`network: ${this.vpn?.active ? `${this.vpn.name} carries the traffic (${this.vpn.adapter})` : 'no VPN in the way'}; Eris ${this.verdict === 'around' ? 'goes around it' : this.verdict === 'through' ? 'goes through it' : this.verdict === 'none' ? 'goes straight out' : "can't tell yet (no home address learnt)"}; router: ${this.mapping}`)
    } finally {
      this.checking = false
    }
  }
}

export const netState = new NetState()

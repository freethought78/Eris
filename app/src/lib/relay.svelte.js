// This PC passing a share it watches on to others in the call (DESIGN.md
// 16.27). The share then comes in through a helper of its own (ptsend -relay,
// front.go): it hands every packet to our app at once and sends it on to
// whoever we serve. Off until who relays for whom is worked out by itself;
// so far only tests (app/test-relay.sh) turn it on.
import { bridge } from './bridge.js'
import { watchers } from './peer.svelte.js'
import { stunFor } from './stream.svelte.js'

class Relay {
  front = false // shares come in through our helper
  on = $state(false) // we pass on what we watch, when asked
  kbps = 0 // the most of our upload that may use (0: as much as fits)
  serving = $state([]) // member ids we pass it on to
  #of = '' // whose share
  #conn = null
  #up = null // (sdp): our helper's offer, to the sharer
  #answer = null // (sdp, error): our helper's answer to our own app

  // through: our app's offer for a share goes to our helper, which asks the
  // sharer itself.
  async through(conn, of, sdp, up, answer) {
    this.#of = String(of)
    this.#conn = conn
    this.#up = up
    this.#answer = answer
    await bridge.startHelper('relay', { kbps: this.kbps })
    bridge.sendHelper('relay', { type: 'front-offer', sdp, url: stunFor(conn) })
  }

  // upAnswer: the sharer's answer; true when it was our helper that asked.
  upAnswer(from, sdp) {
    if (!this.#up || String(from) !== this.#of) return false
    bridge.sendHelper('relay', { type: 'front-up-answer', sdp })
    return true
  }

  // offer: a member of our call asks us for a share we watch.
  offer(conn, from, { of, sdp }) {
    if (!this.on || !this.#up || String(of) !== this.#of || watchers.get(this.#of)?.state !== 'on') return conn.signal(from, { kind: 'relay-answer', of, error: "isn't passing that on" })
    if (!this.serving.includes(from)) this.serving = [...this.serving, from]
    bridge.sendHelper('relay', { type: 'relay-offer', peer: from, sdp, url: stunFor(conn) })
  }

  end(from) {
    if (!this.serving.includes(from)) return
    this.serving = this.serving.filter((x) => x !== from)
    bridge.sendHelper('relay', { type: 'relay-end', peer: from })
  }

  fromHelper(msg) {
    if (msg.type === 'front-answer') this.#answer?.(msg.sdp, msg.error)
    else if (msg.type === 'front-up') this.#up?.(msg.sdp)
    else if (msg.type === 'relay-answer') this.#conn?.signal(msg.peer, { kind: 'relay-answer', of: Number(this.#of), sdp: msg.sdp, error: msg.error })
    else if (msg.type === 'relay-full') {
      // Our upload can't take them (any more): they need someone else.
      this.serving = this.serving.filter((x) => x !== msg.peer)
      this.#conn?.signal(msg.peer, { kind: 'relay-full', of: Number(this.#of) })
    } else if (msg.type === 'error') console.error(`relay: ${msg.error}`)
  }

  // stop: we no longer watch that share, so nor does anyone through us.
  stop(of) {
    if (!this.#up || String(of) !== this.#of) return
    bridge.stopHelper('relay')
    this.#conn = this.#up = this.#answer = null
    this.#of = ''
    this.serving = []
  }
}

export const relay = new Relay()

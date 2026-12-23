// This PC passing a share it watches on to others in the call (DESIGN.md
// 16.27). The share then comes in through a helper of its own (ptsend -relay,
// front.go): it hands every packet to our app at once and sends it on to
// whoever we serve. Who that is, the sharer's app says (feeds.js), and nobody
// else gets it. One share at a time.
import { bridge, isWeb } from './bridge.js'
import { watchers } from './peer.svelte.js'
import { stunFor } from './stream.svelte.js'

const KEY = 'eris-relay' // '1': always; '0': never; none: yes, unless this PC runs a server

class Relay {
  choice = $state('')
  hosting = $state(false) // this PC runs an Eris server: its upload has work already (App.svelte)
  kbps = 0 // the most of our upload that may use (0: as much as fits)
  serving = $state([]) // member ids we pass it on to
  #of = '' // whose share
  #conn = null
  #n = 0
  #ways = new Map() // our app's connections through the helper, by number: {up, answer, lost}
  #allowed = new Set() // who the sharer sent to us
  #running = null
  #run = 0 // the helper's, as a stopped one's last words may come late
  #broken = 0 // until when it isn't tried again, having stopped by itself
  #breaks = 0 // how often it has

  constructor() {
    try {
      this.choice = localStorage.getItem(KEY) || ''
    } catch {}
  }

  get on() {
    return this.choice === '1' || (this.choice !== '0' && !this.hosting)
  }

  choose(on) {
    this.choice = on ? '1' : '0'
    try {
      localStorage.setItem(KEY, this.choice)
    } catch {}
  }

  // can: whether we could pass that share on.
  can(of) {
    return this.on && !isWeb && (!this.#of || this.#of === String(of)) && Date.now() > this.#broken
  }

  // through: our app's offer for a share goes to our helper, which asks for
  // it itself: up(sdp) is its offer; answer(sdp, error) its answer to our app;
  // lost() says it stopped. Returns the number to keep or drop it by.
  through(conn, of, sdp, way) {
    const n = ++this.#n
    this.#of = String(of)
    this.#conn = conn
    this.#ways.set(n, way)
    this.#running ||= bridge.startHelper('relay', { kbps: this.kbps, run: ++this.#run })
    this.#running.then(() => this.#ways.has(n) && bridge.sendHelper('relay', { type: 'front-offer', peer: n, sdp, url: stunFor(conn) }))
    return n
  }

  // upAnswer: whoever gives us the share answered our helper.
  upAnswer(n, sdp) {
    bridge.sendHelper('relay', { type: 'front-up-answer', peer: n, sdp })
  }

  // keep: this is the connection we show now, and what we pass on.
  keep(n) {
    if (!this.#ways.has(n)) return
    for (const o of [...this.#ways.keys()]) if (o !== n) this.#ways.delete(o)
    bridge.sendHelper('relay', { type: 'front-keep', peer: n })
  }

  drop(n) {
    if (!this.#ways.delete(n)) return
    if (this.#ways.size) return bridge.sendHelper('relay', { type: 'front-end', peer: n })
    this.#stop()
  }

  #stop() {
    if (this.#running) bridge.stopHelper('relay')
    this.#running = this.#conn = null
    this.#of = ''
    this.#allowed.clear()
    this.serving = []
  }

  // let, refuse: the sharer sends someone to us, or has them elsewhere now.
  let(conn, from, id) {
    if (conn === this.#conn && String(from) === this.#of) this.#allowed.add(id)
  }

  refuse(conn, from, id) {
    if (conn !== this.#conn || String(from) !== this.#of) return
    this.#allowed.delete(id)
    this.end(id)
  }

  // offer: a member of our call asks us for a share we watch.
  offer(conn, from, { of, sdp }) {
    if (conn !== this.#conn || String(of) !== this.#of || !this.#allowed.has(from) || watchers.get(this.#of)?.state !== 'on') return conn.signal(from, { kind: 'relay-answer', of, error: "isn't passing that on" })
    if (!this.serving.includes(from)) this.serving = [...this.serving, from]
    bridge.sendHelper('relay', { type: 'relay-offer', peer: from, sdp, url: stunFor(conn) })
  }

  end(from) {
    if (!this.serving.includes(from)) return
    this.serving = this.serving.filter((x) => x !== from)
    bridge.sendHelper('relay', { type: 'relay-end', peer: from })
  }

  fromHelper(run, msg) {
    if (run !== this.#run) return
    const way = this.#ways.get(msg.peer)
    const of = Number(this.#of)
    if (msg.type === 'front-answer') way?.answer(msg.sdp, msg.error)
    else if (msg.type === 'front-up') way?.up(msg.sdp)
    else if (msg.type === 'relay-answer') this.#conn?.signal(msg.peer, { kind: 'relay-answer', of, sdp: msg.sdp, error: msg.error })
    else if (msg.type === 'relay-full') {
      // Our upload can't take them (any more): they need someone else.
      this.serving = this.serving.filter((x) => x !== msg.peer)
      this.#allowed.delete(msg.peer)
      this.#conn?.signal(of, { kind: 'relay-room', full: true })
      this.#conn?.signal(msg.peer, { kind: 'relay-full', of })
    } else if (msg.type === 'relay-gone') {
      // They went without a word: the sharer hears there's room again.
      this.serving = this.serving.filter((x) => x !== msg.peer)
      this.#allowed.delete(msg.peer)
      this.#conn?.signal(of, { kind: 'relay-room', gone: msg.peer })
    } else if (msg.type === 'relay-line') this.#conn?.signal(of, { kind: 'relay-room', kbps: msg.kbps })
    else if (msg.type === 'error' || msg.type === 'exit') {
      if (!this.#running) return
      console.error(`relay: stopped (${msg.error || `code ${msg.code}`})`)
      // Shares come in straight again, for a while.
      this.#broken = Date.now() + (this.#breaks++ ? 5 * 60_000 : 20_000)
      const ways = [...this.#ways.values()]
      this.#ways.clear()
      this.#stop()
      for (const w of ways) w.lost()
    }
  }
}

export const relay = new Relay()

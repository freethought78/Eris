// Direct voice (DESIGN.md 16.25, the owner's Option C): every call's voices
// go straight between the PCs in it, one link per pair; no server carries
// any of it, and there's no LiveKit. A pair whose routers can't be got
// through can't hear each other: the call says so on that person, and the
// link is tried again every 30 seconds. (A server switched back to LiveKit
// uses voice.svelte.js's LiveKit path instead.)
//
// Links are set up through the Eris server, like cameras (signal kinds
// dv-offer, dv-answer, dv-no); the PC with the lower member id offers.

const CONNECT_WAIT = 10000 // a link not carrying sound by then has failed
const RETRY = 30000 // a failed link is tried again this long after

export class DirectVoice {
  links = new Map() // member id (string) -> {pc, state: 'connecting'|'on'|'failed', track, timer}
  #signal // (to, data) => send through the Eris server
  #out = null // what we send: a copy of our processed microphone
  #me = ''
  #stun = ''
  #onChange // (id) => the link's state changed (voice.svelte.js re-plans who LiveKit sends us)
  #onTrack // (id, track | null) => their voice, straight from them (or gone)
  #accepts // (id) => whether we're in a direct call with them now
  #bps = 24000 // each link's voice: speech quality; music quality while PC sound is on
  #wanted = new Set()

  constructor({ signal, onChange, onTrack, accepts }) {
    this.#signal = signal
    this.#onChange = onChange
    this.#onTrack = onTrack
    this.#accepts = accepts
  }

  // on: whose voice comes straight to us now.
  on(id) {
    return this.links.get(String(id))?.state === 'on'
  }

  // setOut: the microphone track to send (processed: what others hear),
  // and whether we're sending at all (muted, deafened, waiting our turn).
  setOut(track, sending) {
    if (!track) return
    if (this.#out?.source !== track) {
      const copy = track.clone()
      copy.source = track
      const old = this.#out
      this.#out = copy
      for (const l of this.links.values()) l.sender?.replaceTrack(copy).catch(() => {})
      old?.stop()
    }
    this.#out.enabled = !!sending
  }

  setBitrate(bps) {
    this.#bps = bps
    for (const l of this.links.values()) if (l.sender) this.#rate(l.sender)
  }

  #rate(sender) {
    const p = sender.getParameters()
    if (!p.encodings?.length) p.encodings = [{}]
    p.encodings[0].maxBitrate = this.#bps
    sender.setParameters(p).catch(() => {})
  }

  // want: the members to link with now (the others in our call), as me (our
  // id) through stun. Links to anyone else end.
  want(me, ids, stun) {
    this.#me = String(me)
    this.#stun = stun || ''
    const keep = new Set(ids.map(String))
    this.#wanted = keep
    for (const id of [...this.links.keys()]) if (!keep.has(id)) this.end(id)
    for (const id of keep) {
      if (this.links.has(id) || id === this.#me) continue
      if (Number(this.#me) < Number(id)) this.#offer(id)
      else this.#await(id)
    }
  }

  #pc() {
    return new RTCPeerConnection({ iceServers: this.#stun ? [{ urls: [this.#stun] }] : [] })
  }

  #link(id, pc) {
    const l = { pc, state: 'connecting', track: null, sender: null, timer: 0 }
    this.links.set(id, l)
    l.timer = setTimeout(() => l.state === 'connecting' && this.#fail(id, l, 'not connected in 10 s'), CONNECT_WAIT)
    pc.ontrack = (e) => {
      l.track = e.track
      if (l.state === 'on') this.#onTrack(id, e.track)
    }
    pc.onconnectionstatechange = () => {
      if (this.links.get(id) !== l) return
      const st = pc.connectionState
      if (st === 'connected' && l.state !== 'on') {
        clearTimeout(l.timer)
        l.state = 'on'
        if (l.track) this.#onTrack(id, l.track)
        console.info(`voice: ${id}'s voice comes straight to us now (direct)`)
        this.#onChange(id)
      } else if (st === 'failed' || st === 'closed') this.#fail(id, l, st)
      else if (st === 'disconnected') setTimeout(() => this.links.get(id) === l && pc.connectionState === 'disconnected' && this.#fail(id, l, 'dropped'), 3000)
    }
    return l
  }

  // #await: the other side offers; if nothing comes, the pair stays on LiveKit.
  #await(id) {
    const l = { pc: null, state: 'connecting', track: null, sender: null, timer: 0 }
    this.links.set(id, l)
    l.timer = setTimeout(() => l.state === 'connecting' && this.#fail(id, l, 'no offer came'), CONNECT_WAIT)
  }

  async #ice(pc) {
    await new Promise((res) => {
      if (pc.iceGatheringState === 'complete') return res()
      pc.onicegatheringstatechange = () => pc.iceGatheringState === 'complete' && res()
      setTimeout(res, 3000)
    })
  }

  async #offer(id) {
    const pc = this.#pc()
    const l = this.#link(id, pc)
    try {
      const tr = pc.addTransceiver('audio', { direction: 'sendrecv' })
      l.sender = tr.sender
      if (this.#out) await tr.sender.replaceTrack(this.#out)
      this.#rate(tr.sender)
      await pc.setLocalDescription(await pc.createOffer())
      await this.#ice(pc)
      if (this.links.get(id) !== l) return
      // Each offer has its own number; only the answer carrying it is used
      // (a message can arrive twice: an app connected twice to a server).
      l.n = Math.random().toString(36).slice(2)
      this.#signal(Number(id), { kind: 'dv-offer', sdp: pc.localDescription.sdp, n: l.n })
    } catch (err) {
      this.#fail(id, l, String(err?.message || err))
    }
  }

  // signal: their side of a link (from the Eris server).
  async signal(from, data) {
    const id = String(from)
    if (data.kind === 'dv-no') {
      const l = this.links.get(id)
      if (l) this.#fail(id, l, data.error || 'they use the server for voice')
      return
    }
    if (data.kind === 'dv-offer') {
      const old = this.links.get(id)
      if (old && data.n && old.offerN === data.n) return // the same offer again: answered already
      // (Their offer may come before we've seen them join: accepted if
      // they're in our small call.)
      if (!old && !this.#accepts(id)) return this.#signal(from, { kind: 'dv-no', error: 'not in a direct call with you' })
      if (old) {
        clearTimeout(old.timer)
        old.pc?.close()
      }
      const pc = this.#pc()
      const l = this.#link(id, pc)
      l.offerN = data.n || ''
      try {
        await pc.setRemoteDescription({ type: 'offer', sdp: data.sdp })
        const tr = pc.getTransceivers().find((x) => x.receiver.track.kind === 'audio')
        tr.direction = 'sendrecv'
        l.sender = tr.sender
        if (this.#out) await tr.sender.replaceTrack(this.#out)
        this.#rate(tr.sender)
        await pc.setLocalDescription(await pc.createAnswer())
        await this.#ice(pc)
        if (this.links.get(id) !== l) return
        this.#signal(from, { kind: 'dv-answer', sdp: pc.localDescription.sdp, n: l.offerN })
      } catch (err) {
        this.#fail(id, l, String(err?.message || err))
      }
      return
    }
    if (data.kind === 'dv-answer') {
      const l = this.links.get(id)
      // Only the answer to this link's own offer, once: a repeated or stale
      // one is ignored (it used to tear the link down: 0.16.0).
      if (!l?.pc || l.answered || l.pc.signalingState !== 'have-local-offer' || (data.n && data.n !== l.n)) return
      l.answered = true
      await l.pc.setRemoteDescription({ type: 'answer', sdp: data.sdp }).catch((err) => this.#fail(id, l, String(err?.message || err)))
    }
  }

  // #fail: this pair can't hear each other; tried again in 30 s while
  // they're still in our call.
  #fail(id, l, why) {
    if (this.links.get(id) !== l || l.state === 'failed') return
    clearTimeout(l.timer)
    const was = l.state
    l.state = 'failed'
    l.pc?.close()
    l.pc = null
    if (was === 'on') this.#onTrack(id, null)
    console.info(`voice: no direct link with ${id} (${why}): trying again in 30 s`)
    this.#onChange(id)
    l.timer = setTimeout(() => {
      if (this.links.get(id) !== l || !this.#wanted.has(id)) return
      this.links.delete(id)
      if (Number(this.#me) < Number(id)) this.#offer(id)
      else this.#await(id)
      this.#onChange(id)
    }, RETRY)
  }

  end(id) {
    const l = this.links.get(id)
    if (!l) return
    clearTimeout(l.timer)
    l.pc?.close()
    this.links.delete(id)
    if (l.state === 'on') this.#onTrack(id, null)
    this.#onChange(id)
  }

  // relink: new links (a network changed: ours, or only theirs with id),
  // straight away rather than waiting for the old ones to fail.
  relink(id) {
    const ids = id ? [String(id)].filter((x) => this.links.has(x)) : [...this.links.keys()]
    for (const x of ids) this.end(x)
    this.want(this.#me, [...this.#wanted], this.#stun)
  }

  stop() {
    for (const id of [...this.links.keys()]) this.end(id)
    this.#out?.stop()
    this.#out = null
  }

  // counts: for the diagnostics.
  counts() {
    let on = 0
    let failed = 0
    let connecting = 0
    for (const l of this.links.values()) l.state === 'on' ? on++ : l.state === 'failed' ? failed++ : connecting++
    return { on, failed, connecting }
  }
}

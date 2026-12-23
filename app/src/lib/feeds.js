// Who feeds whom (DESIGN.md 16.27): the sharer's app decides where each
// watcher of its share gets it from, since everyone asks it first and it
// knows who plays. The rules are the owner's:
//
// - Whoever has a controller gets it straight from us, always.
// - While anyone plays, we send to nobody else: the players pass it on to the
//   others, and those to each other, any number of steps, evenly spread.
// - With nobody playing, we send to as many as our line carries at full
//   quality, the best connections first; the others get it from them.
//
// Nobody is moved before what they get now has a successor: they're asked to
// ask again, and keep what they have until the new picture is there.
//
// Plain logic, no connections of its own (test-feeds.mjs runs it with made-up
// members): send(id, data) reaches a member's app, direct(id, offer) has our
// helper answer them, end(id) has it stop sending to them.

const AVOID = 120_000 // ms: whoever couldn't serve someone isn't tried for them again
const FULL = 120_000 // ...and a full upload isn't asked for one more
const MOVE = 45_000 // a move that hasn't been heard of again by then is forgotten (their app gives up after 40 s)
const AGAIN = 10_000 // ...unless nobody else can, after this long
const DOUBT = 10_000 // someone lost it at whoever fed them: those who got it from there aren't sent anyone for this long
const GRACE = 8_000 // someone starts playing: how long the others may still get it from us while they're moved
const TEST = 8_000 // the first watcher's line test is waited for this long at most
const US = 0

export class Feeds {
  cap = 1 // how many our own line carries at full quality
  #known = 0 // from when on we count on knowing our line (Infinity: nobody has asked yet)
  #best = 0 // the most our picture took, kbps
  #m = new Map() // member id -> what we know of them as a watcher
  #over = 0 // since when we send to more than we should
  #o

  constructor({ send, direct, end, players = () => new Set(), here = () => true, changed = () => {}, log = () => {}, now = Date.now }) {
    this.#o = { send, direct, end, players, here, changed, log, now }
    this.#known = Infinity
  }

  get size() {
    return this.#m.size
  }

  // list: who gets it from whom (0: from us), for the tests and the log.
  get list() {
    return [...this.#m.values()].map((w) => ({ id: w.id, from: w.on ? w.from : null, waiting: w.waiting, serves: this.#load(w.id) }))
  }

  // settled: our picture's bitrate and what the line was tested at. Half the
  // line is for the pictures, as for one watcher (helper upfront.go).
  settled(kbps, line) {
    this.#known = 0
    this.#best = Math.max(this.#best, kbps)
    this.cap = Math.max(1, line > 0 ? Math.floor((0.5 * line) / this.#best + 0.02) : 1)
  }

  // ask: someone wants our share. can: they can pass it on as they are; able:
  // they could if asked to; lost: who couldn't give it to them (any more).
  ask(id, offer) {
    const w = this.#m.get(id) || { id, on: false, from: null, next: null, not: new Map(), line: 0, full: 0, moving: 0, waiting: false, direct: false, asked: 0 }
    this.#m.set(id, w)
    w.can = !!offer.can
    w.able = !!offer.able
    if (offer.lost) this.#lost(w, offer.lost)
    const g = this.#pick(w)
    this.#leaveNext(w, g)
    w.waiting = g === null
    w.next = g
    w.moving = this.#o.now() + MOVE
    if (g === null) {
      w.moving = 0
      const plays = this.#o.players().size > 0
      this.#o.send(id, { kind: 'watch-wait', plays, test: !plays && this.#testing() })
      this.#o.log(`${id} waits: ${!plays && this.#testing() ? 'our line is being tested' : 'nobody has room to pass it on'}`)
      this.arrange()
    } else if (g === US) {
      w.direct = true
      if (this.#known === Infinity) this.#known = this.#o.now() + TEST
      this.#o.direct(id, offer)
    } else {
      this.#o.send(g, { kind: 'relay-for', id })
      this.#o.send(id, { kind: 'watch-from', from: g })
      this.#o.log(`${id} is to get it from ${g}`)
    }
  }

  // got: their picture is there, from us or someone else (or still, when a
  // move came to nothing: lost says who couldn't).
  got(id, { from = US, lost = 0 } = {}) {
    const w = this.#m.get(id)
    if (!w) return
    const was = w.from
    const first = !w.on
    if (lost) this.#avoid(w, lost)
    // From someone we no longer meant them to get it from (an answer that took
    // long): it could even go round in a circle. They ask again.
    if (from !== US && from !== w.next && from !== was) {
      this.#leave(from, id)
      return this.#move(w, { lost: from })
    }
    this.#leaveNext(w, from)
    Object.assign(w, { on: true, from, next: null, moving: 0, waiting: false })
    if (was && was !== from) this.#leave(was, id, true)
    if (w.old && w.old !== from) this.#leave(w.old, id, true)
    w.old = null
    if (from !== US && w.direct) {
      w.direct = false
      this.#o.end(id)
    }
    if (first) this.#o.changed(id, true)
    if (first || was !== from) this.#o.log(`who feeds whom: ${this.say()}`)
    this.arrange()
  }

  // gone: they stopped watching, or left.
  gone(id) {
    const w = this.#m.get(id)
    if (!w) return
    this.#m.delete(id)
    for (const g of new Set([w.from, w.next, w.old])) if (g) this.#leave(g, id, g !== w.next)
    if (w.direct) this.#o.end(id)
    for (const c of this.#m.values()) {
      if (c.from !== id && c.next !== id) continue
      // Whoever got it from them asks again at once.
      if (c.from === id) c.from = null
      if (c.next === id) c.next = null
      this.#move(c, { lost: id })
    }
    if (w.on) this.#o.changed(id, false)
    this.arrange()
  }

  // room: a relay's word on its own upload.
  // gone: someone they served went without a word.
  room(id, { full = false, kbps = 0, gone = 0 } = {}) {
    const w = this.#m.get(id)
    if (!w) return
    const g = this.#m.get(gone)
    if (g?.from === id) {
      g.from = null // (if they're there after all, they ask again themselves)
      this.#free(id, gone)
    }
    if (kbps) w.line = kbps
    if (full) w.full = this.#o.now() + FULL
    else this.arrange()
  }

  // arrange moves whoever isn't where the rules want them, a few at a time.
  arrange() {
    const now = this.#o.now()
    for (const id of [...this.#m.keys()]) if (!this.#o.here(id)) return this.gone(id)
    const ws = [...this.#m.values()]
    const plays = this.#o.players()
    for (const w of ws) if (w.moving && w.moving < now) Object.assign(w, { moving: 0, next: null })
    for (const w of ws) if (plays.has(w.id) && w.on && w.from !== US && !w.moving) this.#move(w)
    let wanted = false
    for (const w of ws) {
      if (!w.waiting) continue
      if (this.#pick(w) !== null) this.#move(w)
      else wanted = true
    }
    const allowed = plays.size ? 0 : this.cap
    const ours = ws.filter((w) => w.on && w.from === US && !plays.has(w.id))
    let over = ours.length - allowed
    if (over > 0) {
      // The best stay with us; one at a time for each who can pass it on.
      let slots = Math.max(1, ws.filter((w) => this.#gives(w)).length) - ws.filter((w) => w.moving && w.on).length
      ours.sort((a, b) => a.can - b.can || a.line - b.line || b.id - a.id)
      for (const w of ours) {
        if (over <= 0 || slots <= 0) break
        if (w.moving) over--
        else if (this.#pick(w, true) !== null) this.#move(w), over--, slots--
        else wanted = true
      }
    }
    // While someone plays we send to nobody else, also when nobody can take
    // the others over: their game comes first.
    if (over <= 0 || !plays.size) this.#over = 0
    else if (!this.#over) this.#over = now
    else if (now - this.#over > GRACE) for (const w of ours) if (!w.moving) this.#stop(w)
    // Nobody who could: someone whose share doesn't come in the way it takes
    // is asked to have it so. A player first: they're the first tier.
    if (wanted && !ws.some((w) => w.moving && w.can)) {
      const w = ws
        .filter((w) => w.on && !w.waiting && !w.moving && w.able && !w.can && w.from === US && w.asked < now - 60_000)
        .sort((a, b) => plays.has(b.id) - plays.has(a.id) || b.line - a.line)[0]
      if (w) {
        w.asked = now
        this.#move(w, { front: true })
      }
    }
  }

  clear() {
    this.#m.clear()
    this.cap = 1
    this.#known = Infinity
    this.#best = 0
    this.#over = 0
  }

  say() {
    return this.list.map((w) => `${w.id} from ${w.waiting ? 'nobody yet' : w.from === US ? 'us' : (w.from ?? '...')}`).join(', ')
  }

  // #move asks someone to ask us again, keeping what they have until then.
  #move(w, more = {}) {
    w.moving = this.#o.now() + MOVE
    w.waiting = false
    if (more.lost) this.#avoid(w, more.lost)
    this.#o.send(w.id, { kind: 'watch-move', ...more })
  }

  // #stop: they don't get it from us any more, and nobody else can give it to
  // them for now: they wait, and so does whoever got it from them.
  #stop(w) {
    Object.assign(w, { from: null, next: null, waiting: true, direct: false })
    this.#o.end(w.id)
    this.#o.send(w.id, { kind: 'watch-wait', stopped: true, plays: true })
    this.#o.log(`${w.id} waits: someone plays, and nobody has room to pass it on`)
    for (const c of this.#m.values()) if (c.from === w.id) (c.from = null), this.#move(c, { lost: w.id })
  }

  #avoid(w, g) {
    w.not.set(g, this.#o.now() + AVOID)
  }

  // #lost: g can't give it to them, or no longer does.
  #lost(w, g) {
    this.#avoid(w, g)
    if (w.from !== g) return
    w.from = null
    w.old = g // (what still comes goes on until there's better)
    const giver = this.#m.get(g)
    // Not for want of room: something's wrong there, for others too perhaps.
    if (giver && giver.full <= this.#o.now()) giver.doubt = this.#o.now() + DOUBT
  }

  // #doubtful: it may have stopped coming to them, or on the way to them.
  #doubtful(w) {
    const now = this.#o.now()
    let n = 0
    for (let x = w; x && n < 100; x = this.#m.get(x.from), n++) if ((x.doubt || 0) > now) return true
    return false
  }

  // #free: g has room again, also for those it had none for.
  #free(g, but) {
    const w = this.#m.get(g)
    if (w) w.full = 0
    for (const x of this.#m.values()) if (x.id !== but) x.not.delete(g)
  }

  #leaveNext(w, now) {
    if (w.next && w.next !== now && w.next !== w.from) this.#leave(w.next, w.id)
  }

  // #leave: id isn't to get it from g (any more). fed: they did until now.
  #leave(g, id, fed = false) {
    this.#o.send(g, { kind: 'relay-not', id })
    if (fed) this.#free(g, id)
  }

  #gives(w) {
    return w.on && w.can && w.from !== null && w.full <= this.#o.now()
  }

  #load(g) {
    let n = 0
    for (const w of this.#m.values()) if (w.from === g || w.next === g) n++
    return n
  }

  #depth(w) {
    let n = 0
    for (let x = w; x?.from && n < 100; x = this.#m.get(x.from)) n++
    return n
  }

  // #below: whether a gets it, or is about to, through b.
  #below(a, b, seen = new Set()) {
    if (a === b) return true
    const w = this.#m.get(a)
    if (!w || seen.has(a)) return false
    seen.add(a)
    return !!(w.from && this.#below(w.from, b, seen)) || !!(w.next && this.#below(w.next, b, seen))
  }

  // #testing: our line is being tested with the first watcher. Anyone else's
  // picture on it meanwhile would make it look worse than it is.
  #testing() {
    return this.#known !== Infinity && this.#known > this.#o.now()
  }

  // #pick: whom they get it from: us (0), a member, or null (nobody can now).
  #pick(w, notUs = false) {
    const now = this.#o.now()
    const plays = this.#o.players()
    if (plays.has(w.id)) return US
    if (!notUs && !plays.size) {
      let n = 0
      for (const o of this.#m.values()) if (o !== w && (o.next === US || (o.from === US && o.on))) n++
      if (n && this.#testing()) return null
      if (n < this.cap) return US
    }
    let best = null
    let score = Infinity
    for (const g of this.#m.values()) {
      if (g === w || !this.#gives(g) || this.#doubtful(g) || this.#below(g.id, w.id)) continue
      // Trying whether an upload has room for one more takes seconds, one after
      // the other: whoever comes meanwhile is sent to someone else, or waits
      // until this one can pass it on too. So it doubles with every round.
      if ([...this.#m.values()].some((o) => o !== w && o.next === g.id)) continue
      // Whoever couldn't give it to them comes last, and not at once again.
      const not = (w.not.get(g.id) || 0) - now
      if (not > (w.on && w.from !== null ? 0 : AVOID - AGAIN)) continue
      // The fewest to feed first; of those, the fewest steps from us (a step
      // counts half as much as one more to feed); then the best line.
      const s = this.#load(g.id) - (w.from === g.id || w.next === g.id ? 1 : 0) + 0.5 * this.#depth(g) - Math.min(0.4, g.line / 250_000) + (not > 0 ? 1000 : 0)
      if (s < score) (score = s), (best = g.id)
    }
    if (best !== null) return best
    return notUs || plays.size ? null : US
  }
}

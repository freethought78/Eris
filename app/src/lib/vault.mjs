// A server's vault as one member's app has it (DESIGN.md 16.63): the
// community's record and each private room's (record.mjs), the keys that open
// them, and locking and opening what's said there (crypt.mjs). The server is
// asked for sealed things only, and nothing it says is believed that the
// records don't show.
//
// No interface in here, so tests and bots use the very same (test-vault.mjs).
// host: what it's part of (conn.svelte.js):
//   api(method, path, body) -> {status, json}
//   me() -> the account's crypt.mjs person, before() -> those of its replaced keys
//   you() -> our member {id, role}, rooms(), members(): as the server lists them
//   everyone() -> what the server's everyone role gives that counts in the record: {can, inv}
//   get(name), set(name, value): kept on this PC
//   changed(): something can be opened, or sent, that couldn't before
import * as C from './crypt.mjs'
import * as R from './record.mjs'

const PRIVATE = new Set(['list', 'password'])
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
export const isLocked = (t) => typeof t === 'string' && t.startsWith('e1.')

export class Vault {
  // off: this server has no record yet; waiting: no key yet; open; bad: see problem.
  state = 'off'
  problem = ''
  warning = '' // something odd that doesn't stop us
  #h
  #ahead = null // the furthest anyone's message says the community's record goes: {seq, by}
  #sp = new Map() // space -> {st, keys: Map(epoch -> key), have: Set(pub), last}
  #busy = Promise.resolve()
  #again = 0
  #closed = false
  #doors = new Map() // room id -> the person made from its password
  #made = new Map() // room id -> {door, allowed}: rooms made here, their record still to start
  #seen = new Map() // room id -> Map(message's own mark -> message id): a message shown twice is a copy
  slow = 1 // (tests: 0) what's everybody's job is done by whoever's first, after a random moment

  constructor(host) {
    this.#h = host
  }

  close() {
    this.#closed = true
  }
  kept = (name) => this.#h.get(name)

  #space(name) {
    if (!this.#sp.has(name)) {
      const kept = this.#h.get('vault:' + name)
      const old = kept?.space === name && kept.rules !== R.RULES ? { seq: kept.seq, head: kept.head } : null
      this.#sp.set(name, { st: kept?.space === name && !old ? kept : R.blank(name), old, keys: new Map(), have: new Set() })
    }
    return this.#sp.get(name)
  }
  get community() {
    return this.#space(R.COMMUNITY).st
  }
  get private() {
    return this.community.mode === 'private'
  }
  room(id) {
    return this.#space(R.roomSpace(id)).st
  }
  // may: what the community's record lets us do.
  async may(what) {
    return R.can(this.community, (await this.#h.me()).pub, what)
  }

  // --- Keeping up with the server ---

  // sync: what's new, one at a time. on: the server says it has a record.
  sync(on = true) {
    return (this.#busy = this.#busy.then(() => (this.#closed ? null : this.#sync(on))).catch((err) => this.#broke(err)))
  }
  #broke(err) {
    if (this.#closed) return
    console.warn(`vault: ${err?.message || err}`)
    if (err?.name === 'NotSupportedError') (this.state = 'waiting'), (this.problem = "This browser is too old to open locked messages: update it, or use the Eris app.")
    if (err?.record) (this.state = 'bad'), (this.problem = err.message)
    this.#h.changed()
  }
  #soon(why, ms = 300 + Math.random() * 2500) {
    if (this.#again) return
    this.#again = setTimeout(() => ((this.#again = 0), this.sync()), ms * this.slow)
    this.#again?.unref?.()
  }

  async #sync(on) {
    const me = await this.#h.me()
    const c = this.#space(R.COMMUNITY)
    if (!this.#h.get('old')) this.#h.set('old', this.#h.rooms().filter((r) => PRIVATE.has(r.private)).map((r) => r.id))
    if (!on && !c.st.seq) {
      if (this.#h.you()?.role !== 'owner') return this.#set('off')
      await this.#found()
      on = true
    }
    if (!(await this.#read([R.COMMUNITY]))) return
    if (!c.st.seq) return this.#set('off')
    if (!c.st.people[me.pub] && !(await this.#join())) return
    // Members of private rooms who left the community leave those too, and
    // rooms get their records.
    // (Also of rooms that were private: whether they really were opened.)
    const rooms = this.#h.rooms().filter((r) => r.access && r.private !== 'dm' && (PRIVATE.has(r.private) || this.room(r.id).seq))
    if (rooms.length) await this.#read(rooms.map((r) => R.roomSpace(r.id)))
    for (const r of rooms) if (PRIVATE.has(r.private)) await this.#roomDuty(r, me)
    // Someone's message says there's more to the record than this server
    // shows us: it may be keeping something from us.
    const a = this.#ahead
    this.warning = a && a.seq > c.st.seq ? `${this.#h.members().find((m) => m.id === a.by)?.name || 'Someone'}'s Eris has seen more of this server's record of who belongs to it than the server shows you. It may be keeping something back, such as that someone was removed.` : this.warning.startsWith('This server shows') ? this.warning : ''
    if (await this.#goodbyes(c, me)) return
    await this.#duty(c, me)
    this.#set(c.keys.has(c.st.epoch) ? 'open' : 'waiting')
  }
  #set(state) {
    this.state = state
    if (state === 'open' || state === 'off') this.problem = ''
    this.#h.changed()
  }

  // #read: the newest of these spaces from the server.
  async #read(spaces, as = [], late = false) {
    const me = await this.#h.me()
    const old = await this.#h.before()
    const q = new URLSearchParams(spaces.map((s) => [s, String(this.#space(s).st.seq)]))
    for (const p of [...as, ...old]) q.append('as', p.pub)
    const r = await this.#h.api('GET', '/api/vault?' + q)
    if (r.status !== 200) return false
    for (const name of spaces) {
      const got = r.json[name]
      if (!got) continue
      const sp = this.#space(name)
      if (got.seq < Math.max(sp.st.seq, sp.old?.seq || 0)) throw Object.assign(new Error('This server now shows an older record of who belongs to it than it did before. It may have been put back from a backup, or someone may have tampered with it.'), { record: true })
      try {
        sp.st = await R.follow(sp.st, got.entries, name === R.COMMUNITY ? null : { ...this.community, latest: late })
      } catch (err) {
        if (err.behind && !late) {
          await this.#read([R.COMMUNITY])
          return this.#read(spaces, as, true)
        }
        throw Object.assign(new Error(`This server's record of who belongs to it doesn't add up (${err.message}). Someone may have tampered with it.`), { record: true })
      }
      // Read anew by newer rules: it has to be the very record we had before.
      if (sp.old?.seq && sp.st.hashes[sp.old.seq] && sp.st.hashes[sp.old.seq] !== sp.old.head.slice(0, 12)) throw Object.assign(new Error("This server now shows another record of who belongs to it than it did before. Someone may have tampered with it."), { record: true })
      sp.old = null
      if (name !== R.COMMUNITY && sp.st.seq && sp.st.community !== this.community.id) throw Object.assign(new Error("A private room's record belongs to another server."), { record: true })
      if (got.entries.length) this.#h.set('vault:' + name, sp.st)
      // (There may be several of one: only the one the record names is right.)
      const wrong = new Set()
      for (const b of got.boxes) {
        if (sp.keys.has(b.epoch)) continue
        const who = [me, ...as, ...old].find((p) => p.pub === b.pub)
        const key = who && (await C.openFrom(who, this.#where('seal', sp, b.epoch), b.box).catch(() => null))
        if (key && (await C.keyId(key)) === sp.st.ids[b.epoch]) sp.keys.set(b.epoch, key)
        else if (b.pub === me.pub && b.epoch === sp.st.epoch) wrong.add(b.epoch)
      }
      for (const ch of [...got.chains].sort((a, b) => b.epoch - a.epoch)) {
        if (!sp.keys.has(ch.epoch) || sp.keys.has(ch.epoch - 1)) continue
        const key = await C.unlock(sp.keys.get(ch.epoch), this.#where('chain', sp, ch.epoch), ch.data).catch(() => null)
        if (key && (await C.keyId(key)) === sp.st.ids[ch.epoch - 1]) sp.keys.set(ch.epoch - 1, key)
      }
      // Only wrong ones of the key in use: they go, and whoever has the right
      // one sees we lack it.
      for (const e of wrong) if (!sp.keys.has(e)) await this.#h.api('POST', '/api/vault/' + name, { drop: e })
    }
    return true
  }
  #where(what, sp, epoch) {
    return `eris-${what}-v1|${sp.st.id}|${sp.st.space}|${epoch}`
  }

  // #write: entries for one space, worked out by plan(state, add) from how it
  // stands, with keys to go with them; done again when someone else was
  // first. plan gives false when there's nothing left to do.
  async #write(name, plan) {
    const me = await this.#h.me()
    const sp = this.#space(name)
    for (let i = 0; i < 6; i++) {
      let st = sp.st
      const out = { entries: [], boxes: [], chain: null, keys: new Map() }
      const outer = name === R.COMMUNITY ? null : this.community
      const add = async (type, fields) => {
        const e = await R.make(st, me, type, fields)
        st = await R.add(st, e, outer, true)
        out.entries.push(e)
        return st
      }
      if ((await plan(st, add, out)) === false) return false
      if (!out.entries.length && !out.boxes.length) return false
      const r = await this.#h.api('POST', '/api/vault/' + name, { entries: out.entries, boxes: out.boxes, chain: out.chain })
      if (r.status === 200) {
        sp.st = st
        if (out.entries.length) this.#h.set('vault:' + name, st)
        for (const [e, k] of out.keys) sp.keys.set(e, k)
        for (const b of out.boxes) sp.have.add(b.pub)
        return true
      }
      if (r.status !== 409) throw new Error(r.json?.error || `the server answered ${r.status}`)
      await sleep(30 + Math.random() * 200)
      await this.#read(name === R.COMMUNITY ? [name] : [R.COMMUNITY, name])
    }
    throw new Error('the server is too busy: try again')
  }

  // #newKey: the next key, sealed for everyone in (and for invites that are
  // still good), as part of a plan.
  async #newKey(sp, st, add, out) {
    const key = C.newKey()
    const epoch = st.epoch + 1
    const before = out.keys.get(st.epoch) || sp.keys.get(st.epoch)
    const chained = epoch === 1 || (!st.unlink && !!before)
    if (epoch > 1 && !chained && !st.unlink) throw new Error("we don't have the key before it")
    st = await add('key', { epoch, id: await C.keyId(key), chained })
    out.keys.set(epoch, key)
    if (epoch > 1 && chained) out.chain = { epoch, data: await C.lock(key, `eris-chain-v1|${st.id}|${st.space}|${epoch}`, before) }
    out.boxes.push(...(await this.#boxes(st, epoch, key, this.#holders(st))))
    return st
  }
  #holders(st) {
    const now = Date.now() / 1000
    return [...Object.entries(st.people), ...Object.entries(st.invites).filter(([, i]) => !i.until || i.until > now)].map(([pub, p]) => ({ pub, box: p.box }))
  }
  async #boxes(st, epoch, key, who) {
    const out = []
    for (const p of who) out.push({ epoch, pub: p.pub, box: await C.sealTo(p.box, `eris-seal-v1|${st.id}|${st.space}|${epoch}`, key).catch(() => null) })
    return out.filter((b) => b.box)
  }

  // #found: the community's record starts, by its owner's app: the members
  // the server had keep their place.
  async #found() {
    const known = this.#h.members().map((m) => m.key).filter(Boolean)
    await this.#write(R.COMMUNITY, async (st, add, out) => {
      if (st.seq) return false
      const me = await this.#h.me()
      st = await add('found', { box: me.box, mode: this.#h.inviteOnly?.() ? 'private' : 'public', known: known.filter((k) => k !== me.pub) })
      st = await this.#newKey(this.#space(R.COMMUNITY), st, add, out)
      if (st.mode !== 'public') return
      st = await this.#openLink(st, add, out)
      const all = this.#h.everyone?.()
      if (all?.can.length) await add('grant', { who: '*', ...all })
    }).catch(async (err) => {
      // (Another device of theirs was first.)
      if (!(await this.#read([R.COMMUNITY])) || !this.community.seq) throw err
    })
  }
  // #openLink: a public community's link: an invite without end, its secret
  // locked for the members, so any of them can pass it on.
  async #openLink(st, add, out) {
    const secret = C.random(32)
    const inv = await C.invitePerson(secret)
    const key = out.keys.get(st.epoch) || this.#space(R.COMMUNITY).keys.get(st.epoch)
    st = await add('invite', { pub: inv.pub, box: inv.box, link: `${st.epoch}.${await C.lock(key, 'eris-link-v1|' + st.id, secret)}` })
    out.boxes.push(...(await this.#boxes(st, st.epoch, key, [inv])))
    return st
  }

  // #join: into the community: with the invite we came with, or, into a
  // public one, just so. true when we're in.
  async #join() {
    const me = await this.#h.me()
    const secret = this.#h.get('invite')
    const inv = secret ? await C.invitePerson(C.unb64(secret)) : null
    const sp = this.#space(R.COMMUNITY)
    if (sp.st.past[me.pub]?.now) {
      this.problem = "Your account has a new key, made on another device: link this one again (Settings, Your account)."
      this.#set('waiting')
      return false
    }
    if (inv) await this.#read([R.COMMUNITY], [inv])
    const use = inv && sp.st.invites[inv.pub]
    if (!use && !(sp.st.waiting?.[me.pub] || sp.st.mode === 'public')) {
      this.problem = 'This is a private server: to read it, open an invite link made for you by someone who may invite.'
      this.state = 'waiting'
      this.#h.changed()
      return false
    }
    await this.#write(R.COMMUNITY, async (st, add, out) => {
      if (st.people[me.pub]) return false
      const via = inv && st.invites[inv.pub] ? { via: inv.pub, proof: await inv.sign(R.joinWords(st.id, me.pub, me.box)) } : {}
      st = await add('join', { box: me.box, ...via })
      if (sp.keys.has(st.epoch)) out.boxes.push(...(await this.#boxes(st, st.epoch, sp.keys.get(st.epoch), [me])))
    })
    this.#h.set('invite', null)
    return true
  }

  // #goodbyes: those whose day to leave has come are out, said by whoever is
  // here first (they signed that they want to). true: that's us.
  async #goodbyes(sp, me) {
    const due = (st) => Object.entries(st.people).filter(([, p]) => p.leaving && p.leaving <= Date.now() / 1000).map(([k]) => k)
    if (!due(sp.st).length) return false
    const mine = due(sp.st).includes(me.pub)
    if (!mine) await sleep(Math.random() * 1500 * this.slow)
    await this.#write(R.COMMUNITY, async (st, add) => {
      for (const who of due(st).sort((a) => (a === me.pub ? 1 : -1)).slice(0, 10)) st = await add('left', { who })
    }).catch((err) => console.warn(`vault: noting who left: ${err.message}`)) // (the next time, then)
    if (mine && sp.st.people[me.pub]) return false
    if (mine) this.close()
    return mine
  }

  // #duty: what's anybody's job who has the key: a new one when one is due,
  // and handing it to those in who haven't got it.
  async #duty(sp, me) {
    const st = sp.st
    if (!st.people[me.pub] || !sp.keys.has(st.epoch)) return
    const now = performance.now()
    const have = await this.#h.api('GET', `/api/vault/${st.space}/have?epoch=${st.epoch}`)
    if (have.status !== 200) return
    sp.have = new Set(have.json)
    const lacking = this.#holders(st).filter((p) => !sp.have.has(p.pub))
    if (!st.stale && !lacking.length) return (sp.due = 0)
    if (!sp.due) sp.due = now + (300 + Math.random() * 2500) * this.slow
    if (now < sp.due) return this.#soon('duty', (sp.due - now) / (this.slow || 1) + 20)
    sp.due = 0
    if (st.stale) return this.#rotate(st.space)
    await this.#write(st.space, async (s, add, out) => {
      out.boxes.push(...(await this.#boxes(s, s.epoch, sp.keys.get(s.epoch), this.#holders(s).filter((p) => !sp.have.has(p.pub)))))
    })
  }
  #rotate(space) {
    const sp = this.#space(space)
    return this.#write(space, async (st, add, out) => {
      if (!st.stale) return false
      st = await this.#newKey(sp, st, add, out)
      // Gone public: there's a link for everyone again.
      if (space === R.COMMUNITY && st.mode === 'public' && !Object.values(st.invites).some((i) => i.link)) {
        if (R.isAdmin(st, (await this.#h.me()).pub)) await this.#openLink(st, add, out)
      }
    })
  }

  // --- Private rooms ---

  async #roomDuty(r, me) {
    const name = R.roomSpace(r.id)
    const sp = this.#space(name)
    const com = this.community
    const you = this.#h.you()
    const pubOf = (id) => {
      const k = this.keyOf(id)
      return k && com.people[k] ? { pub: k, box: com.people[k].box } : null
    }
    if (!sp.st.seq) {
      // Its record is started by whoever made it.
      if (!(r.owner ? r.owner === you?.id : you?.role === 'owner')) return
      // Who's in it is what we chose, never what the server lists; but for
      // one from before there were records, there's nothing else to go by.
      const made = this.#made.get(r.id)
      if (!made && !(this.#h.get('old') || []).includes(r.id)) return
      const door = made?.door || null
      const ids = r.private === 'list' ? made?.allowed || r.allowed || [] : []
      await this.#write(name, async (st, add, out) => {
        if (st.seq) return false
        st = await add('found', { box: me.box, community: com.id })
        const who = ids.map(pubOf).filter((p) => p && p.pub !== me.pub)
        if (who.length) st = await add('add', { who })
        if (door) st = await add('invite', { pub: door.pub, box: door.box })
        await this.#newKey(sp, st, add, out)
      })
      this.#wait(r.id, ids.filter((id) => id !== you?.id && !pubOf(id)))
      this.#made.delete(r.id)
    }
    if (!sp.st.people[me.pub]) {
      const door = this.#doors.get(r.id)
      if (!door || !sp.st.invites[door.pub]) return
      await this.#read([name], [door])
      await this.#write(name, async (st, add, out) => {
        if (st.people[me.pub]) return false
        st = await add('join', { box: me.box, via: door.pub, proof: await door.sign(R.joinWords(st.id, me.pub, me.box)) })
        if (sp.keys.has(st.epoch)) out.boxes.push(...(await this.#boxes(st, st.epoch, sp.keys.get(st.epoch), [me])))
      })
    }
    // Whoever left the community is out of here too.
    const gone = Object.keys(sp.st.people).filter((p) => !com.people[p])
    if (gone.length && sp.st.people[me.pub]) {
      const proofs = Object.fromEntries(Object.entries(com.removals).map(([h, p]) => [p, h]))
      await this.#write(name, async (st, add) => {
        for (const p of gone.slice(0, 10)) if (st.people[p] && proofs[p]) st = await add('gone', { who: p, proof: proofs[p], at_c: com.seq })
      })
    }
    // Those we put in before they'd ever opened a locked Eris.
    const later = (this.#h.get('later') || {})[r.id] || []
    const now = later.map((id) => ({ id, p: pubOf(id) })).filter((x) => x.p)
    if (now.length && R.isAdmin(sp.st, me.pub)) {
      await this.setRoom(r.id, now.map((x) => x.p), [])
      this.#wait(r.id, later.filter((id) => !now.some((x) => x.id === id)))
    }
    // Its maker is gone, and it's ours to run now (record.mjs keeper): the server hears it from us.
    if (r.owner && !this.#h.members().some((m) => m.id === r.owner) && R.isAdmin(sp.st, me.pub)) this.#h.claim?.(r.id)
    await this.#duty(sp, me)
  }
  #wait(room, ids) {
    const all = this.#h.get('later') || {}
    if (ids.length) all[room] = ids
    else delete all[room]
    this.#h.set('later', all)
  }

  // made: a room we just made: who it's for, or its password's door.
  made(id, what) {
    this.#made.set(id, what)
    return this.sync()
  }
  // door: a password's own person, tried on a room (the salt is the room's).
  async door(password, salt = C.b64(C.random(12))) {
    const p = await C.passwordPerson(password, salt)
    return { salt, pub: p.pub, box: p.box, person: p }
  }
  knocked(id, person) {
    this.#doors.set(id, person)
  }

  // roomPeople: a members-list room is now for these (member ids).
  roomPeople(id, ids) {
    return (this.#busy = this.#busy.then(async () => {
      const me = await this.#h.me()
      const st = this.room(id)
      if (!st.seq) return this.#made.set(id, { allowed: ids })
      const keys = ids.map((i) => [i, this.keyOf(i)])
      const want = new Set(keys.map(([, k]) => k).filter(Boolean))
      const add = keys.filter(([, k]) => k && this.community.people[k] && !st.people[k]).map(([, k]) => ({ pub: k, box: this.community.people[k].box }))
      const out = Object.keys(st.people).filter((p) => p !== me.pub && !want.has(p) && !st.people[p].can.includes('owner'))
      await this.setRoom(id, add, out)
      this.#wait(id, keys.filter(([i, k]) => i !== this.#h.you()?.id && !(k && this.community.people[k])).map(([i]) => i))
    }))
  }
  // setRoom: people in and out of a private room, and a new key when someone went.
  async setRoom(id, inn, out) {
    const name = R.roomSpace(id)
    const sp = this.#space(name)
    if (!inn.length && !out.length) return
    for (; out.length > 14; out = out.slice(14)) await this.#write(name, async (st, add) => { for (const p of out.slice(0, 14)) if (st.people[p]) st = await add('remove', { who: p }) })
    await this.#write(name, async (st, add, o) => {
      const who = inn.filter((p) => !st.people[p.pub])
      if (who.length) {
        st = await add('add', { who })
        if (!out.length) o.boxes.push(...(await this.#boxes(st, st.epoch, sp.keys.get(st.epoch), who)))
      }
      for (const p of out) if (st.people[p]) st = await add('remove', { who: p })
      if (st.stale) await this.#newKey(sp, st, add, o)
    })
  }
  // newDoor: another password: everybody else is out until they give it.
  newDoor(id, door) {
    return (this.#busy = this.#busy.then(async () => {
      const me = await this.#h.me()
      const name = R.roomSpace(id)
      const sp = this.#space(name)
      if (!sp.st.seq) return this.#made.set(id, { door })
      for (let left = Infinity; left > 0; ) {
        left = Object.keys(sp.st.people).filter((p) => p !== me.pub).length
        await this.#write(name, async (st, add, out) => {
          for (const p of Object.keys(st.people).filter((p) => p !== me.pub).slice(0, 14)) st = await add('remove', { who: p })
          if (Object.keys(st.people).length > 1) return
          for (const p of Object.keys(st.invites)) st = await add('uninvite', { pub: p })
          if (door) st = await add('invite', { pub: door.pub, box: door.box })
          await this.#newKey(sp, st, add, out)
        })
        left = Object.keys(sp.st.people).length - 1
      }
    }))
  }

  // --- What administrators do ---

  #do(plan) {
    return (this.#busy = this.#busy.catch(() => {}).then(() => this.#write(R.COMMUNITY, plan)))
  }
  // remove: one or several out of the community, and at once one new key.
  async remove(pubs) {
    let done = false
    for (let left = [pubs].flat(); left.length; left = left.slice(14)) {
      const last = left.length <= 14
      done = (await this.#do(async (st, add, out) => {
        for (const who of left.slice(0, 14)) if (st.people[who]) st = await add('remove', { who, inv: 1 })
        if (last && st.stale) await this.#newKey(this.#space(R.COMMUNITY), st, add, out)
      })) || done
    }
    return done
  }
  // grant: what someone ('*': everyone) may do; inv: how far their invites may
  // go, {hours, uses} (record.mjs).
  grant(pub, can, inv = null) {
    return this.#do(async (st, add) => {
      const p = pub === '*' ? { can: st.all, inv: st.allInv } : st.people[pub]
      const invites = can.includes('invite')
      const same = (a) => a?.hours === inv?.hours && a?.uses === inv?.uses
      if (!p || p.can.includes('owner') || (p.can.length === can.length && can.every((c) => p.can.includes(c)) && (!invites || same(p.inv)))) return false
      await add('grant', { who: pub, can, ...(invites && inv ? { inv } : {}) })
    })
  }
  // leaving: we leave the community in so many days; staying: we don't after
  // all. handOver: it's theirs now, and we're an administrator. The server
  // reads these too, and does its part (server/vault.go).
  async leaving(days = 7) {
    const me = await this.#h.me()
    return this.#do(async (st, add) => {
      if (!st.people[me.pub]) return false
      await add('leaving', { on: Math.floor(Date.now() / 1000) + Math.round(days * 86400) })
    })
  }
  async staying() {
    const me = await this.#h.me()
    return this.#do(async (st, add) => (st.people[me.pub]?.leaving ? void (await add('staying')) : false))
  }
  handOver(pub) {
    return this.#do(async (st, add) => {
      if (!st.people[pub]) throw new Error("They haven't opened this server with a locked Eris yet, so it can't be handed to them.")
      await add('owner', { who: pub })
    })
  }
  // setMode: public or private. Links given to everyone end with private;
  // what was written in private stays closed to newcomers.
  setMode(mode) {
    return this.#do(async (st, add, out) => {
      if (st.mode === mode) return false
      st = await add('mode', { mode, ...(mode === 'private' ? { strict: 1 } : {}) })
      st = await this.#newKey(this.#space(R.COMMUNITY), st, add, out)
      if (mode === 'public') await this.#openLink(st, add, out)
    })
  }
  // invite: a new one: {code, secret}. until: seconds since 1970, or 0.
  async newInvite() {
    const secret = C.random(32)
    const person = await C.invitePerson(secret)
    return { code: person.pub, secret: C.b64(secret), person }
  }
  async invite(uses = 0, until = 0, made = null) {
    made ||= await this.newInvite()
    const inv = made.person
    const sp = this.#space(R.COMMUNITY)
    await this.#do(async (st, add, out) => {
      st = await add('invite', { pub: inv.pub, box: inv.box, uses, until })
      out.boxes.push(...(await this.#boxes(st, st.epoch, sp.keys.get(st.epoch), [inv])))
    })
    return { code: made.code, secret: made.secret }
  }
  uninvite(code) {
    return this.#do(async (st, add, out) => {
      if (!st.invites[code]) return false
      st = await add('uninvite', { pub: code })
      await this.#newKey(this.#space(R.COMMUNITY), st, add, out)
    })
  }
  // link: a public community's secret, for its link ('' when there's none).
  async link() {
    const sp = this.#space(R.COMMUNITY)
    const [code, i] = Object.entries(sp.st.invites).find(([, i]) => i.link) || []
    if (!code) return null
    const [epoch, words] = i.link.split('.')
    const key = sp.keys.get(Number(epoch))
    return key ? { code, secret: C.b64(await C.unlock(key, 'eris-link-v1|' + sp.st.id, words)) } : null
  }

  // rekey: our account has a new key: said in every record by the old one.
  rekey(next) {
    return (this.#busy = this.#busy.catch(() => {}).then(async () => {
      const me = await this.#h.me()
      for (const [name, sp] of this.#sp) {
        if (!sp.st.people[me.pub] || (name !== R.COMMUNITY && !this.#h.rooms().some((r) => r.access && R.roomSpace(r.id) === name))) continue
        await this.#write(name, async (st, add, out) => {
          if (!st.people[me.pub]) return false
          st = await add('rekey', { pub: next.pub, box: next.box, proof: await next.sign(R.joinWords(st.id, next.pub, next.box)) })
          for (const [e, k] of sp.keys) out.boxes.push(...(await this.#boxes(st, e, k, [next])))
        })
      }
    }))
  }

  // --- Locking and opening ---

  // keyOf: a member's public key: as first seen here, and only ever another
  // when the record says it was replaced.
  keyOf(id) {
    const now = this.#h.members().find((m) => m.id === id)?.key || ''
    const pins = this.#h.get('keys') || {}
    if (!now || pins[id] === now) return now || pins[id] || ''
    let was = pins[id]
    for (let i = 0; was && was !== now && i < 50; i++) was = this.community.past[was]?.now
    if (pins[id] && was !== now) return pins[id] // (someone else's key under their name: not believed)
    pins[id] = now
    this.#h.set('keys', pins)
    return now
  }

  // cantSay: why nothing can be locked for a room just now ('' when it can).
  cantSay(room) {
    if (this.state === 'bad') return this.problem
    if (room.private === 'dm') return R.boxOf(this.community, this.keyOf(room.with)) ? '' : "They haven't opened Eris since messages are locked here. Once they have, you can write to them."
    if (this.#faked(room)) return this.#faked(room)
    const sp = this.#space(PRIVATE.has(room.private) ? R.roomSpace(room.id) : R.COMMUNITY)
    return sp.keys.has(sp.st.epoch) ? '' : this.problem || 'Your Eris is waiting for the key to this room: it comes as soon as someone who has it is online.'
  }

  // #faked: the server calls a private room open, though nobody who runs it
  // said so: what's written there would be locked for everyone.
  #faked(room) {
    const st = this.room(room.id)
    return !room.private && st.seq && !st.open ? 'This room was private, and the server now calls it open, though nobody who runs it did that. Nothing is sent there.' : ''
  }
  // opened: a private room is open to everyone from now on, or private again.
  opened(id, open) {
    return (this.#busy = this.#busy.catch(() => {}).then(() => this.#write(R.roomSpace(id), async (st, add) => {
      if (!st.seq || !!st.open === open) return false
      await add('open', { open })
    })).catch((err) => this.#broke(err)))
  }

  // #keyFor: which key a room's words are locked with now: {epoch, key}.
  async #keyFor(room) {
    if (room.private === 'dm') {
      const box = R.boxOf(this.community, this.keyOf(room.with))
      if (!box) throw new Error("They haven't opened Eris since messages are locked here, so nothing can be locked for them yet. Try again once they've been online.")
      return { epoch: 0, key: await C.between(await this.#h.me(), box, this.community.id) }
    }
    if (this.#faked(room)) throw new Error(this.#faked(room))
    const sp = this.#space(PRIVATE.has(room.private) ? R.roomSpace(room.id) : R.COMMUNITY)
    const key = sp.keys.get(sp.st.epoch)
    if (!key) throw new Error('Your Eris is still waiting for the key to this room: it comes as soon as someone who has it is online.')
    if (sp.st.stale) await (this.#busy = this.#busy.then(() => sp.st.stale && this.#rotate(sp.st.space)).catch(() => {})) // (never locked for someone who's gone)
    return { epoch: sp.st.epoch, key: sp.keys.get(sp.st.epoch) }
  }
  // #keysAt: the keys a room's words may be locked with at an epoch.
  async #keysAt(room, epoch) {
    if (room.private !== 'dm') {
      const names = PRIVATE.has(room.private) ? [R.roomSpace(room.id), R.COMMUNITY] : [R.COMMUNITY, R.roomSpace(room.id)] // (a room may have been made private, or open)
      return names.map((n) => this.#space(n).keys.get(epoch)).filter(Boolean)
    }
    const mine = [await this.#h.me(), ...(await this.#h.before())]
    const theirs = new Set()
    const pub = this.keyOf(room.with)
    if (pub) theirs.add(R.boxOf(this.community, pub))
    // (Someone who left isn't listed any more: whoever it was, they're among those who were here.)
    for (const p of Object.values(this.community.past)) if (!pub || p.now === pub) theirs.add(p.box)
    return Promise.all(mine.flatMap((m) => [...theirs].filter(Boolean).map((b) => C.between(m, b, this.community.id))))
  }

  // lock: something said in a room. what: {t: text, f: files, q: a poll}.
  async lock(room, what, mark = C.b64(C.random(9))) {
    const me = await this.#h.me()
    const { epoch, key } = await this.#keyFor(room)
    const com = this.community
    const words = JSON.stringify({ ...what, u: mark, a: Date.now(), b: me.pub, h: [com.seq, com.hashes[com.seq]] })
    const where = this.#msgWhere(room)
    return `e1.${epoch}.${await C.lock(key, where, JSON.stringify({ w: words, s: await me.sign(where + '|' + words) }))}`
  }
  #msgWhere(room) {
    return `eris-msg-v1|${this.community.id}|${room.id}`
  }

  // open: {ok, what, mark, epoch} of something locked; ok false: not yet
  // (no key), or never (wrong: 'the sender's name isn't theirs').
  async open(room, sealed, by = 0) {
    const m = /^e1\.(\d+)\.(.+)$/.exec(sealed)
    if (!m) return { ok: false, wrong: 'not locked' }
    const epoch = Number(m[1])
    const where = this.#msgWhere(room)
    for (const key of await this.#keysAt(room, epoch)) {
      const plain = await C.unlock(key, where, m[2]).catch(() => null)
      if (!plain) continue
      try {
        const { w, s } = JSON.parse(C.text(plain))
        const what = JSON.parse(w)
        if (!(await C.verify(what.b, where + '|' + w, s))) return { ok: false, wrong: "its signature isn't right" }
        // Whose it is: the key belongs to the member it's shown for.
        if (by) {
          let k = what.b
          const theirs = this.keyOf(by)
          for (let i = 0; k && k !== theirs && i < 50; i++) k = this.community.past[k]?.now
          if (theirs ? k !== theirs : !R.boxOf(this.community, what.b)) return { ok: false, wrong: "it isn't from who it says" }
        }
        // Their place in the record, against ours.
        const [seq, h] = what.h || []
        const ours = this.community.hashes[seq]
        const name = () => this.#h.members().find((m) => m.id === by)?.name || 'someone'
        if (ours && h && ours !== h && !this.warning) {
          this.warning = `This server shows you another record of who belongs to it than it shows ${name()}, or their Eris says so. Someone may have tampered with it: ask them, somewhere else than here.`
          this.#h.changed()
        } else if (seq > (this.#ahead?.seq || 0) && seq > this.community.seq) (this.#ahead = { seq, by }), this.#soon('ahead', 1500)
        return { ok: true, what, mark: what.u, epoch, key }
      } catch {
        return { ok: false, wrong: "it can't be read" }
      }
    }
    return { ok: false }
  }
  // fresh: whether a message is the first with its mark in its room (the
  // server could show an old one again as new).
  fresh(roomId, mark, id) {
    if (!this.#seen.has(roomId)) this.#seen.set(roomId, new Map())
    const seen = this.#seen.get(roomId)
    if (!seen.has(mark)) seen.set(mark, id)
    return seen.get(mark) === id || !id
  }

  // A reaction, for the message it's on (locked with that one's key).
  async lockEmoji(key, id, emoji) {
    return 'e1.' + (await C.lockSame(key, `eris-react-v1|${this.community.id}|${id}`, emoji))
  }
  async openEmoji(key, id, sealed) {
    return C.text(await C.unlock(key, `eris-react-v1|${this.community.id}|${id}`, sealed.slice(3)))
  }

  // A name kept in a room's files: {n: name, t: type, s: size, k: the file's key}.
  async lockName(room, what) {
    const { epoch, key } = await this.#keyFor(room)
    return `e1.${epoch}.${await C.lock(key, `eris-name-v1|${this.community.id}|${room.id}`, JSON.stringify(what))}`
  }
  async openName(room, sealed) {
    const m = /^e1\.(\d+)\.(.+)$/.exec(sealed)
    for (const key of m ? await this.#keysAt(room, Number(m[1])) : []) {
      const plain = await C.unlock(key, `eris-name-v1|${this.community.id}|${room.id}`, m[2]).catch(() => null)
      if (plain) return JSON.parse(C.text(plain))
    }
    return null
  }

  // What two apps tell each other to connect (calls, shares): only for each
  // other, so whoever runs the server can't step in between.
  async lockFor(id, data) {
    const box = R.boxOf(this.community, this.keyOf(id))
    if (!box) return null
    const me = await this.#h.me()
    const key = await C.between(me, box, this.community.id)
    return { e1: await C.lock(key, `eris-signal-v1|${this.#h.you()?.id}|${id}`, JSON.stringify(data)) }
  }
  async openFor(id, sealed) {
    const box = R.boxOf(this.community, this.keyOf(id))
    if (!box) return null
    const key = await C.between(await this.#h.me(), box, this.community.id)
    return JSON.parse(C.text(await C.unlock(key, `eris-signal-v1|${id}|${this.#h.you()?.id}`, sealed.e1)))
  }

  // forget: believe this server's record from the start again (it was put
  // back from a backup, and the person says so).
  forget() {
    for (const name of this.#sp.keys()) this.#h.set('vault:' + name, null)
    this.#sp.clear()
    this.state = 'waiting'
    this.problem = ''
    return this.sync()
  }
}

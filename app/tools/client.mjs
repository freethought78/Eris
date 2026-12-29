// A small Eris client for Node: a member without a window, with the very
// same locks as the app (src/lib/vault.mjs). For tests and bots.
//
//   const c = await client({ base: 'https://127.0.0.1:7300', name: 'web:...'|fingerprint, seed, store })
//   await c.join({ name, owner_code, invite, secret }) or c.token = ...
//   await c.open(); await c.say(roomId, 'hello'); c.on = (m) => ...
import * as C from '../src/lib/crypt.mjs'
import { Vault, isLocked } from '../src/lib/vault.mjs'

// everyoneOf: what the server's everyone role gives that the record holds too.
function everyoneOf(hello) {
  const bit = (key) => hello?.perm_list?.find((p) => p.key === key)?.bit || 0
  const r = hello?.roles?.find((r) => r.everyone)
  const can = r ? ['invite', 'forever'].filter((c) => r.perms & bit(c)) : []
  return { can, inv: { hours: r?.invite_hours || 0, uses: r?.invite_uses || 0 } }
}

export async function client({ base, server, seed = C.random(32), store = new Map(), slow = 1, version = '0.0.0', bot = true }) {
  const me = await C.person(seed)
  const api = async (method, path, body, raw) => {
    const r = await fetch(base + path, { method, headers: { ...(self.token ? { Authorization: 'Bearer ' + self.token } : {}), ...(body && !raw ? { 'Content-Type': 'application/json' } : {}) }, body: raw ? body : body && JSON.stringify(body) })
    const t = await r.text()
    let json = null
    try { json = JSON.parse(t) } catch {}
    return { status: r.status, json, text: t }
  }
  const self = {
    seed, me, api, store, token: '', you: null, members: [], rooms: [], hello: null, errors: [], got: [], on: null, signals: [], old: [], sent: 0,
    vault: null, ws: null,
    async proof(who = me) {
      const c = (await api('GET', '/api/key/challenge')).json.challenge
      return { pubkey: who.pub, challenge: c, sig: await who.sign(`eris-key|${server}|${c}`) }
    },
    async join({ secret = '', ...as }) {
      const inv = secret ? await C.invitePerson(C.unb64(secret)) : null
      const r = await api('POST', '/api/join', { ...as, ...(inv ? { invite: inv.pub } : {}), ...(await self.proof()) })
      if (r.status !== 200) throw new Error(r.json?.error || r.status)
      self.token = r.json.token
      if (secret) store.set('invite', secret)
      return self
    },
    async key() {
      const r = await api('POST', '/api/key', await self.proof())
      if (r.status !== 200) throw new Error(r.json?.error || r.status)
    },
    open() {
      return new Promise((resolve, reject) => {
        const ws = (self.ws = new WebSocket(base.replace(/^http/, 'ws') + '/api/ws'))
        ws.onopen = () => ws.send(JSON.stringify({ type: 'auth', token: self.token, version, bot }))
        ws.onclose = (e) => { self.closed = `${e.code} ${e.reason}`; reject(new Error('closed: ' + self.closed)) }
        let line = Promise.resolve() // what comes is handled in order
        ws.onmessage = (ev) => {
          const m = JSON.parse(ev.data)
          line = line.then(() => self.handle(m)).then(() => m.type === 'hello' && resolve(self)).catch((err) => self.errors.push(String(err.stack || err)))
        }
      })
    },
    close() {
      self.ws?.close()
    },
    send: (m) => self.ws.send(JSON.stringify(m)),
    room: (id) => self.rooms.find((r) => r.id === id),
    async handle(m) {
      if (m.type === 'hello') {
        Object.assign(self, { hello: m, you: m.you, members: m.members, rooms: m.rooms })
        self.vault ||= new Vault({
          // (hold: a test's server that keeps new entries of the record to itself)
          api: async (m, path, b) => { const r = await api(m, path, b); if (m === 'GET' && self.hold?.(path) && r.json?.c) r.json.c = { ...r.json.c, entries: [], seq: self.vault.community.seq }; return r }, me: async () => me, before: async () => self.old, you: () => self.you, rooms: () => self.rooms, members: () => self.members,
          get: (k) => { const v = store.get(k); return v === undefined ? null : structuredClone(v) }, set: (k, v) => (v === null ? store.delete(k) : store.set(k, structuredClone(v))),
          inviteOnly: () => !!self.privateFirst, everyone: () => everyoneOf(self.hello), changed: () => self.changed?.(), claim: (id) => self.send({ type: 'room-claim', id }),
        })
        self.vault.slow = slow
        await self.vault.sync(m.server.locked)
      } else if (m.type === 'vault') self.vault.sync()
      else if (m.type === 'rooms') (self.rooms = m.rooms), self.vault?.sync(self.vault.state !== 'off')
      else if (m.type === 'presence') {
        const i = self.members.findIndex((x) => x.id === m.member.id)
        if (i >= 0) self.members[i] = { ...m.member, online: m.online }
        else self.members.push({ ...m.member, online: m.online })
        if (m.member.id === self.you.id) self.you = m.member
      } else if (m.type === 'member-removed') (self.members = self.members.filter((x) => x.id !== m.id)), self.vault?.sync()
      else if (m.type === 'message' || m.type === 'message-edit') {
        await self.read(m.message)
        self.got.push(m.message)
      } else if (m.type === 'signal') self.signals.push({ from: m.from, raw: m.data, data: m.data?.e1 ? await self.vault.openFor(m.from, m.data).catch(() => null) : m.data })
      else if (m.type === 'error') self.errors.push(m.error)
      self.on?.(m)
    },
    // read: a message opened, in place.
    async read(m) {
      m.raw = m.text
      if (!isLocked(m.text)) return (m.plain = true), m
      const o = await self.vault.open(self.room(m.room_id) || { id: m.room_id, private: '' }, m.text, m.member_id)
      Object.assign(m, o.ok ? { text: o.what.t || '', files: o.what.f || [], poll_words: o.what.q, mark: o.mark, key: o.key, copy: !self.vault.fresh(m.room_id, o.mark, m.id) } : { text: '', sealed: true, wrong: o.wrong })
      return m
    },
    async say(roomId, t, more = {}) {
      const { reply_to = 0, ...what } = more
      self.send({ type: 'message', room_id: roomId, text: await self.vault.lock(self.room(roomId), { t, ...what }), files: (what.f || []).map((f) => f.id), reply_to })
    },
    async history(roomId, before = 0) {
      const r = await api('GET', `/api/rooms/${roomId}/messages?limit=100&before=${before}`)
      if (r.status !== 200) throw new Error(r.json?.error || r.status)
      for (const m of r.json) await self.read(m)
      return r.json
    },
  }
  return self
}

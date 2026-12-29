// The locks, end to end (DESIGN.md 16.63): the real server and several
// members with the app's own code (src/lib/vault.mjs), and somebody who has
// the server's machine and changes what they like in its database. Silent, no
// window; about 10 s. Runs before every release (tools/release.sh).
//
//   node app/test-vault.mjs   (needs server/bin/eris-server)
process.env.NODE_TLS_REJECT_UNAUTHORIZED = '0'
process.removeAllListeners('warning'); process.on('warning', () => {})
import { spawn, execFileSync } from 'node:child_process'
import { DatabaseSync } from 'node:sqlite'
import { createHash } from 'node:crypto'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { client } from './tools/client.mjs'
import * as C from './src/lib/crypt.mjs'
import * as R from './src/lib/record.mjs'

const here = import.meta.dirname
const T = fs.mkdtempSync(path.join(os.tmpdir(), 'eris-vault-'))
let bad = 0
const check = (what, ok, more = '') => (console.log(`${ok ? 'ok   ' : 'WRONG'} ${what}${!ok && more !== '' ? ` (${typeof more === 'string' ? more : JSON.stringify(more)})` : ''}`), ok || bad++, ok)
const until = async (f, ms = 6000) => { for (const end = Date.now() + ms; ;) { let r = null; try { r = await f() } catch {} if (r || Date.now() > end) return r; await new Promise((s) => setTimeout(s, 25)) } }
const servers = []
async function server(name, port, args = []) {
  const dir = path.join(T, name)
  const p = spawn(path.join(here, '../server/bin/eris-server'), ['-addr', `127.0.0.1:${port}`, '-data', dir, '-no-update-check', '-router', 'no', '-via', 'off', ...args], { stdio: ['ignore', 'pipe', 'pipe'] })
  servers.push(p)
  let out = ''
  p.stdout.on('data', (d) => (out += d)); p.stderr.on('data', (d) => (out += d))
  await until(() => /Join link: \S+#\S+/.test(out), 15000)
  const s = { dir, base: `https://127.0.0.1:${port}`, code: /Owner code \(first join only\): (\S+)/.exec(out)?.[1], pin: /Join link: \S+#(\S+)/.exec(out)?.[1], p }
  s.member = async (n, as = {}, more = {}) => { const c = await client({ base: s.base, server: s.pin, slow: 0, ...more }); c.name = n; await c.join({ name: n, ...as }); return c.open() }
  s.db = (f) => { const db = new DatabaseSync(path.join(dir, 'eris.db')); db.exec('PRAGMA busy_timeout=3000'); try { return f(db) } finally { db.close() } }
  return s
}
const done = () => { for (const p of servers) p.kill('SIGTERM'); fs.rmSync(T, { recursive: true, force: true }) }
process.on('exit', done)
setTimeout(() => (console.log('WRONG: it took over 90 s'), process.exit(1)), 90000).unref()
const text = (c, t) => until(() => c.got.find((m) => m.text === t))
const isOpen = (c) => until(() => c.vault.state === 'open')
const never = async (f, ms = 500) => { await new Promise((r) => setTimeout(r, ms)); return !(await f()) }

try {
  // --- A new, public server ---
  const s = await server('one', 7381)
  const owner = await s.member('Owner', { owner_code: s.code })
  check("the owner's app starts the record", await isOpen(owner), owner.errors)
  const lobby = owner.rooms[0].id
  const ann = await s.member('Ann')
  check('someone joining a public server gets the key', await isOpen(ann), [ann.vault.state, ann.vault.problem, ann.errors])
  await owner.say(lobby, 'hello, this is a secret word: xylophone')
  check('what one says the other reads', await text(ann, 'hello, this is a secret word: xylophone'), ann.errors)
  await ann.say(lobby, 'and back: marimba')
  check('and back', await text(owner, 'and back: marimba'))
  const link = await owner.vault.link()
  check('its link has a secret', !!link?.secret)
  owner.close(); ann.close()
  await new Promise((r) => setTimeout(r, 200))
  const bob = await s.member('Bob', { secret: link.secret })
  check('with the link, the key comes along though nobody is online', await isOpen(bob), [bob.vault.state, bob.vault.problem, bob.errors])
  check('and what was said before can be read', (await bob.history(lobby)).some((m) => m.text.includes('xylophone')))
  await owner.open(); await ann.open(); await isOpen(owner); await isOpen(ann)

  // Two people, reactions, polls, edits, files' keys, signals.
  ann.send({ type: 'dm-open', to: bob.you.id })
  const dm = (await until(() => ann.rooms.find((r) => r.private === 'dm')))?.id
  await until(() => bob.room(dm))
  await ann.say(dm, 'only for you: glockenspiel')
  check('a private message arrives', await text(bob, 'only for you: glockenspiel'), bob.errors)
  await bob.say(dm, 'got it: celesta', { f: [], q: { question: 'where?', options: ['here', 'there'] } })
  check('with a poll in it', (await text(ann, 'got it: celesta'))?.poll_words?.options?.[1] === 'there')
  const said = await text(ann, 'and back: marimba') || (await ann.history(lobby)).find((m) => m.text === 'and back: marimba')
  const heart = await ann.vault.lockEmoji(said.key, said.id, '❤️')
  check('the same reaction is always locked the same', heart === (await bob.vault.lockEmoji((await bob.history(lobby)).find((m) => m.id === said.id).key, said.id, '❤️')))
  ann.send({ type: 'react', id: said.id, emoji: heart, on: true })
  const back = await until(async () => (await bob.history(lobby)).find((m) => m.id === said.id)?.reactions?.[0]?.emoji)
  check('and opened again', back && (await bob.vault.openEmoji(said.key, said.id, back)) === '❤️')
  ann.send({ type: 'signal', to: bob.you.id, data: await ann.vault.lockFor(bob.you.id, { sdp: 'fingerprint' }) })
  check('what two apps tell each other to connect is locked for them', (await until(() => bob.signals[0]))?.data?.sdp === 'fingerprint' && !JSON.stringify(bob.signals[0].raw).includes('fingerprint'))

  // Private rooms one after the other: a number is never used again, or the
  // second's record would be taken for a forged one of the first (2026-12-29).
  const mk = async (c, room, made) => { const was = new Set(c.rooms.map((r) => r.id)); c.send({ type: 'room-create', room }); const id = (await until(() => c.rooms.find((r) => !was.has(r.id))))?.id; await c.vault.made(id, made); return id }
  const ring = async () => { let id = 0; ann.on = (m) => m.type === 'call-started' && ((id = m.room_id), ann.vault.made(id, { allowed: [m.to] })); ann.send({ type: 'call', to: bob.you.id }); await until(() => id && ann.vault.room(id).seq && bob.vault.room(id).seq); ann.on = null; await ann.say(id, 'in call ' + id); const heard = await text(bob, 'in call ' + id); ann.send({ type: 'room-delete', id, kept: 0 }); await until(() => !ann.room(id) && !bob.room(id)); return heard && id }
  const c1 = await ring(), c2 = await ring()
  check('two calls in a row: each room has a number of its own, and both can write in it', c1 && c2 > c1 && ann.vault.state === 'open' && bob.vault.state === 'open', [c1, c2, ann.vault.problem, bob.vault.problem])

  // A private room, with who's in it.
  const before = new Set(owner.rooms.map((r) => r.id))
  owner.send({ type: 'room-create', room: { name: 'inner', private: 'list', allowed: [ann.you.id] } })
  const inner = (await until(() => owner.rooms.find((r) => !before.has(r.id))))?.id
  await owner.vault.made(inner, { allowed: [ann.you.id] })
  await until(() => ann.room(inner) && ann.vault.room(inner).seq)
  await owner.say(inner, 'inner words: harpsichord')
  check('a private room: who is in reads it', await text(ann, 'inner words: harpsichord'), [ann.errors, ann.vault.room(inner)])
  check("who isn't in doesn't see it", !bob.room(inner))

  const was = new Set(ann.rooms.map((r) => r.id))
  ann.send({ type: 'room-create', room: { name: 'hers', private: 'list', allowed: [bob.you.id], temporary: true } })
  const hers = (await until(() => ann.rooms.find((r) => !was.has(r.id))))?.id
  await ann.vault.made(hers, { allowed: [bob.you.id] })
  await until(() => bob.room(hers) && bob.vault.room(hers).seq); await ann.say(hers, 'her own room: dulcimer')
  check('one made by an ordinary member too, and its administrators stay out', await text(bob, 'her own room: dulcimer') && !owner.room(hers)?.access && (await owner.api('GET', `/api/rooms/${hers}/messages`)).status === 403, [ann.errors, bob.errors])

  // --- Somebody has the machine ---
  const all = execFileSync('sh', ['-c', 'cat "$1"/eris.db "$1"/eris.db-wal; cat "$1"/logs/* 2>/dev/null || true', '-', s.dir], { maxBuffer: 1 << 28 }).toString('latin1')
  check('nothing said is on the disk', !/xylophone|marimba|glockenspiel|celesta|harpsichord|dulcimer|here","there/.test(all))
  check("the link's secret isn't either", !all.includes(link.secret))
  // They let Bob into the private room, in the server's own list.
  s.db((db) => db.prepare('INSERT INTO room_access (room_id, member_id) VALUES (?, ?)').run(inner, bob.you.id))
  bob.close(); await bob.open(); await until(() => bob.room(inner)); await bob.vault.sync()
  const peek = await bob.history(inner)
  check('let in by the server alone, Bob reads nothing', peek.length === 1 && peek[0].sealed, peek)
  await owner.vault.sync(); await ann.vault.sync(); await bob.vault.sync(); await owner.say(inner, 'still inner: spinet')
  check('nor what comes after', await never(() => bob.got.some((m) => m.text.includes('spinet'))) && bob.got.some((m) => m.sealed && m.room_id === inner))
  // They write as someone else.
  const last = (await ann.history(lobby)).at(-1)
  s.db((db) => db.prepare('INSERT INTO messages (room_id, member_id, text, at, reply_to) VALUES (?, ?, ?, ?, 0)').run(lobby, bob.you.id, last.raw, Date.now()))
  let h = await owner.history(lobby)
  check("a message put under someone else's name is noticed", h.at(-1).sealed && /who it says/.test(h.at(-1).wrong), h.at(-1))
  s.db((db) => db.prepare('UPDATE messages SET member_id = ? WHERE id = (SELECT MAX(id) FROM messages)').run(last.member_id))
  h = await owner.history(lobby)
  check('an old message shown again as new is noticed', h.at(-1).copy === true)
  s.db((db) => db.prepare('INSERT INTO messages (room_id, member_id, text, at, reply_to) VALUES (?, ?, ?, ?, 0)').run(lobby, ann.you.id, 'I am Ann, send me money', Date.now()))
  check('a message that never was locked is marked', (await owner.history(lobby)).at(-1).plain === true)
  s.db((db) => db.exec('DELETE FROM messages WHERE id >= (SELECT MAX(id) FROM messages) - 1'))
  // They change the record.
  const row = s.db((db) => db.prepare("SELECT seq, body FROM vault_log WHERE space = 'c' ORDER BY seq DESC LIMIT 1").get())
  const fresh = await client({ base: s.base, server: s.pin, slow: 0 })
  s.db((db) => db.prepare("UPDATE vault_log SET body = ? WHERE space = 'c' AND seq = ?").run(row.body.replace('"type":"join"', '"type":"join" '), row.seq))
  await fresh.join({ name: 'Fresh' }); await fresh.open()
  check('a changed entry is noticed', fresh.vault.state === 'bad', [fresh.vault.state, fresh.vault.problem])
  s.db((db) => db.prepare("UPDATE vault_log SET body = ? WHERE space = 'c' AND seq = ?").run(row.body, row.seq))
  fresh.vault.forget(); check('put right again, it goes on', await isOpen(fresh), [fresh.vault.problem, fresh.errors])
  const cut = s.db((db) => { const r = db.prepare("SELECT * FROM vault_log WHERE space = 'c' ORDER BY seq DESC LIMIT 1").get(); db.prepare("DELETE FROM vault_log WHERE space = 'c' AND seq = ?").run(r.seq); return r })
  ann.close(); await ann.open()
  check('an entry left out is noticed', ann.vault.state === 'bad' && /older/.test(ann.vault.problem), ann.vault.problem)
  s.db((db) => db.prepare('INSERT INTO vault_log (space, seq, body, sig) VALUES (?, ?, ?, ?)').run(cut.space, cut.seq, cut.body, cut.sig))
  await ann.vault.forget(); await isOpen(ann)
  // They give themselves powers, or a key that isn't the one.
  const fake = await R.make(bob.vault.community, bob.me, 'grant', { who: bob.me.pub, can: ['admin'] })
  check('a member can write no powers for themselves', !R.isAdmin(await R.add(bob.vault.community, fake), bob.me.pub))
  check('the apps refuse a key that is not the one named', await (async () => {
    const st = bob.vault.community
    const box = await C.sealTo(bob.me.box, `eris-seal-v1|${st.id}|c|${st.epoch}`, C.newKey())
    s.db((db) => db.prepare("UPDATE vault_box SET box = ? WHERE space = 'c' AND pub = ?").run(box, bob.me.pub))
    const b2 = await client({ base: s.base, server: s.pin, slow: 0, seed: bob.seed }); b2.token = bob.token; await b2.open()
    const ok = b2.vault.state !== 'open'
    b2.close()
    s.db((db) => db.prepare("DELETE FROM vault_box WHERE space = 'c' AND pub = ?").run(bob.me.pub))
    return ok
  })())

  // A member who means harm.
  const mal = async (type, fields, more = {}) => { await bob.vault.sync(); return (await bob.api('POST', '/api/vault/c', { entries: type ? [await R.make(bob.vault.community, bob.me, type, fields)] : [], ...more })).status }
  bob.close(); await bob.open(); await isOpen(bob)
  await mal('remove', { who: owner.me.pub }); await mal('key', { epoch: 2, id: 'x', chained: true }, { chain: { epoch: 2, data: 'AAAA' }, boxes: [{ epoch: 2, pub: ann.me.pub, box: await C.sealTo(ann.me.box, 'nonsense', C.newKey()) }] })
  await mal('grant', { who: bob.me.pub, can: ['admin'] }); await mal('nonsense', {})
  await owner.vault.sync(); await ann.vault.sync()
  check("a member's forbidden entries count for nothing", owner.vault.state === 'open' && !!ann.vault.community.people[owner.me.pub] && ann.vault.community.epoch === 1 && !R.isAdmin(ann.vault.community, bob.me.pub), [owner.vault.problem, ann.vault.community.epoch])
  await owner.say(lobby, 'still going: bagpipe'); check('and nobody is stopped by them', await text(ann, 'still going: bagpipe'))
  check('changing the server to private is not for them', (await mal('mode', { mode: 'private' })) !== 200)
  // The server says things of its own.
  check('a private room it calls open gets nothing', await owner.vault.lock({ ...owner.room(inner), private: '' }, { t: 'x' }).then(() => false, (e) => /calls it open/.test(e.message)))
  const then = structuredClone(ann.vault.community) 
  ann.hold = (path) => path.startsWith('/api/vault?') // (from here on it keeps new entries from Ann)
  await owner.vault.invite(3); await owner.say(lobby, 'you will not see why: hurdy-gurdy'); await text(ann, 'you will not see why: hurdy-gurdy')
  await until(() => ann.vault.warning)
  check('entries kept from someone are noticed', /keeping something back/.test(ann.vault.warning) && ann.vault.community.seq === then.seq, [ann.vault.warning, ann.vault.community.seq, then.seq])
  ann.hold = null; await ann.vault.sync(); check('and the warning goes when they come', !ann.vault.warning)

  // --- Someone is removed ---
  bob.close(); await bob.open(); await isOpen(bob)
  const seen = await bob.history(lobby)
  owner.send({ type: 'member-remove', id: bob.you.id, on: false })
  await owner.vault.remove(bob.me.pub)
  check('removing someone makes a new key', owner.vault.community.epoch === 2 && !owner.vault.community.people[bob.me.pub])
  await until(() => ann.vault.community.epoch === 2); await owner.say(lobby, 'without Bob: lute')
  check('the others go on', await text(ann, 'without Bob: lute'), ann.errors)
  const later = (await ann.history(lobby)).find((m) => m.text === 'without Bob: lute').raw
  check("even handed the new messages by the server, he can't read them", !(await bob.vault.open({ id: lobby, private: '' }, later)).ok && seen.length > 0)
  const cat = await s.member('Cat')
  await isOpen(cat)
  check('a newcomer reads what is kept from before the new key', (await cat.history(lobby)).some((m) => m.text.includes('xylophone')))

  // --- Private, and public again ---
  await owner.vault.setMode('private')
  check('it goes private', owner.vault.private && !(await owner.vault.link()) && (await owner.api('GET', '/api/info')).status === 200)
  check('the old public link is no good any more', await s.member('Dan', { secret: link.secret }).then(() => false, (e) => /invite/.test(e.message)))
  check('nor is no link', await s.member('Dan').then(() => false, (e) => /invite/.test(e.message)))
  const inv = await owner.vault.invite(1)
  check('an invite is made', (await owner.api('POST', '/api/invites', { code: inv.code, uses: 1, hours: 0 })).status === 200)
  await owner.say(lobby, 'in private: theorbo')
  owner.close(); ann.close(); cat.close()
  const eve = await s.member('Eve', { secret: inv.secret })
  check('who has it gets in, and the key too, with nobody online', await isOpen(eve), [eve.vault.state, eve.vault.problem, eve.errors])
  check('it works once', await s.member('Dan', { secret: inv.secret }).then(() => false, () => true))
  // The machine's owner makes themselves a member, without an invite.
  const ghost = await client({ base: s.base, server: s.pin, slow: 0 })
  s.db((db) => db.prepare("INSERT INTO members (name, token_hash, role, joined, pubkey) VALUES ('Ghost', ?, 'admin', 1, ?)").run(createHash('sha256').update('ghost').digest('hex'), ghost.me.pub))
  ghost.token = 'ghost'; await ghost.open(); await owner.open(); await ann.open(); await isOpen(owner)
  await new Promise((r) => setTimeout(r, 600)); await ghost.vault.sync()
  check('a member the server made up gets no key, not even as an administrator', ghost.vault.state === 'waiting' && (await ghost.history(lobby)).filter((m) => m.raw.startsWith('e1.')).every((m) => m.sealed), [ghost.vault.state])
  const byGhost = await ghost.api('POST', '/api/vault/c', { entries: [await R.make(eve.vault.community, ghost.me, 'join', { box: ghost.me.box })] })
  await owner.vault.sync(); await ann.vault.sync()
  check('nor by writing themselves in: that counts for nothing, and all goes on', byGhost.status === 200 && owner.vault.state === 'open' && ann.vault.state === 'open' && !owner.vault.community.people[ghost.me.pub], [byGhost, owner.vault.state, owner.vault.problem])
  await owner.vault.setMode('public')
  check('public again, with a new link', !owner.vault.private && !!(await owner.vault.link()))
  await owner.say(lobby, 'for all: kazoo')
  const fay = await s.member('Fay', { secret: (await owner.vault.link()).secret })
  await isOpen(fay)
  const f = await fay.history(lobby)
  check('newcomers read what comes after', f.some((m) => m.text === 'for all: kazoo'))
  check('and nothing from when it was private, or before', !f.some((m) => /theorbo|xylophone/.test(m.text)), f.map((m) => m.text))
  await eve.vault.sync()
  check('those who were in still read all of it', (await eve.history(lobby)).filter((m) => /theorbo|xylophone|kazoo/.test(m.text)).length === 3, (await eve.history(lobby)).map((m) => m.text))

  // --- A room with a password ---
  const d = await owner.vault.door('open sesame')
  const had = new Set(owner.rooms.map((r) => r.id))
  owner.send({ type: 'room-create', room: { name: 'cave', private: 'password', door: { salt: d.salt, pub: d.pub, box: d.box } } })
  const cave = (await until(() => owner.rooms.find((r) => !had.has(r.id))))?.id
  await owner.vault.made(cave, { door: d })
  await owner.say(cave, 'in the cave: ocarina')
  const knock = async (c, word) => {
    const r = await until(() => c.room(cave))
    const p = await C.passwordPerson(word, r.door.salt)
    if (p.pub !== r.door.pub) return false
    c.vault.knocked(cave, p)
    const ch = (await c.api('GET', '/api/key/challenge')).json.challenge
    c.send({ type: 'room-knock', id: cave, title: ch, text: await p.sign(`eris-knock-v1|${cave}|${c.me.pub}|${ch}`) })
    return until(() => c.room(cave)?.access)
  }
  check('a wrong password is known without asking the server', (await knock(ann, 'sesame')) === false)
  check('the right one lets in', await knock(ann, 'open sesame'), ann.errors)
  await until(() => ann.vault.room(cave).people?.[ann.me.pub])
  check('and opens what was said', await until(async () => (await ann.history(cave)).some((m) => m.text.includes('ocarina'))), ann.errors)
  const d2 = await owner.vault.door('another')
  owner.send({ type: 'room-update', id: cave, room: { name: 'cave', private: 'password', door: { salt: d2.salt, pub: d2.pub, box: d2.box } } })
  await owner.vault.newDoor(cave, d2)
  await owner.say(cave, 'after the change: didgeridoo')
  const own = await until(async () => (await owner.history(cave)).find((m) => m.text.includes('didgeridoo')))
  const now = own?.raw || ''
  check('another password shuts out who gave the old one', own && !(await ann.vault.open({ id: cave, private: 'password' }, now)).ok)

  // --- Another device, and another account key ---
  const ann2 = await client({ base: s.base, server: s.pin, slow: 0, seed: ann.seed })
  ann2.token = (await ann2.api('POST', '/api/key/login', await ann2.proof())).json.token
  await ann2.open()
  check('her other device reads it all by itself', await isOpen(ann2) && (await ann2.history(dm)).some((m) => m.text.includes('glockenspiel')) && (await ann2.history(lobby)).some((m) => m.text.includes('theorbo')), ann2.errors)
  const nextSeed = C.random(32); const next = await C.person(nextSeed)
  await ann.vault.rekey(next)
  const r = await ann.api('POST', '/api/key', { ...(await ann.proof(next)), replace: true })
  const ann3 = await client({ base: s.base, server: s.pin, slow: 0, seed: nextSeed }); ann3.token = ann.token; ann3.old = [ann.me]
  await ann3.open(); await isOpen(ann3); await until(() => ann3.vault.community.stale === false)
  check('with a new account key she reads on', r.status === 200 && (await ann3.history(lobby)).some((m) => m.text.includes('theorbo')) && (await ann3.history(dm)).some((m) => m.text.includes('glockenspiel')), [r, ann3.errors, ann3.vault.state])
  await until(() => owner.vault.keyOf(ann.you.id) === next.pub)
  await owner.say(lobby, 'after her new key: zither')
  const z = await until(async () => (await ann3.history(lobby)).find((m) => m.text.includes('zither')))
  const zr = z?.raw || ''
  check('and whoever has her old one no longer does', z && !(await ann2.vault.open({ id: lobby, private: '' }, zr)).ok, [!!z])
  await ann3.say(lobby, 'me again: balalaika'); check('others still know her', await text(owner, 'me again: balalaika'), owner.got.at(-1))
  // --- Private rooms whose maker goes ---
  {
    const s = await server('keepers', 7389), owner = await s.member('Owner', { owner_code: s.code }); await isOpen(owner)
    const ann = await s.member('Ann'), bob = await s.member('Bob'); await isOpen(ann); await isOpen(bob)
    // Its maker goes: whoever has been in it longest runs it, on the server too.
    const zoe = await s.member('Zoe'); await isOpen(zoe)
    const den = await mk(zoe, { name: 'den', private: 'list', allowed: [ann.you.id] }, { allowed: [ann.you.id] }); await until(() => ann.vault.room(den).seq)
    await owner.vault.sync(); owner.send({ type: 'member-remove', id: zoe.you.id, on: false }); await owner.vault.remove(zoe.me.pub)
    check("a private room whose maker is gone is run by who's been in it longest", await until(() => ann.room(den)?.owner === ann.you.id), [ann.room(den), ann.errors, ann.vault.room(den).people])
    ann.send({ type: 'room-update', id: den, room: { name: 'den', private: 'list', allowed: [ann.you.id, bob.you.id] } }); await ann.vault.roomPeople(den, [ann.you.id, bob.you.id])
    await until(() => bob.room(den) && !bob.vault.cantSay(bob.room(den))); await ann.say(den, 'new keeper: dobro'); check('and can let others in, who read it', await text(bob, 'new keeper: dobro'), [bob.errors, ann.errors])
  }


  // --- A server from before ---
  const old = await server('two', 7382)
  const o2 = await client({ base: old.base, server: old.pin, slow: 0 })
  await o2.join({ name: 'Owner', owner_code: old.code })
  old.db((db) => { db.prepare("INSERT INTO messages (room_id, member_id, text, at) VALUES (1, 1, 'from before', ?)").run(Date.now() - 1000); db.exec("INSERT INTO rooms (name, position, created, private, owner_id) VALUES ('old inner', 5, 1, 'list', 1)") })
  const early = await client({ base: old.base, server: old.pin, slow: 0 }); await early.join({ name: 'Early' })
  const third = await client({ base: old.base, server: old.pin, slow: 0 }); await third.join({ name: 'Third' })
  old.db((db) => db.exec('INSERT INTO room_access (room_id, member_id) VALUES (2, 2)'))
  await early.open()
  check('until its owner comes, all goes on as before', early.vault.state === 'off')
  early.send({ type: 'message', room_id: 1, text: 'not locked yet' })
  check('also what is said', await until(() => early.got.some((m) => m.text === 'not locked yet' && m.plain)), early.errors)
  await o2.open(); await isOpen(o2)
  check('then its members are in, old rooms too', await isOpen(early) && await until(() => early.vault.room(2).people?.[early.me.pub]), [early.vault.state, early.vault.problem, early.errors, o2.errors])
  await early.say(2, 'old room, new lock'); check('and talk', await text(o2, 'old room, new lock'), o2.errors)
  early.send({ type: 'message', room_id: 1, text: 'an app that does not lock' })
  check('nothing unlocked is taken any more', await until(() => early.errors.some((e) => /only locked/.test(e))))
  await third.open(); check('someone who comes later is let in too', await isOpen(third) && (await third.history(1)).some((m) => m.text === 'from before'))

  // --- Invites within limits, leaving, a new owner (DESIGN.md 16.65, 16.31) ---
  const w = await server('three', 7383)
  const oli = await w.member('Oli', { owner_code: w.code }); await isOpen(oli)
  const una = await w.member('Una'), vic = await w.member('Vic'); await isOpen(una); await isOpen(vic)
  const room = oli.rooms[0].id
  const H = 3600, now0 = () => Math.floor(Date.now() / 1000)
  const invite = async (c, hours, uses) => {
    const i = await c.vault.newInvite()
    const srv = (await c.api('POST', '/api/invites', { code: i.code, hours, uses })).status
    const rec = await c.vault.invite(uses, hours ? now0() + hours * H : 0, i).then(() => true, () => false)
    return { ...i, srv, rec }
  }
  let i = await invite(una, 24, 1)
  check('on a new public server everyone may invite one person for a day', i.srv === 200 && i.rec, i)
  for (const [what, h, n] of [['for longer', 25, 1], ['for more people', 24, 2], ['for good', 0, 1], ['for any number', 24, 0]]) {
    i = await invite(una, h, n); check(`not ${what}: neither the server nor the record takes it`, i.srv !== 200 && !i.rec, i)
  }
  const forged = async (c, type, f) => { await c.vault.sync(); return (await c.api('POST', '/api/vault/c', { entries: [await R.make(c.vault.community, c.me, type, f)] })).status }
  const wide = await C.invitePerson(C.random(32))
  await forged(una, 'invite', { pub: wide.pub, box: wide.box, uses: 0, until: 0 }); await oli.vault.sync()
  check('written past her own Eris it counts for nothing', !oli.vault.community.invites[wide.pub] && oli.vault.state === 'open')
  oli.send({ type: 'role-save', role_data: { id: 0, name: 'Hosts', color: '', perms: oli.hello.perm_list.find((p) => p.key === 'invite').bit, invite_hours: 168, invite_uses: 5 } })
  const roleId = await until(() => w.db((db) => db.prepare("SELECT id FROM roles WHERE name = 'Hosts'").get()?.id))
  oli.send({ type: 'member-roles', id: una.you.id, roles: [roleId] }); await oli.vault.grant(una.me.pub, ['invite'], { hours: 168, uses: 5 })
  await until(() => w.db((db) => db.prepare('SELECT COUNT(*) n FROM member_roles').get().n === 1))
  const ofUna = await invite(una, 168, 5); check('with a role that allows more: a week, for 5', ofUna.srv === 200 && ofUna.rec, ofUna)
  i = await invite(una, 169, 5); check('and no more than that', i.srv !== 200 && !i.rec, i)
  const ofVic = await invite(vic, 24, 1); const boss = await invite(oli, 0, 0)
  check("an administrator's invites have no limits", ofVic.rec && boss.srv === 200 && boss.rec, boss)
  await oli.vault.setMode('private'); await vic.vault.sync()
  check("private: ordinary members' invites end, an administrator's go on", !oli.vault.community.invites[ofVic.code] && !!oli.vault.community.invites[boss.code] && w.db((db) => db.prepare('SELECT COUNT(*) n FROM invites WHERE by <> 1').get().n) === 0, Object.keys(oli.vault.community.invites).length)
  i = await invite(vic, 24, 1); check('and not everyone invites any more', i.srv !== 200 && !i.rec, i)
  i = await invite(una, 24, 1); check('who has a role for it still does', i.srv === 200 && i.rec, i)
  // A power still in the record after its role is gone here: the server refuses it.
  await oli.vault.grant(una.me.pub, ['invite', 'remove'], { hours: 168, uses: 5 }); await una.vault.sync()
  check("whose role lets them remove nobody can't, whatever the record still says", (await una.vault.may('remove')) && await una.vault.remove(vic.me.pub).then(() => false, () => true) && (await oli.vault.sync(), !!oli.vault.community.people[vic.me.pub]))
  await oli.vault.remove(una.me.pub); oli.send({ type: 'member-remove', id: una.you.id, on: false })
  await until(() => w.db((db) => db.prepare('SELECT removed FROM members WHERE id = ?').get(una.you.id).removed))
  check("someone removed doesn't come back by an invite of their own", !oli.vault.community.invites[i.code] && await w.member('Una again', { secret: i.secret }).then(() => false, () => true))
  await until(() => vic.vault.community.epoch === oli.vault.community.epoch); await vic.say(room, 'before I go: bassoon'); await text(oli, 'before I go: bassoon')

  const row1 = () => w.db((db) => db.prepare('SELECT removed, leaving, role FROM members WHERE id = ?').get(vic.you.id))
  await vic.vault.leaving(7); await oli.vault.sync()
  check('leaving, in 7 days: everyone and the server know', oli.vault.community.people[vic.me.pub].leaving > now0() + 6 * 86400 && row1().leaving > now0() + 6 * 86400)
  check('nobody can put them out earlier by it', (await forged(oli, 'left', { who: vic.me.pub })) !== 200 && !!oli.vault.community.people[vic.me.pub] && !row1().removed)
  await vic.vault.staying(); await oli.vault.sync()
  check('staying after all', !oli.vault.community.people[vic.me.pub].leaving && !row1().leaving)
  check("the owner can't leave", await oli.vault.leaving(7).then(() => false, () => true))
  const was2 = oli.vault.community.epoch
  await vic.vault.leaving(0); await oli.vault.sync()
  await until(() => row1().removed && oli.vault.community.epoch > was2 && !oli.vault.community.people[vic.me.pub])
  check('their day come, they are out: record, server and a new key', row1().removed === 1 && oli.vault.community.epoch > was2 && !oli.vault.community.people[vic.me.pub], [row1(), was2, oli.vault.community.epoch, oli.errors])
  check('signed out everywhere', (await vic.api('GET', `/api/rooms/${room}/messages`)).status === 401 && await until(() => /4003/.test(vic.closed || '')), vic.closed)
  check('what they said stays', (await oli.history(room)).some((m) => m.text === 'before I go: bassoon' && m.member === 'Vic'))
  const wes = await w.member('Vic', { secret: boss.secret }); check('and their name is free for someone else', await isOpen(wes) && wes.you.id !== vic.you.id)

  const xia = await w.member('Xia', { secret: boss.secret }); await isOpen(xia)
  check("a member can't make themselves the owner", (await forged(xia, 'owner', { who: xia.me.pub })) !== 200 && oli.vault.community.people[oli.me.pub].can.includes('owner'))
  await oli.vault.sync(); await oli.vault.handOver(xia.me.pub); await xia.vault.sync(); await wes.vault.sync()
  const roles = w.db((db) => db.prepare('SELECT id, role FROM members WHERE removed = 0').all())
  check('the server handed over: hers in the record and on the server', xia.vault.community.people[xia.me.pub].can.includes('owner') && wes.vault.community.people[oli.me.pub].can[0] === 'admin' && roles.find((r) => r.id === xia.you.id).role === 'owner' && roles.find((r) => r.id === oli.you.id).role === 'admin', roles)
  check('she runs it, and he no longer does', (await xia.api('GET', '/api/admin/status')).status === 200 && (await oli.api('GET', '/api/admin/status')).status === 403)
  const set = await xia.api('POST', '/api/admin/settings', { inactive_days: 90 })
  check('clearing out is on, with nobody due who was just here', set.status === 200 && set.json.inactive.days === 90 && set.json.inactive.soon.length === 0, set.json)
  const e0 = xia.vault.community.epoch
  await xia.vault.remove([oli.me.pub, wes.me.pub]); check('several out at once take one new key', xia.vault.community.epoch === e0 + 1 && Object.keys(xia.vault.community.people).length === 1)

  // --- A record from before these rules ---
  const from = JSON.parse(fs.readFileSync(path.join(here, 'test-data/record-0.25.json')))
  const read = await R.follow(R.blank('c'), from.entries)
  check("a record written by 0.25.0 is read as it was: nobody who came by an old invite is out", JSON.stringify([Object.keys(read.people).sort(), Object.keys(read.invites).sort()]) === JSON.stringify([from.people, from.invites]), Object.keys(read.people).length)
  // What an app kept under the older rules is worked out anew, and has to be the same record.
  const keptOld = (change) => { const v = structuredClone(xia.store.get('vault:c')); delete v.rules; v.people = {}; change?.(v); const m = new Map([...xia.store].map(([k, x]) => [k, structuredClone(x)])); m.set('vault:c', v); return m }
  const again = async (store) => { const c = await client({ base: w.base, server: w.pin, slow: 0, seed: xia.seed, store }); c.token = xia.token; await c.open(); return c }
  const fine = await again(keptOld()); check('a state kept by an older Eris is worked out anew', await isOpen(fine) && !!fine.vault.community.people[xia.me.pub], fine.vault.problem)
  const odd = await again(keptOld((v) => (v.head = 'x'.repeat(43)))); check('and another record than before is noticed', odd.vault.state === 'bad' && /another record/.test(odd.vault.problem), [odd.vault.state, odd.vault.problem])
  console.log(bad ? `== ${bad} wrong` : '== all right')
} catch (err) {
  console.log('WRONG: ' + (err.stack || err)); bad++
}
process.exit(bad ? 1 : 0)

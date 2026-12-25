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
  console.log(bad ? `== ${bad} wrong` : '== all right')
} catch (err) {
  console.log('WRONG: ' + (err.stack || err)); bad++
}
process.exit(bad ? 1 : 0)

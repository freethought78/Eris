// Who feeds whom (src/lib/feeds.js, DESIGN.md 16.27), with made-up members:
// a few situations by hand, then thousands of random comings and goings, each
// checked against the owner's rules once things have settled. No connections,
// under a second.
import fs from 'node:fs'
const { Feeds } = await import('data:text/javascript,' + encodeURIComponent(fs.readFileSync(new URL('./src/lib/feeds.js', import.meta.url), 'utf8')))

let bad = 0
const check = (ok, what) => ok || (bad++, console.error('WRONG:', what))
let clock = 1_000_000
let rnd = 7
const rand = (n) => ((rnd = (rnd * 48271) % 2147483647), rnd % n)

// World: the members' apps, as voice.svelte.js behaves.
function world({ room = () => 99, seconds = 1 } = {}) {
  const w = { players: new Set(), here: new Set(), apps: new Map(), todo: [], sounds: [] }
  const f = (w.f = new Feeds({
    now: () => clock,
    players: () => w.players,
    here: (id) => w.here.has(id),
    report: (r) => (w.report = r),
    changed: (id, on) => w.sounds.push([id, on]),
    direct: (id) => (w.apps.get(id).direct = true, w.todo.push(() => w.apps.get(id)?.next && arrive(id, 0))),
    end: (id) => w.apps.has(id) && (w.apps.get(id).direct = false),
    send: (id, d) => w.todo.push(() => w.apps.get(id) && hear(id, d)),
  }))
  const ask = (id, more = {}) => {
    const a = w.apps.get(id)
    a.next = true
    f.ask(id, { can: a.can, able: a.able, ...more })
  }
  const arrive = (id, from) => {
    const a = w.apps.get(id)
    a.next = false
    a.from = from
    f.got(id, { from })
  }
  const serves = (g) => [...w.apps.values()].filter((a) => a.from === g).length
  const hear = (id, d) => {
    const a = w.apps.get(id)
    if (d.kind === 'relay-for') a.allowed.add(d.id)
    if (d.kind === 'relay-not') {
      a.allowed.delete(d.id)
      const b = w.apps.get(d.id)
      if (b?.from === id) (b.from = null), ask(d.id, { lost: id })
    }
    if (d.kind === 'watch-wait') {
      a.next = false
      if (d.stopped) {
        a.from = null
        for (const b of w.apps.values()) if (b.from === id) b.from = null // their picture stops too
      }
    }
    if (d.kind === 'watch-move') {
      if (d.front) a.can = true
      ask(id, d.lost ? { lost: d.lost } : {})
    }
    if (d.kind === 'watch-from') {
      const g = w.apps.get(d.from)
      check(d.from !== id, 'fed by themselves')
      if (!g || !g.allowed.has(id) || g.from === null) return ask(id, { lost: d.from })
      if (serves(d.from) - (a.from === d.from) >= room(d.from)) {
        f.room(d.from, { full: true })
        // Moving, with a picture: they keep it and say so. Else they ask again.
        if (a.from !== null && w.apps.has(a.from || id)) return (a.next = false), f.got(id, { from: a.from, lost: d.from })
        return ask(id, { lost: d.from })
      }
      arrive(id, d.from)
    }
  }
  w.join = (id, { can = true, able = true } = {}) => (w.here.add(id), w.apps.set(id, { id, can, able, from: null, next: false, allowed: new Set(), direct: false }), ask(id))
  w.ask = ask
  w.leave = (id, quietly) => {
    w.here.delete(id)
    w.apps.delete(id)
    w.players.delete(id)
    for (const a of w.apps.values()) if (a.from === id) a.from = null
    if (!quietly) f.gone(id)
  }
  w.settle = () => {
    for (let i = 0; i < 60; i++) {
      let n = 0
      while (w.todo.length && n++ < 5000) w.todo.shift()()
      check(n < 5000, 'never settles')
      clock += seconds * 1000
      f.arrange()
      if (!w.todo.length && i > 30) break
    }
  }
  return w
}
const from = (w) => Object.fromEntries([...w.apps.values()].map((a) => [a.id, a.from]))

// Everyone's fed, no circles, and the rules hold.
function rules(w, what, roomy) {
  const ours = [...w.apps.values()].filter((a) => a.from === 0)
  for (const p of w.players) if (w.apps.has(p)) check(w.apps.get(p).from === 0, `${what}: a player isn't fed by us: ${JSON.stringify(from(w))}`)
  const givers = [...w.players].some((p) => w.apps.get(p)?.can || w.apps.get(p)?.able)
  if (w.players.size) check(ours.every((a) => w.players.has(a.id)), `${what}: we send to others while someone plays: ${JSON.stringify(from(w))} players ${[...w.players]}`)
  for (const a of w.apps.values()) {
    if (roomy && (givers || !w.players.size)) check(a.from !== null, `${what}: ${a.id} gets nothing: ${JSON.stringify(from(w))} players ${[...w.players]}`)
    let n = 0
    for (let x = a; x?.from; x = w.apps.get(x.from)) if (++n > 50) break
    check(n <= 50, `${what}: a circle: ${JSON.stringify(from(w))}`)
    check(a.direct === (a.from === 0), `${what}: ${a.id} ${a.direct ? 'is still' : "isn't"} sent to by us`)
  }
}

// One player, then three watchers: we send to the player alone.
let w = world()
w.players.add(1)
w.join(1)
w.settle()
for (const id of [2, 3, 4]) w.join(id), w.settle()
rules(w, 'one player', true)
console.log('  one player, 3 watch:', JSON.stringify(from(w)))
// A watcher is handed a controller, then the first gives theirs back.
w.players.add(3)
w.f.arrange(), w.settle()
rules(w, 'a second player', true)
w.players.delete(1)
w.f.arrange(), w.settle()
rules(w, 'the first gave theirs back', true)
console.log('  then 3 plays instead:', JSON.stringify(from(w)))
// Whoever feeds others vanishes.
w.leave(3)
w.settle()
rules(w, 'the player left', true)

// Group watching: our line carries two; the third gets it from one of them.
w = world()
w.f.settled(5000, 21000)
check(w.f.cap === 2, `a line of 21 carries ${w.f.cap} of 5`)
for (const id of [1, 2, 3, 4, 5]) w.join(id), w.settle()
rules(w, 'group watching', true)
check([...w.apps.values()].filter((a) => a.from === 0).length === 2, `we send to two: ${JSON.stringify(from(w))}`)
console.log('  nobody plays, 5 watch:', JSON.stringify(from(w)))
w.players.add(4)
w.f.arrange(), w.settle()
rules(w, 'someone starts playing', true)
console.log('  then 4 plays:', JSON.stringify(from(w)))

// A player whose share doesn't come in the way passing on takes: asked to.
w = world()
w.players.add(1)
w.join(1, { can: false })
w.settle()
w.join(2), w.settle()
rules(w, 'the player is asked to pass it on', true)
check(w.apps.get(2).from === 1, `2 gets it from the player: ${JSON.stringify(from(w))}`)
// ...and one who can't: the other waits, as the rules want.
w = world()
w.players.add(1)
w.join(1, { can: false, able: false })
w.join(2), w.settle()
check(w.apps.get(2).from === null && !w.apps.get(2).direct, 'nobody can pass it on: they wait')

// Evenly spread.
w = world()
w.players.add(1), w.players.add(2)
w.join(1), w.join(2), w.settle()
for (let id = 3; id <= 14; id++) w.join(id), w.settle()
rules(w, 'twelve watch', true)
const loads = [...w.apps.keys()].map((g) => [...w.apps.values()].filter((a) => a.from === g).length)
check(Math.max(...loads) <= 3, `evenly: ${loads}`)
console.log('  2 players, 12 watch:', JSON.stringify(from(w)), 'each feeds', loads.join(' '))

// A power cut: 2 feeds 3 and 4, the player has room for one only.
w = world({ room: (g) => (g === 1 ? 1 : 99) })
w.players.add(1)
w.join(1), w.settle()
for (const id of [2, 3, 4]) w.join(id), w.settle()
const cut = w.apps.get(1) && [...w.apps.values()].find((a) => a.from === 1).id
const left = [...w.apps.values()].filter((a) => a.from === cut)
w.apps.delete(cut) // (still in the call, as far as anyone knows)
for (const a of left) (a.from = null), w.ask(a.id, { lost: cut })
w.f.room(1, { gone: cut })
w.settle()
check([...w.apps.values()].every((a) => a.from !== null), `after a power cut: ${JSON.stringify(from(w))}`)
rules(w, 'a power cut', true)
console.log('  one who passed it on went without a word:', JSON.stringify(from(w)))

// The best connections nearest to us, whenever they came: 1 and 2 can feed
// one and nobody, 3 can feed many.
const steps = (w, id) => { let n = 0; for (let x = w.apps.get(id); x?.from; x = w.apps.get(x.from)) n++; return n }
const many = (g) => ({ 1: 1, 2: 0 })[g] ?? 6
w = world({ room: many })
w.f.settled(8000, 16000)
w.join(1), w.settle()
w.join(2, { can: false, able: false }), w.settle()
w.join(3), w.settle()
for (const id of [4, 5]) w.join(id), w.settle()
for (let i = 0; i < 8; i++) (clock += 60_000), w.settle()
rules(w, 'the strongest came late', true)
check(steps(w, 3) < steps(w, 2) || steps(w, 3) < steps(w, 1), `who can feed many isn't nearer: ${JSON.stringify(from(w))}`)
console.log('  the strongest (3) came late:', JSON.stringify(from(w)))
// While someone plays: next to the player, not behind the weak.
w = world({ room: (g) => ({ 1: 2, 2: 0, 3: 1 })[g] ?? 6 })
w.players.add(1), w.join(1), w.settle()
w.join(2, { can: false, able: false }), w.settle()
for (const id of [3, 4, 5, 6]) w.join(id), w.settle()
for (let i = 0; i < 10; i++) (clock += 60_000), w.settle()
rules(w, 'the strongest behind the weak', true)
check([4, 5, 6].some((id) => steps(w, id) === 1), `none who can feed many is next to the player: ${JSON.stringify(from(w))}`)
check(steps(w, 2) > 1, `who can feed nobody is next to the player: ${JSON.stringify(from(w))}`)
console.log('  someone plays, 2 can feed nobody:', JSON.stringify(from(w)))
// And then it stays as it is.
const calm = JSON.stringify(from(w))
for (let i = 0; i < 20; i++) (clock += 60_000), w.settle()
check(JSON.stringify(from(w)) === calm, `places keep changing: ${calm} ${JSON.stringify(from(w))}`)

// The player can feed one, and that one can feed nobody: the others don't wait
// behind them.
w = world({ room: (g) => (g === 1 ? 1 : g === 2 ? 0 : 6) })
w.players.add(1), w.join(1), w.settle()
w.join(2, { can: false, able: false }), w.settle()
for (const id of [3, 4]) w.join(id), w.settle()
for (let i = 0; i < 6; i++) (clock += 30_000), w.settle()
rules(w, 'the only place taken', true)
console.log('  the only place taken by one who can feed nobody:', JSON.stringify(from(w)))

// What the report of a group's share says.
w = world()
w.players.add(1), w.join(1), w.settle()
for (const id of [2, 3]) w.join(id), w.settle()
w.f.how(3, { s: 60, bad: 2, fps: 59, lost: 0.1 })
w.leave(3), w.settle()
w.f.clear()
check(w.report?.most === 3 && w.report.played[0] === 1 && w.report.who.length === 3, `the report: ${JSON.stringify(w.report)}`)
check(w.report.who[2].how?.fps === 59 && w.report.who[2].from.length === 1, `the report's third: ${JSON.stringify(w.report?.who[2])}`)
w = world()
w.join(1), w.settle(), w.f.clear()
check(!w.report, 'a report about one watcher')

// Random comings and goings.
for (let run = 0; run < 400; run++) {
  const tight = run % 2
  w = world({ room: tight ? (g) => 1 + (g % 3) : () => 99 })
  w.f.settled(5000, 5000 + rand(40000))
  let next = 1
  for (let step = 0; step < 40; step++) {
    const ids = [...w.apps.keys()]
    const any = ids[rand(ids.length || 1)]
    const what = rand(10)
    if (what < 4 || !ids.length) w.join(next++, { can: rand(4) > 0, able: rand(6) > 0 })
    else if (what < 6) w.leave(any, rand(2))
    else if (what < 7) w.players.size < 3 && w.players.add(any)
    else if (what < 8) w.players.delete([...w.players][0])
    else if (w.todo.length) w.todo.shift()()
    w.f.arrange()
    for (let n = rand(6); n > 0 && w.todo.length; n--) w.todo.shift()()
  }
  clock += 200_000 // (what was full, or avoided, is tried again)
  w.settle()
  rules(w, `run ${run}`, !tight)
  if (bad > 10) break
}
console.log(bad ? `== who feeds whom: ${bad} wrong` : '== who feeds whom: right in every situation tried')
process.exit(bad ? 1 : 0)

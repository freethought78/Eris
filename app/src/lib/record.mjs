// A space's record (DESIGN.md 16.63): signed entries, each naming the one
// before it. Every app works out from it, by itself, who's in, who may do
// what and which key is in use; the server only keeps it. An entry that isn't
// signed right, or isn't the next one, means someone changed the record: an
// app never goes past it, and says so. One that's signed but not allowed (any
// member can send the server one) counts for nothing, in every app alike.
//
// An entry is {body, sig}: body the exact text that was signed (JSON: space,
// seq, prev, type, by, at and its own fields), so nobody has to write it the
// same way again.
import { hash, verify } from './crypt.mjs'

export const COMMUNITY = 'c'
export const roomSpace = (id) => 'r' + id
// RULES goes up when entries can mean something they didn't: a state kept from
// an older Eris is then worked out anew from the first entry (vault.mjs).
export const RULES = 2
const KEEP = 400 // how many entries' hashes are remembered, to compare with others'

export const blank = (space) => ({ rules: RULES, space, id: '', seq: 0, head: '', mode: 'public', people: {}, past: {}, invites: {}, epoch: 0, keyId: '', chained: true, stale: false, unlink: false, ids: {}, all: [], hashes: {}, removals: {} })

const FAIL = (why) => { throw new Error(why) }
const isAdmin = (st, pub) => !!st.people[pub]?.can.some((c) => c === 'owner' || c === 'admin')
const can = (st, pub, what) => isAdmin(st, pub) || (!!st.people[pub] && (st.people[pub].can.includes(what) || st.all.includes(what)))
const POWERS = ['admin', 'invite', 'forever', 'remove']
const count = (n, most) => (Number.isInteger(n) && n > 0 ? Math.min(n, most) : 0)
// limits: how far someone's invites may go: {hours, uses}, 0 for no limit.
const limits = (v) => (v && typeof v === 'object' ? { hours: count(v.hours, 8760), uses: count(v.uses, 1000) } : undefined)
// mayInvite: whether they may make this invite. 'invite' is for ones that end
// by themselves, within their limits; 'forever' for any (DESIGN.md 16.65).
// A power given before there were limits has none, or people who came by such
// an invite would be out again when the record is read anew.
function mayInvite(st, pub, e) {
  if (isAdmin(st, pub)) return true
  const p = st.people[pub]
  return [[p.can, p.inv], [st.all, st.allInv]].some(([can, inv]) => {
    if (can.includes('forever')) return true
    if (!can.includes('invite')) return false
    if (!inv) return true
    return e.until > 0 && (!inv.hours || e.until - e.at <= inv.hours * 3600 + 120) && (!inv.uses || (e.uses > 0 && e.uses <= inv.uses))
  })
}
const isKey = (s) => typeof s === 'string' && /^[A-Za-z0-9_-]{43}$/.test(s)

// make: the next entry, signed. who: crypt.mjs person.
export async function make(st, who, type, fields = {}, at = Math.floor(Date.now() / 1000)) {
  const body = JSON.stringify({ space: st.space, seq: st.seq + 1, prev: st.head, type, by: who.pub, at, ...fields })
  return { body, sig: await who.sign('eris-record-v1|' + body) }
}
// What someone joining signs with their invite: them, in this space.
export const joinWords = (id, pub, box) => `eris-join-v1|${id}|${pub}|${box}`

// add: the state after one more entry. st isn't changed. outer: the
// community's state, for a room's record. strict: throws when the entry isn't
// allowed (for what we're about to send ourselves).
export async function add(st, entry, outer = null, strict = false) {
  let e
  try {
    e = JSON.parse(entry.body)
  } catch {
    FAIL('an entry is not readable')
  }
  if (e.space !== st.space || e.seq !== st.seq + 1 || e.prev !== st.head) FAIL(`entry ${st.seq + 1} is out of place`)
  if (!isKey(e.by) || !(await verify(e.by, 'eris-record-v1|' + entry.body, entry.sig))) FAIL(`entry ${e.seq} isn't signed by who it says`)
  const h = await hash(entry.body)
  // Needs more of the community's record than we have: that first.
  if (e.type === 'gone' && outer && e.at_c > outer.seq && !outer.latest) throw Object.assign(new Error('behind'), { behind: true })
  let s = structuredClone(st)
  try {
    await apply(s, e, h, outer)
  } catch (err) {
    if (strict || st.seq === 0) throw err
    s = structuredClone(st) // (as if it weren't there)
  }
  s.seq = e.seq
  s.head = h
  s.hashes[e.seq] = h.slice(0, 12)
  delete s.hashes[e.seq - KEEP]
  return s
}

// apply: what an entry does, or a throw when it may not.
async function apply(s, e, h, outer) {
  const put = (pub, box, more = {}) => {
    if (!isKey(pub) || !isKey(box)) FAIL(`entry ${e.seq}: a key is missing`)
    s.people[pub] = { box, can: [], since: e.seq, ...more }
    delete s.past[pub]
  }
  const drop = (pub) => {
    s.past[pub] = { box: s.people[pub].box, until: e.seq }
    if (!s.community) s.removals[h.slice(0, 20)] = pub // (what shows a room that they left the community)
    delete s.people[pub]
    s.stale = true
  }
  // The invites they made end with them, or they'd come back in by one. (The
  // public link isn't theirs.)
  const dropInvites = (pub) => { for (const [p, i] of Object.entries(s.invites)) if (i.by === pub && !i.link) delete s.invites[p] }
  // A room whose last keeper went: whoever has been in it longest runs it.
  const keeper = () => {
    if (!s.community || Object.keys(s.people).some((p) => isAdmin(s, p))) return
    const next = Object.entries(s.people).sort((a, b) => a[1].since - b[1].since || (a[0] < b[0] ? -1 : 1))[0]
    if (next) next[1].can = ['admin']
  }
  const inside = () => s.people[e.by] || FAIL(`entry ${e.seq} is by someone who isn't in`)
  const admin = () => isAdmin(s, e.by) || FAIL(`entry ${e.seq} is by someone who may not do that`)

  if (s.seq === 0) {
    if (e.type !== 'found') FAIL('the record has no beginning')
    s.id = h
    s.mode = e.mode === 'private' ? 'private' : 'public'
    s.community = e.community || ''
    s.at = e.at
    s.waiting = {} // members from before the record: they need no invite
    for (const p of e.known || []) if (isKey(p)) s.waiting[p] = true
    put(e.by, e.box, { can: ['owner'] })
  } else {
    switch (e.type) {
      case 'join': { // by whoever comes in
        if (s.people[e.by]) FAIL(`entry ${e.seq}: they are in already`)
        if (s.past[e.by]?.now) FAIL(`entry ${e.seq}: that key was replaced`)
        const inv = e.via && s.invites[e.via]
        if (e.via) {
          if (!inv) FAIL(`entry ${e.seq}: no such invite`)
          if (inv.left === 0 || (inv.until && e.at > inv.until)) FAIL(`entry ${e.seq}: that invite is used up`)
          if (!(await verify(e.via, joinWords(s.id, e.by, e.box), e.proof))) FAIL(`entry ${e.seq}: they didn't have the invite`)
          if (inv.left > 0 && --inv.left === 0) delete s.invites[e.via]
        } else if (!s.waiting?.[e.by] && !(s.mode === 'public' && !s.community)) FAIL(`entry ${e.seq}: they weren't invited`)
        if (s.waiting) delete s.waiting[e.by]
        put(e.by, e.box, { via: e.via || '' })
        break
      }
      case 'add': // into a private room: community members, by one who runs it
        admin()
        if (!s.community) FAIL(`entry ${e.seq}: nobody is put in a community`)
        for (const p of e.who || []) if (!s.people[p.pub]) put(p.pub, p.box)
        break
      case 'remove': {
        const t = s.people[e.who] || FAIL(`entry ${e.seq}: they aren't in`)
        if (e.who !== e.by) {
          if (!can(s, e.by, 'remove')) FAIL(`entry ${e.seq} is by someone who may not do that`)
          if (t.can.includes('owner') || (t.can.includes('admin') && !s.people[e.by].can.includes('owner'))) FAIL(`entry ${e.seq}: only the owner removes administrators`)
        }
        drop(e.who)
        if (e.inv) dropInvites(e.who) // (entries from before 0.26 don't say so: those are read as they were)
        keeper()
        break
      }
      case 'leaving': // the community, on a day they choose (DESIGN.md 16.31): until then they can still stay
        if (s.community || inside().can.includes('owner')) FAIL(`entry ${e.seq}: the owner hands the server over first`)
        if (!(e.on >= e.at && e.on <= e.at + 60 * 86400)) FAIL(`entry ${e.seq}: a bad day`)
        inside().leaving = e.on
        break
      case 'staying':
        delete inside().leaving
        break
      case 'left': { // their day has come: anyone in it may note that
        inside()
        const t = s.people[e.who]
        if (!t?.leaving || e.at < t.leaving) FAIL(`entry ${e.seq}: they aren't leaving, or not yet`)
        drop(e.who)
        dropInvites(e.who)
        break
      }
      case 'gone': // out of a room because they left the community: anyone in it may note that
        inside()
        if (!s.people[e.who] || !outer || outer.removals[e.proof] !== e.who) FAIL(`entry ${e.seq}: they haven't left`)
        drop(e.who)
        keeper()
        break
      case 'open': // a private room is open to everyone from now on, or private again
        admin()
        if (!s.community) FAIL(`entry ${e.seq}: only for a room`)
        s.open = !!e.open
        break
      case 'grant': {
        admin()
        if (e.who === '*') { // what everybody may do: only invite
          s.all = (e.can || []).filter((c) => c === 'invite' || c === 'forever')
          s.allInv = limits(e.inv)
          break
        }
        const t = s.people[e.who] || FAIL(`entry ${e.seq}: they aren't in`)
        const want = [...new Set((e.can || []).filter((c) => POWERS.includes(c)))]
        const owner = s.people[e.by].can.includes('owner')
        if (t.can.includes('owner') || (!owner && (t.can.includes('admin') || want.includes('admin')))) FAIL(`entry ${e.seq}: only the owner makes administrators`)
        t.can = want
        t.inv = limits(e.inv)
        break
      }
      case 'owner': // the community (or room) handed to another
        if (!inside().can.includes('owner') || !s.people[e.who]) FAIL(`entry ${e.seq} is by someone who may not do that`)
        s.people[e.by].can = ['admin']
        s.people[e.who].can = ['owner']
        delete s.people[e.who].leaving
        break
      case 'invite':
        inside()
        if (!mayInvite(s, e.by, e)) FAIL(`entry ${e.seq} is by someone who may not make such an invite`)
        if (!isKey(e.pub) || !isKey(e.box) || s.people[e.pub] || s.invites[e.pub]) FAIL(`entry ${e.seq}: a bad invite`)
        s.invites[e.pub] = { box: e.box, by: e.by, left: e.uses > 0 ? e.uses : -1, until: e.until > 0 ? e.until : 0, ...(e.link ? { link: String(e.link) } : {}) }
        break
      case 'uninvite':
        if (!s.invites[e.pub]) FAIL(`entry ${e.seq}: no such invite`)
        if (!isAdmin(s, e.by) && s.invites[e.pub].by !== e.by) FAIL(`entry ${e.seq} is by someone who may not do that`)
        delete s.invites[e.pub]
        s.stale = true // (whoever had the link may have taken the key with it)
        break
      case 'mode':
        admin()
        if (s.community || !['public', 'private'].includes(e.mode)) FAIL(`entry ${e.seq}: a bad mode`)
        // Newcomers to a public one read nothing from when it was private: the
        // next key doesn't open the ones before it.
        s.unlink = s.unlink || (e.mode === 'public' && s.mode === 'private')
        s.mode = e.mode
        // Links given to everyone stop with it; those made for someone stay.
        if (e.mode === 'private') for (const [p, i] of Object.entries(s.invites)) if (i.link || (e.strict && !isAdmin(s, i.by))) delete s.invites[p]
        // Nor does everyone go on inviting: administrators choose anew who may.
        // (Entries from before 0.26 didn't say so: those are read as they were.)
        if (e.mode === 'private' && e.strict) (s.all = []), (s.allInv = undefined)
        s.stale = true
        break
      case 'key': // a new key: an administrator any time; anyone in, when one is due
        inside()
        if (!s.stale && !isAdmin(s, e.by) && s.epoch > 0) FAIL(`entry ${e.seq}: no new key was due`)
        if (e.epoch !== s.epoch + 1 || typeof e.id !== 'string') FAIL(`entry ${e.seq}: a bad key`)
        if (s.unlink && e.chained !== false) FAIL(`entry ${e.seq}: that key may not open the ones before it`)
        Object.assign(s, { epoch: e.epoch, keyId: e.id, chained: e.chained !== false, stale: false, unlink: false })
        s.ids[e.epoch] = e.id
        break
      case 'rekey': { // someone's account has a new key: signed by the old and the new
        const t = inside()
        if (!isKey(e.pub) || !isKey(e.box) || s.people[e.pub] || !(await verify(e.pub, joinWords(s.id, e.pub, e.box), e.proof))) FAIL(`entry ${e.seq}: a bad new key`)
        s.people[e.pub] = { ...t, box: e.box }
        s.past[e.by] = { box: t.box, until: e.seq, now: e.pub }
        if (!s.community) s.removals[h.slice(0, 20)] = e.by
        delete s.people[e.by]
        s.stale = true
        break
      }
      default:
        FAIL(`entry ${e.seq}: "${e.type}" isn't something this Eris knows`)
    }
  }
}

// follow: the state after all of entries.
export async function follow(st, entries, outer = null) {
  for (const e of entries) st = await add(st, e, outer)
  return st
}

export { isAdmin, can }
// boxOf: a person's locking key, also once they've left (their messages stay).
export const boxOf = (st, pub) => st.people[pub]?.box || st.past[pub]?.box || ''

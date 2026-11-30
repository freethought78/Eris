// Your own emoji (DESIGN.md 15; on Discord, Nitro's): pictures kept in this
// app on this PC (IndexedDB), to use on any server. Using one on a server
// that hasn't got it adds it there as that server's emoji first (so everyone
// there sees it), and remembers it for next time.
const DB = 'eris-my-emoji'

function db() {
  return new Promise((resolve, reject) => {
    const r = indexedDB.open(DB, 1)
    r.onupgradeneeded = () => r.result.createObjectStore('emoji', { keyPath: 'name' })
    r.onsuccess = () => resolve(r.result)
    r.onerror = () => reject(r.error)
  })
}
async function store(mode) {
  return (await db()).transaction('emoji', mode).objectStore('emoji')
}
const done = (req) => new Promise((resolve, reject) => ((req.onsuccess = () => resolve(req.result)), (req.onerror = () => reject(req.error))))

const urls = new Map() // name -> object URL for showing it

// myEmoji: [{name, url}], by name.
export async function myEmoji() {
  try {
    const all = await done((await store('readonly')).getAll())
    return all
      .sort((a, b) => a.name.localeCompare(b.name))
      .map((e) => {
        if (!urls.has(e.name)) urls.set(e.name, URL.createObjectURL(new Blob([e.data], { type: e.type })))
        return { name: e.name, url: urls.get(e.name) }
      })
  } catch {
    return []
  }
}

const cleanName = (n) => String(n || '').toLowerCase().replace(/[^a-z0-9_]+/g, '_').replace(/^_+|_+$/g, '').slice(0, 32)

async function freeName(name) {
  const s = await store('readonly')
  let n = cleanName(name) || 'emoji'
  for (let i = 2; await done(s.get(n)); i++) n = cleanName(name).slice(0, 29) + '_' + i
  return n
}

// keep puts a picture among your own emoji; `from` notes a server that
// already has it ({address, name, file}).
export async function keep(name, blob, from = null) {
  const rec = { name: await freeName(name), type: blob.type || 'image/png', data: await blob.arrayBuffer(), on: {} }
  if (from) rec.on[from.address] = { name: from.name, file: from.file }
  await done((await store('readwrite')).put(rec))
  return rec.name
}

// keepFromServer keeps one of a server's emoji.
export async function keepFromServer(conn, x) {
  const r = await fetch(conn.emojiUrl(x.name))
  if (!r.ok) throw new Error(`Couldn't get :${x.name}: (${r.status}).`)
  return keep(x.name, await r.blob(), { address: conn.entry.address, name: x.name, file: x.file })
}

export async function forget(name) {
  await done((await store('readwrite')).delete(name))
  if (urls.has(name)) URL.revokeObjectURL(urls.get(name))
  urls.delete(name)
}

// use gives the :name: one of your emoji has on conn's server, adding it
// there first if it isn't there yet.
export async function use(conn, name) {
  const rec = await done((await store('readonly')).get(name))
  if (!rec) throw new Error('That emoji is gone.')
  const addr = conn.entry.address
  const there = rec.on?.[addr]
  if (there && conn.emoji.some((e) => e.name === there.name && e.file === there.file)) return there.name
  let n = rec.name
  for (let i = 2; conn.emoji.some((e) => e.name === n); i++) n = rec.name.slice(0, 29) + '_' + i
  await conn.addEmoji(n, new File([rec.data], n, { type: rec.type }))
  // The server tells everyone its new emoji list in a moment.
  for (let t = 0; t < 50 && !conn.emoji.some((e) => e.name === n); t++) await new Promise((r) => setTimeout(r, 100))
  const added = conn.emoji.find((e) => e.name === n)
  if (added) {
    rec.on = { ...(rec.on || {}), [addr]: { name: n, file: added.file } }
    await done((await store('readwrite')).put(rec))
  }
  return n
}

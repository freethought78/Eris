// Your own game packs (DESIGN.md 12.8), kept in this app on this PC
// (IndexedDB: packs with pictures can be big), to set out on any server's
// table or add to a server's library.
const DB = 'eris-packs'

function db() {
  return new Promise((resolve, reject) => {
    const r = indexedDB.open(DB, 1)
    r.onupgradeneeded = () => r.result.createObjectStore('packs', { keyPath: 'key' })
    r.onsuccess = () => resolve(r.result)
    r.onerror = () => reject(r.error)
  })
}

async function store(mode) {
  return (await db()).transaction('packs', mode).objectStore('packs')
}

const done = (req) => new Promise((resolve, reject) => ((req.onsuccess = () => resolve(req.result)), (req.onerror = () => reject(req.error))))

// myPacks: [{key, name, author, ...}] without their contents.
export async function myPacks() {
  try {
    const all = await done((await store('readonly')).getAll())
    return all.map(({ key, pack }) => ({ key, name: pack.name, author: pack.author || '', licence: pack.licence || '', players: pack.players || '' })).sort((a, b) => a.name.localeCompare(b.name))
  } catch {
    return []
  }
}

export async function myPack(key) {
  return (await done((await store('readonly')).get(key)))?.pack || null
}

export async function keepPack(pack) {
  const key = (pack.name || 'game') + ' ' + Date.now().toString(36)
  await done((await store('readwrite')).put({ key, pack }))
  return key
}

export async function dropPack(key) {
  await done((await store('readwrite')).delete(key))
}

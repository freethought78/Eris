// Encrypted files (DESIGN.md 16.28): a server with outside storage gives
// each file its own key; the app encrypts the file before it leaves this PC
// and decrypts it when it comes back, so the storage only ever holds
// unreadable data. The format is server/efile.go's: pieces of 1 MiB, each
// sealed with AES-256-GCM; piece i's nonce is i (8 bytes, big-endian), three
// zero bytes, then 1 on the last piece. Both sides make the same bytes
// (efile.test.mjs and efile_test.go check one shared example).

export const CHUNK = 1 << 20
const TAG = 16

export const pieces = (n) => Math.max(1, Math.ceil(n / CHUNK))
export const sealedSize = (n) => n + TAG * pieces(n)

function nonce(i, last) {
  const n = new Uint8Array(12)
  new DataView(n.buffer).setBigUint64(0, BigInt(i))
  n[11] = last ? 1 : 0
  return n
}

function fromB64url(s) {
  const b = atob(s.replace(/-/g, '+').replace(/_/g, '/'))
  return Uint8Array.from(b, (c) => c.charCodeAt(0))
}

const importKey = (key, use) => crypto.subtle.importKey('raw', fromB64url(key), 'AES-GCM', false, [use])

// seal: the file (a Blob or File), encrypted, as a Blob of its pieces.
export async function seal(file, key, progress) {
  const k = await importKey(key, 'encrypt')
  const n = pieces(file.size)
  const parts = []
  for (let i = 0; i < n; i++) {
    const plain = await file.slice(i * CHUNK, (i + 1) * CHUNK).arrayBuffer()
    parts.push(new Uint8Array(await crypto.subtle.encrypt({ name: 'AES-GCM', iv: nonce(i, i === n - 1) }, k, plain)))
    progress?.((i + 1) / n)
  }
  return new Blob(parts)
}

// open: a fetched file (a Response) decrypted piece by piece as it arrives,
// as a Blob of type. size: the file's own size, so a cut-off answer fails.
export async function open(res, key, size, type, progress) {
  const k = await importKey(key, 'decrypt')
  const n = pieces(size)
  const reader = res.body.getReader()
  const parts = []
  let buf = new Uint8Array(0)
  let i = 0
  const want = (j) => (j === n - 1 ? size - j * CHUNK : CHUNK) + TAG
  const take = async () => {
    while (i < n && buf.length >= want(i)) {
      const piece = buf.subarray(0, want(i))
      try {
        parts.push(new Uint8Array(await crypto.subtle.decrypt({ name: 'AES-GCM', iv: nonce(i, i === n - 1) }, k, piece)))
      } catch {
        throw new Error('the file is damaged, or its key is wrong')
      }
      buf = buf.slice(want(i))
      i++
      progress?.(i / n)
    }
  }
  for (;;) {
    const { done, value } = await reader.read()
    if (done) break
    const joined = new Uint8Array(buf.length + value.length)
    joined.set(buf)
    joined.set(value, buf.length)
    buf = joined
    await take()
  }
  if (i !== n || buf.length) throw new Error("the file didn't arrive whole")
  return new Blob(parts, { type })
}

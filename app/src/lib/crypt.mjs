// The locks (DESIGN.md 16.63): only standard parts, put together here and
// nowhere else. Signing: Ed25519. Between two: X25519. One key for many:
// AES-256-GCM. A key handed to one member: HPKE (RFC 9180, the hpke
// library). All of it is the browser's own (WebCrypto), so it's the same in
// the app, in browsers and in Node (app/test-vault.mjs, bots).
//
// Every use names what it's for and where ("eris-...|community|room"), so
// nothing made for one place is any good in another.
import { CipherSuite, KEM_DHKEM_X25519_HKDF_SHA256, KDF_HKDF_SHA256, AEAD_AES_256_GCM } from 'hpke'

const subtle = crypto.subtle
const enc = new TextEncoder()
const dec = new TextDecoder()
export const utf8 = (s) => enc.encode(s)
export const b64 = (buf) => {
  const b = new Uint8Array(buf)
  let s = ''
  for (let i = 0; i < b.length; i += 8192) s += String.fromCharCode(...b.subarray(i, i + 8192))
  return btoa(s).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}
export const unb64 = (s) => Uint8Array.from(atob(s.replace(/-/g, '+').replace(/_/g, '/')), (c) => c.charCodeAt(0))
export const random = (n) => crypto.getRandomValues(new Uint8Array(n))
export const newKey = () => random(32)
export const hash = async (s) => b64(await subtle.digest('SHA-256', typeof s === 'string' ? utf8(s) : s))
const join = (...parts) => {
  const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0))
  let at = 0
  for (const p of parts) (out.set(p, at), (at += p.length))
  return out
}

// derive: 32 bytes for one purpose out of a secret.
export async function derive(secret, purpose) {
  const k = await subtle.importKey('raw', secret, 'HKDF', false, ['deriveBits'])
  return new Uint8Array(await subtle.deriveBits({ name: 'HKDF', hash: 'SHA-256', salt: new Uint8Array(0), info: utf8(purpose) }, k, 256))
}

// A private key's 32 bytes, wrapped as WebCrypto takes them (PKCS #8).
const P8 = { Ed25519: [0x30, 0x2e, 2, 1, 0, 0x30, 5, 6, 3, 0x2b, 0x65, 0x70, 4, 0x22, 4, 0x20], X25519: [0x30, 0x2e, 2, 1, 0, 0x30, 5, 6, 3, 0x2b, 0x65, 0x6e, 4, 0x22, 4, 0x20] }
async function fromSeed(name, seed, uses) {
  const priv = await subtle.importKey('pkcs8', join(new Uint8Array(P8[name]), seed), { name }, true, uses)
  return { priv, pub: (await subtle.exportKey('jwk', priv)).x }
}

// person: everything one holder of a seed can do: sign, and open what's
// sealed to them. An account (its Ed25519 seed), an invite (its secret), a
// room's password. {pub, box, sign, boxPriv}
const persons = new Map()
export async function person(seed, signSeed = seed) {
  const id = b64(seed)
  if (!persons.has(id)) {
    persons.set(id, (async () => {
      const s = await fromSeed('Ed25519', signSeed, ['sign'])
      const x = await fromSeed('X25519', await derive(seed, 'eris-box-v1'), ['deriveBits'])
      return { pub: s.pub, box: x.pub, boxPriv: x.priv, sign: async (text) => b64(await subtle.sign('Ed25519', s.priv, utf8(text))) }
    })())
  }
  return persons.get(id)
}
// The account's, from its key as the app keeps it (account.svelte.js).
export const accountPerson = (priv) => person(unb64(priv).slice(-32))
// An invite's, from the secret in its link.
export const invitePerson = async (secret) => person(secret, await derive(secret, 'eris-invite-sign-v1'))
// A room's password's: slow to work out on purpose, so guesses cost.
export async function passwordPerson(password, place, rounds = 600000) {
  const k = await subtle.importKey('raw', utf8(password.normalize('NFC')), 'PBKDF2', false, ['deriveBits'])
  const secret = new Uint8Array(await subtle.deriveBits({ name: 'PBKDF2', hash: 'SHA-256', salt: utf8('eris-door-v1|' + place), iterations: rounds }, k, 256))
  return invitePerson(secret)
}

const verifiers = new Map()
export async function verify(pub, text, sig) {
  try {
    if (!verifiers.has(pub)) verifiers.set(pub, subtle.importKey('raw', unb64(pub), 'Ed25519', false, ['verify']))
    return await subtle.verify('Ed25519', await verifiers.get(pub), unb64(sig), utf8(text))
  } catch {
    return false
  }
}

// lock / unlock: with a key many have. where: what it's for and where it
// belongs; opened anywhere else, it fails.
const aes = (key, use) => subtle.importKey('raw', key, 'AES-GCM', false, [use])
export async function lock(key, where, data, iv = random(12)) {
  const ct = await subtle.encrypt({ name: 'AES-GCM', iv, additionalData: utf8(where) }, await aes(key, 'encrypt'), typeof data === 'string' ? utf8(data) : data)
  return b64(join(iv, new Uint8Array(ct)))
}
export async function unlock(key, where, sealed) {
  const b = unb64(sealed)
  return new Uint8Array(await subtle.decrypt({ name: 'AES-GCM', iv: b.slice(0, 12), additionalData: utf8(where) }, await aes(key, 'decrypt'), b.slice(12)))
}
export const text = (bytes) => dec.decode(bytes)
// lockSame: the same words in the same place always come out the same, so
// the server can count equal reactions without knowing them.
export async function lockSame(key, where, words) {
  const k = await subtle.importKey('raw', await derive(key, 'eris-same-v1'), { name: 'HMAC', hash: 'SHA-256' }, false, ['sign'])
  const iv = new Uint8Array(await subtle.sign('HMAC', k, utf8(where + '|' + words))).slice(0, 12)
  return lock(key, where, words, iv)
}
// keyId: says which key it is, without saying the key.
export const keyId = async (key) => b64((await derive(key, 'eris-key-id-v1')).slice(0, 16))

// sealTo / openFrom: for one person's locking key.
const suite = new CipherSuite(KEM_DHKEM_X25519_HKDF_SHA256, KDF_HKDF_SHA256, AEAD_AES_256_GCM)
export async function sealTo(box, where, data) {
  const { encapsulatedSecret, ciphertext } = await suite.Seal(await suite.DeserializePublicKey(unb64(box)), data, { info: utf8(where) })
  return b64(join(encapsulatedSecret, ciphertext))
}
export async function openFrom(who, where, sealed) {
  const b = unb64(sealed)
  return suite.Open(who.boxPriv, b.slice(0, 32), b.slice(32), { info: utf8(where) })
}

// between: the key two people share, each working it out alone.
export async function between(me, theirBox, where) {
  const pub = await subtle.importKey('raw', unb64(theirBox), 'X25519', false, [])
  const shared = new Uint8Array(await subtle.deriveBits({ name: 'X25519', public: pub }, me.boxPriv, 256))
  return derive(shared, `eris-two-v1|${where}|${[me.box, theirBox].sort().join('|')}`)
}

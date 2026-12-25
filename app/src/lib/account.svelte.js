// One account everywhere (DESIGN.md 16.36): the member's key pair, the same
// on every device and client, made here (Ed25519, WebCrypto) and kept by the
// app (desktop: its folder; web: the browser's storage). Each server knows
// the member by its public key: an app registers it with every server it's
// on (signed in with its token), and a device with the key signs in to any
// of them by signing that server's one-time challenge.
//
// The key moves to another device or client by a one-time link: encrypted
// here, with the list of servers, under a random secret that only the link
// carries (after "#", never sent anywhere); the encrypted blob waits in the
// mailbox beside the web client (web/functions) until it's opened once, or
// 10 minutes have passed.

import { bridge, isWeb } from './bridge.js'
import { httpBase, parseLink, webLink } from './conn.svelte.js'
import { LINK_BASE } from './defaults.js'
import { accountPerson } from './crypt.mjs'

const b64 = (buf) => btoa(String.fromCharCode(...new Uint8Array(buf))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
const unb64 = (s) => Uint8Array.from(atob(s.replace(/-/g, '+').replace(/_/g, '/')), (c) => c.charCodeAt(0))
const text = new TextEncoder()
const ALG = { name: 'Ed25519' }

async function makeKey() {
  const kp = await crypto.subtle.generateKey(ALG, true, ['sign', 'verify'])
  return {
    pub: b64(await crypto.subtle.exportKey('raw', kp.publicKey)),
    priv: b64(await crypto.subtle.exportKey('pkcs8', kp.privateKey)),
    key: kp.privateKey,
  }
}

async function importKey(saved) {
  return { pub: saved.pub, priv: saved.priv, old: saved.old || [], key: await crypto.subtle.importKey('pkcs8', unb64(saved.priv), ALG, true, ['sign']) }
}

// The servers, as they travel with the key: each by its desktop link and its
// name for browsers.
function travelling(entry, conn, pin) {
  if (isWeb) return { web: entry.address, link: conn?.desktopLink || '' }
  return { link: `eris://${entry.address}#${pin}`, web: conn?.webName || entry.address.replace(/:\d+$/, '') }
}

class Account {
  pub = $state('')
  #id = null // {pub, priv, key}
  #app = null // {list(), conns(), add(entry)}: App.svelte

  attach(app) {
    this.#app = app
  }

  async ready() {
    if (this.#id) return this.#id
    const saved = await bridge.identityLoad?.()
    this.#id = saved?.pub && saved?.priv ? await importKey(saved) : await this.#fresh()
    this.pub = this.#id.pub
    return this.#id
  }

  // The account as the locks use it (crypt.mjs): now, and with the keys it
  // had before, which still open what was written for them.
  person = async () => accountPerson((await this.ready()).priv)
  before = async () => Promise.all(((await this.ready()).old || []).map(accountPerson))

  async #fresh() {
    const id = await makeKey()
    await bridge.identitySave({ pub: id.pub, priv: id.priv })
    return id
  }

  // proof: a signed challenge from the server at entry, naming that server
  // (its pinned fingerprint, or its name for browsers: server/keys.go).
  async proof(entry, id) {
    id ||= await this.ready()
    const r = await bridge.api({ method: 'GET', url: httpBase(entry) + '/api/key/challenge' })
    if (r.status !== 200 || !r.json?.challenge) return null
    // The server as this app knows it: its name for browsers; otherwise the
    // fingerprint the app checks it by (a server that moved to a new name
    // keeps its pin in the app, not in the saved entry: 16.13).
    const name = isWeb ? 'web:' + entry.address.replace(/:\d+$/, '') : entry.pin || (await bridge.pinOf?.(entry.address)) || ''
    if (!name) return null
    const sig = await crypto.subtle.sign(ALG, id.key, text.encode(`eris-key|${name}|${r.json.challenge}`))
    return { pubkey: id.pub, challenge: r.json.challenge, sig: b64(sig) }
  }

  // sync: after a server's hello, register our key there if the account has
  // none yet; another key there means this device isn't linked to it.
  async sync(conn, theirs) {
    const id = await this.ready()
    if (theirs === id.pub) return (conn.keyNote = '')
    if (theirs) {
      conn.keyNote = "This device has another account key than yours here: link it from a device that has your account (Settings, Your account)."
      return
    }
    const p = await this.proof(conn.entry, id)
    if (!p) return
    const r = await bridge.api({ method: 'POST', url: httpBase(conn.entry) + '/api/key', token: conn.entry.token, body: p })
    console.info(`account: key ${r.status === 200 ? 'registered' : 'not registered (' + (r.json?.error || r.status) + ')'} on ${conn.entry.address}`)
  }

  // login: a session on the server at entry for the account with our key.
  async login(entry) {
    const p = await this.proof(entry)
    if (!p) throw new Error("the server didn't answer")
    const r = await bridge.api({ method: 'POST', url: httpBase(entry) + '/api/key/login', body: p })
    if (r.status !== 200) throw new Error(r.json?.error || `the server answered ${r.status}`)
    return r.json // {token, member}
  }

  async #payload(id) {
    const conns = this.#app?.conns() || {}
    const servers = []
    for (const e of this.#app?.list() || []) servers.push(travelling(e, conns[e.address], e.pin || (await bridge.pinOf?.(e.address)) || ''))
    return { v: 1, pub: id.pub, priv: id.priv, old: id.old || [], servers }
  }

  // makeLink: a one-time link that signs another device in as this account.
  async makeLink() {
    const id = await this.ready()
    const slot = b64(crypto.getRandomValues(new Uint8Array(16)))
    const secret = crypto.getRandomValues(new Uint8Array(32))
    const key = await crypto.subtle.importKey('raw', secret, 'AES-GCM', false, ['encrypt'])
    const iv = crypto.getRandomValues(new Uint8Array(12))
    const sealed = new Uint8Array(await crypto.subtle.encrypt({ name: 'AES-GCM', iv }, key, text.encode(JSON.stringify(await this.#payload(id)))))
    const blob = new Uint8Array(iv.length + sealed.length)
    blob.set(iv)
    blob.set(sealed, iv.length)
    const res = await fetch(`${LINK_BASE}/api/link/${slot}`, { method: 'PUT', body: blob })
    if (!res.ok) throw new Error(`the link couldn't be made (${res.status})`)
    return `${LINK_BASE}/#link=${slot}.${b64(secret)}`
  }

  // useLink: this device becomes the account in the link, on its servers.
  async useLink(link) {
    const m = /([A-Za-z0-9_-]{22,64})\.([A-Za-z0-9_-]{43})/.exec(String(link || ''))
    if (!m) throw new Error("that isn't an Eris sign-in link")
    const res = await fetch(`${LINK_BASE}/api/link/${m[1]}`)
    if (!res.ok) throw new Error(res.status === 404 ? 'this link was used already, or has run out: make a new one' : `the link couldn't be opened (${res.status})`)
    const blob = new Uint8Array(await res.arrayBuffer())
    const key = await crypto.subtle.importKey('raw', unb64(m[2]), 'AES-GCM', false, ['decrypt'])
    const plain = await crypto.subtle.decrypt({ name: 'AES-GCM', iv: blob.slice(0, 12) }, key, blob.slice(12))
    return this.#adopt(JSON.parse(new TextDecoder().decode(plain)))
  }

  // #adopt: take the account (its key) and sign in to each of its servers.
  async #adopt(p) {
    if (!p?.pub || !p?.priv) throw new Error("that doesn't hold an account")
    this.#id = await importKey(p)
    this.pub = p.pub
    await bridge.identitySave({ pub: p.pub, priv: p.priv, old: p.old || [] })
    const out = { joined: [], failed: [] }
    for (const s of p.servers || []) {
      const label = s.web || s.link
      try {
        let entry
        if (isWeb) entry = { address: s.web || webLink(s.link).address, pin: '' }
        else {
          if (!s.link) throw new Error('it has no address for the app')
          const l = parseLink(s.link)
          await bridge.pin(l.address, l.pin)
          entry = { address: l.address, pin: l.pin }
        }
        const r = await this.login(entry)
        await this.#app.add({ ...entry, token: r.token, name: r.member.name, role: r.member.role })
        out.joined.push(label)
      } catch (err) {
        out.failed.push(`${label}: ${err.message || err}`)
      }
    }
    return out
  }

  // A recovery file: the account's key and servers, to keep somewhere safe.
  async recoveryFile() {
    const id = await this.ready()
    return new Blob([JSON.stringify({ eris_account: 1, ...(await this.#payload(id)) }, null, 2)], { type: 'application/json' })
  }

  async useFile(file) {
    const p = JSON.parse(await file.text())
    if (!p?.eris_account) throw new Error("that isn't an Eris recovery file")
    return this.#adopt(p)
  }

  // replaceKey: a new key pair for the account on every server it's on; every
  // other device and session is signed out there until linked again.
  async replaceKey() {
    const next = await makeKey()
    const was = await this.ready()
    next.old = [was.priv, ...(was.old || [])].slice(0, 20)
    const out = { done: [], failed: [] }
    for (const [address, conn] of Object.entries(this.#app?.conns() || {})) {
      // First every record there, signed by the old key; then the server.
      if (conn.locked) await conn.vault.rekey(await accountPerson(next.priv)).catch((err) => console.warn(`account: ${err.message || err}`))
      const p = await this.proof(conn.entry, next).catch(() => null)
      const r = p ? await bridge.api({ method: 'POST', url: httpBase(conn.entry) + '/api/key', token: conn.entry.token, body: { ...p, replace: true } }) : null
      if (r?.status === 200) out.done.push(conn.serverName || address)
      else out.failed.push(`${conn.serverName || address}: ${r?.json?.error || "it didn't answer"}`)
    }
    if (out.done.length) {
      this.#id = next
      this.pub = next.pub
      await bridge.identitySave({ pub: next.pub, priv: next.priv, old: next.old })
      for (const c of Object.values(this.#app?.conns() || {})) c.vault.sync()
    }
    return out
  }
}

export const account = new Account()

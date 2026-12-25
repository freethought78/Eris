// The web version of the bridge (DESIGN.md 17, 16.35): what the interface
// asks of the PC, done by the browser instead. The web client is served by
// Cloudflare Pages; each server it joins answers it on its own name (port
// 443, a certificate the browser checks as for any site: server/web.go).
// What only the desktop app can do (the streaming
// helper, hosting a server, the key outside the window, updates, the VPN
// check) is left out: those calls are missing here, or do nothing.

import { version } from '../../package.json'

const SERVERS = 'eris-web-servers'

// call: one request to the server; the same answer shape as the desktop's.
async function call({ method = 'GET', url, token, type, body, timeout }) {
  try {
    const res = await fetch(url, {
      method,
      headers: { ...(token ? { Authorization: 'Bearer ' + token } : {}), ...(type ? { 'Content-Type': type } : {}) },
      body,
      credentials: 'omit',
      signal: AbortSignal.timeout(timeout || 10000),
    })
    let json = null
    try {
      json = await res.json()
    } catch {}
    return { status: res.status, json }
  } catch (err) {
    return { status: 0, json: { error: err.message || String(err) } }
  }
}

// Memberships as saved (a server's name, and its token).
const ours = (list) => (Array.isArray(list) ? list : []).filter((s) => s && typeof s.address === 'string' && typeof s.token === 'string')

let helperListener = null

// When this page was last used, for showing as Away (App.svelte). A browser
// says only what happens in the page itself.
let used = Date.now()
for (const e of ['pointerdown', 'pointermove', 'keydown', 'wheel', 'touchstart']) globalThis.addEventListener?.(e, () => (used = Date.now()), { capture: true, passive: true })

export const webBridge = {
  web: true,
  idleSeconds: async () => Math.floor((Date.now() - used) / 1000),
  info: async () => ({ version, platform: 'web', canHost: false, dev: false, auto: null, test: false }),
  loadServers: async () => {
    try {
      return ours(JSON.parse(localStorage.getItem(SERVERS) || '[]'))
    } catch {
      return []
    }
  },
  saveServers: async (list) => localStorage.setItem(SERVERS, JSON.stringify(ours(list))),
  // The account key (DESIGN.md 16.36), in this browser's storage.
  identityLoad: async () => {
    try {
      return JSON.parse(localStorage.getItem('eris-web-identity') || 'null')
    } catch {
      return null
    }
  },
  identitySave: async (id) => localStorage.setItem('eris-web-identity', JSON.stringify({ pub: id.pub, priv: id.priv, old: id.old || [] })),
  api: ({ body, ...req }) => call({ ...req, type: body !== undefined ? 'application/json' : undefined, body: body !== undefined ? JSON.stringify(body) : undefined }),
  upload: ({ url, token, type, data }) => call({ method: 'POST', url, token, type: type || 'application/octet-stream', body: data, timeout: 10 * 60 * 1000 }),
  download: (url) => {
    const a = document.createElement('a')
    a.href = url
    a.download = ''
    a.click()
  },
  pin: async () => {}, // the browser checks the certificate itself
  focusWindow: () => window.focus(),
  hostStatus: async () => null,
  checkUpdate: () => {}, // always the newest: the server serves this page
  appSettings: async () => ({ closeToTray: false }),
  clipboardFiles: async () => [],
  logTail: async () => '',
  // The streaming helper isn't here: Play Together and Go Live need the app.
  onHelper: (fn) => (helperListener = fn),
  startHelper: async (role, opts) => {
    helperListener?.({ role, run: opts?.run || 0, msg: { type: 'error', error: 'that needs the Eris app on your PC' } })
  },
  stopHelper: () => {},
  sendHelper: () => {},
  installPadDriver: async () => ({ ok: false, error: 'that needs the Eris app on your PC' }),
}

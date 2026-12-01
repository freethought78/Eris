import { version } from '../../package.json'

export const isBrowser = !window.eris

const serverKey = 'eris-browser-server'
export const joinFingerprint = /^[A-Za-z0-9_-]{43}$/

export function browserBase({ address, pin }) {
  if (address === location.host && !pin) return location.origin
  return `${location.origin}/remote/${encodeURIComponent(address)}/${encodeURIComponent(pin)}`
}

function sameOriginURL(url, prefix) {
  const target = new URL(url, location.origin)
  const path = target.pathname.replace(/^\/remote\/[^/]+\/[^/]+(?=\/api\/)/, '')
  if (target.origin !== location.origin || !path.startsWith(prefix)) {
    throw new Error('Eris requests must go through the local client.')
  }
  return target
}

async function request({ method, url, token, type, body }) {
  try {
    const response = await fetch(sameOriginURL(url, '/api/'), {
      method,
      headers: {
        ...(token ? { Authorization: 'Bearer ' + token } : {}),
        ...(type ? { 'Content-Type': type } : {}),
      },
      body,
      credentials: 'omit',
      redirect: 'error',
    })
    const json = await response.json().catch(() => null)
    return { status: response.status, json }
  } catch (error) {
    return { status: 0, json: { error: error.message } }
  }
}

// The Electron preload supplies the same transport and storage calls.
export const platform = window.eris ?? {
  info: async () => ({ version, platform: 'browser', canHost: false }),
  loadServers: async () => {
    try {
      const saved = JSON.parse(localStorage.getItem(serverKey))
      const entries = Array.isArray(saved) ? saved : [saved]
      return entries.filter((entry) => typeof entry?.token === 'string' && typeof entry.address === 'string' &&
        (entry.address === location.host && !entry.pin || typeof entry.pin === 'string' && joinFingerprint.test(entry.pin)))
    } catch {
      return []
    }
  },
  saveServers: async (entries) => {
    if (entries.length) localStorage.setItem(serverKey, JSON.stringify(entries))
    else localStorage.removeItem(serverKey)
  },
  api: ({ body, ...req }) => request({
    ...req,
    type: body === undefined ? undefined : 'application/json',
    body: JSON.stringify(body),
  }),
  upload: ({ data, type, ...req }) => request({
    ...req,
    method: 'POST',
    type: type || 'application/octet-stream',
    body: data,
  }),
  download: (url) => {
    const link = document.createElement('a')
    link.href = sameOriginURL(url, '/api/files/').href
    link.download = ''
    link.click()
  },
  focusWindow: () => window.focus(),
  // Link previews from this PC's own local server (server/preview.go),
  // never the server the link was posted on.
  preview: async (url) => {
    const r = await request({ method: 'GET', url: `${location.origin}/api/preview?u=${encodeURIComponent(url)}` })
    if (r.status !== 200 || !r.json?.url) return null
    return { ...r.json, image: r.json.image ? location.origin + r.json.image : '' }
  },
}

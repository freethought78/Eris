import { version } from '../../package.json'

export const isBrowser = !window.eris

const serverKey = 'eris-browser-server'

function sameOriginURL(url, prefix) {
  const target = new URL(url, location.origin)
  if (target.origin !== location.origin || !target.pathname.startsWith(prefix)) {
    throw new Error('The browser client only connects to its local Eris server.')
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
      const entry = JSON.parse(localStorage.getItem(serverKey))
      return entry?.address === location.host && typeof entry.token === 'string' ? [entry] : []
    } catch {
      return []
    }
  },
  saveServers: async ([entry]) => {
    if (entry) localStorage.setItem(serverKey, JSON.stringify(entry))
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
}

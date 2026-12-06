// Link previews, read by this app itself (DESIGN.md 15.3): a linked page's
// site, title, a few words and its picture. Each member's app reads its own,
// never the server they're on, as when they open the link. The same rules
// as the browser client's local server (server/preview.go): only addresses
// on the public internet (checked after DNS, for every redirect too, so a
// link can't make this PC read something on its own network), at most
// 512 KB of a page and 3 MB of a picture, 4 redirects, 10 seconds. The
// picture comes back as a data: URL. What was found is kept for a few hours.
const http = require('node:http')
const https = require('node:https')
const dns = require('node:dns')
const net = require('node:net')
const zlib = require('node:zlib')

const MAX_PAGE = 512 << 10
const MAX_IMAGE = 3 << 20
const TTL = 6 * 60 * 60 * 1000
const IMAGE_TYPES = new Set(['image/png', 'image/jpeg', 'image/gif', 'image/webp', 'image/avif'])

let localOK = false // tests: pages on this PC
function allowLocal(on) {
  localOK = !!on
}

// publicIP: an address on the internet, not this PC, the home network, a
// carrier's shared range or anything else that isn't the public internet.
function publicIP(ip) {
  if (net.isIPv4(ip)) {
    const [a, b, c] = ip.split('.').map(Number)
    return !(
      a === 0 || a === 10 || a === 127 || a >= 224 ||
      (a === 100 && (b & 0xc0) === 64) ||
      (a === 169 && b === 254) ||
      (a === 172 && (b & 0xf0) === 16) ||
      (a === 192 && b === 168) ||
      (a === 192 && b === 0 && c === 0) ||
      (a === 198 && (b & 0xfe) === 18)
    )
  }
  if (net.isIPv6(ip)) {
    const x = ip.toLowerCase()
    const mapped = /^::ffff:(\d+\.\d+\.\d+\.\d+)$/.exec(x)
    if (mapped) return publicIP(mapped[1])
    if (x === '::' || x === '::1') return false
    const first = parseInt(x.split(':')[0] || '0', 16)
    if ((first & 0xffc0) === 0xfe80) return false // link-local
    if ((first & 0xfe00) === 0xfc00) return false // unique local (home networks)
    if ((first & 0xff00) === 0xff00) return false // multicast
    return true
  }
  return false
}

const allowed = (ip) => localOK || publicIP(ip)

// lookup: DNS, keeping only public addresses (a name can't point here).
function lookup(hostname, options, cb) {
  dns.lookup(hostname, { ...options, all: true }, (err, addrs) => {
    if (err) return cb(err)
    const ok = addrs.filter((a) => allowed(a.address))
    if (!ok.length) return cb(Object.assign(new Error('not a public address'), { code: 'ENOTFOUND' }))
    if (options.all) cb(null, ok)
    else cb(null, ok[0].address, ok[0].family)
  })
}

// get: one URL, following up to 4 redirects; resolves {res, url, body}
// with at most `max` bytes of the body (null when it was longer).
function get(raw, accept, max, deadline, hops = 0) {
  return new Promise((resolve, reject) => {
    let u
    try {
      u = new URL(raw)
    } catch {
      return reject(new Error('not a link'))
    }
    if (u.protocol !== 'http:' && u.protocol !== 'https:') return reject(new Error('not a web link'))
    const host = u.hostname.replace(/^\[|\]$/g, '')
    if (net.isIP(host) && !allowed(host)) return reject(new Error('not a public address'))
    const left = deadline - Date.now()
    if (left <= 0) return reject(new Error('too slow'))
    const req = (u.protocol === 'https:' ? https : http).get(u, {
      lookup,
      timeout: Math.min(left, 6000),
      headers: {
        // Some sites only give their preview tags to link-preview robots.
        'User-Agent': 'Mozilla/5.0 (compatible; ErisLinkPreview/1.0)',
        Accept: accept,
        'Accept-Language': 'en',
        'Accept-Encoding': 'gzip, deflate, br',
      },
    })
    const timer = setTimeout(() => req.destroy(new Error('too slow')), left)
    const done = (f, v) => (clearTimeout(timer), f(v))
    req.on('timeout', () => req.destroy(new Error('too slow')))
    req.on('error', (e) => done(reject, e))
    req.on('response', (res) => {
      if (res.statusCode >= 300 && res.statusCode < 400 && res.headers.location) {
        res.resume()
        clearTimeout(timer)
        if (hops >= 4) return reject(new Error('too many redirects'))
        let next
        try {
          next = new URL(res.headers.location, u).toString()
        } catch {
          return reject(new Error('bad redirect'))
        }
        return get(next, accept, max, deadline, hops + 1).then(resolve, reject)
      }
      let stream = res
      const enc = String(res.headers['content-encoding'] || '').toLowerCase()
      if (enc === 'gzip' || enc === 'x-gzip') stream = res.pipe(zlib.createGunzip())
      else if (enc === 'deflate') stream = res.pipe(zlib.createInflate())
      else if (enc === 'br') stream = res.pipe(zlib.createBrotliDecompress())
      const chunks = []
      let size = 0
      let over = false
      stream.on('data', (c) => {
        size += c.length
        if (size > max) {
          over = true
          chunks.push(c.subarray(0, Math.max(0, c.length - (size - max))))
          res.destroy()
          stream.destroy()
          done(resolve, { res, url: u, body: null, partial: Buffer.concat(chunks) })
          return
        }
        chunks.push(c)
      })
      stream.on('end', () => !over && done(resolve, { res, url: u, body: Buffer.concat(chunks) }))
      stream.on('error', (e) => !over && done(reject, e))
    })
  })
}

const typeOf = (res) => String(res.headers['content-type'] || '').toLowerCase().split(';')[0].trim()

async function image(raw, deadline) {
  const r = await get(raw, 'image/avif,image/webp,image/png,image/jpeg,image/gif;q=0.9', MAX_IMAGE, deadline)
  const t = typeOf(r.res)
  if (r.res.statusCode !== 200 || !IMAGE_TYPES.has(t) || !r.body?.length) return ''
  return `data:${t};base64,${r.body.toString('base64')}`
}

const unescape = (s) =>
  s.replace(/&(#x[0-9a-f]+|#\d+|amp|lt|gt|quot|apos|#39|nbsp);/gi, (m, e) => {
    const k = e.toLowerCase()
    if (k[0] === '#') {
      const n = k[1] === 'x' ? parseInt(k.slice(2), 16) : parseInt(k.slice(1), 10)
      try {
        return String.fromCodePoint(n)
      } catch {
        return m
      }
    }
    return { amp: '&', lt: '<', gt: '>', quot: '"', apos: "'", nbsp: ' ' }[k] ?? m
  })
const squash = (s) => s.split(/\s+/).filter(Boolean).join(' ')
function clip(s, n) {
  const chars = [...s]
  return chars.length <= n ? s : chars.slice(0, n - 1).join('').trim() + '…'
}

// page: the preview of one link, or null.
// A video's title and channel come from YouTube's own oEmbed answer (Dev
// Notes #228). Videos whose uploader turned off embedding get no oEmbed
// answer (401), so for those the watch page itself is read: it's big (about
// 2 MB), and its title tags sit roughly halfway, so up to YT_PAGE is read.
const YT = /^https?:\/\/(?:www\.|m\.)?(?:youtube\.com\/(?:watch|shorts\/|live\/|embed\/)|youtu\.be\/)/i
const YT_PAGE = 1536 << 10
const ytResult = (raw, title, channel) =>
  title?.trim() ? { url: raw, site: 'YouTube', title: clip(squash(title), 200), description: clip(squash(String(channel || '')), 120) } : null
async function youtube(raw, deadline) {
  const r = await get('https://www.youtube.com/oembed?format=json&url=' + encodeURIComponent(raw), 'application/json', 64 << 10, deadline)
  if (r.res.statusCode === 200 && r.body) {
    const j = JSON.parse(r.body.toString('utf8'))
    if (j && typeof j.title === 'string') return ytResult(raw, j.title, j.author_name)
  }
  const w = await get(raw, 'text/html', YT_PAGE, deadline)
  if (w.res.statusCode !== 200) return null
  const head = (w.body ?? w.partial ?? Buffer.alloc(0)).toString('utf8')
  const title = /<meta\s+property="og:title"\s+content="([^"]*)"/i.exec(head)?.[1]
  const channel = /<link\s+itemprop="name"\s+content="([^"]*)"/i.exec(head)?.[1]
  return ytResult(raw, title && unescape(title), channel && unescape(channel))
}

async function page(raw) {
  const deadline = Date.now() + 10000
  if (YT.test(raw)) return youtube(raw, deadline)
  const r = await get(raw, 'text/html,application/xhtml+xml;q=0.9,image/*;q=0.8,*/*;q=0.5', MAX_PAGE, deadline)
  if (r.res.statusCode !== 200) return null
  const site = r.url.hostname.replace(/^www\./, '')
  const t = typeOf(r.res)
  if (t.startsWith('image/')) {
    // A link straight to a picture: the picture (refetched only if the
    // first read was cut short by the page limit).
    const img = r.body && IMAGE_TYPES.has(t) ? `data:${t};base64,${r.body.toString('base64')}` : await image(r.url.toString(), deadline).catch(() => '')
    return img ? { url: raw, site, image: img } : null
  }
  if (!t.includes('html')) return null
  const buf = r.body ?? r.partial ?? Buffer.alloc(0)
  const cs = /charset=([\w-]+)/i.exec(String(r.res.headers['content-type'] || ''))?.[1]?.toLowerCase()
  let head = buf.toString(cs === 'iso-8859-1' || cs === 'windows-1252' || cs === 'latin1' ? 'latin1' : 'utf8')
  const end = head.toLowerCase().indexOf('</head>')
  if (end > 0) head = head.slice(0, end)
  const meta = {}
  for (const tag of head.match(/<meta\s[^>]*>/gis) || []) {
    const a = {}
    for (const m of tag.matchAll(/([a-z:_-]+)\s*=\s*("([^"]*)"|'([^']*)'|([^\s>]+))/gis)) a[m[1].toLowerCase()] = m[3] ?? m[4] ?? m[5] ?? ''
    const k = ((a.property || '') + (a.name || '')).toLowerCase()
    if (k && a.content && !meta[k]) meta[k] = unescape(a.content)
  }
  const first = (...keys) => keys.map((k) => (meta[k] || '').trim()).find(Boolean) || ''
  let title = first('og:title', 'twitter:title')
  if (!title) {
    const m = /<title[^>]*>(.*?)<\/title>/is.exec(head)
    if (m) title = unescape(m[1]).trim()
  }
  const p = {
    url: raw,
    site: clip(first('og:site_name') || site, 80),
    title: clip(squash(title), 200),
    description: clip(squash(first('og:description', 'twitter:description', 'description')), 350),
  }
  const color = first('theme-color')
  if (/^#[0-9a-f]{3,8}$/i.test(color)) p.color = color
  if (!p.title && !p.description) return null
  const img = first('og:image:secure_url', 'og:image', 'og:image:url', 'twitter:image', 'twitter:image:src')
  if (img) {
    try {
      const iu = new URL(img, r.url)
      if (iu.protocol === 'http:' || iu.protocol === 'https:') p.image = await image(iu.toString(), deadline).catch(() => '')
    } catch {}
  }
  return p
}

// preview: what a link shows (cached; four reads at a time), or null.
const cache = new Map() // url -> {at, p: Promise}
let running = 0
const waiting = []
async function slot(fn) {
  if (running >= 4) await new Promise((r) => waiting.push(r))
  running++
  try {
    return await fn()
  } finally {
    running--
    waiting.shift()?.()
  }
}

function preview(raw) {
  if (typeof raw !== 'string' || raw.length > 2000) return Promise.resolve(null)
  let key
  try {
    const u = new URL(raw)
    if (u.protocol !== 'http:' && u.protocol !== 'https:') return Promise.resolve(null)
    u.hash = ''
    key = u.toString()
  } catch {
    return Promise.resolve(null)
  }
  const hit = cache.get(key)
  if (hit && Date.now() - hit.at < TTL) return hit.p
  if (cache.size > 500) {
    for (const [k, v] of cache) if (Date.now() - v.at > TTL || cache.size > 400) cache.delete(k)
  }
  const p = slot(() => page(key)).catch(() => null)
  cache.set(key, { at: Date.now(), p })
  return p
}

module.exports = { preview, publicIP, allowLocal }

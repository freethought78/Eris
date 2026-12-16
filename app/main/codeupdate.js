// Code updates (DESIGN.md 16.38): after installing, Eris updates by downloading
// only its own code (app.asar), the helper and the server, not Electron. Each
// release has a list for each platform, code-<os>-<arch>.json:
//   { version, base, files: [{ path, sha256, size, url, mode? }] }
// Files are stored by content (tools/release.sh), so a file that didn't change
// keeps its old address, isn't uploaded again, and isn't downloaded again
// either: it's copied from the version already on this PC. A ".gz" address is
// compressed; every file is checked against its sha256 before it's used.
// The new version goes in <code root>/<version>/ and current.json names it;
// main/boot.js starts it. Kept free of Electron, so it can be tested on its
// own (app/test-codeupdate.mjs).
let fs
try {
  fs = require('original-fs') // (Electron: app.asar is a file here, not a folder)
} catch {
  fs = require('node:fs')
}
const path = require('node:path')
const crypto = require('node:crypto')
const zlib = require('node:zlib')
const { newer } = require('./version.js')

const RELEASES = 'https://github.com/freethought78/Eris/releases'

function platform() {
  const os = process.platform === 'win32' ? 'windows' : process.platform
  const arch = process.arch === 'x64' ? 'amd64' : process.arch
  return `${os}-${arch}`
}

// Where a track's newest list is: the stable track's latest release, or the
// rolling "test" pre-release for Eris Test (16.37).
function listURL(track) {
  if (process.env.ERIS_CODE_LIST_URL) return process.env.ERIS_CODE_LIST_URL // (testing: a local copy)
  const name = `code-${platform()}.json`
  return track === 'test' ? `${RELEASES}/download/test/${name}` : `${RELEASES}/latest/download/${name}`
}

const sha256 = (buf) => crypto.createHash('sha256').update(buf).digest('hex')

function current(root) {
  try {
    return JSON.parse(fs.readFileSync(path.join(root, 'current.json'), 'utf8'))
  } catch {
    return null
  }
}

async function fetchList(url, fetchFn = fetch) {
  const r = await fetchFn(url, { redirect: 'follow', cache: 'no-store' })
  if (r.status === 404) return null // no list yet (a release from before code updates)
  if (!r.ok) throw new Error(`${url}: ${r.status}`)
  return r.json()
}

// plan: what a list means for this app. 'latest': nothing newer. 'code': a
// code update. 'installer': newer, but for another Electron (a full update).
// 'failed': this very version didn't start properly here: wait for a newer one.
function plan(list, { running, base, root }) {
  if (!list?.version || !newer(list.version, running)) return 'latest'
  if (list.base !== base) return 'installer'
  const cur = current(root)
  if (cur && cur.version === list.version && !cur.good && (cur.tries || 0) >= 2) return 'failed'
  return 'code'
}

// The files already on this PC, by checksum (each version folder keeps its list).
function known(root) {
  const have = new Map()
  let dirs = []
  try {
    dirs = fs.readdirSync(root)
  } catch {}
  for (const d of dirs) {
    try {
      const l = JSON.parse(fs.readFileSync(path.join(root, d, 'code.json'), 'utf8'))
      for (const f of l.files) {
        const p = path.join(root, d, f.path)
        if (fs.existsSync(p)) have.set(f.sha256, p)
      }
    } catch {}
  }
  return have
}

function safePath(p) {
  const n = path.normalize(String(p || ''))
  if (!n || path.isAbsolute(n) || n.split(/[\\/]/).includes('..')) throw new Error(`bad file name in the list: ${p}`)
  return n
}

// install: the list's files into <root>/<version>/, then current.json points
// at it (not yet marked good). progress(done, total), in bytes of the files
// themselves, as they arrive.
async function install(list, { root, fetchFn = fetch, progress = () => {} }) {
  const dest = path.join(root, list.version)
  const tmp = dest + '.part'
  fs.rmSync(tmp, { recursive: true, force: true })
  fs.mkdirSync(tmp, { recursive: true })
  const have = known(root)
  // Progress counts what's downloaded; files copied from this PC don't.
  const total = list.files.filter((f) => !have.has(f.sha256)).reduce((n, f) => n + (f.size || 0), 0) || 1
  let done = 0
  for (const f of list.files) {
    const out = path.join(tmp, safePath(f.path))
    fs.mkdirSync(path.dirname(out), { recursive: true })
    let buf
    if (have.has(f.sha256)) buf = fs.readFileSync(have.get(f.sha256))
    else {
      const r = await fetchFn(f.url, { redirect: 'follow' })
      if (!r.ok) throw new Error(`${f.path}: ${r.status}`)
      // Read as it comes, so the progress moves within a file too.
      const len = Number(r.headers?.get?.('content-length')) || 0
      const parts = []
      let got = 0
      if (r.body && Symbol.asyncIterator in r.body) {
        for await (const c of r.body) {
          parts.push(Buffer.from(c))
          got += c.length
          if (len) progress(done + Math.min(1, got / len) * (f.size || 0), total)
        }
        buf = Buffer.concat(parts)
      } else buf = Buffer.from(await r.arrayBuffer())
      if (/\.gz$/.test(new URL(f.url).pathname)) buf = zlib.gunzipSync(buf)
    }
    if (sha256(buf) !== f.sha256) throw new Error(`${f.path}: the download doesn't match its checksum`)
    fs.writeFileSync(out, buf)
    if (f.mode) fs.chmodSync(out, f.mode)
    if (!have.has(f.sha256)) {
      done += f.size || 0
      progress(done, total)
    }
  }
  fs.writeFileSync(path.join(tmp, 'code.json'), JSON.stringify(list))
  fs.rmSync(dest, { recursive: true, force: true })
  fs.renameSync(tmp, dest)
  const old = current(root)
  const prev = old?.good ? old.version : old?.prev || '' // kept until this one has started properly
  fs.writeFileSync(path.join(root, 'current.json'), JSON.stringify({ version: list.version, base: list.base, good: false, tries: 0, prev }))
  return dest
}

// markGood: the running update started properly; older versions go, except
// the one before it.
function markGood(root, version) {
  const cur = current(root)
  if (!cur || cur.version !== version || cur.good) return
  const prev = cur.prev || ''
  fs.writeFileSync(path.join(root, 'current.json'), JSON.stringify({ ...cur, good: true, tries: 0 }))
  for (const d of fs.readdirSync(root)) {
    // (never an update being downloaded right now: found testing, 2026-12-15)
    if (d === 'current.json' || d === version || d === prev || d.endsWith('.part')) continue
    fs.rmSync(path.join(root, d), { recursive: true, force: true })
  }
}

module.exports = { platform, listURL, fetchList, plan, install, markGood, current }

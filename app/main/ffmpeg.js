// FFmpeg for the Windows streaming helper (ptsend.exe and ptrecv.exe load its
// DLLs). It isn't in the installer or in Eris's releases: it's downloaded once,
// straight from the people who build it (BtbN's FFmpeg-Builds, the LGPL build;
// their last build of each month is kept for two years), checked against its
// checksum, and only its DLLs and license are kept, in this PC's Eris folder,
// across Eris's updates until ffmpeg.json names another version (DESIGN.md
// 16.33, 16.39). Linux uses the system's FFmpeg.

const { app, net } = require('electron')
const crypto = require('node:crypto')
const fs = require('node:fs')
const path = require('node:path')
const { spawn } = require('node:child_process')

const pin = require('./ffmpeg.json') // {tag, url, sha256, kept_until, dlls}

const root = () => path.join(app.getPath('userData'), 'ffmpeg')
const dirOf = (p) => path.join(root(), p.tag)
const dir = () => dirOf(pin)
const haveAll = (d, p = pin) => p.dlls.every((f) => fs.existsSync(path.join(d, f)))

// What's happening, for the window (never silent: DESIGN.md 16.40):
// {state: 'idle'|'downloading'|'unpacking'|'ready'|'error', done, total, error}.
let status = { state: 'idle' }
let tell = () => {}
const set = (s) => {
  status = s
  tell(status)
}
const pending = new Map() // tag -> promise

// ensure: where the DLLs are once they're here ('' when not needed: not
// Windows, or a development copy whose DLLs sit beside the helper, near).
function ensure(near) {
  if (process.platform !== 'win32' || (near && haveAll(near)) || !pin.tag) return Promise.resolve('')
  return fetchPin(pin)
}

// fetchPin: a given FFmpeg (this one, or the next version's, fetched as part
// of a code update before Eris restarts into it: updater.js).
function fetchPin(p, progress) {
  if (haveAll(dirOf(p), p)) return Promise.resolve(dirOf(p))
  if (!pending.has(p.tag)) {
    pending.set(p.tag, fetchIt(p, progress).finally(() => pending.delete(p.tag)))
  }
  return pending.get(p.tag)
}

async function fetchIt(p, progress = () => {}) {
  fs.mkdirSync(root(), { recursive: true })
  const part = path.join(root(), p.tag + '.zip.part')
  console.info(`ffmpeg: downloading ${p.tag} from its builders (once; it's kept for later updates)`)
  try {
    const res = await net.fetch(p.url)
    if (!res.ok) throw new Error(`the download answered ${res.status}`)
    const total = Number(res.headers.get('content-length')) || 0
    let done = 0
    let shown = 0
    set({ state: 'downloading', done, total })
    progress(done, total)
    const hash = crypto.createHash('sha256')
    const out = fs.createWriteStream(part)
    for await (const chunk of res.body) {
      hash.update(chunk)
      done += chunk.length
      if (!out.write(chunk)) await new Promise((r) => out.once('drain', r))
      if (done - shown > 256 * 1024 || done === total) {
        shown = done
        set({ state: 'downloading', done, total })
        progress(done, total)
      }
    }
    await new Promise((r, j) => out.end((err) => (err ? j(err) : r())))
    if (hash.digest('hex') !== p.sha256) {
      fs.rmSync(part, { force: true })
      throw new Error("the download didn't match its checksum")
    }
    set({ state: 'unpacking', done, total })
    const d = dirOf(p)
    const tmp = d + '.new'
    const unpacked = d + '.zip'
    for (const x of [tmp, unpacked]) fs.rmSync(x, { recursive: true, force: true })
    fs.mkdirSync(tmp, { recursive: true })
    fs.mkdirSync(unpacked, { recursive: true })
    // Windows' own tar (Windows 10 and later) opens zips. The builders' zip
    // holds one folder (bin, lib, include, doc...): only bin's DLLs and the
    // license are kept.
    await new Promise((resolve, reject) => {
      const c = spawn('tar', ['-xf', part, '-C', unpacked], { windowsHide: true })
      c.on('exit', (code) => (code === 0 ? resolve() : reject(new Error(`unpacking stopped with ${code}`))))
      c.on('error', reject)
    })
    const top = fs.readdirSync(unpacked).map((x) => path.join(unpacked, x)).find((x) => fs.existsSync(path.join(x, 'bin')))
    if (!top) throw new Error('the download has no bin folder')
    for (const f of p.dlls) if (fs.existsSync(path.join(top, 'bin', f))) fs.renameSync(path.join(top, 'bin', f), path.join(tmp, f))
    if (fs.existsSync(path.join(top, 'LICENSE.txt'))) fs.renameSync(path.join(top, 'LICENSE.txt'), path.join(tmp, 'FFMPEG-LICENSE.txt'))
    fs.rmSync(unpacked, { recursive: true, force: true })
    if (!haveAll(tmp, p)) throw new Error('the download is missing some of its files')
    fs.rmSync(d, { recursive: true, force: true })
    fs.renameSync(tmp, d)
    fs.rmSync(part, { force: true })
    // Other versions go, except the one this code uses (an update's may be fetched ahead).
    for (const old of fs.readdirSync(root())) if (old !== p.tag && old !== pin.tag) fs.rmSync(path.join(root(), old), { recursive: true, force: true })
    console.info(`ffmpeg: ${p.tag} ready`)
    set({ state: 'ready', done, total })
    return d
  } catch (err) {
    set({ state: 'error', error: String(err.message || err) })
    throw err
  }
}

// env: the environment for a helper, with the DLLs' folder on its PATH.
function env(base, d) {
  if (!d) return base
  const key = Object.keys(base).find((k) => k.toUpperCase() === 'PATH') || 'PATH'
  return { ...base, [key]: d + ';' + (base[key] || '') }
}

module.exports = {
  ensure,
  env,
  fetchPin,
  pin,
  status: () => status,
  onStatus: (fn) => (tell = fn),
  needed: () => process.platform === 'win32' && !!pin.tag && !haveAll(dir()),
}

// FFmpeg for the Windows streaming helper (ptsend.exe and ptrecv.exe load its
// DLLs). It isn't in the installer or in Eris's releases: it's published once
// per FFmpeg version, in its own release of Eris's repository
// (tools/ffmpeg-release.sh writes ffmpeg.json), and downloaded once into this
// PC's Eris folder, where it stays across Eris's updates until ffmpeg.json
// names another version (DESIGN.md 16.33). Linux uses the system's FFmpeg.

const { app, net } = require('electron')
const crypto = require('node:crypto')
const fs = require('node:fs')
const path = require('node:path')
const { spawn } = require('node:child_process')

const pin = require('./ffmpeg.json') // {tag, file, sha256, dlls}
const REPO = 'https://github.com/freethought78/Eris/releases/download'

const root = () => path.join(app.getPath('userData'), 'ffmpeg')
const dir = () => path.join(root(), pin.tag)
const haveAll = (d) => pin.dlls.every((f) => fs.existsSync(path.join(d, f)))

let pending = null

// ensure: where the DLLs are once they're here ('' when not needed: not
// Windows, or a development copy whose DLLs sit beside the helper, near).
function ensure(near) {
  if (process.platform !== 'win32' || (near && haveAll(near)) || !pin.tag) return Promise.resolve('')
  if (haveAll(dir())) return Promise.resolve(dir())
  pending ||= fetchIt().finally(() => (pending = null))
  return pending
}

async function fetchIt() {
  fs.mkdirSync(root(), { recursive: true })
  const part = path.join(root(), pin.file + '.part')
  console.info(`ffmpeg: downloading ${pin.tag} (once; it's kept for later updates)`)
  const res = await net.fetch(`${REPO}/${pin.tag}/${pin.file}`)
  if (!res.ok) throw new Error(`the download answered ${res.status}`)
  const hash = crypto.createHash('sha256')
  const out = fs.createWriteStream(part)
  for await (const chunk of res.body) {
    hash.update(chunk)
    if (!out.write(chunk)) await new Promise((r) => out.once('drain', r))
  }
  await new Promise((r, j) => out.end((err) => (err ? j(err) : r())))
  if (hash.digest('hex') !== pin.sha256) {
    fs.rmSync(part, { force: true })
    throw new Error("the download didn't match its checksum")
  }
  const tmp = dir() + '.new'
  fs.rmSync(tmp, { recursive: true, force: true })
  fs.mkdirSync(tmp, { recursive: true })
  // Windows' own tar (Windows 10 and later) opens zips.
  await new Promise((resolve, reject) => {
    const c = spawn('tar', ['-xf', part, '-C', tmp], { windowsHide: true })
    c.on('exit', (code) => (code === 0 ? resolve() : reject(new Error(`unpacking stopped with ${code}`))))
    c.on('error', reject)
  })
  if (!haveAll(tmp)) throw new Error('the download is missing some of its files')
  fs.rmSync(dir(), { recursive: true, force: true })
  fs.renameSync(tmp, dir())
  fs.rmSync(part, { force: true })
  // Earlier versions go.
  for (const old of fs.readdirSync(root())) if (old !== pin.tag) fs.rmSync(path.join(root(), old), { recursive: true, force: true })
  console.info(`ffmpeg: ${pin.tag} ready`)
  return dir()
}

// env: the environment for a helper, with the DLLs' folder on its PATH.
function env(base, d) {
  if (!d) return base
  const key = Object.keys(base).find((k) => k.toUpperCase() === 'PATH') || 'PATH'
  return { ...base, [key]: d + ';' + (base[key] || '') }
}

module.exports = { ensure, env }

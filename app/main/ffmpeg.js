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
  const part = path.join(root(), pin.tag + '.zip.part')
  console.info(`ffmpeg: downloading ${pin.tag} from its builders (once; it's kept for later updates)`)
  const res = await net.fetch(pin.url)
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
  const unpacked = dir() + '.zip'
  for (const d of [tmp, unpacked]) fs.rmSync(d, { recursive: true, force: true })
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
  const top = fs.readdirSync(unpacked).map((d) => path.join(unpacked, d)).find((d) => fs.existsSync(path.join(d, 'bin')))
  if (!top) throw new Error('the download has no bin folder')
  for (const f of pin.dlls) if (fs.existsSync(path.join(top, 'bin', f))) fs.renameSync(path.join(top, 'bin', f), path.join(tmp, f))
  if (fs.existsSync(path.join(top, 'LICENSE.txt'))) fs.renameSync(path.join(top, 'LICENSE.txt'), path.join(tmp, 'FFMPEG-LICENSE.txt'))
  fs.rmSync(unpacked, { recursive: true, force: true })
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

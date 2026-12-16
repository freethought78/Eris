// The app's first file (DESIGN.md 16.38). An installed Eris carries Electron
// and a copy of its code; updates after that are code only: Eris's code, the
// helper and the server, downloaded by main/codeupdate.js into
// <userData>/code/<version>/ and started from here, so Electron (most of
// an installer) isn't sent again with every release. A new installer comes
// only when Electron itself changes (the "base").
//
// Safety: downloaded code runs only if it's for this base and newer than the
// installed copy. Until it has started properly once (main.js marks it good
// when the window has loaded), it gets two tries; after that, or if it fails
// to load at all, the installed copy runs, and that version isn't installed
// again (only a newer one). So a broken update can't stop Eris from starting.
const { app } = require('electron')
const path = require('node:path')
const fs = require('node:fs')

const pkg = require('../package.json')
// Which track this installed app is (Eris or Eris Test: 16.37), and its base,
// for the code that runs, whichever copy that is.
process.env.ERIS_TRACK = pkg.erisTrack === 'test' ? 'test' : 'stable'
process.env.ERIS_BASE = `${pkg.erisBase || 1}-${process.versions.electron}`
process.env.ERIS_INSTALLED_VERSION = pkg.version

function pick() {
  if (!app.isPackaged || process.env.ERIS_NO_CODE_UPDATES) return ''
  const root = path.join(app.getPath('userData'), 'code')
  const file = path.join(root, 'current.json')
  let cur
  try {
    cur = JSON.parse(fs.readFileSync(file, 'utf8'))
  } catch {
    return ''
  }
  const { newer } = require('./version.js')
  if (cur.base !== process.env.ERIS_BASE || !newer(cur.version, pkg.version)) return ''
  if (!cur.good) {
    if ((cur.tries || 0) >= 2) return '' // it never started properly: the installed copy runs
    cur.tries = (cur.tries || 0) + 1
    try {
      fs.writeFileSync(file, JSON.stringify(cur))
    } catch {}
  }
  const dir = path.join(root, cur.version)
  return fs.existsSync(path.join(dir, 'app.asar', 'main', 'main.js')) ? dir : ''
}

const dir = pick()
if (dir) {
  process.env.ERIS_CODE_DIR = dir
  try {
    require(path.join(dir, 'app.asar', 'main', 'main.js'))
  } catch (err) {
    // It didn't even load: never again, and start over with the installed copy.
    console.error(`code update ${dir} failed to load: ${err.stack || err}`)
    try {
      const f = path.join(path.dirname(dir), 'current.json')
      fs.writeFileSync(f, JSON.stringify({ ...JSON.parse(fs.readFileSync(f, 'utf8')), tries: 99, good: false }))
    } catch {}
    if (process.env.APPIMAGE) app.relaunch({ execPath: process.env.APPIMAGE, args: process.argv.slice(1) })
    else app.relaunch()
    app.exit(1)
  }
} else {
  require('./main.js')
}

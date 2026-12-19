// Can an Eris from before code updates (0.19.1 and older) still update? Asks
// electron-updater itself (the version those apps carry) what it would download
// on Windows and Linux, and checks that file is there at its stated size
// (DESIGN.md 16.47). Nothing is downloaded or changed.
//
//   node app/test-oldupdate.mjs          the newest release, as it is now
//   node app/test-oldupdate.mjs 0.21.0   the same, once 0.21.0 is the newest
//   node app/test-oldupdate.mjs DIR      before publishing: with DIR's latest*.yml
import fs from 'node:fs'
import { createRequire } from 'node:module'

const require = createRequire(import.meta.url)
const { GitHubProvider } = require('electron-updater/out/providers/GitHubProvider.js')
const { HttpError } = require('builder-util-runtime')
const semver = require('semver')
const OLD = '0.19.1'

const arg = process.argv[2] || ''
const version = semver.valid(arg)
const dir = arg && !version ? arg : ''

async function offered(platform, yml) {
  const executor = {
    async request(o) {
      const url = `https://${o.hostname}${o.path}`
      if (dir && url.endsWith('/' + yml)) return fs.readFileSync(`${dir}/${yml}`, 'utf8')
      const r = await fetch(url, { headers: o.headers })
      if (!r.ok) throw new HttpError(r.status, `${r.status} for ${url}`)
      return r.text()
    },
  }
  const updater = { allowPrerelease: false, channel: null, currentVersion: semver.parse(OLD), fullChangelog: false }
  const p = new GitHubProvider({ provider: 'github', owner: 'freethought78', repo: 'Eris' }, updater, { executor, platform, isUseMultipleRangeRequest: false })
  const info = await p.getLatestVersion()
  if (version && info.tag !== 'v' + version) throw new Error(`the newest release is still ${info.tag}`)
  if (!semver.gt(info.version, OLD)) throw new Error(`it offers ${info.version}, no newer than ${OLD}`)
  const file = p.resolveFiles(info)[0]
  const r = await fetch(file.url, { method: 'HEAD' })
  const size = Number(r.headers.get('content-length'))
  if (!r.ok || size !== file.info.size) throw new Error(`${file.url} answers ${r.status} with ${size} bytes, not ${file.info.size}`)
  return `${info.tag} offers ${file.url.pathname.split('/').pop()}`
}

let bad = 0
for (const [platform, yml] of [['win32', 'latest.yml'], ['linux', 'latest-linux.yml']]) {
  // Just published, GitHub may take a minute to show it.
  for (let left = version ? 40 : 1; ; ) {
    try {
      console.log(`${platform}: ${OLD} can update (${await offered(platform, yml)})`)
      break
    } catch (err) {
      if (--left > 0) { await new Promise((r) => setTimeout(r, 3000)); continue }
      bad++
      console.log(`${platform}: ${OLD} CAN'T update: ${String(err.message).split('\n')[0]}`)
      break
    }
  }
}
process.exit(bad ? 1 : 0)

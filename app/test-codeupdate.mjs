// Code updates (DESIGN.md 16.38, main/codeupdate.js), on their own: a local
// web server stands in for GitHub. Checks that a version installs, that a
// file that didn't change is copied from the PC rather than downloaded, that
// a wrong checksum or a bad file name is refused, and the decisions (latest,
// code, installer, failed). In the release gate: a broken updater would
// strand every member (updates are compulsory, 16.14). Under a second.
import { createRequire } from 'node:module'
import http from 'node:http'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import zlib from 'node:zlib'
import crypto from 'node:crypto'
import assert from 'node:assert/strict'

const require = createRequire(import.meta.url)
const code = require('./main/codeupdate.js')
const sha = (b) => crypto.createHash('sha256').update(b).digest('hex')

const blobs = new Map() // url path -> bytes
const asked = []
const srv = http.createServer((req, res) => {
  asked.push(req.url)
  if (!blobs.has(req.url)) return res.writeHead(404).end()
  res.writeHead(200).end(blobs.get(req.url))
})
await new Promise((r) => srv.listen(0, '127.0.0.1', r))
const base = `http://127.0.0.1:${srv.address().port}`
const put = (name, bytes, gz) => {
  blobs.set('/' + name, gz ? zlib.gzipSync(bytes) : bytes)
  return `${base}/${name}`
}
const root = fs.mkdtempSync(path.join(os.tmpdir(), 'eris-codeupdate-'))
try {
  const asar1 = Buffer.from('app code v1'), helper = Buffer.from('helper, unchanged'), server = Buffer.from('server v1')
  const v1 = {
    version: '0.20.0-rc.1', base: '1-45',
    files: [
      { path: 'app.asar', sha256: sha(asar1), size: asar1.length, url: put('a1.gz', asar1, true) },
      { path: 'helper/ptsend', sha256: sha(helper), size: helper.length, url: put('h.gz', helper, true), mode: 0o755 },
      { path: 'server/eris-server', sha256: sha(server), size: server.length, url: put('s1', server) },
    ],
  }
  const opts = { running: '0.19.1', base: '1-45', root }
  assert.equal(code.plan(v1, opts), 'code')
  assert.equal(code.plan(v1, { ...opts, running: '0.20.0-rc.1' }), 'latest')
  assert.equal(code.plan({ ...v1, base: '1-46' }, opts), 'installer')
  assert.equal(code.plan(null, opts), 'latest')

  await code.install(v1, { root })
  const d1 = path.join(root, v1.version)
  assert.equal(fs.readFileSync(path.join(d1, 'app.asar'), 'utf8'), 'app code v1')
  assert.equal(fs.statSync(path.join(d1, 'helper/ptsend')).mode & 0o777, 0o755)
  assert.deepEqual(code.current(root), { version: v1.version, base: '1-45', good: false, tries: 0, prev: '' })
  code.markGood(root, v1.version)
  assert.equal(code.current(root).good, true)

  // The next version: only the changed files are fetched.
  const asar2 = Buffer.from('app code v2'), server2 = Buffer.from('server v2')
  const v2 = {
    version: '0.20.0-rc.2', base: '1-45',
    files: [
      { path: 'app.asar', sha256: sha(asar2), size: asar2.length, url: put('a2.gz', asar2, true) },
      { path: 'helper/ptsend', sha256: sha(helper), size: helper.length, url: `${base}/h.gz`, mode: 0o755 },
      { path: 'server/eris-server', sha256: sha(server2), size: server2.length, url: put('s2', server2) },
    ],
  }
  asked.length = 0
  await code.install(v2, { root })
  assert.deepEqual(asked.sort(), ['/a2.gz', '/s2'], 'the unchanged helper must not be downloaded again')
  assert.equal(code.current(root).prev, v1.version)
  // Not started properly twice: 'failed', so it isn't fetched again.
  fs.writeFileSync(path.join(root, 'current.json'), JSON.stringify({ ...code.current(root), tries: 2 }))
  assert.equal(code.plan(v2, { ...opts, running: v1.version }), 'failed')
  fs.writeFileSync(path.join(root, 'current.json'), JSON.stringify({ ...code.current(root), tries: 0 }))
  code.markGood(root, v2.version)
  assert.ok(fs.existsSync(path.join(root, v1.version)), 'the version before stays')

  // Refused: a wrong checksum, a file name leaving the folder.
  const bad = { ...v2, version: '0.20.0-rc.3', files: [{ ...v2.files[0], sha256: sha(Buffer.from('other')) }] }
  await assert.rejects(code.install(bad, { root }), /checksum/)
  const escape = { ...v2, version: '0.20.0-rc.4', files: [{ ...v2.files[0], path: '../outside' }] }
  await assert.rejects(code.install(escape, { root }), /bad file name/)
  assert.equal(code.current(root).version, v2.version, 'a refused update changes nothing')
  console.log('code updates: all checks pass')
} finally {
  srv.close()
  fs.rmSync(root, { recursive: true, force: true })
}

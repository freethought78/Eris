// node app/src/lib/efile.test.mjs: the app's encryption makes the same bytes
// as the server's (server/efile_test.go's shared example), and reads them back.
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'

// (The app's .js files are ES modules to Vite; Node reads this one as one.)
const src = readFileSync(new URL('./efile.js', import.meta.url), 'utf8')
const { seal, open, sealedSize, CHUNK } = await import('data:text/javascript,' + encodeURIComponent(src))

const WANT = 'f9143edb027b8fe5a571800dc784946b3f71922387f7ce1e587e18e013778ecd' // efileExampleSHA
const key = Buffer.from(Array.from({ length: 32 }, (_, i) => i)).toString('base64url')
const plain = Uint8Array.from({ length: CHUNK + 5 }, (_, i) => i % 251)

const sealed = new Uint8Array(await (await seal(new Blob([plain]), key)).arrayBuffer())
const got = createHash('sha256').update(sealed).digest('hex')
let fail = 0
const check = (ok, what) => (console.log((ok ? 'ok   ' : 'FAIL ') + what), ok || fail++)
check(got === WANT, `same bytes as the server (${got.slice(0, 12)}…)`)
check(sealed.length === sealedSize(plain.length), 'sealed size')

// Read back, in odd-sized deliveries, as a network would.
const respond = (bytes) => new Response(new ReadableStream({
  start(c) {
    for (let at = 0; at < bytes.length; at += 70001) c.enqueue(bytes.slice(at, at + 70001))
    c.close()
  },
}))
const back = new Uint8Array(await (await open(respond(sealed), key, plain.length, 'image/png')).arrayBuffer())
check(back.length === plain.length && back.every((b, i) => b === plain[i]), 'opens again')
for (const [what, bad] of [['cut short', sealed.slice(0, sealed.length - 1)], ['a changed byte', sealed.map((b, i) => (i === 9 ? b ^ 1 : b))]]) {
  let refused = false
  try {
    await open(respond(bad), key, plain.length, '')
  } catch {
    refused = true
  }
  check(refused, `refuses: ${what}`)
}
const empty = await open(respond(new Uint8Array(await (await seal(new Blob([]), key)).arrayBuffer())), key, 0, '')
check(empty.size === 0, 'an empty file')
process.exit(fail ? 1 : 0)

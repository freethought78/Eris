// Looks for names the app uses that no longer exist: a function or library
// taken out while a call to it stayed. The build doesn't notice these, and
// one hid behind an empty catch from 0.18.0 to 0.20.2 (Settings listed no
// devices: DESIGN.md 16.43). Runs before every release (tools/release.sh), in
// about a second; a file it can't read fails too, never passes as clean.
//
// A name counts as known if it's declared anywhere in its file, so one used
// outside the block that declares it isn't caught.
//
//   node app/test-names.mjs
import fs from 'node:fs'
import path from 'node:path'
import { createRequire } from 'node:module'

const require = createRequire(import.meta.url)
const { parse } = require('acorn') // (svelte brings it)
const { compile, compileModule } = require('svelte/compiler')
const here = import.meta.dirname

// What the browser and Electron give, beyond what Node has too. A new one
// used for the first time is added here.
const GIVEN = new Set([
  ...Object.getOwnPropertyNames(globalThis),
  ...`undefined arguments require module exports __dirname __filename
  window document self location history screen parent localStorage sessionStorage indexedDB
  innerWidth innerHeight devicePixelRatio open close alert confirm prompt matchMedia getComputedStyle getSelection
  addEventListener removeEventListener requestAnimationFrame cancelAnimationFrame
  Node Element HTMLElement Event KeyboardEvent MouseEvent PointerEvent Image Audio FileReader DOMParser CSS
  Notification XMLHttpRequest ResizeObserver DataTransfer IntersectionObserver MutationObserver createImageBitmap OffscreenCanvas
  AudioContext OfflineAudioContext AudioWorkletNode AudioWorkletProcessor registerProcessor sampleRate currentTime
  MediaStream MediaStreamTrack MediaRecorder RTCPeerConnection RTCRtpSender RTCRtpReceiver
  VideoDecoder VideoEncoder EncodedVideoChunk VideoFrame`.split(/\s+/),
])

function sources(dir) {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((f) => {
    const p = path.join(dir, f.name)
    return f.isDirectory() ? sources(p) : /\.(js|mjs|cjs|svelte)$/.test(f.name) ? [p] : []
  })
}

// unknown: the names a file uses that nothing declares.
function unknown(file) {
  let code = fs.readFileSync(file, 'utf8')
  if (file.endsWith('.svelte')) code = compile(code, { generate: 'client', filename: file }).js.code
  else if (file.endsWith('.svelte.js')) code = compileModule(code, { generate: 'client', filename: file }).js.code
  const tree = parse(code, {
    ecmaVersion: 'latest', sourceType: file.endsWith('.cjs') ? 'script' : 'module',
    allowHashBang: true, allowReturnOutsideFunction: true, allowAwaitOutsideFunction: true,
  })
  const declared = new Set()
  const used = new Set()
  const declare = (n) => {
    if (!n) return
    if (n.type === 'Identifier') declared.add(n.name)
    else if (n.type === 'ObjectPattern') for (const p of n.properties) declare(p.type === 'RestElement' ? p.argument : p.value)
    else if (n.type === 'ArrayPattern') n.elements.forEach(declare)
    else if (n.type === 'AssignmentPattern') declare(n.left)
    else if (n.type === 'RestElement') declare(n.argument)
  }
  // Not a use: x.name, { name: ... }, a method's or field's name, a loop's label.
  const justAName = (up, key) =>
    (up.type === 'MemberExpression' && key === 'property' && !up.computed) ||
    (/^(Property|MethodDefinition|PropertyDefinition)$/.test(up.type) && key === 'key' && !up.computed) ||
    /^(LabeledStatement|BreakStatement|ContinueStatement|MetaProperty|ExportSpecifier)$/.test(up.type)
  const walk = (n, up, key) => {
    if (Array.isArray(n)) return n.forEach((x) => walk(x, up, key))
    if (typeof n?.type !== 'string') return
    if (n.type === 'Identifier') return void (justAName(up, key) || used.add(n.name))
    if (/^Import.*Specifier$/.test(n.type)) return declare(n.local)
    if (n.type === 'VariableDeclarator' || /^(Function|Class)/.test(n.type)) declare(n.id)
    if (/Function/.test(n.type)) n.params.forEach(declare)
    if (n.type === 'CatchClause') declare(n.param)
    for (const k in n) if (n[k] && typeof n[k] === 'object') walk(n[k], n, k)
  }
  walk(tree, {}, '')
  return [...used].filter((name) => !declared.has(name) && !GIVEN.has(name))
}

const files = ['src', 'main'].flatMap((d) => sources(path.join(here, d)))
let bad = 0
for (const f of files) {
  let problem = ''
  try {
    const names = unknown(f)
    if (names.length) problem = `uses what doesn't exist: ${names.join(', ')}`
  } catch (err) {
    problem = `couldn't be read: ${err.message}`
  }
  if (problem) bad++, console.log(`${path.relative(here, f)} ${problem}`)
}
console.log(`== ${files.length} files, ${bad} with a problem`)
process.exit(bad || !files.length ? 1 : 0)

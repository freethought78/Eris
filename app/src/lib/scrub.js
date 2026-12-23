// What a diagnostics entry may hold and where it goes (DESIGN.md 16.55). Every
// entry passes here, whatever wrote it: no internet or home-network addresses,
// no user names out of folder names, and only to the server it's about.
// Plain functions (test-scrub.mjs).

const V4 = /(?<![\d.])(?:(?:25[0-5]|2[0-4]\d|1?\d?\d)\.){3}(?:25[0-5]|2[0-4]\d|1?\d?\d)(?![\d.]*\d)/g
// IPv6, also shortened; a time (08:29:18) has too few parts. (Hardware
// addresses and fingerprints go with it.)
const V6 = /(?<![\w:])(?:(?:[0-9a-f]{1,4}:){3,7}[0-9a-f]{1,4}|(?:[0-9a-f]{1,4}:){1,7}:(?:[0-9a-f]{1,4}(?::[0-9a-f]{1,4}){0,6})?|::(?:[0-9a-f]{1,4}(?::[0-9a-f]{1,4}){0,6}))(?![\w:])/gi
const HOME = /((?:\b[a-z]:)?[\\/]+(?:users|home|documents and settings)[\\/]+)[^\\/:"'<>|\r\n]+/gi

// scrub: the entry without them. hide: other words to leave out (the VPN's
// name), as [word, what to say instead].
export function scrub(x, hide = []) {
  if (typeof x === 'string') {
    let s = x.replace(V4, '(address)').replace(V6, '(address)').replace(HOME, '$1(user)')
    for (const [word, instead] of hide) if (word) s = s.replaceAll(word, instead)
    return s
  }
  if (Array.isArray(x)) return x.map((v) => scrub(v, hide))
  if (x && typeof x === 'object') return Object.fromEntries(Object.entries(x).map(([k, v]) => [k, scrub(v, hide)]))
  return x
}

// about: which server a line of the app's log is about: the one it begins with
// ("server ADDRESS: ...", whatever else it mentions), or the one it names;
// else the one whose call we're in; else none (it stays on this PC).
// servers: the addresses of all we know; call: that of the call, or ''.
export function about(text, servers, call) {
  const own = /^server (\S+:\d+)/.exec(text)?.[1]
  if (own) return servers.includes(own) ? own : ''
  const named = servers.filter((a) => a && text.includes(a))
  if (named.length) return named.length === 1 ? named[0] : ''
  if (/\bserver \S+:\d+/.test(text)) return '' // (one we no longer have)
  return call || ''
}

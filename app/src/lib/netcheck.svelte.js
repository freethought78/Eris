// What this PC's network is like for direct connections (DESIGN.md 16.3, step
// A), for the diagnostics: no pictures, only results. It asks the Eris
// server's own STUN on two ports (server/main.go: the TCP port's number and
// that plus 2) from the same socket, and compares the outside ports seen:
//   easy    - one outside port for everyone: direct connections usually work
//   strict  - a new outside port for each place (a "symmetric" router or some
//             VPNs): direct connections often fail, unless the other side is easy
//   unknown - the second port didn't answer (an older server, or not forwarded)
// It also says whether this PC has an IPv6 address on the internet (IPv6 needs
// no router tricks), and what kind of addresses it could offer.
import { stunFor } from './stream.svelte.js'

export async function checkNetwork(conn) {
  const first = stunFor(conn)
  const m = /^stun:(.+):(\d+)$/.exec(first)
  if (!m) return null
  const second = `stun:${m[1]}:${Number(m[2]) + 2}`
  const started = performance.now()
  const pc = new RTCPeerConnection({ iceServers: [{ urls: first }, { urls: second }] })
  const cands = []
  const failed = new Set()
  pc.onicecandidate = (e) => e.candidate?.candidate && cands.push(e.candidate)
  pc.onicecandidateerror = (e) => failed.add(String(e.url || '').replace(/\?.*$/, ''))
  try {
    pc.createDataChannel('check')
    await pc.setLocalDescription(await pc.createOffer())
    await new Promise((res) => {
      if (pc.iceGatheringState === 'complete') return res()
      pc.onicegatheringstatechange = () => pc.iceGatheringState === 'complete' && res()
      setTimeout(res, 5000)
    })
  } catch {
    pc.close()
    return null
  }
  pc.close()
  const srflx = cands.filter((c) => c.type === 'srflx' && c.protocol === 'udp')
  const byBase = new Map() // the local socket -> the outside ports seen for it
  for (const c of srflx) {
    const k = `${c.relatedAddress}:${c.relatedPort}`
    if (!byBase.has(k)) byBase.set(k, new Set())
    byBase.get(k).add(c.port)
  }
  const ports = [...byBase.values()]
  let mapping = 'unknown'
  if (ports.some((s) => s.size > 1)) mapping = 'strict'
  else if (ports.length && !failed.has(second) && !failed.has(first)) mapping = 'easy'
  const host = cands.filter((c) => c.type === 'host')
  return {
    mapping,
    outside: [...new Set(srflx.map((c) => c.address))],
    ipv6: host.some((c) => (c.address || '').includes(':') && !/^f[cde]|^::1/i.test(c.address)),
    local: host.filter((c) => !(c.address || '').includes(':')).length,
    answered: [first, second].filter((u) => !failed.has(u)).length,
    ms: Math.round(performance.now() - started),
  }
}

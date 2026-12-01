// How a helper's picture arrives, once a second (playing or watching): what
// the app shows (the game bar, Media info) and what it reports to the
// helper, which sets the quality from it. The same for the call and the
// peer-to-peer connection (peer.svelte.js).

// measure reads one second's figures from a stats report. prev is the last
// call's `last`; pong the helper's latest answer to our ping (or null).
// Returns {last} until there's a second to compare, then {last, out, view}.
export function measure(rep, prev, pong, playing) {
  let v = null
  let rtt = 0
  rep.forEach((x) => {
    if (x.type === 'inbound-rtp' && x.kind === 'video') v = x
    if (x.type === 'candidate-pair' && x.nominated && x.state === 'succeeded') rtt = (x.currentRoundTripTime || 0) * 1000
  })
  if (!v) return { last: null }
  const last = { ...v, at: performance.now() }
  if (!prev) return { last }
  const secs = (last.at - prev.at) / 1000
  const d = (k) => (v[k] || 0) - (prev[k] || 0)
  const got = d('packetsReceived')
  const lost = Math.max(0, d('packetsLost'))
  const emitted = d('jitterBufferEmittedCount')
  const decoded = d('framesDecoded')
  // Your input back on your screen: there and back (the ping), the host
  // waiting for its next frame (half a frame on average) and encoding it,
  // then here everything from its first packet to its decoding. Not
  // counted: the game's own reaction and the screen's.
  const processing = decoded > 0 ? (1000 * d('totalProcessingDelay')) / decoded : 0
  const rt = pong ? pong.ping + 500 / pong.fps + pong.enc + processing : 0
  const out = {
    rt: Math.round(rt),
    lost: got + lost > 0 ? (100 * lost) / (got + lost) : 0,
    fps: v.framesPerSecond || decoded / secs,
    kbps: (d('bytesReceived') * 8) / secs / 1000,
    jb: emitted > 0 ? (1000 * d('jitterBufferDelay')) / emitted : 0,
    freeze: d('freezeCount'),
    player: playing,
  }
  const view = {
    ...out,
    rtt,
    decode: decoded > 0 ? (1000 * d('totalDecodeTime')) / decoded : 0,
    // From a frame's first packet arriving to it being decoded: waiting
    // for the rest of it, the smoothing wait, and decoding.
    processing,
    ping: pong ? Math.round(pong.ping) : 0,
    enc: pong?.enc || 0,
    // The host's time for our inputs, arriving to its virtual controller (ms).
    in: pong?.in ?? null,
    in95: pong?.in95 ?? null,
    w: v.frameWidth,
    h: v.frameHeight,
    codec: rep.get(v.codecId)?.mimeType,
    decoder: v.decoderImplementation,
    hw: v.powerEfficientDecoder,
  }
  return { last, out, view }
}

// parsePong reads the helper's answer to a ping.
export function parsePong(bytes) {
  try {
    const m = JSON.parse(new TextDecoder().decode(bytes))
    return { ping: performance.now() - m.t, enc: m.enc || 0, fps: m.fps || 60, in: m.in ?? null, in95: m.in95 ?? null, at: performance.now() }
  } catch {
    return null
  }
}

export const pingBytes = () => new TextEncoder().encode(JSON.stringify({ t: performance.now() }))

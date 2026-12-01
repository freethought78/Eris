// Live media info for a video (Dev Notes #69: right-click a video): its
// size, frame rate, bitrate, codec, whether the graphics card handles it,
// loss and delays, from the engine's own figures, once a second.

// mediaInfo reads one video's figures; pass the previous result back in
// to get rates (bitrate, loss) over the time between.
import { statsFor } from './peer.svelte.js'

export async function mediaInfo(track, prev) {
  // A call's track, or a share's (peer to peer).
  const rep = await (track?.getRTCStatsReport?.() ?? statsFor(track))
  if (!rep) return null
  let v = null
  let rtt = null
  rep.forEach((x) => {
    if ((x.type === 'inbound-rtp' || x.type === 'outbound-rtp') && x.kind === 'video' && (!v || (x.bytesSent ?? x.bytesReceived) > (v.bytesSent ?? v.bytesReceived))) v = x
    if (x.type === 'candidate-pair' && x.nominated && x.state === 'succeeded') rtt = x.currentRoundTripTime
  })
  if (!v) return null
  const now = performance.now()
  const inbound = v.type === 'inbound-rtp'
  const bytes = inbound ? v.bytesReceived : v.bytesSent
  const lines = []
  const secs = prev ? (now - prev.at) / 1000 : 0
  lines.push(['Picture', v.frameWidth ? `${v.frameWidth}×${v.frameHeight}` : '-'])
  lines.push(['Frame rate', v.framesPerSecond != null ? `${Math.round(v.framesPerSecond)} fps` : '-'])
  lines.push(['Bitrate', secs > 0 ? `${(((bytes - prev.bytes) * 8) / secs / 1e6).toFixed(2)} Mbps` : '...'])
  lines.push(['Codec', rep.get(v.codecId)?.mimeType?.replace('video/', '') || '-'])
  if (inbound) {
    const hw = v.powerEfficientDecoder
    lines.push(['Decoder', `${v.decoderImplementation || '-'}${hw === true ? ' (graphics card)' : hw === false ? ' (processor)' : ''}`])
    const got = v.packetsReceived - (prev?.got || 0)
    const lost = Math.max(0, v.packetsLost - (prev?.lost || 0))
    lines.push(['Packets lost', secs > 0 && got + lost > 0 ? `${((100 * lost) / (got + lost)).toFixed(1)}% (now), ${v.packetsLost} in all` : `${v.packetsLost} in all`])
    if (v.jitter != null) lines.push(['Jitter', `${Math.round(v.jitter * 1000)} ms`])
    const emitted = v.jitterBufferEmittedCount - (prev?.emitted || 0)
    const wait = v.jitterBufferDelay - (prev?.jb || 0)
    if (emitted > 0) lines.push(['Smoothing wait', `${Math.round((1000 * wait) / emitted)} ms`])
    const dec = v.framesDecoded - (prev?.decoded || 0)
    const decT = v.totalDecodeTime - (prev?.decT || 0)
    if (dec > 0) lines.push(['Decoding', `${((1000 * decT) / dec).toFixed(1)} ms a frame`])
    lines.push(['Frozen', `${v.freezeCount || 0} times`])
  } else {
    const hw = v.powerEfficientEncoder
    lines.push(['Encoder', `${v.encoderImplementation || '-'}${hw === true ? ' (graphics card)' : hw === false ? ' (processor)' : ''}`])
    if (v.qualityLimitationReason && v.qualityLimitationReason !== 'none') lines.push(['Held back by', v.qualityLimitationReason])
  }
  if (rtt != null) lines.push(['Round trip', `${Math.round(rtt * 1000)} ms`])
  return {
    lines,
    at: now,
    bytes,
    got: v.packetsReceived,
    lost: v.packetsLost,
    emitted: v.jitterBufferEmittedCount,
    jb: v.jitterBufferDelay,
    decoded: v.framesDecoded,
    decT: v.totalDecodeTime,
  }
}

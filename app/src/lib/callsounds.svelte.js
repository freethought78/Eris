// Sounds for what happens in your call (Dev Notes #123): someone joining or
// leaving it, someone in it starting to share their screen or going live,
// and your own mute. They're worked out from what the call shows once it's
// connected (voice.people, voice.shares, voice.muted), never from inside the
// call's own code: nothing here runs while a call connects, or can hold it
// up (after 0.7.0's voice trouble, 2026-11-29). Played a moment later, so
// the call's own updates are never kept waiting on a sound.
import { voice } from './voice.svelte.js'
import { play } from './sounds.js'

let started = false

export function watchCallSounds() {
  if (started) return
  started = true
  let call = null // "server#room" of the call being watched
  let people = new Set()
  let sharers = new Set()
  let muted = false
  const later = (e, up) => setTimeout(() => play(e, up), 0)
  $effect.root(() => {
    $effect(() => {
      const here = voice.state === 'connected' && voice.conn ? `${voice.conn.entry.address}#${voice.roomId}` : null
      const ids = new Set(voice.people.filter((p) => !p.local).map((p) => p.id))
      const sh = new Set(voice.shares.filter((s) => !s.local).map((s) => s.id))
      const m = voice.muted
      if (!here) {
        call = null
        return
      }
      if (here !== call) {
        // Just in: no sounds for who was already there.
        call = here
        people = ids
        sharers = sh
        muted = m
        return
      }
      if ([...ids].some((id) => !people.has(id))) later('join')
      if ([...people].some((id) => !ids.has(id))) later('leave')
      if ([...sh].some((id) => !sharers.has(id))) later('live')
      if (m !== muted) later('mute', !m)
      people = ids
      sharers = sh
      muted = m
    })
  })
}

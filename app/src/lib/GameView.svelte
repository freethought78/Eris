<script>
  // Playing someone's game: it fills the window (or the screen), straight
  // from their PC (peer to peer, with no smoothing wait), while pads.js sends
  // our controller back the same way. The bar at the top shows how the
  // picture arrives and hides itself while you play.
  import { voice, attach } from './voice.svelte.js'
  import { stream } from './stream.svelte.js'
  import { watcher } from './peer.svelte.js'

  let el = $state(null)
  let bar = $state(true)
  let full = $state(false)
  let timer = 0

  let p = $derived(stream.playing)
  let host = $derived(p ? p.conn.member(p.hostId)?.name || 'the host' : '')
  let track = $derived(voice.stage && p && voice.stage.id === String(p.hostId) ? voice.stage.track : null)
  let st = $derived(voice.playStats)
  // The picture's delay we can see from here: half the round trip, the wait
  // from a frame's first packet to its decoding, and about one frame to
  // show it. The host's capture and encoding (a few ms) come on top.
  let delay = $derived(st ? Math.round(st.rtt / 2 + st.processing + 1000 / Math.max(30, st.fps || 60)) : 0)

  function poke() {
    bar = true
    clearTimeout(timer)
    timer = setTimeout(() => (bar = false), 2500)
  }

  async function toggleFull() {
    if (document.fullscreenElement) await document.exitFullscreen().catch(() => {})
    else await el?.requestFullscreen().catch(() => {})
  }

  $effect(() => {
    poke()
    const f = () => (full = !!document.fullscreenElement)
    document.addEventListener('fullscreenchange', f)
    return () => {
      document.removeEventListener('fullscreenchange', f)
      clearTimeout(timer)
      if (document.fullscreenElement) document.exitFullscreen().catch(() => {})
    }
  })
</script>

<div class="game" class:hide={!bar} bind:this={el} role="presentation" onmousemove={poke} ondblclick={toggleFull}>
  {#if track}
    <div class="screen" use:attach={track}></div>
  {:else}
    <p class="wait">Waiting for {host}'s picture...</p>
  {/if}
  <div class="bar" class:show={bar}>
    <span class="title">Playing {host}'s game</span>
    {#if st}
      <span class="muted">
        {st.w}×{st.h} · {Math.round(st.fps)} fps · {(st.kbps / 1000).toFixed(1)} Mbps ·
        <span title={`Straight from ${host}'s PC: ${watcher.route}`}>peer to peer</span> ·
        {#if st.rt}<span title="From your controller to its result on your screen: {st.ping} ms there and back over the call, the host's next frame and encoding, and {Math.round(st.processing)} ms here. The game's own reaction and your screen's come on top.">your input back in about {st.rt} ms</span>{:else}about {delay} ms behind{/if}
        {#if st.lost > 0.5}· losing {st.lost.toFixed(1)}%{/if}
        {#if st.hw === false}· decoded without the graphics card{/if}
      </span>
    {/if}
    <span class="grow"></span>
    <button onclick={toggleFull}>{full ? 'Leave full screen' : 'Full screen'}</button>
    <button class="danger" onclick={() => stream.leave()}>Stop playing</button>
  </div>
</div>

<style>
  .game { position: fixed; inset: 0; z-index: 30; background: #000; display: grid; place-items: center; }
  .game.hide { cursor: none; }
  .screen { width: 100%; height: 100%; }
  .screen :global(video) { width: 100%; height: 100%; object-fit: contain; display: block; }
  .wait { color: var(--muted); }
  .bar { position: absolute; top: 0; left: 0; right: 0; display: flex; gap: 10px; align-items: center; padding: 8px 12px; background: rgba(0, 0, 0, 0.7); opacity: 0; transition: opacity 0.2s; font-size: 13px; }
  .bar.show { opacity: 1; }
  .title { font-weight: 600; }
  .muted { color: var(--muted); }
  .grow { flex: 1; }
  .danger { color: var(--highlight); }
</style>

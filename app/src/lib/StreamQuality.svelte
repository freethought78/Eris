<script>
  // Your stream's picture (Dev Notes #175): resolution, bitrate and frame
  // rate, each by hand or Automatic, plus Automatic for all three. In
  // Settings > Your stream, and on a right-click of your own share's
  // preview (Dev Notes #191). Changes take effect at once, even mid-stream.
  import { quality, setQuality, stream } from './stream.svelte.js'

  let { compact = false } = $props()

  const HEIGHTS = [1440, 1080, 900, 720, 540, 480]
  const RATES = [2000, 3000, 4000, 6000, 8000, 10000, 12000, 15000, 20000, 25000, 30000]
  const FPS = [15, 20, 30, 45, 60, 90, 120]
  let allAuto = $derived(!quality.height && !quality.kbps && !quality.fps)
  function setAllAuto(on) {
    // Off: a starting point by hand (change any of them below).
    setQuality(on ? { height: 0, kbps: 0, fps: 0 } : { height: 1080, kbps: 8000, fps: 60 })
  }
</script>

<div class="sq" class:compact>
  <label class="opt"><input type="checkbox" checked={allAuto} onchange={(e) => setAllAuto(e.target.checked)} /> <b>Automatic</b> (all three)</label>
  <div class="quality">
    <label>Resolution
      <select value={quality.height} onchange={(e) => setQuality({ height: Number(e.target.value) })}>
        <option value={0}>Automatic</option>
        {#each HEIGHTS as h}<option value={h}>{h}p</option>{/each}
      </select>
    </label>
    <label>Bitrate
      <select value={quality.kbps} onchange={(e) => setQuality({ kbps: Number(e.target.value) })}>
        <option value={0}>Automatic</option>
        {#each RATES as k}<option value={k}>{k / 1000} Mbps</option>{/each}
      </select>
    </label>
    <label>Frame rate
      <select value={quality.fps} onchange={(e) => setQuality({ fps: Number(e.target.value) })}>
        <option value={0}>Automatic</option>
        {#each FPS as f}<option value={f}>{f} fps</option>{/each}
      </select>
    </label>
  </div>
  {#if compact && stream.settled}
    <p class="muted small">Now: {stream.settled.h}p, {stream.settled.fps} fps, {(stream.settled.kbps / 1000).toFixed(1)} Mbps{stream.settled.line ? ` (line ${(stream.settled.line / 1000).toFixed(0)} Mbps)` : ''}, held while anyone watches.</p>
  {/if}
</div>

<style>
  .sq { display: grid; gap: 10px; }
  .opt { display: flex; gap: 8px; align-items: center; }
  .opt input { width: auto; }
  .quality { display: flex; flex-wrap: wrap; gap: 12px; }
  .compact .quality { gap: 8px; }
  .quality label { display: grid; gap: 4px; font-size: 13px; color: var(--muted); }
  .quality select { min-width: 140px; font: inherit; font-weight: 400; color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: var(--radius); padding: 6px 8px; }
  .compact .quality select { min-width: 110px; }
  .small { font-size: 12px; margin: 0; }
</style>

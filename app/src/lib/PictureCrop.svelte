<script>
  // Pan and zoom a picture in a circle to choose what an avatar shows.
  import { cropper } from './picture.svelte.js'

  const V = 280 // the circle's size on screen
  let nat = $state({ w: 0, h: 0 })
  let scale = $state(1)
  let min = $state(1)
  let off = $state({ x: 0, y: 0 }) // the picture's top-left, in the viewport

  function loaded(e) {
    nat = { w: e.target.naturalWidth, h: e.target.naturalHeight }
    min = V / Math.min(nat.w, nat.h) // the smallest side fills the circle
    scale = min
    off = { x: (V - nat.w * scale) / 2, y: (V - nat.h * scale) / 2 }
  }

  function clamp(o, s = scale) {
    return { x: Math.min(0, Math.max(V - nat.w * s, o.x)), y: Math.min(0, Math.max(V - nat.h * s, o.y)) }
  }

  function zoomTo(s, cx = V / 2, cy = V / 2) {
    s = Math.min(min * 8, Math.max(min, s))
    const px = (cx - off.x) / scale
    const py = (cy - off.y) / scale
    off = clamp({ x: cx - px * s, y: cy - py * s }, s)
    scale = s
  }

  function down(e) {
    const x0 = e.clientX, y0 = e.clientY, o0 = off
    const mv = (ev) => (off = clamp({ x: o0.x + ev.clientX - x0, y: o0.y + ev.clientY - y0 }))
    const up = () => (window.removeEventListener('pointermove', mv), window.removeEventListener('pointerup', up))
    window.addEventListener('pointermove', mv)
    window.addEventListener('pointerup', up)
  }

  function wheel(e) {
    e.preventDefault()
    const r = e.currentTarget.getBoundingClientRect()
    zoomTo(scale * (e.deltaY < 0 ? 1.1 : 1 / 1.1), e.clientX - r.left, e.clientY - r.top)
  }

  function ok() {
    cropper.done({ x: Math.round(-off.x / scale), y: Math.round(-off.y / scale), side: Math.round(V / scale) })
  }
</script>

{#if cropper.at}
  <div class="shade" role="presentation" onclick={() => cropper.done(null)}></div>
  <div class="box">
    <b>Choose what shows</b>
    <span class="muted small">Drag to move the picture, wheel (or the slider) to zoom.</span>
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="view" style="width: {V}px; height: {V}px" onpointerdown={down} onwheel={wheel}>
      <img src={cropper.at.url} alt="" onload={loaded} draggable="false"
        style="width: {nat.w * scale}px; height: {nat.h * scale}px; left: {off.x}px; top: {off.y}px" />
      <div class="ring"></div>
    </div>
    <input type="range" min={min} max={min * 8} step={min / 50} value={scale} oninput={(e) => zoomTo(Number(e.target.value))} aria-label="Zoom" />
    <div class="row">
      <button onclick={() => cropper.done(null)}>Cancel</button>
      <button class="primary" onclick={ok} disabled={!nat.w}>Use it</button>
    </div>
  </div>
{/if}

<style>
  .shade { position: fixed; inset: 0; z-index: 40; background: rgba(0, 0, 0, 0.5); }
  .box { position: fixed; z-index: 41; top: 50%; left: 50%; transform: translate(-50%, -50%); background: var(--surface); border: 1px solid var(--border); border-radius: 10px; padding: 16px; display: grid; gap: 10px; justify-items: center; box-shadow: 0 10px 30px rgba(0, 0, 0, 0.5); }
  .view { position: relative; overflow: hidden; background: #000; cursor: grab; touch-action: none; border-radius: 8px; }
  .view img { position: absolute; user-select: none; pointer-events: none; max-width: none; }
  .ring { position: absolute; inset: 0; border-radius: 50%; box-shadow: 0 0 0 999px rgba(0, 0, 0, 0.55); pointer-events: none; }
  input[type='range'] { width: 100%; }
  .row { display: flex; gap: 8px; justify-self: end; }
  .small { font-size: 12px; }
</style>

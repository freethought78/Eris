<script>
  // Settings, Appearance (Dev Notes #145): palette presets, or your own.
  import { PRESETS, COLORS, loadPalette, savePalette, colorsOf } from './palette.js'

  let p = $state(loadPalette())
  let colors = $derived(colorsOf(p))
  let previews = $state((() => {
    try {
      return localStorage.getItem('eris-previews') !== 'off'
    } catch {
      return true
    }
  })())
  function setPreviews(on) {
    try {
      localStorage.setItem('eris-previews', on ? 'on' : 'off')
    } catch {}
  }
  const pick = (key) => (p = { preset: key }) && savePalette(p)
  function setColor(k, v) {
    p = { preset: p.preset, own: { ...(p.own || {}), [k]: v } }
    savePalette(p)
  }
</script>

<div class="look">
  <h3>Palette</h3>
  <p class="muted small">How Eris looks on this PC.</p>
  <div class="presets">
    {#each Object.entries(PRESETS) as [key, pr] (key)}
      <button class="preset" class:on={p.preset === key && !p.own} onclick={() => pick(key)} title={pr.name}>
        <span class="sw" style:background={pr.bg}>
          <span style:background={pr.surface}></span><span style:background={pr.highlight}></span><span style:background={pr.good}></span>
        </span>
        <span class="nm">{pr.name}</span>
      </button>
    {/each}
  </div>
  <h3>Your own</h3>
  <p class="muted small">Start from any palette above and change its colours here{p.own ? ` (based on ${PRESETS[p.preset]?.name || 'Classic'})` : ''}.</p>
  <div class="own">
    {#each COLORS as [k, label] (k)}
      <label><input type="color" value={colors[k]} oninput={(e) => setColor(k, e.target.value)} /> {label}</label>
    {/each}
  </div>
  {#if p.own}<button onclick={() => pick(p.preset)}>Back to {PRESETS[p.preset]?.name || 'Classic'} as it was</button>{/if}
  <h3>Chat</h3>
  <label class="chk"><input type="checkbox" bind:checked={previews} onchange={() => setPreviews(previews)} /> Show previews of links (the server reads the page, so the site never sees your address)</label>
</div>

<style>
  .look { display: grid; gap: 8px; max-width: 620px; }
  h3 { margin: 6px 0 0; }
  .chk { display: flex; gap: 8px; align-items: center; font-size: 13px; }
  .chk input { width: auto; flex: none; margin: 0; }
  .small { font-size: 12px; margin: 0; }
  .presets { display: grid; grid-template-columns: repeat(auto-fill, minmax(118px, 1fr)); gap: 8px; }
  .preset { display: grid; gap: 4px; padding: 6px; background: var(--surface-2); text-align: left; }
  .preset.on { outline: 2px solid var(--focus); }
  .sw { display: flex; gap: 4px; align-items: flex-end; height: 34px; border-radius: 4px; padding: 5px; }
  .sw span { flex: 1; height: 100%; border-radius: 3px; }
  .sw span:nth-child(n + 2) { height: 50%; }
  .nm { font-size: 12px; }
  .own { display: grid; grid-template-columns: repeat(auto-fill, minmax(180px, 1fr)); gap: 6px 12px; }
  .own label { display: flex; align-items: center; gap: 8px; font-size: 13px; }
  .own input { width: 36px; height: 26px; padding: 0; border: none; background: none; }
</style>

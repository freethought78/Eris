<script>
  // The window's own question box (ask.svelte.js).
  import { asker } from './ask.svelte.js'

  let { win = window } = $props()
  let shown = $derived(asker.at?.win === win)
  let input = $state(null)
  let value = $state('')
  $effect(() => {
    if (shown) {
      value = asker.at.value
      win.requestAnimationFrame(() => (input?.focus(), input?.select()))
    }
  })
</script>

{#if shown}
  <div class="shade" role="presentation" onclick={() => asker.answer(null)}></div>
  <form class="box" onsubmit={(e) => (e.preventDefault(), asker.answer(value))}>
    <label>{asker.at.question}<input bind:this={input} bind:value onkeydown={(e) => e.key === 'Escape' && (e.stopPropagation(), asker.answer(null))} /></label>
    <div class="row">
      <button type="button" onclick={() => asker.answer(null)}>Cancel</button>
      <button type="submit" class="primary">OK</button>
    </div>
  </form>
{/if}

<style>
  .shade { position: fixed; inset: 0; z-index: 40; background: rgba(0, 0, 0, 0.4); }
  .box { position: fixed; z-index: 41; top: 30%; left: 50%; transform: translateX(-50%); width: 340px; background: var(--surface); border: 1px solid var(--border); border-radius: 10px; padding: 16px; display: grid; gap: 12px; box-shadow: 0 10px 30px rgba(0, 0, 0, 0.5); }
  label { display: grid; gap: 8px; font-size: 14px; }
  input { font: inherit; color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: var(--radius); padding: 7px 9px; }
  .row { display: flex; justify-content: flex-end; gap: 8px; }
</style>

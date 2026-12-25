<script>
  // The right-click menu (menu.svelte.js): kept inside the window, closed by
  // a click anywhere else, Escape, or choosing something.
  import { menu } from './menu.svelte.js'

  let { win = window } = $props() // the window it's in (Settings has its own)
  let shown = $derived(menu.at?.win === win ? menu.at : null)
  let box = $state(null)
  let pos = $derived.by(() => {
    const at = shown
    if (!at) return { x: 0, y: 0 }
    const w = box?.offsetWidth || 200
    const h = box?.offsetHeight || 40 * at.items.length
    return { x: Math.max(4, Math.min(at.x, win.innerWidth - w - 4)), y: Math.max(4, Math.min(at.y, win.innerHeight - h - 4)) }
  })

  // In fullscreen only the fullscreen element is drawn, so the menu goes
  // inside it there, or it opens behind the video (Dev Notes #203).
  function onTop(node) {
    const document = win.document
    const put = () => (document.fullscreenElement || document.body).appendChild(node)
    put()
    document.addEventListener('fullscreenchange', put)
    return { destroy: () => (document.removeEventListener('fullscreenchange', put), node.remove()) }
  }

  $effect(() => {
    const key = (e) => e.key === 'Escape' && shown && (e.stopImmediatePropagation(), menu.close()) // (the menu alone)
    const blur = () => shown && menu.close()
    win.addEventListener('keydown', key, true)
    win.addEventListener('blur', blur)
    return () => (win.removeEventListener('keydown', key, true), win.removeEventListener('blur', blur))
  })

  function pick(fn) {
    menu.close()
    fn?.()
  }
</script>

{#if shown}
  <div use:onTop>
  <div class="shade" role="presentation" onclick={() => menu.close()} oncontextmenu={(e) => (e.preventDefault(), menu.close())}></div>
  <div class="menu" role="menu" bind:this={box} style="left: {pos.x}px; top: {pos.y}px">
    {#each shown.items as it, i (i)}
      {#if it === 'sep'}
        <div class="sep"></div>
      {:else if it.emojis}
        <div class="emojis">
          {#each it.emojis as e (e)}<button role="menuitem" title={e} onclick={() => pick(() => it.onpick(e))}>{e}</button>{/each}
        </div>
      {:else}
        <button role="menuitem" class:danger-item={it.danger} disabled={it.disabled} onclick={() => pick(it.onclick)}>{it.label}</button>
      {/if}
    {/each}
  </div>
  </div>
{/if}

<style>
  .shade { position: fixed; inset: 0; z-index: 20; }
  .menu { position: fixed; z-index: 21; min-width: 190px; max-width: 300px; background: var(--surface); border: 1px solid var(--border); border-radius: var(--radius); padding: 4px; box-shadow: 0 6px 20px rgba(0, 0, 0, 0.4); }
  .menu > button { display: block; width: 100%; text-align: left; background: none; border: none; padding: 7px 10px; border-radius: 4px; }
  .menu > button:hover:not(:disabled) { background: var(--surface-2); }
  .danger-item { color: var(--highlight); }
  .sep { height: 1px; background: var(--border); margin: 4px 2px; }
  .emojis { display: flex; flex-wrap: wrap; gap: 2px; padding: 2px; }
  .emojis button { background: none; border: none; padding: 4px 5px; font-size: 18px; border-radius: 4px; line-height: 1; }
  .emojis button:hover { background: var(--surface-2); }
</style>

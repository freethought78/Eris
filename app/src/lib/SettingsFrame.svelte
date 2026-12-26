<script>
  // What a settings window looks like: its sections down the side, the chosen
  // one beside them. In a window of its own (own, win: windows.js), or over
  // Eris where that isn't possible. Esc closes it. Used by Settings.svelte
  // (you and this Eris) and ServerSettings.svelte (one server).
  import { onMount, onDestroy } from 'svelte'

  // sections: [[id, label]]; current: the one shown (bound).
  let { title, sections, current = $bindable(), onclose, own = false, win = window, children } = $props()

  const key = (e) => e.key === 'Escape' && onclose()
  onMount(() => win.addEventListener('keydown', key))
  onDestroy(() => win.removeEventListener('keydown', key))
</script>

<div class="settings">
  <nav>
    <h3>{title}</h3>
    {#each sections as [id, label] (id)}
      <button class:sel={current === id} onclick={() => (current = id)}>{label}</button>
    {/each}
  </nav>
  <!-- Outside the scrolling page, so it stays in view on every page (Dev Notes #103). -->
  {#if !own}<button class="close" title="Close (Esc)" onclick={onclose}>✕</button>{/if}
  <main class:own>
    {@render children()}
  </main>
</div>

<style>
  .settings { position: fixed; inset: 0; z-index: 6; display: flex; background: var(--bg); }
  nav { width: 240px; background: var(--surface); border-right: 1px solid var(--border); padding: 24px 12px; display: flex; flex-direction: column; gap: 2px; }
  nav h3 { overflow-wrap: anywhere; margin: 0 8px 10px; font-size: 12px; text-transform: uppercase; letter-spacing: 0.06em; color: var(--muted); }
  nav button { background: none; border: none; text-align: left; padding: 8px 10px; color: var(--muted); border-radius: var(--radius); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  nav button:hover { background: var(--surface-2); color: var(--text); }
  nav button.sel { background: var(--accent); color: var(--text); }
  /* Room on the right for the round close button, so it never sits on a
     section's own buttons (Dev Notes #65: on "Start server"). */
  main { flex: 1; position: relative; display: flex; min-width: 0; padding: 24px 64px 24px 28px; overflow-y: auto; }
  main.own { padding-right: 28px; } /* (its window has its own close button) */
  main :global(.panel) { padding: 0; }
  .close { position: absolute; top: 16px; right: 28px; border-radius: 50%; width: 36px; height: 36px; padding: 0; z-index: 1; }
</style>

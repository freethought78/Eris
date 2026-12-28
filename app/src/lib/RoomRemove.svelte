<script>
  // Which files go when a room is deleted (removeroom.svelte.js): all of
  // them listed, before anything is.
  import { removing } from './removeroom.svelte.js'

  let at = $derived(removing.at?.win === window ? removing.at : null)
  let no = $state(null)
  $effect(() => {
    if (at) requestAnimationFrame(() => no?.focus())
  })
  const size = (n) => (n >= 2 ** 30 ? (n / 2 ** 30).toFixed(1) + ' GB' : n >= 2 ** 20 ? (n / 2 ** 20).toFixed(1) + ' MB' : Math.max(1, Math.round(n / 1024)) + ' KB')
  function answer(yes) {
    const a = at
    removing.at = null
    a?.resolve(yes)
  }
</script>

{#if at}
  <div class="shade" role="presentation" onclick={() => answer(false)}></div>
  <div class="box" role="alertdialog" aria-label={`Delete #${at.room.name}`} tabindex="-1" onkeydown={(e) => e.key === 'Escape' && (e.stopPropagation(), answer(false))}>
    <h3>Delete #{at.room.name}?</h3>
    <p>{at.count === 1 ? 'A file kept' : `${at.count} files kept`} in it ({size(at.bytes)}) {at.count === 1 ? 'goes' : 'go'} too, with all its messages. This can't be undone.</p>
    {#if at.files}
      <ul>{#each at.files as f, i (i)}<li><span class="name">{f.path}</span><span class="muted">{size(f.size)}</span></li>{/each}</ul>
    {:else}<p class="muted">It's a private room you aren't in, so Eris can't show you which files they are. Someone who's in it can.</p>{/if}
    <div class="row">
      <button bind:this={no} onclick={() => answer(false)}>Cancel</button>
      <button class="danger" onclick={() => answer(true)}>Delete the room and {at.count === 1 ? 'its file' : `its ${at.count} files`}</button>
    </div>
  </div>
{/if}

<style>
  .shade { position: fixed; inset: 0; z-index: 40; background: rgba(0, 0, 0, 0.5); }
  .box { position: fixed; z-index: 41; top: 12%; left: 50%; transform: translateX(-50%); width: min(520px, 92vw); max-height: 76vh; background: var(--surface); border: 1px solid var(--border); border-radius: 10px; padding: 16px; display: flex; flex-direction: column; gap: 10px; box-shadow: 0 10px 30px rgba(0, 0, 0, 0.5); }
  h3, p { margin: 0; }
  p { font-size: 14px; }
  ul { margin: 0; padding: 6px 10px; list-style: none; overflow: auto; min-height: 40px; background: var(--bg); border: 1px solid var(--border); border-radius: var(--radius); font-size: 13px; }
  li { display: flex; gap: 12px; padding: 3px 0; }
  .name { flex: 1; min-width: 0; overflow-wrap: anywhere; }
  .muted { color: var(--muted); }
  .row { display: flex; justify-content: flex-end; gap: 8px; }
</style>

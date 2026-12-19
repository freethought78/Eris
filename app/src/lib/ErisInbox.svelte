<script>
  // "Eris": the app's own conversation (notes.svelte.js), in place of a
  // room's chat. Things to answer or come back to; each can be removed.
  import { sizes, sizer } from './sizes.svelte.js'
  import { notes } from './notes.svelte.js'
  let { server = '' } = $props() // the server whose notes these are (Dev Notes #250)
  let list = $derived(notes.for(server))

  const when = (ms) => {
    const d = new Date(ms)
    const t = d.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })
    return d.toDateString() === new Date().toDateString() ? t : `${d.toLocaleDateString()} ${t}`
  }
</script>

<section class="inbox" aria-label="Eris" style:--z={sizes.chat} onwheel={sizer('chat')}>
  <header>
    <h2>@Eris</h2>
    <span class="muted">Things from this app to answer or come back to. Only on this PC.</span>
    <span class="grow"></span>
    {#if list.some((n) => !n.actions.length)}<button class="clear" onclick={() => list.filter((n) => !n.actions.length).forEach((n) => notes.remove(n.id))} title="Remove everything that's been answered">Clear answered</button>{/if}
  </header>
  <div class="list">
    {#each list as n (n.id)}
      <div class="note">
        <div class="top"><b>Eris</b> <span class="muted small">{when(n.at)}</span>
          <span class="grow"></span>
          <button class="x" title="Remove" onclick={() => notes.remove(n.id)}>×</button>
        </div>
        <div class="text">{n.text}</div>
        {#if n.link}<a href={n.link} target="_blank" rel="noreferrer">{n.link}</a>{/if}
        {#if n.actions.length}
          <div class="acts">
            {#each n.actions as a, i (i)}<button class:primary={a.primary} onclick={() => notes.act(n.id, i)}>{a.label}</button>{/each}
          </div>
        {:else if n.outcome}
          <div class="muted small">✓ {n.outcome}</div>
        {:else if n.asked}
          <div class="muted small">No longer open: Eris has restarted since.</div>
        {/if}
      </div>
    {:else}
      <p class="muted empty">Nothing here. When something needs your answer, or is worth coming back to, Eris puts it here.</p>
    {/each}
  </div>
</section>

<style>
  .inbox > * { zoom: var(--z, 1); } /* (sized with the chat, whose place it takes) */
  .inbox { flex: 1; display: flex; flex-direction: column; min-width: 0; background: var(--bg); }
  header { display: flex; align-items: center; gap: 10px; padding: 12px 18px; border-bottom: 1px solid var(--border); flex-wrap: wrap; }
  h2 { margin: 0; font-size: 15px; text-transform: none; letter-spacing: 0; color: var(--text); }
  .grow { flex: 1; }
  .clear { padding: 3px 10px; font-size: 12px; background: none; }
  .list { flex: 1; overflow-y: auto; padding: 12px 18px; display: flex; flex-direction: column; gap: 10px; }
  .note { background: var(--surface); border: 1px solid var(--border); border-radius: var(--radius); padding: 10px 12px; display: grid; gap: 6px; max-width: 720px; }
  .top { display: flex; align-items: center; gap: 8px; }
  .text { white-space: pre-wrap; overflow-wrap: anywhere; }
  .acts { display: flex; gap: 8px; flex-wrap: wrap; }
  .acts button { padding: 4px 12px; font-size: 13px; }
  .x { background: none; border: none; padding: 0 6px; color: var(--muted); }
  .small { font-size: 12px; }
  .empty { margin: 24px 0; }
</style>

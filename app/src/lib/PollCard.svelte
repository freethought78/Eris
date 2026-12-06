<script>
  // A poll in a message (server/polls.go): click an answer to choose it
  // (again to take it back); bars show how many chose each, and hovering a
  // bar shows who. A hidden poll shows nothing of the others' choices
  // until it ends: only your own, and how many have voted (the server
  // sends no more than that).
  import Vote from '@lucide/svelte/icons/vote'
  let { conn, m } = $props()
  let p = $derived(m.poll)
  let hiding = $derived(p.hidden && !p.closed)
  let total = $derived(hiding ? p.voters || 0 : new Set(p.options.flatMap((o) => o.votes)).size)
  let mine = $derived(p.options.map((o) => o.votes.includes(conn.you?.id)))
  let canEnd = $derived(!p.closed && (m.member_id === conn.you?.id || conn.canIn('messages', conn.room(m.room_id))))
  const names = (ids) => ids.map((id) => conn.member(id)?.name || '?').join(', ')
  const most = $derived(Math.max(...p.options.map((o) => o.votes.length)))
</script>

<div class="poll" class:closed={p.closed}>
  <div class="q"><Vote size={16} class="qicon" /> {p.question}</div>
  {#each p.options as o, i (i)}
    {@const n = o.votes.length}
    <button class="opt" class:mine={mine[i]} class:win={p.closed && n && n === most} disabled={p.closed} title={hiding ? (mine[i] ? 'Your choice' : 'Results show when it ends') : n ? names(o.votes) : 'Nobody yet'} onclick={() => conn.vote(m.id, i, !mine[i])}>
      {#if !hiding}<span class="bar" style:width={total ? (100 * n) / total + '%' : '0'}></span>{/if}
      <span class="mark">{p.multi ? (mine[i] ? '☑' : '☐') : mine[i] ? '◉' : '○'}</span>
      <span class="t">{o.text}</span>
      {#if !hiding}<span class="n">{n}{total ? ` · ${Math.round((100 * n) / total)}%` : ''}</span>{/if}
    </button>
  {/each}
  <div class="foot muted small">
    {total} {total === 1 ? 'person' : 'people'} voted · {p.closed ? 'ended' : p.multi ? 'choose any' : 'choose one'}{hiding ? ' · results when it ends' : ''}
    {#if canEnd}<button class="end" onclick={() => confirm('End this poll? Nobody can vote after.') && conn.endPoll(m.id)}>End poll</button>{/if}
  </div>
</div>

<style>
  .poll { display: grid; gap: 5px; max-width: 460px; margin: 4px 0; padding: 10px; background: var(--surface-2); border: 1px solid var(--border); border-radius: var(--radius); }
  .q :global(.qicon) { vertical-align: -3px; color: var(--muted); }
  .q { font-weight: 600; white-space: pre-wrap; word-wrap: break-word; }
  .opt { position: relative; display: flex; gap: 8px; align-items: center; text-align: left; padding: 6px 8px; background: var(--surface); border: 1px solid var(--border); border-radius: 4px; overflow: hidden; }
  .opt:not(:disabled):hover { border-color: var(--focus); }
  .opt.mine { border-color: var(--focus); }
  .opt.win { border-color: var(--good); }
  .bar { position: absolute; inset: 0 auto 0 0; background: color-mix(in srgb, var(--focus) 22%, transparent); transition: width 0.3s; }
  .opt.win .bar { background: color-mix(in srgb, var(--good) 25%, transparent); }
  .mark, .t, .n { position: relative; }
  .t { flex: 1; min-width: 0; word-wrap: break-word; }
  .n { font-size: 12px; color: var(--muted); white-space: nowrap; }
  .foot { display: flex; align-items: center; gap: 8px; }
  .small { font-size: 12px; }
  .end { margin-left: auto; font-size: 12px; padding: 2px 8px; }
  .opt:disabled { cursor: default; color: var(--text); opacity: 1; }
</style>

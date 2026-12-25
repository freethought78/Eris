<script>
  import { confirm } from './windows.js'
  // Settings, Bans (Dev Notes #127: off the members list): who's banned
  // from this server, by their internet address, and lifting a ban. For
  // those allowed to ban; the server checks it too.
  let { conn } = $props()
  conn.loadBans()
</script>

<div class="pane">
  <h2>Bans</h2>
  <p class="muted small">Someone banned can't join again from their internet address until the ban is lifted. Ban someone from their menu or card in the members list.</p>
  {#if !conn.bans}
    <p class="muted small">Loading...</p>
  {:else if !conn.bans.length}
    <p class="muted">Nobody is banned.</p>
  {:else}
    {#each conn.bans as b (b.ip)}
      <div class="ban">
        <span class="name">{b.name}</span>
        <span class="muted small">{b.at ? new Date(b.at * 1000).toLocaleDateString() : ''}</span>
        <button onclick={() => confirm(`Lift the ban on ${b.name}? They can join again (as a new member).`) && conn.unban(b.ip)}>Lift the ban</button>
      </div>
    {/each}
  {/if}
</div>

<style>
  .pane { display: grid; gap: 10px; align-content: start; flex: 1; }
  h2 { margin: 0; font-size: 18px; text-transform: none; letter-spacing: 0; color: var(--text); }
  .ban { display: flex; align-items: center; gap: 10px; padding: 6px 10px; background: var(--surface); border-radius: var(--radius); max-width: 520px; }
  .ban button { margin-left: auto; padding: 2px 10px; font-size: 12px; }
  .small { font-size: 12px; }
</style>

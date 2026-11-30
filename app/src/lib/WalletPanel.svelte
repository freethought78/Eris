<script>
  // Chips (server/chips.go): your server-wide wallet, and for the server's
  // owner how wallets refill; admins see refill requests. Play money only:
  // never bought, never cashed out.
  let { conn } = $props()

  $effect(() => {
    conn.send({ type: 'wallet-get' })
  })
  let w = $derived(conn.wallet)
  let owner = $derived(conn.you?.role === 'owner')
  let admin = $derived(owner || conn.you?.role === 'admin' || conn.can('admin'))
  let rules = $state(null)
  $effect(() => {
    if (w?.rules && !rules) rules = { ...w.rules }
  })
  const save = () => conn.send({ type: 'wallet-rules', data: { ...rules, start: Number(rules.start) || 1000 } })
</script>

<div class="wallet">
  <h3>Chips</h3>
  <p class="muted small">Play money for the tables: never bought, never cashed out. A table plays either with its own chips (gone with the table) or with everyone's wallet here.</p>
  {#if w}
    <p>Your wallet: <b>{w.chips}</b> chips{w.resets ? ` (reset ${w.resets}x)` : ''}.</p>
    <div class="row">
      {#if w.rules?.self_reset}<button onclick={() => conn.send({ type: 'wallet-reset' })}>Reset to {w.rules.start}</button>{/if}
      {#if w.rules?.ask_admin && !admin}<button onclick={() => conn.send({ type: 'wallet-ask' })}>Ask an admin for a refill</button>{/if}
    </div>
    {#if admin && w.asks?.length}
      <h4>Refill requests</h4>
      {#each w.asks as a (a.member_id)}
        <div class="row"><span>{conn.member(a.member_id)?.name || '?'}: {a.chips} chips</span><button onclick={() => conn.send({ type: 'wallet-refill', id: a.member_id })}>Refill</button></div>
      {/each}
    {/if}
    {#if owner && rules}
      <h4>How wallets refill (your choice)</h4>
      <label>Starting amount <input type="number" min="1" bind:value={rules.start} /></label>
      <label class="opt"><input type="checkbox" bind:checked={rules.daily} /> Once a day, wallets below it are topped up to it</label>
      <label class="opt"><input type="checkbox" bind:checked={rules.when_empty} /> An empty wallet refills (once a day)</label>
      <label class="opt"><input type="checkbox" bind:checked={rules.ask_admin} /> Members may ask an admin for a refill</label>
      <label class="opt"><input type="checkbox" bind:checked={rules.self_reset} /> Members may reset their own wallet whenever they like (resets are shown)</label>
      <div class="row"><button class="primary" onclick={save}>Save</button></div>
    {/if}
  {:else}
    <p class="muted">Loading...</p>
  {/if}
</div>

<style>
  .wallet { display: grid; gap: 8px; max-width: 520px; }
  h3, h4 { margin: 4px 0 0; }
  .small { font-size: 12px; margin: 0; }
  .row { display: flex; gap: 8px; align-items: center; }
  label { display: grid; gap: 4px; font-size: 13px; }
  .opt { display: flex; align-items: center; gap: 8px; }
  .opt input { width: auto; }
  p { margin: 0; }
</style>

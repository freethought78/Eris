<script>
  // A temporary invite, made right where it was asked for (invites.svelte.js):
  // how long, for how many, make, copy.
  import { inviting, hoursFor, usesFor, spanOf, peopleOf } from './invites.svelte.js'
  import InviteLinks from './InviteLinks.svelte'

  let at = $derived(inviting.at)
  let rule = $derived(at?.conn.inviteRule)
  let hours = $state(24)
  let uses = $state(1)
  let made = $state(null)
  let error = $state('')
  let busy = $state(false)
  let box = $state(null)
  let size = $state({ w: 360, h: 200 })
  let left = $derived(at ? Math.max(8, Math.min(at.x, innerWidth - size.w - 8)) : 0)
  let top = $derived(at ? Math.max(8, Math.min(at.y, innerHeight - size.h - 8)) : 0)

  $effect(() => {
    if (!at) return
    made = null
    error = ''
    busy = false
    const h = hoursFor(rule), u = usesFor(rule)
    hours = h.includes(24) ? 24 : h.at(-1)
    uses = u[0]
  })
  $effect(() => {
    if (!box) return
    const o = new ResizeObserver(() => (size = { w: box.offsetWidth, h: box.offsetHeight }))
    o.observe(box)
    return () => o.disconnect()
  })
  async function make() {
    const { conn } = at
    busy = true
    error = ''
    try {
      const l = await conn.makeInvite(hours, uses)
      if (inviting.at?.conn === conn) made = l
    } catch (err) {
      error = err.message || String(err)
    }
    busy = false
  }
</script>

<svelte:window onkeydown={(e) => at && e.key === 'Escape' && inviting.close()} />

{#if at}
  <div class="shade" role="presentation" onclick={() => inviting.close()}></div>
  <div class="invitebox" role="dialog" aria-label="Invite someone" bind:this={box} style="left: {left}px; top: {top}px">
    <h3>Invite someone to {at.conn.serverName || at.conn.entry.address}</h3>
    {#if made}
      <InviteLinks {...made} />
      <p class="muted small">Copy it now: it's shown only this once. It works for {spanOf(hours)}{uses ? `, for ${peopleOf(uses)}` : ''}. Send it privately: whoever has it can join and read what's kept here.</p>
      <div class="row"><button class="primary" onclick={() => inviting.close()}>Done</button></div>
    {:else}
      <div class="row">
        <label>Works for <select bind:value={hours}>{#each hoursFor(rule) as h (h)}<option value={h}>{spanOf(h)}</option>{/each}</select></label>
        <label>For <select bind:value={uses}>{#each usesFor(rule) as u (u)}<option value={u}>{u ? peopleOf(u) : 'any number of people'}</option>{/each}</select></label>
      </div>
      {#if at.conn.vaultState !== 'open'}<p class="muted small">Waiting for this server's key: your Eris gets it as soon as someone else from here is online.</p>{/if}
      {#if error}<p class="error">{error}</p>{/if}
      <div class="row end">
        <button onclick={() => inviting.close()}>Cancel</button>
        <button class="primary" disabled={busy || at.conn.vaultState !== 'open'} onclick={make}>{busy ? 'Making it...' : 'Make the link'}</button>
      </div>
    {/if}
  </div>
{/if}

<style>
  .shade { position: fixed; inset: 0; z-index: 30; }
  .invitebox { position: fixed; z-index: 31; width: min(360px, calc(100vw - 16px)); background: var(--surface); border: 1px solid var(--border); border-radius: 10px; padding: 14px; box-shadow: 0 8px 30px rgba(0, 0, 0, 0.5); display: grid; gap: 12px; }
  h3 { margin: 0; font-size: 14px; overflow-wrap: anywhere; }
  p { margin: 0; }
  .small { font-size: 12px; }
  .row { display: flex; flex-wrap: wrap; gap: 8px 14px; }
  .row.end, .row:last-child { justify-content: flex-end; }
  label { display: flex; align-items: center; gap: 6px; font-size: 13px; }
  select { font: inherit; color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: var(--radius); padding: 5px 8px; }
</style>

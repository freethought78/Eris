<script>
  // Giving one member roles (from their menu or card: Roles...). Roles with
  // Administrator are the owner's to give; the server checks everything.
  import { memberRoles } from './roles.svelte.js'

  let conn = $derived(memberRoles.conn)
  let m = $derived(memberRoles.member)
  let picked = $state(new Set())
  $effect(() => {
    picked = new Set(m?.roles || [])
  })
  let adminBit = $derived(conn?.permList.find((p) => p.key === 'admin')?.bit || 0)

  // Why a role isn't yours to give or take ('' when it is).
  const not = (r) => (r.perms & adminBit && conn.you?.role !== 'owner' ? 'Only the owner gives and takes Administrator' : conn.notMine(r.perms))

  function save() {
    conn.setMemberRoles(m.id, [...picked])
    close()
  }
  function close() {
    memberRoles.conn = null
    memberRoles.member = null
  }
</script>

<svelte:window onkeydown={(e) => m && e.key === 'Escape' && close()} />
{#if conn && m}
  <div class="backdrop" role="presentation" onclick={(e) => e.target === e.currentTarget && close()}>
    <div class="dialog">
      <h3>{m.name}'s roles</h3>
      {#each conn.roles.filter((r) => !r.everyone) as r (r.id)}
        <label class="opt" class:off={!!not(r)} title={not(r) || undefined}>
          <input type="checkbox" checked={picked.has(r.id)} disabled={!!not(r)}
            onchange={(e) => { const s = new Set(picked); e.target.checked ? s.add(r.id) : s.delete(r.id); picked = s }} />
          <span class="dot" style="background: {r.color || 'var(--muted)'}"></span>{r.name}
          {#if r.perms & adminBit}<span class="muted small">(Administrator)</span>{/if}
        </label>
      {:else}
        <p class="muted">No roles yet: make some in the server's settings, Roles.</p>
      {/each}
      <p class="muted small">Everyone also has the everyone role.</p>
      <div class="row">
        <span class="grow"></span>
        <button onclick={close}>Cancel</button>
        <button class="primary" onclick={save}>Save</button>
      </div>
    </div>
  </div>
{/if}

<style>
  .backdrop { position: fixed; inset: 0; background: rgba(0, 0, 0, 0.6); display: grid; place-items: center; z-index: 40; }
  .dialog { background: var(--surface); border: 1px solid var(--border); border-radius: 10px; padding: 20px; width: min(420px, 92vw); display: grid; gap: 8px; }
  h3 { margin: 0 0 6px; }
  .opt { display: flex; gap: 8px; align-items: center; }
  .opt input { width: auto; }
  .opt.off { opacity: 0.55; }
  .dot { width: 10px; height: 10px; border-radius: 50%; flex: none; }
  .row { display: flex; gap: 8px; margin-top: 8px; }
  .grow { flex: 1; }
  .small { font-size: 12px; }
</style>

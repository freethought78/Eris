<script>
  import { confirm } from './windows.js'
  import EmojiPicker from './EmojiPicker.svelte'
  import { spanOf, peopleOf } from './invites.svelte.js'
  // Settings, Roles: the server's roles, after Discord's. Pick one to change
  // its name, colour and permissions; everyone's role is what every member
  // may do. You can't give what you can't do, and Administrator is the
  // owner's to give (the server checks it all).
  let { conn } = $props()

  let selId = $state(conn.roles[0]?.id || 0)
  let sel = $derived(conn.roles.find((r) => r.id === selId) || conn.roles[0])
  let draft = $state(null)
  let iconAt = $state(null) // the emoji picker for a role's icon
  $effect(() => {
    if (sel && (!draft || draft.id !== sel.id)) draft = { ...sel }
  })
  let owner = $derived(conn.you?.role === 'owner')
  let adminBit = $derived(conn.permList.find((p) => p.key === 'admin')?.bit || 0)
  let groups = $derived([...new Set(conn.shownPerms(conn.permList).map((p) => p.group))])
  let dirty = $derived(!!draft && !!sel && (draft.name !== sel.name || draft.color !== sel.color || (draft.icon || '') !== (sel.icon || '') || draft.perms !== sel.perms || (invites && (draft.invite_hours !== sel.invite_hours || draft.invite_uses !== sel.invite_uses))))
  // How far its temporary invites go (DESIGN.md 16.65), as administrators say.
  let invites = $derived(!!draft && !!(draft.perms & (conn.permList.find((p) => p.key === 'invite')?.bit || 0)))
  const HOURS = [1, 24, 72, 168, 720, 8760]
  const USES = [1, 5, 10, 25, 100, 1000]
  const choices = (list, now) => [...new Set([...list, now])].filter(Boolean).sort((a, b) => a - b)

  function mayChange(p) {
    if (p.key === 'admin') return owner && !draft?.everyone
    return conn.can('admin') || (!p.signed && (conn.myPerms & p.bit) === p.bit)
  }
  let notMine = $derived(sel ? (!owner && sel.perms & adminBit ? 'Only the owner deletes an Administrator role' : conn.notMine(sel.perms)) : '')
  function toggle(p, on) {
    draft = { ...draft, perms: on ? draft.perms | p.bit : draft.perms & ~p.bit }
  }
  function save() {
    conn.saveRole({ id: draft.id, name: draft.name, color: draft.color || '', icon: draft.icon || '', perms: draft.perms, invite_hours: Number(draft.invite_hours), invite_uses: Number(draft.invite_uses) })
  }
  // A new one is shown as soon as it's made.
  let making = $state(null) // the roles there were
  $effect(() => {
    const made = making && conn.roles.find((r) => !making.includes(r.id))
    if (made) (selId = made.id), (making = null)
  })
  function add() {
    making = conn.roles.map((r) => r.id)
    conn.saveRole({ id: 0, name: 'New role', color: '', perms: 0, invite_hours: 24, invite_uses: 1 })
  }
  function del() {
    if (confirm(`Delete the role ${sel.name}? Members who have it lose it.`)) {
      conn.deleteRole(sel.id)
      selId = conn.roles[0]?.id || 0
    }
  }
</script>

{#if iconAt}<EmojiPicker {conn} at={iconAt.at} onpick={(em) => !em.startsWith(':') && (draft = { ...draft, icon: em })} onclose={() => (iconAt = null)} />{/if}

<div class="pane">
  <h2>Roles</h2>
  <p class="muted small">What members may do. Everyone has the <b>everyone</b> role; give members more from their menu or card (Roles...). The owner and administrators may do everything.</p>
  <div class="cols">
    <div class="list">
      {#each conn.roles as r (r.id)}
        <button class:sel={r.id === sel?.id} onclick={() => (selId = r.id)}><span class="dot" style="background: {r.color || 'var(--muted)'}"></span>{r.everyone ? 'everyone' : r.name}</button>
      {/each}
      <button class="new" onclick={add}>+ New role</button>
    </div>
    {#if draft}
      <div class="edit">
        {#if !draft.everyone}
          <label>Name <input bind:value={draft.name} maxlength="32" /></label>
          <label class="color">Colour <input type="color" value={draft.color || '#8a8fa3'} oninput={(e) => (draft = { ...draft, color: e.target.value })} />
            {#if draft.color}<button class="small" onclick={() => (draft = { ...draft, color: '' })}>No colour</button>{/if}</label>
          <label class="color">Icon <input class="icon" value={draft.icon || ''} maxlength="8" placeholder="an emoji" title="Shown beside its members' names (the highest role's)" oninput={(e) => (draft = { ...draft, icon: e.target.value })} />
            <button class="small" onclick={(e) => (e.preventDefault(), (iconAt = { at: { x: e.clientX + 176, y: e.clientY } }))}>Pick...</button>
            {#if draft.icon}<button class="small" onclick={() => (draft = { ...draft, icon: '' })}>None</button>{/if}</label>
        {:else}
          <p class="muted small">Everyone's permissions: what every member may do, whatever else they have.</p>
        {/if}
        {#each groups as g}
          <h4>{g}</h4>
          {#each conn.shownPerms(conn.permList).filter((p) => p.group === g) as p (p.key)}
            <label class="perm" class:off={!mayChange(p)} title={mayChange(p) ? undefined : p.key === 'admin' ? (draft.everyone ? "Everyone can't be Administrator" : 'Only the owner gives it') : p.signed ? 'Only administrators decide who may remove, ban or invite people' : "You can't give what you may not do yourself"}>
              <input type="checkbox" checked={(draft.perms & p.bit) === p.bit} disabled={!mayChange(p)} onchange={(e) => toggle(p, e.target.checked)} />
              <span><b>{p.name}</b>{#if p.help}<span class="muted small help">{p.help}</span>{/if}</span>
            </label>
            {#if p.key === 'invite' && invites}
              <div class="limits">
                <label>Lasting up to <select bind:value={draft.invite_hours} disabled={!mayChange(p)}>{#each choices(HOURS, draft.invite_hours) as h (h)}<option value={h}>{spanOf(h)}</option>{/each}<option value={0}>any time</option></select></label>
                <label>for up to <select bind:value={draft.invite_uses} disabled={!mayChange(p)}>{#each choices(USES, draft.invite_uses) as u (u)}<option value={u}>{peopleOf(u)}</option>{/each}<option value={0}>any number of people</option></select></label>
              </div>
            {/if}
          {/each}
        {/each}
        <div class="row">
          {#if !draft.everyone}<button class="danger" disabled={!!notMine} title={notMine || undefined} onclick={del}>Delete role</button>{/if}
          <span class="grow"></span>
          {#if dirty}<button onclick={() => (draft = { ...sel })}>Undo</button>{/if}
          <button class="primary" disabled={!dirty} onclick={save}>Save</button>
        </div>
      </div>
    {/if}
  </div>
</div>

<style>
  .icon { width: 70px; }
  .pane { display: grid; gap: 10px; align-content: start; flex: 1; }
  h2 { margin: 0; font-size: 18px; text-transform: none; letter-spacing: 0; color: var(--text); }
  .help { margin-left: 8px; }
  h4 { margin: 10px 0 2px; font-size: 12px; text-transform: uppercase; letter-spacing: 0.06em; color: var(--muted); }
  .cols { display: grid; grid-template-columns: 180px 1fr; gap: 16px; }
  .list { display: grid; gap: 2px; align-content: start; }
  .list button { text-align: left; background: none; border: none; padding: 6px 8px; border-radius: 6px; display: flex; gap: 8px; align-items: center; }
  .list button.sel { background: var(--accent); }
  .list .new { color: var(--muted); }
  .dot { width: 10px; height: 10px; border-radius: 50%; flex: none; }
  .edit { display: grid; gap: 6px; align-content: start; }
  .edit label { display: grid; gap: 4px; }
  .color { display: flex !important; align-items: center; gap: 8px; }
  .color input { width: 44px; height: 28px; padding: 0; }
  .perm { display: flex !important; gap: 8px; align-items: flex-start; }
  .perm input { width: auto; margin-top: 3px; }
  .perm.off { opacity: 0.55; }
  .limits { display: flex; flex-wrap: wrap; gap: 6px 14px; margin: 0 0 4px 24px; font-size: 13px; }
  .limits label { display: flex; align-items: center; gap: 6px; }
  select { font: inherit; color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: var(--radius); padding: 4px 6px; }
  .row { display: flex; gap: 8px; margin-top: 10px; }
  .grow { flex: 1; }
  .small { font-size: 12px; }
  .danger { color: var(--highlight); }
</style>

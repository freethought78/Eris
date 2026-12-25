<script>
  import { confirm } from './windows.js'
  import EmojiPicker from './EmojiPicker.svelte'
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
  let groups = $derived([...new Set(conn.shownPerms(conn.permList).map((p) => p.group))])
  let dirty = $derived(!!draft && !!sel && (draft.name !== sel.name || draft.color !== sel.color || (draft.icon || '') !== (sel.icon || '') || draft.perms !== sel.perms))

  function mayChange(p) {
    if (p.key === 'admin') return owner && !draft?.everyone
    return owner || (conn.myPerms & p.bit) === p.bit || conn.can('admin')
  }
  function toggle(p, on) {
    draft = { ...draft, perms: on ? draft.perms | p.bit : draft.perms & ~p.bit }
  }
  function save() {
    conn.saveRole({ id: draft.id, name: draft.name, color: draft.color || '', icon: draft.icon || '', perms: draft.perms })
  }
  function add() {
    conn.saveRole({ id: 0, name: 'New role', color: '', perms: 0 })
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
            <label class="perm" class:off={!mayChange(p)}>
              <input type="checkbox" checked={(draft.perms & p.bit) === p.bit} disabled={!mayChange(p)} onchange={(e) => toggle(p, e.target.checked)} />
              <span><b>{p.name}</b>{#if p.help}<span class="muted small help">{p.help}</span>{/if}</span>
            </label>
          {/each}
        {/each}
        <div class="row">
          {#if !draft.everyone}<button class="danger" onclick={del}>Delete role</button>{/if}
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
  .row { display: flex; gap: 8px; margin-top: 10px; }
  .grow { flex: 1; }
  .small { font-size: 12px; }
  .danger { color: var(--highlight); }
</style>

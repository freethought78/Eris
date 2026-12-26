<script>
  // Joining and invites (a server's settings; DESIGN.md 16.63, 16.65): whether
  // it's public or private, its public link, invites without an end, and the
  // ones that work now. Temporary ones are made by a right-click
  // (InviteBox.svelte). A link's secret is only ever in the link itself: the
  // server never has it, so an invite is shown once.
  import { confirm } from './windows.js'
  import { usesFor, peopleOf } from './invites.svelte.js'
  import InviteLinks from './InviteLinks.svelte'

  let { conn } = $props()

  let open = $state(null) // the public link: {app, web}
  let list = $state([])
  let uses = $state(1)
  let made = $state(null) // the invite just made: {app, web}
  let error = $state('')
  let busy = $state('')

  let runs = $derived(conn.can('admin'))
  let rule = $derived(conn.inviteRule)
  // One administrator only: if their key is lost, nobody can run the place.
  let alone = $derived(runs && conn.members.filter((m) => m.role === 'owner' || m.role === 'admin' || conn.memberMay(m.id, 'admin')).length < 2 && conn.members.length > 2)
  async function load() {
    open = await conn.publicLink()
    list = conn.inviteRule.any ? await conn.invites() : []
  }
  $effect(() => {
    conn.privateServer
    conn.vaultState
    load()
  })

  async function during(what, fn) {
    busy = what
    error = ''
    try {
      await fn()
    } catch (err) {
      error = err.message || String(err)
    }
    busy = ''
    load()
  }

  function setPrivate(on) {
    const ask = on
      ? 'Make this server private?\n\nNew people can only join by an invite someone here makes for them, and the public link stops working. So do invites made by anyone but administrators, and only administrators can invite until you give a role the permission (Roles). Everyone who is a member now stays: look through the list and remove anyone who shouldn\'t be here. What was written while it was public may already have been read by others.'
      : 'Make this server public?\n\nAnyone with its link can join and read the open rooms from then on. What was written while it was private stays closed to them, and private rooms and direct messages stay as they are. Members are told.'
    if (confirm(ask)) during('mode', () => conn.setPrivate(on))
  }
  const left = (inv) => (inv.uses_left < 0 ? `used ${inv.used} time${inv.used === 1 ? '' : 's'}` : `${inv.uses_left} use${inv.uses_left === 1 ? '' : 's'} left`)
  const who = (id) => conn.member(id)?.name || 'someone who left'
</script>

<div class="pane">
  <h2>Who can join</h2>
  {#if runs}
    <label class="opt"><input type="radio" name="mode" checked={!conn.privateServer} disabled={!!busy} onclick={(e) => conn.privateServer && (e.preventDefault(), setPrivate(false))} />
      <span><b>Public</b><br /><span class="muted small">Anyone with the link can join and read the open rooms.</span></span></label>
    <label class="opt"><input type="radio" name="mode" checked={conn.privateServer} disabled={!!busy} onclick={(e) => !conn.privateServer && (e.preventDefault(), setPrivate(true))} />
      <span><b>Private</b><br /><span class="muted small">Only people invited by someone here. Nobody else can read anything, not even whoever runs the machine the server is on.</span></span></label>
  {:else}
    <p>{conn.privateServer ? 'This server is private: people join by an invite.' : 'This server is public: anyone with the link can join.'}</p>
  {/if}
  {#if alone}<p class="small">You're the only administrator. Name a second one you trust (their card, Make admin), and keep a recovery file (Your account): if your key were lost, nobody could run this server any more.</p>{/if}
  <p class="muted small">Private rooms and direct messages are only for the people in them, on every server.</p>

  {#if open}
    <h2>The link</h2>
    <InviteLinks {...open} />
  {/if}

  {#if rule.forever}
    <h2>A permanent invite</h2>
    <p class="muted small">A link without an end, until someone here takes it back. For one that ends by itself: right-click the server or its rooms, <i>Invite someone...</i></p>
    <div class="make">
      <select bind:value={uses} aria-label="How often it works">{#each usesFor(rule) as u (u)}<option value={u}>for {u ? peopleOf(u) : 'any number of people'}</option>{/each}</select>
      <button class="primary" disabled={!!busy || conn.vaultState !== 'open'} onclick={() => during('invite', async () => (made = await conn.makeInvite(0, uses)))}>{busy === 'invite' ? 'Making it...' : 'Make a permanent invite'}</button>
    </div>
    {#if made}
      <InviteLinks {...made} />
      <p class="muted small">Copy it now: it's shown only this once. Send it privately, as whoever has it can join and read what's kept here.</p>
    {/if}
  {/if}
  {#if error}<p class="error">{error}</p>{/if}

  {#if rule.any}
    <h2>{runs ? 'Invites that work now' : 'Your invites that work now'}</h2>
    {#if !list.length}<p class="muted small">None. To make one: right-click the server or its rooms, <i>Invite someone...</i></p>{/if}
  {/if}
  {#each list as inv (inv.code)}
    <div class="inv">
      <span>{who(inv.by)}'s invite, {left(inv)}, {inv.expires ? `until ${new Date(inv.expires * 1000).toLocaleString([], { dateStyle: 'short', timeStyle: 'short' })}` : 'no time limit'}</span>
      <button class="mini" disabled={!!busy} onclick={() => during('back', () => conn.revokeInvite(inv.code))}>Take back</button>
    </div>
  {/each}
</div>

<style>
  .pane { display: grid; gap: 12px; align-content: start; flex: 1; max-width: 640px; }
  h2 { margin: 8px 0 0; font-size: 18px; text-transform: none; letter-spacing: 0; color: var(--text); }
  p { margin: 0; }
  .small { font-size: 12px; }
  .opt { display: flex; gap: 10px; align-items: flex-start; }
  .opt input { width: auto; margin-top: 3px; }
  .make { display: flex; flex-wrap: wrap; gap: 8px; }
  select { font: inherit; color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: var(--radius); padding: 6px 8px; }
  .mini { padding: 2px 8px; font-size: 12px; }
  .inv { display: flex; gap: 10px; align-items: center; justify-content: space-between; border-top: 1px solid var(--border); padding-top: 8px; font-size: 13px; }
</style>

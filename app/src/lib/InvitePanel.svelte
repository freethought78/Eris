<script>
  // Inviting people (Settings; DESIGN.md 16.63): whether a server is public or
  // private, its public link, and invites. A link's secret is only ever in the
  // link itself: the server never has it, so an invite is shown once.
  import { front, confirm } from './windows.js'

  let { conn } = $props()

  let open = $state(null) // the public link: {app, web}
  let list = $state([])
  let hours = $state(24)
  let uses = $state(1)
  let made = $state(null) // the invite just made: {app, web}
  let error = $state('')
  let busy = $state('')
  let copied = $state('')

  let runs = $derived(conn.can('admin'))
  // One administrator only: if their key is lost, nobody can run the place.
  let alone = $derived(runs && conn.members.filter((m) => m.role === 'owner' || m.role === 'admin' || conn.memberMay(m.id, 'admin')).length < 2 && conn.members.length > 2)
  async function load() {
    open = await conn.publicLink()
    list = await conn.invites()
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
  const copy = (t) => front().navigator.clipboard.writeText(t).then(() => ((copied = t), setTimeout(() => (copied = ''), 2000)))

  function setPrivate(on) {
    const ask = on
      ? 'Make this server private?\n\nNew people can only join by an invite someone here makes for them, and the public link stops working. Everyone who is a member now stays: look through the list and remove anyone who shouldn\'t be here. What was written while it was public may already have been read by others.'
      : 'Make this server public?\n\nAnyone with its link can join and read the open rooms from then on. What was written while it was private stays closed to them, and private rooms and direct messages stay as they are. Members are told.'
    if (confirm(ask)) during('mode', () => conn.setPrivate(on))
  }
  const left = (inv) => (inv.uses_left < 0 ? `used ${inv.used} time${inv.used === 1 ? '' : 's'}` : `${inv.uses_left} use${inv.uses_left === 1 ? '' : 's'} left`)
  const who = (id) => conn.member(id)?.name || 'someone who left'
</script>

{#snippet link(label, text)}
  {#if text}
    <span class="muted">{label}</span>
    <b class="link">{text} <button class="mini" onclick={() => copy(text)}>{copied === text ? 'Copied' : 'Copy'}</button></b>
  {/if}
{/snippet}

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
    <div class="facts">{@render link('For the app', open.app)}{@render link('In a browser', open.web)}</div>
  {/if}

  <h2>Invite someone</h2>
  <div class="make">
    <select bind:value={hours} aria-label="How long it works"><option value={1}>for 1 hour</option><option value={24}>for 1 day</option><option value={168}>for 7 days</option><option value={0}>with no time limit</option></select>
    <select bind:value={uses} aria-label="How often it works"><option value={1}>for 1 person</option><option value={5}>for 5 people</option><option value={25}>for 25 people</option><option value={0}>for any number</option></select>
    <button class="primary" disabled={!!busy || conn.vaultState !== 'open'} onclick={() => during('invite', async () => (made = await conn.makeInvite(hours, uses)))}>{busy === 'invite' ? 'Making it...' : 'Make an invite link'}</button>
  </div>
  {#if error}<p class="error">{error}</p>{/if}
  {#if made}
    <div class="facts">{@render link('For the app', made.app)}{@render link('In a browser', made.web)}</div>
    <p class="muted small">Copy it now: it's shown only this once. Send it to them privately, as whoever has it can join and read what's kept here.</p>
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
  .facts { display: grid; grid-template-columns: auto 1fr; gap: 6px 14px; align-items: baseline; }
  .link { font-weight: 400; overflow-wrap: anywhere; user-select: text; }
  .make { display: flex; flex-wrap: wrap; gap: 8px; }
  select { font: inherit; color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: var(--radius); padding: 6px 8px; }
  .mini { padding: 2px 8px; font-size: 12px; }
  .inv { display: flex; gap: 10px; align-items: center; justify-content: space-between; border-top: 1px solid var(--border); padding-top: 8px; font-size: 13px; }
</style>

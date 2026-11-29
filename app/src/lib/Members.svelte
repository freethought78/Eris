<script>
  // Who's on the server: online first (with their picture and status), who's
  // live (with Ask to play). Click someone for their profile card (message,
  // mention, and for the owner and admins: roles, remove, ban); right-click
  // for the same as a menu. The owner and admins also see who's banned.
  import { stream } from './stream.svelte.js'
  import { isBrowser } from './platform.js'
  import { menu } from './menu.svelte.js'
  import Avatar from './Avatar.svelte'
  import { memberActions } from './memberMenu.js'

  let { conn } = $props()

  let sorted = $derived(
    [...conn.members].sort((a, b) => (b.online ? 1 : 0) - (a.online ? 1 : 0) || a.name.localeCompare(b.name)),
  )
  let online = $derived(sorted.filter((m) => m.online))
  let offline = $derived(sorted.filter((m) => !m.online))
  let you = $derived(conn.you)
  let staff = $derived(conn.can('ban'))

  let card = $state(null) // {id, y}: the profile card open
  let cardMember = $derived(card ? conn.members.find((m) => m.id === card.id) : null)
  let showBans = $state(false)

  // Shift+wheel over the list sizes it (names and pictures), kept on this PC.
  let scale = $state(Number(localStorage.getItem('eris-members-scale')) || 1)
  function wheel(e) {
    if (!e.shiftKey || e.ctrlKey) return
    e.preventDefault()
    scale = Math.round(Math.min(2.2, Math.max(0.7, scale + ((e.deltaY || e.deltaX) < 0 ? 0.1 : -0.1))) * 100) / 100
    try {
      localStorage.setItem('eris-members-scale', String(scale))
    } catch {}
  }

  const cap = (s) => (s ? s[0].toUpperCase() + s.slice(1) : '')
  const statusText = (m) => (!m.online ? 'Offline' : m.status === 'away' ? 'Away' : m.status === 'busy' ? 'Busy' : 'Online')

  const actions = (m) => memberActions(conn, m, { onclose: () => (card = null) })

  function open(e, m) {
    const r = e.currentTarget.getBoundingClientRect()
    card = card?.id === m.id ? null : { id: m.id, y: Math.min(r.top, window.innerHeight - 330) }
  }

  function toggleBans() {
    showBans = !showBans
    if (showBans) conn.loadBans()
  }
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && (card = null)} />

<aside class="members" style="--s: {scale}" onwheel={wheel}>
  {#each [['Online', online], ['Offline', offline]] as [title, list]}
    {#if list.length}
      <h4>{title} — {list.length}</h4>
      {#each list as m (m.id)}
        <div class="m" class:off={!m.online} class:sel={card?.id === m.id} role="button" tabindex="0" title="Click for their card, right-click for more"
          onclick={(e) => open(e, m)}
          onkeydown={(e) => e.key === 'Enter' && open(e, m)}
          oncontextmenu={(e) => menu.open(e, actions(m))}>
          <Avatar {conn} member={m} size={Math.round(28 * scale)} />
          <span class="name" style:color={conn.colorOf(m) || null}>{m.name}{m.id === you?.id ? ' (You)' : ''}</span>
          {#if m.role !== 'member'}<span class="role">{cap(m.role)}</span>{/if}
        </div>
        {#if !isBrowser && conn.live[m.id] && m.id !== you?.id}
          <div class="live">
            <span class="badge">LIVE</span>
            <span class="muted small">{conn.live[m.id].title}</span>
            {#if stream.playing?.hostId === m.id}
              <button onclick={() => stream.leave()}>{stream.playing.state === 'asking' ? 'Cancel' : 'Leave'}</button>
            {:else}
              <button class="primary" onclick={() => stream.join(conn, m.id)} title="Asks {m.name} to let you play">Ask to play</button>
            {/if}
          </div>
        {/if}
      {/each}
    {/if}
  {/each}
  {#if staff}
    <button class="banbtn muted" onclick={toggleBans}>{showBans ? 'Hide bans' : 'Bans...'}</button>
    {#if showBans}
      {#if !conn.bans}
        <p class="muted small">Loading...</p>
      {:else if !conn.bans.length}
        <p class="muted small">Nobody is banned.</p>
      {:else}
        {#each conn.bans as b (b.ip)}
          <div class="ban">
            <span class="name">{b.name}</span>
            <button onclick={() => confirm(`Lift the ban on ${b.name}? They can join again (as a new member).`) && conn.unban(b.ip)}>Lift</button>
          </div>
        {/each}
      {/if}
    {/if}
  {/if}
</aside>

{#if cardMember}
  <div class="shade" role="presentation" onclick={() => (card = null)}></div>
  <div class="card" style="top: {Math.max(8, card.y)}px">
    <div class="top">
      <Avatar {conn} member={cardMember} size={64} />
      <div class="who">
        <b style:color={conn.colorOf(cardMember) || null}>{cardMember.name}</b>
        <span class="muted small">{cap(cardMember.role)} · {statusText(cardMember)}</span>
        <span class="muted small">Joined {new Date(cardMember.joined * 1000).toLocaleDateString()}</span>
      </div>
    </div>
    {#if cardMember.roles?.length}
      <div class="roles">
        {#each conn.roles.filter((r) => cardMember.roles.includes(r.id)) as r (r.id)}<span class="role"><span class="rdot" style="background: {r.color || 'var(--muted)'}"></span>{r.name}</span>{/each}
      </div>
    {/if}
    <div class="acts">
      {#each actions(cardMember).filter((a) => a && a !== 'sep') as a (a.label)}
        <button class:danger={a.danger} onclick={() => ((card = null), a.onclick())}>{a.label}</button>
      {/each}
    </div>
  </div>
{/if}

<style>
  .members { font-size: calc(14px * var(--s, 1)); width: calc(220px * min(var(--s, 1), 1.4)); background: var(--surface); border-left: 1px solid var(--border); padding: 12px 10px; overflow-y: auto; }
  h4 { margin: 10px 4px 6px; font-size: calc(11px * var(--s, 1)); text-transform: uppercase; letter-spacing: 0.06em; color: var(--muted); font-weight: 600; }
  .m { display: flex; align-items: center; gap: 8px; padding: 4px 6px; border-radius: var(--radius); cursor: pointer; }
  .m:hover, .m.sel { background: var(--surface-2); }
  .m.off { opacity: 0.5; }
  .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .role { margin-left: auto; font-size: calc(11px * var(--s, 1)); color: var(--muted); }
  .live { display: flex; align-items: center; gap: 6px; padding: 0 6px 6px 42px; flex-wrap: wrap; }
  .badge { background: var(--highlight); color: white; font-size: 10px; font-weight: 700; padding: 1px 5px; border-radius: 4px; }
  .small { font-size: 11px; }
  .live button { padding: 3px 8px; font-size: 12px; }
  .banbtn { margin: 14px 4px 4px; background: none; border: none; padding: 2px 0; font-size: 12px; }
  .ban { display: flex; align-items: center; gap: 6px; padding: 3px 6px; font-size: 13px; }
  .ban button { margin-left: auto; padding: 2px 8px; font-size: 12px; }
  .shade { position: fixed; inset: 0; z-index: 15; }
  .card { position: fixed; right: 232px; z-index: 16; width: 270px; background: var(--surface); border: 1px solid var(--border); border-radius: 10px; padding: 14px; box-shadow: 0 8px 28px rgba(0, 0, 0, 0.45); display: grid; gap: 12px; }
  .top { display: flex; gap: 12px; align-items: center; }
  .who { display: grid; gap: 2px; min-width: 0; }
  .who b { font-size: 16px; overflow: hidden; text-overflow: ellipsis; }
  .acts { display: grid; gap: 6px; }
  .acts button { text-align: left; padding: 6px 10px; }
  .roles { display: flex; flex-wrap: wrap; gap: 4px; }
  .role { display: inline-flex; align-items: center; gap: 5px; font-size: 12px; background: var(--surface-2); border-radius: 10px; padding: 2px 8px; }
  .rdot { width: 8px; height: 8px; border-radius: 50%; }
</style>

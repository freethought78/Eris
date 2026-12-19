<script>
  // Who's on the server: online first (with their picture and status), and
  // whose game you're playing (with Stop playing). Click someone for their profile card (message,
  // mention, and for the owner and admins: roles, remove, ban); right-click
  // for the same as a menu. The owner and admins also see who's banned.
  import { stream } from './stream.svelte.js'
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

  let card = $state(null) // {id, y, right}: the profile card open, beside the list
  let list = $state() // the list, however wide it is now
  let cardMember = $derived(card ? conn.members.find((m) => m.id === card.id) : null)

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
  const statusText = (m) => (!m.online ? 'Offline' : m.status === 'away' ? 'Away' : m.status === 'busy' ? 'Busy' : m.status === 'dnd' ? 'Do not disturb' : 'Online')

  const actions = (m) => memberActions(conn, m, { onclose: () => (card = null) })

  function open(e, m) {
    const r = e.currentTarget.getBoundingClientRect()
    card = card?.id === m.id ? null : {
      id: m.id,
      y: Math.min(r.top, window.innerHeight - 330),
      right: Math.max(8, Math.min(window.innerWidth - list.getBoundingClientRect().left + 8, window.innerWidth - 278)), // (on a phone: over it)
    }
  }

</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && (card = null)} />

<aside class="members" style="--s: {scale}" onwheel={wheel} bind:this={list}>
  {#each [['Online', online], ['Offline', offline]] as [title, group]}
    {#if group.length}
      <h4>{title} — {group.length}</h4>
      {#each group as m (m.id)}
        <div class="m" class:off={!m.online} class:sel={card?.id === m.id} role="button" tabindex="0" title="Click for their card, right-click for more"
          onclick={(e) => open(e, m)}
          onkeydown={(e) => e.key === 'Enter' && open(e, m)}
          oncontextmenu={(e) => menu.open(e, actions(m))}>
          <Avatar {conn} member={m} size={Math.round(28 * scale)} />
          <span class="name" style={conn.nameStyle(m)}>{m.name}{m.id === you?.id ? ' (You)' : ''}{#if m.status_text}<span class="note" title={m.status_text}>{m.status_text}</span>{/if}</span>{#if conn.roleIcon(m)}<span class="ricon" title={conn.roleIconTitle(m)}>{conn.roleIcon(m)}</span>{/if}
          {#if m.role !== 'member'}<span class="role">{cap(m.role)}</span>{/if}
        </div>
        <!-- Controllers are offered by the host (Dev Notes #188): no asking here,
             only a way out while you play their game. -->
        {#if stream.playing?.lk && stream.playing.hostId === m.id && stream.playing.conn === conn}
          <div class="live">
            <span class="badge">PLAYING</span>
            <span class="muted small">with their controller</span>
            <button onclick={() => stream.leave()}>{stream.playing.state === 'asking' ? 'Cancel' : 'Stop playing'}</button>
          </div>
        {/if}
      {/each}
    {/if}
  {/each}
</aside>

{#if cardMember}
  <div class="shade" role="presentation" onclick={() => (card = null)}></div>
  <div class="card" class:banner={!!(cardMember.banner || cardMember.profile?.accent)} style="top: {Math.max(8, card.y)}px; right: {card.right}px" style:border-color={cardMember.profile?.accent || null}>
    {#if cardMember.banner}<img class="bannerimg" src={conn.bannerUrl(cardMember)} alt="" />{:else if cardMember.profile?.accent}<div class="bannerimg" style:background={cardMember.profile.accent}></div>{/if}
    <div class="top">
      <Avatar {conn} member={cardMember} size={64} />
      <div class="who">
        <b style={conn.nameStyle(cardMember)}>{cardMember.name}</b>
        <span class="muted small">{cap(cardMember.role)} · {statusText(cardMember)}</span>
        {#if cardMember.status_text}<span class="small">{cardMember.status_text}</span>{/if}
        <span class="muted small">Joined {new Date(cardMember.joined * 1000).toLocaleDateString()}</span>
      </div>
    </div>
    {#if cardMember.profile?.about}<div class="about">{cardMember.profile.about}</div>{/if}
    {#if cardMember.roles?.length}
      <div class="roles">
        {#each conn.roles.filter((r) => cardMember.roles.includes(r.id)) as r (r.id)}<span class="role"><span class="rdot" style="background: {r.color || 'var(--muted)'}"></span>{r.icon ? r.icon + ' ' : ''}{r.name}</span>{/each}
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
  .members { font-size: calc(14px * var(--s, 1)); width: var(--members-w, calc(220px * min(var(--s, 1), 1.4))); min-width: 150px; flex: 0 1 auto; box-sizing: border-box; background: var(--surface); border-left: 1px solid var(--border); padding: 12px 10px; overflow-y: auto; }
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
  .shade { position: fixed; inset: 0; z-index: 15; }
  .card { position: fixed; z-index: 16; width: 270px; background: var(--surface); border: 1px solid var(--border); border-radius: 10px; padding: 14px; box-shadow: 0 8px 28px rgba(0, 0, 0, 0.45); display: grid; gap: 12px; }
  .top { display: flex; gap: 12px; align-items: center; }
  .card.banner { padding-top: 0; overflow: hidden; }
  .bannerimg { display: block; margin: 0 -14px; width: calc(100% + 28px); aspect-ratio: 17 / 6; object-fit: cover; }
  .about { white-space: pre-wrap; word-wrap: break-word; font-size: 13px; max-height: 9em; overflow-y: auto; user-select: text; }
  .ricon { margin-left: 4px; flex: none; }
  .who { display: grid; gap: 2px; min-width: 0; }
  .who b { font-size: 16px; overflow: hidden; text-overflow: ellipsis; justify-self: start; max-width: 100%; }
  .acts { display: grid; gap: 6px; }
  .acts button { text-align: left; padding: 6px 10px; }
  .roles { display: flex; flex-wrap: wrap; gap: 4px; }
  .role { display: inline-flex; align-items: center; gap: 5px; font-size: 12px; background: var(--surface-2); border-radius: 10px; padding: 2px 8px; }
  .rdot { width: 8px; height: 8px; border-radius: 50%; }
  .name .note { display: block; font-size: 11px; color: var(--muted); font-weight: 400; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>

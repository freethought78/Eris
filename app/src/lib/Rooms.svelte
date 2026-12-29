<script>
  // The rooms list: every room of the server, a lock on private ones, a dot
  // on rooms with unread messages (a count for messages for you), your
  // direct messages under them, and under each room who's in its voice
  // (their picture ringed green while they speak, when you're in that voice too).
  // Click a room to look at it (the phone button at the bottom joins its
  // voice, Dev Notes #309); double-clicking a room joins straight away. The
  // owner and admins add and change rooms. The voice bar stays at the bottom,
  // however long the list.
  import { voice } from './voice.svelte.js'
  import VoiceBar from './VoiceBar.svelte'
  import { sizes, sizer } from './sizes.svelte.js'
  import { menu } from './menu.svelte.js'
  import { removeRoom } from './removeroom.svelte.js'
  import { memberActions } from './memberMenu.js'
  import Avatar from './Avatar.svelte'
  import { notes } from './notes.svelte.js'
  import Settings from '@lucide/svelte/icons/settings'
  import MicOff from '@lucide/svelte/icons/mic-off'
  import Video from '@lucide/svelte/icons/video'
  import MonitorUp from '@lucide/svelte/icons/monitor-up'

  let { conn, selected, onselect, onedit, oncreate, onsettings, onserver = () => [], canHost = false } = $props()
  // onserver(e): what a right-click offers about the server itself (App.svelte).

  let staff = $derived(conn.can('rooms'))
  let volumeFor = $state(null) // member id whose volume slider is open

  // Closing a conversation: off the list until a new message (the server
  // keeps it); if it was shown, the first room instead.
  function closeDM(r) {
    conn.closeDM(r.id)
    if (selected === r.id) {
      const next = conn.roomList[0]
      if (next) onselect(next.id)
    }
  }

  // The slider closes when anything else is clicked (Dev Notes #90).
  function outside(e) {
    if (volumeFor !== null && !e.target.closest?.('.volume, .who')) volumeFor = null
  }

  // Clicking someone's share icon offers to tune in (Dev Notes #80), and
  // shows it: the call's room opens with that share in front, even while
  // another is being watched (Dev Notes #276).
  function tuneIn(m) {
    if (!voice.isWatching(m.id)) {
      if (!confirm(`Watch ${m.name}'s screen?`)) return
      voice.watch(String(m.id))
    }
    voice.showShare = String(m.id)
    const rid = conn.voice[m.id]
    if (rid) onselect(rid)
  }

  function inVoice(roomId) {
    return Object.entries(conn.voice)
      .filter(([, rid]) => rid === roomId)
      .map(([mid]) => ({ id: Number(mid), name: conn.member(Number(mid))?.name || '?' }))
      .sort((a, b) => a.name.localeCompare(b.name))
  }

  // What the call itself says about someone (speaking, muted), when we're in it.
  function live(roomId, memberId) {
    if (!voice.isIn(conn, roomId)) return null
    return voice.people.find((p) => p.id === String(memberId)) || null
  }

  // Open rooms, then private ones (under their own heading), then direct messages.
  let ordered = $derived([...conn.roomList.filter((r) => !r.private), ...conn.roomList.filter((r) => r.private), ...conn.dms])

  // Dragging someone in a call onto another room moves them to its call
  // (with Move members in both rooms: Dev Notes #102).
  const canMove = (roomId) => conn.canIn('move', conn.room(roomId))
  let dragging = $state(null) // member id being dragged
  let dropOn = $state(null) // room id under it
  const DRAG = 'application/x-eris-member'
  function dragStart(e, m) {
    dragging = m.id
    e.dataTransfer.setData(DRAG, String(m.id))
    e.dataTransfer.effectAllowed = 'move'
  }
  function dragOver(e, r) {
    if (dragging === null || r.private === 'dm' || !r.access || conn.voice[dragging] === r.id || !canMove(r.id)) return
    e.preventDefault()
    e.dataTransfer.dropEffect = 'move'
    dropOn = r.id
  }
  function drop(e, r) {
    e.preventDefault()
    const id = Number(e.dataTransfer.getData(DRAG)) || dragging
    dragging = dropOn = null
    if (id && conn.voice[id] !== r.id) conn.moveMember(id, r.id)
  }

  function join(r) {
    onselect(r.id)
    if (r.access && conn.voiceOn) voice.join(conn, r.id)
  }

  // Who may put a table in a room or take it away (as the server checks).
  const tableRights = (r) => conn.hasModule('table') && r.private !== 'dm' && r.access && (staff || r.owner === conn.you?.id || conn.canIn('tables', r))
  function setTable(r, on) {
    if (!on && !confirm(`Take the table out of #${r.name}? Everything on it goes too.`)) return
    conn.send({ type: on ? 'table-add' : 'table-remove', room_id: r.id })
  }

  const filesRights = (r) => conn.hasModule('files') && r.private !== 'dm' && !r.temporary && r.access && (staff || r.owner === conn.you?.id || conn.canIn('managefiles', r))

  // Right-click a room: when it tells you about new messages (Mute), its
  // table (Dev Notes #165), and a direct message's own actions.
  function roomMenu(e, r) {
    const lv = conn.level(r.id)
    const opt = (v, label) => ({ label: (lv === v ? '✓ ' : '\u2003') + label, onclick: () => conn.setLevel(r.id, v) })
    const items = [
      { label: 'Tell me about', disabled: true },
      opt('all', 'Every message'),
      opt('mentions', r.private === 'dm' ? 'Every message (as usual)' : 'Only @mentions (as usual)'),
      opt('none', 'Nothing (mute)'),
    ]
    if (r.private === 'dm') items.push('sep', { label: 'Close conversation', onclick: () => closeDM(r) }, ...(conn.member(r.with) ? memberActions(conn, conn.member(r.with)) : []))
    if (tableRights(r)) items.push('sep', { label: r.table ? 'Remove the table' : 'Add a table (cards, dice, board games)', onclick: () => setTable(r, !r.table) })
    if (filesRights(r)) items.push(tableRights(r) ? null : 'sep', { label: r.files ? 'Remove Files (once empty)' : 'Add Files (folders that stay)', onclick: () => conn.send({ type: 'room-files', room_id: r.id, on: !r.files }) })
    if (r.private !== 'dm' && !r.access && conn.can('admin')) items.push('sep', { label: 'Delete the room...', danger: true, onclick: () => removeRoom(conn, r) })
    if (r.private !== 'dm' && r.access && (staff || r.owner === conn.you?.id)) items.push('sep', { label: 'Room settings...', onclick: () => onedit(r) })
    const about = r.private === 'dm' ? [] : onserver(e)
    if (about.length) items.push('sep', ...about)
    menu.open(e, items)
  }
</script>

<svelte:window onpointerdown={outside} />

{#snippet eris()}
  <!-- The app's own conversation (Dev Notes #188): things to answer or come back to. -->
  <div class="room" class:sel={notes.open} class:unread={notes.unreadFor(conn.entry.address) > 0} role="listitem">
    <button class="name" onclick={() => notes.show(true, conn.entry.address)} title="Eris: things from this app to answer or come back to">
      <span class="mark">@</span><span class="text">Eris</span>
      {#if notes.unreadFor(conn.entry.address) && !notes.open}<span class="badge">{notes.unreadFor(conn.entry.address)}</span>{/if}
    </button>
  </div>
{/snippet}

<!-- Shift+wheel sizes it: names, pictures and the voice buttons. -->
<div class="rooms" style:--z={sizes.rooms} onwheel={sizer('rooms')}>
  <!-- Right-click where there's nothing: the server's own menu. -->
  <div class="list" role="presentation" oncontextmenu={(e) => menu.open(e, onserver(e))}>
  <div class="head">
    <span>Rooms</span>
    {#if staff || conn.can('createrooms')}<button class="add" title={staff ? 'Add a room' : 'Add a room of your own (it goes when everyone has left)'} onclick={oncreate}>+</button>{/if}
  </div>
  {#each ordered as r, i (r.id)}
    {#if r.private === 'dm' && ordered[i - 1]?.private !== 'dm'}
      <div class="head"><span>Direct messages</span></div>
      {@render eris()}
    {:else if r.private && r.private !== 'dm' && (i === 0 || !ordered[i - 1]?.private)}
      <div class="head sep"><span>Private</span></div>
    {/if}
    <div class="room" class:sel={r.id === selected && !notes.open} class:unread={conn.unread(r) && r.id !== selected} class:drop={dropOn === r.id} role="listitem"
      ondragover={(e) => dragOver(e, r)} ondragleave={() => dropOn === r.id && (dropOn = null)} ondrop={(e) => drop(e, r)}
      oncontextmenu={(e) => roomMenu(e, r)}>
      <button
        class="name"
        onclick={() => onselect(r.id)}
        ondblclick={() => join(r)}
        title={(r.private === 'dm' ? 'Direct messages: only the two of you. ' : r.private === 'password' ? 'Private: password. ' : r.private === 'list' ? 'Private: members list. ' : '') + (conn.voiceOn ? (r.private === 'dm' ? 'Double-click to call.' : 'Double-click to join its voice.') : '')}
      >
        <span class="mark">{r.private === 'dm' ? '@' : r.private ? (r.access ? '🔓' : '🔒') : '#'}</span>{#if r.mic_queue}<span class="mark" title="Its call takes turns">✋</span>{/if}
        <span class="text">{conn.roomName(r)}</span>{#if conn.level(r.id) === 'none'}<span class="mark muted" title="Muted: no notifications">🔕</span>{/if}
        {#if conn.mentions[r.id] && r.id !== selected}<span class="badge" title="Messages for you">{conn.mentions[r.id]}</span>
        {:else if conn.unread(r) && r.id !== selected}<span class="dot"></span>{/if}
      </button>
      {#if r.private !== 'dm' && r.access && (staff || r.owner === conn.you?.id)}<button class="hover gear" title="Room settings" onclick={() => onedit(r)}><Settings size={14} /></button>{/if}
    </div>
    {#each inVoice(r.id) as m (m.id)}
      {@const l = live(r.id, m.id)}
      <div class="talker" class:speaking={l?.speaking} role="listitem" draggable={canMove(r.id)} title={canMove(r.id) ? 'Drag onto another room to move them to its call' : undefined}
        ondragstart={(e) => dragStart(e, m)} ondragend={() => (dragging = dropOn = null)} oncontextmenu={(e) => conn.member(m.id) && menu.open(e, memberActions(conn, conn.member(m.id)))}>
        <span class="ring"><Avatar {conn} member={conn.member(m.id) || m} size={20} dot={false} /></span>
        {#if l && !l.local}
          <button class="who" title="Their volume" onclick={() => (volumeFor = volumeFor === m.id ? null : m.id)}>{m.name}</button>
        {:else}
          <span class="who">{m.name}{m.id === conn.you?.id ? ' (You)' : ''}</span>
        {/if}
        {#if r.mic_queue && conn.queue(r.id).includes(m.id)}
          {@const n = conn.queue(r.id).indexOf(m.id)}
          {#if conn.runsRoom(r)}<button class="icon hand" title={n === 0 ? 'Speaking now: click to pass the turn on' : `${n + 1} in line: click to take them out of the line`} onclick={() => (n === 0 ? conn.queueNext(r.id) : conn.queueRemove(r.id, m.id))}>✋{n === 0 ? '' : n + 1}</button>
          {:else}<span class="icon hand" title={n === 0 ? 'Speaking now' : `${n + 1} in line`}>✋{n === 0 ? '' : n + 1}</span>{/if}
        {/if}
        {#if l?.muted}<span class="icon" title={l.quiet ? "Can't speak in this room, only listen" : 'Muted'}><MicOff size={13} /></span>{/if}
        {#if l?.voiceNote}<span class="icon warn" title={l.voiceNote}>⚠</span>{/if}
        {#if conn.cameras[m.id] === r.id}<span class="icon" title="Camera on"><Video size={13} /></span>{/if}
        {#if l && voice.shares.some((s) => s.id === String(m.id))}
          {#if l.local}<span class="icon" title="You're sharing your screen"><MonitorUp size={13} /></span>
          {:else}<button class="icon tune" title="Sharing their screen: click to watch" onclick={() => tuneIn(m)}><MonitorUp size={13} /></button>{/if}
        {/if}
      </div>
      {#if volumeFor === m.id && l}
        <label class="volume">
          <input type="range" min="0" max="3" step="0.05" value={voice.volume(m.id)} oninput={(e) => voice.setVolume(m.id, Number(e.target.value))} title="Up to 300%; a limiter keeps loud moments from crackling" />
          <span>{Math.round(voice.volume(m.id) * 100)}%</span>
        </label>
      {/if}
    {/each}
    {#if r.private === 'list' && r.allowed?.length}
      {#each r.allowed.filter((id) => conn.voice[id] !== r.id).map((id) => conn.member(id)).filter(Boolean) as m (m.id)}
        <div class="talker away" role="listitem" title="Allowed in; not in the call now" oncontextmenu={(e) => menu.open(e, memberActions(conn, m))}>
          <span class="ring"><Avatar {conn} member={m} size={20} dot={false} /></span><span class="who">{m.name}{m.id === conn.you?.id ? ' (You)' : ''}</span>
        </div>
      {/each}
    {/if}
  {/each}
  {#if !ordered.some((r) => r.private === 'dm')}
    <div class="head sep"><span>Direct messages</span></div>
    {@render eris()}
  {/if}
  </div>
  <VoiceBar {onsettings} {conn} {canHost} room={conn.room(selected)} />
</div>

<style>
  /* Its dragged width (Grip.svelte), giving way before the chat gets narrow. */
  .rooms { width: var(--rooms-w, calc(230px * min(var(--z, 1), 1.4))); min-width: 180px; flex: 0 1 auto; background: var(--surface); border-right: 1px solid var(--border); display: flex; flex-direction: column; }
  .list { zoom: var(--z, 1); flex: 1; min-height: 0; overflow: hidden auto; display: flex; flex-direction: column; padding: 10px 8px; gap: 2px; }
  .list > * { flex: none; }
  .head { display: flex; align-items: center; justify-content: space-between; color: var(--muted); font-size: 12px; text-transform: uppercase; letter-spacing: 0.06em; padding: 4px 6px 8px; }
  .head > span { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
  .add { flex: none; background: none; border: none; padding: 0 4px; font-size: 18px; line-height: 1; color: var(--muted); }
  .room { display: flex; align-items: center; border-radius: var(--radius); }
  .room:hover { background: var(--surface-2); }
  .room.sel { background: var(--accent); }
  .name { flex: 1; display: flex; align-items: center; gap: 6px; background: none; border: none; text-align: left; padding: 6px 8px; color: var(--muted); min-width: 0; }
  .room.sel .name, .room.unread .name { color: var(--text); }
  .room.unread .text { font-weight: 600; }
  .mark { width: 16px; text-align: center; font-size: 12px; opacity: 0.8; }
  .text { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .badge { margin-left: auto; flex: none; min-width: 18px; height: 18px; padding: 0 5px; border-radius: 9px; background: var(--highlight); color: #fff; font-size: 11px; font-weight: 700; display: grid; place-items: center; }
  .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--text); margin-left: auto; flex: none; }
  .hover { background: none; border: none; padding: 4px 6px; color: var(--muted); visibility: hidden; display: grid; place-items: center; }
  .room:hover .hover, .room.sel .gear { visibility: visible; }
  .room.drop { outline: 2px dashed var(--accent); outline-offset: -2px; border-radius: 6px; }
  .talker[draggable='true'] { cursor: grab; }
  .hand { font-size: 11px; color: var(--warn); background: none; border: none; padding: 0; }
  .talker { display: flex; align-items: center; gap: 6px; padding: 2px 8px 2px min(30px, 12%); font-size: 13px; color: var(--muted); }
  /* Speaking: a green ring round their picture, as Discord does (Dev Notes #189). */
  .ring { display: inline-flex; border-radius: 50%; flex: none; transition: box-shadow 0.08s; }
  .talker.away { opacity: 0.45; }
  .head.sep { margin-top: 8px; }
  .talker.speaking .ring { box-shadow: 0 0 0 2px var(--surface), 0 0 0 4px var(--good); }
  .talker.speaking .who { color: var(--text); }
  .who { min-width: 0; background: none; border: none; padding: 0; color: inherit; font: inherit; text-align: left; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  button.who:hover { text-decoration: underline; }
  .icon { display: grid; place-items: center; color: var(--muted); }
  .volume { display: flex; align-items: center; gap: 6px; padding: 2px 8px 6px min(44px, 16%); font-size: 11px; color: var(--muted); }
  .volume input { flex: 1; min-width: 0; max-width: 220px; padding: 0; }
  .tune { background: none; border: none; padding: 0; cursor: pointer; color: var(--good); }
  .tune:hover { color: var(--text); }
</style>

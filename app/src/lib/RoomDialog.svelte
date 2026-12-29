<script>
  // Adding or changing a room (its owner, the server's owner and admins):
  // its name, whether it's open, private with a password, or private for
  // picked members, and whether it disappears when everyone has left
  // (always, for rooms members make).
  import { removeRoom } from './removeroom.svelte.js'
  let { conn, room = null, onclose } = $props()

  let name = $state(room?.name || '')
  let topic = $state(room?.topic || '')
  let privacy = $state(room?.private || '')
  let password = $state('')
  let allowed = $state(new Set(room?.allowed || []))
  let error = $state('')

  // Anyone besides yourself can be picked.
  let others = $derived(conn.members.filter((m) => m.id !== conn.you?.id))
  let staff = $derived(conn.can('rooms'))
  let keeps = $derived(conn.keepsRoom(room)) // who's in it, and its password, are ours to say
  let temporary = $state(room ? !!room.temporary : false)
  let micQueue = $state(!!room?.mic_queue)
  let pcSound = $state(!!room?.pc_sound) // Dev Notes #220
  // Its table (Dev Notes #165): one switch; on puts a table in, off takes it
  // away with what's on it. For whoever may change the room or manage tables.
  let table = $state(!!room?.table)
  // Its files (server/shelf.go), kept for good: not in a room that disappears.
  let files = $state(!!room?.files)
  let filesRights = $derived(conn.hasModule('files') && staffOrOwn('managefiles'))
  const staffOrOwn = (perm) => !room || staff || room.owner === conn.you?.id || conn.canIn(perm, room)
  let tableRights = $derived(conn.hasModule('table') && (!room || staff || room.owner === conn.you?.id || conn.canIn('tables', room)))

  // Its own permissions (Discord's channel permissions): for everyone and
  // for each role, each one allowed, denied or as the server has it.
  let perms = $state(Object.fromEntries((room?.perms || []).map((p) => [p.role, { allow: p.allow, deny: p.deny }])))
  let showPerms = $state(false)
  let roleSel = $state(conn.roles.find((r) => r.everyone)?.id ?? conn.roles[0]?.id)
  let groups = $derived(Object.entries(Object.groupBy(conn.shownPerms(conn.roomPermList), (p) => p.group)))
  const admin = () => conn.you?.role === 'owner' || conn.you?.role === 'admin' || conn.can('admin')
  function stateOf(bit) {
    const p = perms[roleSel]
    return p?.allow & bit ? 'allow' : p?.deny & bit ? 'deny' : ''
  }
  function setState(bit, to) {
    const p = { ...(perms[roleSel] || { allow: 0, deny: 0 }) }
    p.allow &= ~bit
    p.deny &= ~bit
    if (to === 'allow') p.allow |= bit
    if (to === 'deny') p.deny |= bit
    perms = { ...perms, [roleSel]: p }
  }
  // You can't allow what you can't do yourself; what's allowed there already
  // may stay (the server checks too).
  const allowed0 = (role, bit) => (room?.perms || []).some((p) => p.role === role && p.allow & bit)
  const mayAllow = (bit) => admin() || bit === conn.roomPermList[0]?.bit || (conn.myPerms & bit) === bit || allowed0(roleSel, bit)
  const changed = (id) => perms[id] && (perms[id].allow || perms[id].deny)

  function save(e) {
    e.preventDefault()
    error = ''
    if (!name.trim()) return (error = 'Give the room a name.')
    if (privacy === 'password' && !password && room?.private !== 'password') return (error = 'Set a password for the room.')
    const settings = { name: name.trim(), private: privacy, password: privacy === 'password' ? password : '', allowed: [...allowed], temporary: staff ? temporary : room ? !!room.temporary : true, mic_queue: micQueue, pc_sound: pcSound, topic: topic.trim() }
    if (conn.roomPermList.length) settings.perms = Object.entries(perms).map(([role, p]) => ({ role: Number(role), allow: p.allow, deny: p.deny })).filter((p) => p.allow || p.deny)
    if (room && room.table && !table && !confirm(`Take the table out of #${room.name}? Everything on it goes too.`)) return
    if (room) {
      conn.updateRoom(room.id, settings)
      if (tableRights && table !== !!room.table) conn.send({ type: table ? 'table-add' : 'table-remove', room_id: room.id })
      if (filesRights && !settings.temporary && files !== !!room.files) conn.send({ type: 'room-files', room_id: room.id, on: files })
    } else conn.createRoom(settings, { table, files: files && !settings.temporary })
    onclose()
  }

  const remove = async () => (await removeRoom(conn, room)) && onclose()

  function toggle(id) {
    const s = new Set(allowed)
    s.has(id) ? s.delete(id) : s.add(id)
    allowed = s
  }
</script>

<div class="backdrop">
  <form class="dialog" onsubmit={save}>
    <h3>{room ? `Room settings: #${room.name}` : 'Add a room'}</h3>
    <label>Name <input bind:value={name} maxlength="32" autofocus /></label>
    <label>Topic <input bind:value={topic} maxlength="300" placeholder="What this room is for (shown under its name)" /></label>
    <fieldset disabled={!keeps}>
      <label class="opt"><input type="radio" bind:group={privacy} value="" /> Open to everyone on the server</label>
      <label class="opt"><input type="radio" bind:group={privacy} value="password" /> Private, with a password</label>
      <label class="opt"><input type="radio" bind:group={privacy} value="list" /> Private, for members I pick</label>
    </fieldset>
    {#if !keeps}<p class="muted small">Only {conn.member(room.owner)?.name || (room.owner ? 'whoever runs it' : "the server's owner")} says whether this room is private, and for whom.</p>
    {:else if privacy === 'password'}
      <label>
        {room?.private === 'password' ? 'New password (empty keeps the current one)' : 'Password'}
        <input type="password" bind:value={password} />
      </label>
      <p class="muted small">Whoever gives the password once is in from then on. A new password locks everyone out until they give it.</p>
    {:else if privacy === 'list'}
      <div class="list">
        {#each others as m (m.id)}
          <label class="opt"><input type="checkbox" checked={allowed.has(m.id)} onchange={() => toggle(m.id)} /> {m.name}</label>
        {:else}
          <p class="muted small">No other members yet.</p>
        {/each}
      </div>
    {/if}
    {#if privacy}<p class="muted small">Only the people in it can read a private room: not the server's administrators, nor whoever runs the machine it's on.</p>{/if}
    {#if staff}
      <label class="opt"><input type="checkbox" bind:checked={temporary} /> It disappears when everyone has left (for a game night or a call)</label>
    {:else if !room || room.temporary}
      <p class="muted small">Rooms you make disappear when everyone has left. You can change who's allowed in, from its ⚙.</p>
    {/if}
    {#if room?.private !== 'dm'}
      <label class="opt" title="Raise your hand to speak; only the first in line (and whoever runs the room) can speak, and passes on with Done"><input type="checkbox" bind:checked={micQueue} /> Its call takes turns: people raise their hand to speak</label>
      <label class="opt" title="Members can send what their PC plays (music, a video) into the call beside their voice, from the 🎵 button in the call. With taking turns, only whoever has the floor."><input type="checkbox" bind:checked={pcSound} /> Members can play their PC's sound into its call</label>
    {/if}
    {#if room?.private !== 'dm' && tableRights}
      <label class="opt" title="Cards, dice, tokens and board games to play with together, in a tab of its own"><input type="checkbox" bind:checked={table} /> It has a table (cards, dice, board games), in a tab beside Chat</label>
    {/if}
    {#if room?.private !== 'dm' && filesRights && staff}
      <label class="opt" title={temporary ? 'Files stay for good, so not in a room that disappears' : 'Folders of files that stay until someone deletes them'}><input type="checkbox" bind:checked={files} disabled={temporary} /> It keeps files in folders, in a tab beside Chat{temporary ? ' (not in a room that disappears)' : ''}</label>
    {/if}
    {#if conn.roomPermList.length && conn.roles.length}
      <button type="button" class="link" onclick={() => (showPerms = !showPerms)}>{showPerms ? '▾' : '▸'} Permissions in this room{Object.keys(perms).some(changed) ? ' (changed)' : ''}</button>
      {#if showPerms}
        <div class="perms">
          <p class="muted small">On top of what roles may do on the whole server: ✓ allows, ✕ denies, / leaves it as the server has it. Administrators can always do everything.</p>
          <div class="roles">
            {#each conn.roles as r (r.id)}
              <button type="button" class:sel={roleSel === r.id} style:color={r.color || null} onclick={() => (roleSel = r.id)}>{r.everyone ? '@everyone' : r.name}{changed(r.id) ? ' •' : ''}</button>
            {/each}
          </div>
          {#each groups as [group, list] (group)}
            <h4>{group}</h4>
            {#each list as p (p.key)}
              {@const st = stateOf(p.bit)}
              <div class="perm" title={p.help}>
                <span>{p.name}</span>
                <span class="tri">
                  <button type="button" class="deny" class:on={st === 'deny'} title="Deny" onclick={() => setState(p.bit, 'deny')}>✕</button>
                  <button type="button" class:on={st === ''} title="As the server has it" onclick={() => setState(p.bit, '')}>/</button>
                  <button type="button" class="allow" class:on={st === 'allow'} disabled={!mayAllow(p.bit)} title={mayAllow(p.bit) ? 'Allow' : "You can't allow what you can't do yourself"} onclick={() => setState(p.bit, 'allow')}>✓</button>
                </span>
              </div>
            {/each}
          {/each}
        </div>
      {/if}
    {/if}
    {#if error}<p class="error">{error}</p>{/if}
    <div class="row">
      {#if room}<button type="button" class="danger" onclick={remove}>Delete room</button>{/if}
      <span class="grow"></span>
      <button type="button" onclick={onclose}>Cancel</button>
      <button class="primary">{room ? 'Save' : 'Add room'}</button>
    </div>
  </form>
</div>

<style>
  .backdrop { position: fixed; inset: 0; background: rgba(0, 0, 0, 0.55); display: grid; place-items: center; z-index: 5; }
  .dialog { background: var(--surface); border: 1px solid var(--border); border-radius: 10px; padding: 20px; width: 440px; max-height: 90vh; overflow-y: auto; display: grid; gap: 12px; }
  .link { background: none; border: none; padding: 0; text-align: left; color: var(--text); font-size: 14px; justify-self: start; }
  .perms { display: grid; gap: 4px; }
  .roles { display: flex; flex-wrap: wrap; gap: 4px; margin: 4px 0; }
  .roles button { font-size: 12px; padding: 3px 8px; background: var(--surface-2); }
  .roles button.sel { outline: 2px solid var(--accent); }
  h4 { margin: 6px 0 0; font-size: 11px; text-transform: uppercase; letter-spacing: 0.06em; color: var(--muted); }
  .perm { display: flex; align-items: center; justify-content: space-between; font-size: 13px; padding: 2px 0; }
  .tri { display: flex; gap: 2px; }
  .tri button { width: 28px; height: 24px; padding: 0; background: var(--surface-2); color: var(--muted); }
  .tri button.on { background: var(--border); color: var(--text); }
  .tri button.deny.on { background: var(--highlight); color: #fff; }
  .tri button.allow.on { background: var(--good); color: #102; }
  .tri button:disabled { opacity: 0.35; }
  h3 { margin: 0 0 4px; }
  label { display: grid; gap: 4px; font-size: 13px; }
  fieldset { border: none; padding: 0; margin: 0; display: grid; gap: 6px; }
  .opt { display: flex; align-items: center; gap: 8px; font-size: 14px; }
  .opt input { width: auto; }
  .list { display: grid; gap: 6px; max-height: 200px; overflow-y: auto; }
  .small { font-size: 12px; margin: 0; }
  .row { display: flex; gap: 8px; align-items: center; }
  .grow { flex: 1; }
  p { margin: 0; }
</style>

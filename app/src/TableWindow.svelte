<script>
  // A room's table in a window of its own (popped out of the room: Chat.svelte),
  // for the most room to play. It's this same app showing only the table, with
  // its own connection to the server as the same member; closing it puts the
  // table back in the room.
  import { onMount } from 'svelte'
  import { Conn } from './lib/conn.svelte.js'
  import { platform } from './lib/platform.js'
  import { setQuiet } from './lib/sounds.js'
  import Table from './lib/Table.svelte'
  import ContextMenu from './lib/ContextMenu.svelte'
  import AskBox from './lib/AskBox.svelte'

  const q = new URLSearchParams(location.hash.slice('#table?'.length))
  const address = q.get('a') || ''
  const roomId = Number(q.get('r'))
  let conn = $state(null)
  let error = $state('')
  let room = $derived(conn?.rooms.find((r) => r.id === roomId) || null)

  let told = false
  $effect(() => {
    if (room?.table && !told) {
      told = true
      console.info(`table window: showing #${room.name}'s table`)
    }
  })
  $effect(() => {
    document.title = `${room ? '#' + room.name + ' table' : 'Table'} - ${conn?.serverName || 'Eris'}`
  })

  // Telling the room's window we're open (each second), and when we close;
  // it can ask us to show ourselves, or to close (Chat.svelte).
  const key = address + '#' + roomId
  const channel = new BroadcastChannel('eris-tables')
  channel.onmessage = (e) => {
    if (e.data?.to !== key) return
    if (e.data.do === 'close') window.close()
    if (e.data.do === 'focus') window.focus()
  }
  const alive = () => channel.postMessage({ from: key, open: true })
  alive()
  const beat = setInterval(alive, 1000)
  window.addEventListener('beforeunload', () => {
    clearInterval(beat)
    channel.postMessage({ from: key, open: false })
  })

  onMount(async () => {
    const info = await platform.info()
    setQuiet(!!info.test)
    Conn.appVersion = info.version
    const entry = (await platform.loadServers()).find((s) => s.address === address)
    if (!entry) {
      error = "This server isn't in your list any more."
      return console.warn(`table window: ${error}`)
    }
    conn = new Conn(entry)
    return () => conn?.close?.()
  })
</script>

<ContextMenu />
<AskBox />
<div class="tw">
  {#if error}<p class="msg">{error}</p>
  {:else if room?.table && room.access}
    {#key room.id}<Table {conn} {room} />{/key}
  {:else if conn?.status === 'online' && conn.rooms.length}
    <p class="msg">This room has no table now.</p>
  {:else}
    <p class="msg">Connecting...</p>
  {/if}
</div>

<style>
  .tw { position: fixed; inset: 0; display: flex; flex-direction: column; background: #1e5a3c; }
  .msg { margin: auto; color: var(--muted); }
</style>

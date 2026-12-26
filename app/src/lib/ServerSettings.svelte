<script module>
  // sectionsOf: what somebody has to see or do in this server's settings
  // (none: there's nothing to open). host: it's the server on this PC.
  export function sectionsOf(conn, host = false) {
    const on = conn && conn.status === 'online'
    return [
      ...(on && conn.you?.role === 'owner' ? [['server', 'The server']] : []),
      ...(host ? [['host', 'On this PC']] : []),
      ...(on && conn.locked && (conn.can('admin') || conn.inviteRule.any) ? [['invite', 'Joining and invites']] : []),
      ...(on && conn.can('roles') && conn.roles.length ? [['roles', 'Roles']] : []),
      ...(on && conn.can('ban') ? [['bans', 'Bans']] : []),
      ...(on && conn.hasModule('table') ? [['chips', 'Chips']] : []),
    ]
  }
</script>

<script>
  // One server's settings (DESIGN.md 16.65), in a window of its own: only
  // what's about that server, and only what you may see or do there. For a
  // server hosted on this PC also what's done on the PC itself, also while it
  // isn't running or isn't in your list yet (conn: null).
  import SettingsFrame from './SettingsFrame.svelte'
  import ServerPanel from './ServerPanel.svelte'
  import RolesPanel from './RolesPanel.svelte'
  import BansPanel from './BansPanel.svelte'
  import WalletPanel from './WalletPanel.svelte'
  import InvitePanel from './InvitePanel.svelte'

  // host: it's this PC's server; local/remote: ServerPanel's apis.
  let { conn = null, host = false, info, section = '', localApi, remoteApi, onjoin, listed, linkOf, onclose, own = false, win = window } = $props()

  let sections = $derived(sectionsOf(conn, host))
  let picked = $state(section)
  $effect(() => {
    if (section) picked = section
  })
  // (What's chosen can go: a role taken away, the connection lost.)
  let current = $derived(sections.some(([id]) => id === picked) ? picked : sections[0]?.[0] || '')
  let name = $derived(conn?.serverName || conn?.entry.address || 'Your server')
</script>

<SettingsFrame title={name} {sections} bind:current={() => current, (v) => (picked = v)} {onclose} {own} {win}>
  {#if current === 'server'}
    <ServerPanel api={remoteApi(conn)} title={name} appVersion={info.version} {linkOf} />
  {:else if current === 'host'}
    <ServerPanel api={localApi} local title="On this PC" appVersion={info.version} {onjoin} {listed} {linkOf} />
  {:else if current === 'invite'}
    <InvitePanel {conn} />
  {:else if current === 'roles'}
    <RolesPanel {conn} />
  {:else if current === 'bans'}
    <BansPanel {conn} />
  {:else if current === 'chips'}
    <WalletPanel {conn} />
  {:else}
    <div class="pane"><p>{conn && conn.status !== 'online' ? "You're not connected to this server right now." : 'Nothing here is yours to change.'}</p></div>
  {/if}
</SettingsFrame>

<style>
  .pane { flex: 1; }
  p { margin: 0; }
</style>

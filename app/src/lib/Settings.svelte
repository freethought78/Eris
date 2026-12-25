<script>
  import { bridge, isWeb } from './bridge.js'
  // Settings, like Discord's: sections down the side. In a window of its own
  // (own: SettingsWindow.svelte), or over Eris where that isn't possible.
  // Voice & video (your devices), Your server (hosting a server on this PC:
  // start it the first time, stop, restart, updates, its log), This server
  // (owner controls for the server you're looking at, from any PC), Your
  // stream (its picture, by hand or automatic) and About (this app's version, updates and diagnostics). Esc closes it.
  import { onMount, onDestroy } from 'svelte'
  import DeviceSettings from './DeviceSettings.svelte'
  import { voice } from './voice.svelte.js'
  import ServerPanel from './ServerPanel.svelte'
  import AccountPanel from './AccountPanel.svelte'
  import RolesPanel from './RolesPanel.svelte'
  import BansPanel from './BansPanel.svelte'
  import WalletPanel from './WalletPanel.svelte'
  import InvitePanel from './InvitePanel.svelte'
  import AppearancePanel from './AppearancePanel.svelte'
  import { diag } from './diag.svelte.js'
  import { update } from './update.svelte.js'
  import StreamQuality from './StreamQuality.svelte'
  import VpnPanel from './VpnPanel.svelte'
  import { introducer, setIntroducer } from './conn.svelte.js'
  import { relay } from './relay.svelte.js'
  import { here } from './windows.js'

  // conn: the server shown (or null); local/remote: ServerPanel apis.
  let { conn, info, section = 'voice', localApi, remoteApi, onjoin, listed, onclose, linkOf, own = false } = $props()

  let current = $state(section)
  $effect(() => {
    if (section) current = section // (asked for another while it's open)
  })
  let owner = $derived(conn?.you?.role === 'owner')

  const key = (e) => e.key === 'Escape' && onclose()
  const win = here()
  onMount(() => win.addEventListener('keydown', key))
  onDestroy(() => win.removeEventListener('keydown', key))

  let sections = $derived([
    ['account', 'Your account'],
    ['voice', 'Voice & video'],
    ['sounds', 'Sounds'],
    ...(isWeb ? [] : [['network', 'Network'], ['stream', 'Your stream']]),
    ...(info.canHostServer ? [['host', 'Your server (this PC)']] : []),
    ...(owner ? [['server', `Server: ${conn.serverName || conn.entry.address}`]] : []),
    ...(conn?.locked && conn.can('invite') ? [['invite', 'Inviting people']] : []),
    ...(conn?.can('roles') && conn.roles.length ? [['roles', 'Roles']] : []),
    ...(conn?.can('ban') ? [['bans', 'Bans']] : []),
    ...(conn?.hasModule('table') ? [['chips', 'Chips']] : []),
    ['look', 'Appearance'],
    ['about', 'About Eris'],
  ])

  // The app's own settings (main/main.js app.json).
  let appSet = $state({ closeToTray: true })
  bridge.appSettings?.().then((s) => (appSet = s))
  const setApp = async (change) => (appSet = await bridge.appSettings(change))
</script>

<div class="settings">
  <nav>
    <h3>Settings</h3>
    {#each sections as [id, label] (id)}
      <button class:sel={current === id} onclick={() => (current = id)}>{label}</button>
    {/each}
  </nav>
  <!-- Outside the scrolling page, so it stays in view on every page (Dev Notes #103). -->
  {#if !own}<button class="close" title="Close (Esc)" onclick={onclose}>✕</button>{/if}
  <main class:own>
    {#if current === 'account'}
      <AccountPanel />
    {:else if current === 'voice'}
      <div class="stack">
        <DeviceSettings />
        <div class="pane">
        <h2>Private mode</h2>
        <label class="check"><input type="checkbox" checked={voice.privateMode} onchange={(e) => voice.setPrivate(e.target.checked)} />
          Make no direct connections from this PC, so nobody in a call learns your internet address.</label>
        <p class="muted small">Cameras, shares and Play Together go straight between PCs, and the two PCs then know each other's address (a rough location; it doesn't open your PC). Calls go straight between PCs too, so with this on you chat as usual but can't be in calls, send or see cameras, share, watch or play. Kept on this PC.</p>
      </div>
      </div>
    {:else if current === 'sounds'}
      <DeviceSettings part="sounds" table={!conn || conn.hasModule('table')} />
    {:else if current === 'network'}
      <div class="stack">
        <div class="pane">
          <h2>Reaching servers behind home routers</h2>
          <label class="check"><input type="checkbox" checked={introducer.on} onchange={(e) => setIntroducer(e.target.checked)} />
            Use an introducer when a server can't be reached straight.</label>
          <p class="muted small">Eris's introducer (ft.erischat.net) puts your PC and the server in touch when a home router is in the way, and then they connect straight. It learns your internet address and which server you're looking for, never what you say or send. With this off, Eris never contacts one: servers on rented machines, or with their router set up, work as before; some servers at people's homes can't be reached, and calls on them may not connect.{info.canHostServer ? ' A server you host from this PC follows this from the next time you start it.' : ''}</p>
        </div>
        <VpnPanel />
      </div>
    {:else if current === 'bans' && conn}
      <BansPanel {conn} />
    {:else if current === 'look'}
      <AppearancePanel />
    {:else if current === 'invite' && conn}
      <InvitePanel {conn} />
    {:else if current === 'chips' && conn}
      <WalletPanel {conn} />
    {:else if current === 'roles' && conn}
      <RolesPanel {conn} />
    {:else if current === 'stream'}
      <div class="pane">
        <h2>Your stream</h2>
        <p>Go Live and sharing a whole screen send your picture into the call from your graphics card. Set its size, bitrate and frame rate yourself, or leave them to Eris.</p>
        <StreamQuality />
        <p class="muted small">Automatic: worked out once, when the first person starts watching, then held for as long as anyone watches (nothing changes mid-stream). Eris tests the line between your two PCs for a second and a half, then uses half of what it carries. The frame rate is the lower of your screen's refresh and theirs. The resolution is the biggest that bitrate keeps clean, up to their screen, and up to 1080p when either PC codes on the processor. A resolution bigger than your screen sends your screen's size.</p>
        <p class="muted small">While you share, right-click your own preview for these same settings. Changes take effect straight away, even while you stream. Each one goes into the stream's diagnostics, with how the settings were worked out and how the picture arrived for everyone watching, so test sessions can compare settings.</p>
        <h2>Passing shares on</h2>
        <label class="check"><input type="checkbox" checked={relay.on} onchange={(e) => relay.choose(e.target.checked)} />
          Pass a share you're watching on to others in the call.</label>
        <p class="muted small">One person's internet connection can't send their screen to everyone at once, so people watching pass it on to each other. Whoever plays always gets it straight from the sharer. Eris uses only what your upload has to spare, and gives it up when you need it.{relay.hosting ? ' Off unless you turn it on here, as this PC runs an Eris server.' : ''}</p>
      </div>
    {:else if current === 'host'}
      <ServerPanel api={localApi} local title="Your server (on this PC)" appVersion={info.version} {onjoin} {listed} {linkOf} />
    {:else if current === 'server' && owner}
      {#key conn.entry.address}
        <ServerPanel api={remoteApi(conn)} title={`Server: ${conn.serverName || conn.entry.address}`} appVersion={info.version} {linkOf} />
      {/key}
    {:else}
      <div class="pane">
        <h2>About Eris</h2>
        <p>Version <b>{info.version}</b>{info.dev ? ' (a dev build)' : ''}.</p>
        {#if isWeb}
        <p class="muted small">This is Eris in your browser: always the newest, served by this server. Sharing your screen works here; Play Together, hosting a server, and your push-to-talk key outside this tab need the Eris app.</p>
        {:else}
        <p>
          <!-- Updates go by themselves (the owner's rule): status only, no
               choices; one "Check for updates" for a PC not on any server. -->
          {#if update.state === 'available'}Eris {update.version} is out: updating...
          {:else if update.state === 'downloading'}Downloading Eris {update.version}... {update.percent}%
          {:else if update.state === 'ready'}Eris {update.version} is ready: restarting to update...
          {:else if update.state === 'latest'}You have the latest version.
          {:else if update.state === 'dev'}A dev build doesn't update itself.
          {:else if update.state === 'checking'}Checking for updates...
          {:else}<button onclick={() => update.check()}>Check for updates</button>{/if}
        </p>
        <p class="muted small">Eris also checks when a server you connect to is newer than it.</p>
        <label class="check"><input type="checkbox" checked={appSet.closeToTray} onchange={(e) => setApp({ closeToTray: e.target.checked })} />
          Closing the window keeps Eris running (a call goes on). Open it again from its tray icon, or by starting Eris; quit from the tray icon's menu.</label>
        {/if}
        <h2>Diagnostics</h2>
        <label class="opt">
          <input type="checkbox" checked={diag.enabled} onchange={(e) => diag.setEnabled(e.target.checked)} />
          Help server owners fix problems: send them this app's diagnostics
        </label>
        <p class="muted small">Sent only to the owner of the server they're about: its errors and, once you're in a call there, this app's log during it, how the call and shares connect, your graphics card and its driver, what kind of router you have and whether a VPN is on; and, while Eris is being tested, when a share drops or the streaming helper fails, a few minutes of this PC's own error log (graphics drivers, programs that crashed, sound devices). Never your messages, never your internet address or your VPN's name. They're kept for 3 days (on Eris's own server, figures of shares watched by several people for longer, without names).</p>
      </div>
    {/if}
  </main>
</div>

<style>
  .settings { position: fixed; inset: 0; z-index: 6; display: flex; background: var(--bg); }
  nav { width: 240px; background: var(--surface); border-right: 1px solid var(--border); padding: 24px 12px; display: flex; flex-direction: column; gap: 2px; }
  nav h3 { margin: 0 8px 10px; font-size: 12px; text-transform: uppercase; letter-spacing: 0.06em; color: var(--muted); }
  nav button { background: none; border: none; text-align: left; padding: 8px 10px; color: var(--muted); border-radius: var(--radius); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  nav button:hover { background: var(--surface-2); color: var(--text); }
  nav button.sel { background: var(--accent); color: var(--text); }
  /* Room on the right for the round close button, so it never sits on a
     section's own buttons (Dev Notes #65: on "Start server"). */
  main { flex: 1; position: relative; display: flex; min-width: 0; padding: 24px 64px 24px 28px; overflow-y: auto; }
  main.own { padding-right: 28px; } /* (its window has its own close button) */
  main :global(.panel) { padding: 0; }
  .close { position: absolute; top: 16px; right: 28px; border-radius: 50%; width: 36px; height: 36px; padding: 0; z-index: 1; }
  .stack { display: grid; gap: 28px; align-content: start; flex: 1; }
  .pane { display: grid; gap: 12px; align-content: start; flex: 1; }
  .pane h2 { margin: 0; font-size: 18px; text-transform: none; letter-spacing: 0; color: var(--text); }
  .pane p { margin: 0; }
  .check { display: flex; gap: 8px; align-items: flex-start; font-size: 13px; color: var(--muted); max-width: 520px; }
  .check input { width: auto; margin-top: 2px; }
  .small { font-size: 12px; }
  .opt { display: flex; gap: 8px; align-items: center; }
  .opt input { width: auto; }
</style>

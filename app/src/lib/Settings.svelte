<script>
  import { isBrowser, platform } from './platform.js'
  // Settings, like Discord's: a full view with sections down the side.
  // Voice & video (your devices), Your server (hosting a server on this PC:
  // start it the first time, stop, restart, updates, its log), This server
  // (owner controls for the server you're looking at, from any PC), Your
  // stream (its picture, by hand or automatic) and About (this app's version, updates and diagnostics). Esc closes it.
  import { onMount, onDestroy } from 'svelte'
  import DeviceSettings from './DeviceSettings.svelte'
  import ServerPanel from './ServerPanel.svelte'
  import RolesPanel from './RolesPanel.svelte'
  import BansPanel from './BansPanel.svelte'
  import WalletPanel from './WalletPanel.svelte'
  import AppearancePanel from './AppearancePanel.svelte'
  import { diag } from './diag.svelte.js'
  import { update } from './update.svelte.js'
  import { quality, setQuality } from './stream.svelte.js'

  // conn: the server shown (or null); local/remote: ServerPanel apis.
  let { conn, info, section = 'voice', localApi, remoteApi, onjoin, listed, onclose } = $props()

  let current = $state(section)
  let owner = $derived(conn?.you?.role === 'owner')

  const key = (e) => e.key === 'Escape' && onclose()
  onMount(() => window.addEventListener('keydown', key))
  onDestroy(() => window.removeEventListener('keydown', key))

  let sections = $derived([
    ['voice', 'Voice & video'],
    ...(!isBrowser ? [['stream', 'Your stream']] : []),
    ...(info.canHostServer ? [['host', 'Your server (this PC)']] : []),
    ...(owner && !isBrowser ? [['server', `Server: ${conn.serverName || conn.entry.address}`]] : []),
    ...(conn?.can('roles') && conn.roles.length ? [['roles', 'Roles']] : []),
    ...(conn?.can('ban') ? [['bans', 'Bans']] : []),
    ...(conn ? [['chips', 'Chips']] : []),
    ['look', 'Appearance'],
    ['about', 'About Eris'],
  ])

  // Your stream's picture (Dev Notes #175): each by hand or automatic (0).
  const HEIGHTS = [1440, 1080, 900, 720, 540, 480]
  const RATES = [2000, 3000, 4000, 6000, 8000, 10000, 12000, 15000, 20000, 25000, 30000]
  const FPS = [15, 20, 30, 45, 60, 90, 120]
  let allAuto = $derived(!quality.height && !quality.kbps && !quality.fps)
  function setAllAuto(on) {
    // Off: a starting point by hand (change any of them below).
    setQuality(on ? { height: 0, kbps: 0, fps: 0 } : { height: 1080, kbps: 8000, fps: 60 })
  }

  // The app's own settings (main/main.js app.json).
  let appSet = $state({ closeToTray: true })
  platform.appSettings?.().then((s) => (appSet = s))
  const setApp = async (change) => (appSet = await platform.appSettings(change))
</script>

<div class="settings">
  <nav>
    <h3>Settings</h3>
    {#each sections as [id, label] (id)}
      <button class:sel={current === id} onclick={() => (current = id)}>{label}</button>
    {/each}
  </nav>
  <!-- Outside the scrolling page, so it stays in view on every page (Dev Notes #103). -->
  <button class="close" title="Close (Esc)" onclick={onclose}>✕</button>
  <main>
    {#if current === 'voice'}
      <DeviceSettings />
    {:else if current === 'bans' && conn}
      <BansPanel {conn} />
    {:else if current === 'look'}
      <AppearancePanel />
    {:else if current === 'chips' && conn}
      <WalletPanel {conn} />
    {:else if current === 'roles' && conn}
      <RolesPanel {conn} />
    {:else if current === 'stream'}
      <div class="pane">
        <h2>Your stream</h2>
        <p>Go Live and sharing a whole screen send your picture into the call from your graphics card. Set its size, bitrate and frame rate yourself, or leave them to Eris.</p>
        <label class="opt"><input type="checkbox" checked={allAuto} onchange={(e) => setAllAuto(e.target.checked)} /> <b>Automatic</b> (all three)</label>
        <div class="quality">
          <label>Resolution
            <select value={quality.height} onchange={(e) => setQuality({ height: Number(e.target.value) })}>
              <option value={0}>Automatic</option>
              {#each HEIGHTS as h}<option value={h}>{h}p</option>{/each}
            </select>
          </label>
          <label>Bitrate
            <select value={quality.kbps} onchange={(e) => setQuality({ kbps: Number(e.target.value) })}>
              <option value={0}>Automatic</option>
              {#each RATES as k}<option value={k}>{k / 1000} Mbps</option>{/each}
            </select>
          </label>
          <label>Frame rate
            <select value={quality.fps} onchange={(e) => setQuality({ fps: Number(e.target.value) })}>
              <option value={0}>Automatic</option>
              {#each FPS as f}<option value={f}>{f} fps</option>{/each}
            </select>
          </label>
        </div>
        <p class="muted small">Automatic: worked out once, when the first person starts watching, then held for as long as anyone watches (nothing changes mid-stream). Eris tests the line between your two PCs for a second and a half, then uses half of what it carries. The frame rate is the lower of your screen's refresh and theirs. The resolution is the biggest that bitrate keeps clean, up to their screen, and up to 1080p when either PC codes on the processor. A resolution bigger than your screen sends your screen's size.</p>
        <p class="muted small">Changes take effect straight away, even while you stream. Each one goes into the stream's diagnostics, with how the settings were worked out and how the picture arrived for everyone watching, so test sessions can compare settings.</p>
      </div>
    {:else if current === 'host'}
      <ServerPanel api={localApi} local title="Your server (on this PC)" appVersion={info.version} {onjoin} {listed} />
    {:else if current === 'server' && owner}
      {#key conn.entry.address}
        <ServerPanel api={remoteApi(conn)} title={`Server: ${conn.serverName || conn.entry.address}`} appVersion={info.version} />
      {/key}
    {:else}
      <div class="pane">
        <h2>About Eris</h2>
        <p>Version <b>{info.version}</b>{info.dev ? ' (a dev build)' : ''}.</p>
        {#if !isBrowser}
        <p>
          {#if update.state === 'available'}Eris {update.version} is out. <button class="primary" onclick={() => update.download()}>Update</button>
          {:else if update.state === 'downloading'}Downloading {update.version}... {update.percent}%
          {:else if update.state === 'ready'}Eris {update.version} is ready. <button class="primary" onclick={() => update.install()}>Restart and update</button>
          {:else if update.state === 'latest'}You have the latest version. <button onclick={() => update.check()}>Check again</button>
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
        <p class="muted small">That's this app's log, connection stats while in voice, and Play Together sessions' logs, sent to the server they're about. Never your messages. They're kept for 14 days.</p>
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
  main :global(.panel) { padding: 0; }
  .close { position: absolute; top: 16px; right: 28px; border-radius: 50%; width: 36px; height: 36px; padding: 0; z-index: 1; }
  .pane { display: grid; gap: 12px; align-content: start; flex: 1; }
  .pane h2 { margin: 0; font-size: 18px; text-transform: none; letter-spacing: 0; color: var(--text); }
  .pane p { margin: 0; }
  .check { display: flex; gap: 8px; align-items: flex-start; font-size: 13px; color: var(--muted); max-width: 520px; }
  .check input { width: auto; margin-top: 2px; }
  .small { font-size: 12px; }
  .opt { display: flex; gap: 8px; align-items: center; }
  .opt input { width: auto; }
  .quality { display: flex; flex-wrap: wrap; gap: 12px; }
  .quality label { display: grid; gap: 4px; font-size: 13px; color: var(--muted); }
  .quality select { min-width: 140px; font: inherit; font-weight: 400; color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: var(--radius); padding: 6px 8px; }
</style>

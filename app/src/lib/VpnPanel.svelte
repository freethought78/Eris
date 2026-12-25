<script>
  import { front } from './windows.js'
  // Your VPN (Settings, Network; DESIGN.md 16.19): whether a VPN
  // carries Eris's traffic, how to leave Eris outside it (that VPN's own
  // steps, or one click where it allows), and a check that it worked.
  import { bridge } from './bridge.js'
  import { netState } from './netstate.svelte.js'
  import { guideFor } from './vpnguide.js'

  let busy = $state(false)
  let note = $state('')
  let v = $derived(netState.vpn)
  let g = $derived(v?.id ? guideFor(v.id, v.platform) : null)
  netState.refresh()

  async function oneClick(on) {
    busy = true
    note = ''
    const r = await bridge.vpnBypass(on)
    busy = false
    if (!r.ok) note = r.error
    else if (r.restarting) note = 'Eris is starting again, outside the VPN...'
    else if (r.next) note = 'Eris goes through the VPN again from its next start.'
    else note = 'Done.'
    netState.refresh()
  }
  const copy = (p) => front().navigator.clipboard.writeText(p).then(() => (note = 'Copied.'))
</script>

<div class="pane vpn">
  <h2>Your VPN</h2>
  {#if !v}
    <p class="muted">{netState.checking ? 'Looking...' : 'Not checked yet: join a server first.'}</p>
  {:else}
    {#if !v.active}
      <p>No VPN carries this PC's traffic now{v.name ? ` (${v.name} is installed, not connected)` : ''}: cameras and shares go straight out.</p>
    {:else if netState.verdict === 'around'}
      <p class="good">✓ {v.name} is on, and Eris goes around it: your camera and shares can reach people.</p>
    {:else if netState.verdict === 'through'}
      <p class="bad">{v.name} is on and carries Eris's traffic too. Many VPNs let nothing in, so your camera and shares may not reach anyone. Leave Eris outside the VPN (below): everything else stays inside it.</p>
    {:else}
      <p>{v.name} is on. Eris can't tell yet whether it goes around it: it learns this PC's home address when no VPN is on (turn the VPN off once with Eris open), or just try a camera or a share.</p>
    {/if}
    {#if v.active || v.chosen}
      {#if v.oneClick}
        {#if v.chosen === 'mullvad'}
          <p class="muted small">Eris is set to go around {v.name}{v.excluded ? ' (and does now)' : ''}.
            <button class="link" disabled={busy} onclick={() => oneClick(false)}>Go through it again</button></p>
        {:else}
          <p><button disabled={busy} onclick={() => oneClick(true)}>Leave Eris outside {v.name}</button>
            <span class="muted small">Eris starts again; your other apps stay inside the VPN.</span></p>
        {/if}
      {/if}
      {#if g && !(v.oneClick && v.chosen)}
        <p class="steps">{#if g.support === 'beta'}<span class="tag">test version</span> {/if}{g.steps}</p>
      {/if}
      {#if g?.support !== 'no' && !v.oneClick}
        <div class="paths">
          <span class="muted small">Eris's programs:</span>
          {#each v.paths as p (p)}<div><code>{p}</code> <button class="link" onclick={() => copy(p)}>Copy</button></div>{/each}
        </div>
      {/if}
      <p><button disabled={netState.checking} onclick={() => netState.refresh()}>{netState.checking ? 'Checking...' : 'Check again'}</button>
        <span class="muted small">Coming out from {netState.outside || '?'}{netState.home ? `; home ${netState.home}` : ''}.</span></p>
    {/if}
    <p class="muted small">Outside the VPN, the server and the people you connect to straight see your home internet address, as with no VPN. Steps for other VPNs come from their own help pages and can change: Eris checks the result itself.</p>
  {/if}
  {#if note}<p class="muted small">{note}</p>{/if}
</div>

<style>
  .good { color: var(--good); }
  .bad { color: var(--danger, #e66); }
  .steps { background: rgba(255, 255, 255, 0.05); padding: 8px 10px; border-radius: var(--radius); }
  .tag { font-size: 11px; padding: 1px 6px; border-radius: 8px; background: rgba(255, 200, 0, 0.2); }
  .paths code { font-size: 12px; word-break: break-all; }
  button.link { background: none; border: none; color: var(--accent); padding: 0 4px; cursor: pointer; }
</style>

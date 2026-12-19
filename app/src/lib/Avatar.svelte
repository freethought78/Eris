<script>
  // A member's picture (or their initials on a colour of their own), with
  // their status as a dot: green online, yellow away, red busy, grey
  // offline (or invisible).
  import { shownStatus } from './status.js'
  let { conn, member, size = 32, dot = true } = $props()

  let url = $derived(conn.avatarUrl(member))
  let failed = $state(false)
  $effect(() => {
    url
    failed = false
  })
  const hue = (s) => [...(s || '?')].reduce((h, c) => (h * 31 + c.codePointAt(0)) % 360, 7)
  let state = $derived(!member?.online ? 'offline' : ['away', 'busy', 'dnd'].includes(shownStatus(member)) ? shownStatus(member) : 'online')
</script>

<span class="av" style="width: {size}px; height: {size}px; font-size: {Math.round(size * 0.42)}px; --h: {hue(member?.name)}">
  {#if url && !failed}
    <img src={url} alt="" onerror={() => (failed = true)} />
  {:else}
    {(member?.name || '?').slice(0, 1).toUpperCase()}
  {/if}
  {#if dot}<span class="dot {state}" title={state === 'offline' ? 'Offline' : state === 'dnd' ? 'Do not disturb' : state[0].toUpperCase() + state.slice(1)}></span>{/if}
</span>

<style>
  .av { position: relative; flex: none; border-radius: 50%; display: inline-grid; place-items: center; background: hsl(var(--h) 45% 38%); color: #fff; font-weight: 700; user-select: none; }
  img { width: 100%; height: 100%; border-radius: 50%; object-fit: cover; }
  .dot { position: absolute; right: -1px; bottom: -1px; width: 34%; height: 34%; min-width: 8px; min-height: 8px; border-radius: 50%; border: 2px solid var(--surface); box-sizing: border-box; }
  .dot.online { background: var(--good); }
  .dot.away { background: var(--warn); }
  .dot.busy { background: var(--highlight); }
  .dot.offline { background: #6b7280; }
  .dot.dnd { background: #e53935; box-shadow: inset 0 0 0 2px #e53935, inset 0 -1px 0 4px #fff3; }
</style>

<script>
  // An invite's links, just made: for the app and for a browser. Shown once,
  // as only the link itself has its secret (vault.mjs).
  import { front } from './windows.js'
  let { app = '', web = '' } = $props()
  let copied = $state('')
  const copy = (t) => front().navigator.clipboard.writeText(t).then(() => ((copied = t), setTimeout(() => (copied = ''), 2000)))
</script>

<div class="links">
  {#each [['For the app', app], ['In a browser', web]] as [label, text] (label)}
    {#if text}
      <span class="muted">{label}</span>
      <span class="link">{text}</span>
      <button class="mini" onclick={() => copy(text)}>{copied === text ? 'Copied' : 'Copy'}</button>
    {/if}
  {/each}
</div>

<style>
  .links { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; gap: 6px 12px; align-items: center; font-size: 13px; }
  .link { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; user-select: all; }
  .mini { padding: 2px 8px; font-size: 12px; }
</style>

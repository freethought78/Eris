<script>
  // Something Eris is doing that takes more than a moment: what it is, how far
  // along (a bar), and for downloads the size, speed and time left (DESIGN.md
  // 16.40: nobody is left looking at a screen that says nothing). overlay: in
  // the middle of the window over everything (an update nothing can go on
  // without); otherwise a card with the other notices.
  import { howFar } from './update.svelte.js'
  let { title, line = '', done = 0, total = 0, speed = 0, busy = false, note = '', bad = false, overlay = false } = $props()
  let pct = $derived(total ? Math.min(100, (done / total) * 100) : 0)
</script>

<div class:overlay>
  <div class="panel" class:bad role="status" aria-live="polite">
    <b>{title}</b>
    {#if line}<span>{line}</span>{/if}
    {#if total || busy}
      <div class="bar" class:busy={!total}><div style:width={total ? pct + '%' : ''}></div></div>
    {/if}
    {#if total}<span class="muted">{howFar(done, total, speed)}</span>{/if}
    {#if note}<span class="muted">{note}</span>{/if}
  </div>
</div>

<style>
  .overlay { position: fixed; inset: 0; z-index: 30; display: grid; place-items: center; background: rgba(10, 10, 20, 0.72); }
  .panel { pointer-events: auto; display: grid; gap: 6px; min-width: min(360px, calc(100vw - 32px)); max-width: 460px; padding: 14px 16px; background: var(--surface-2); border: 1px solid var(--border); border-left: 3px solid var(--accent, var(--highlight)); border-radius: var(--radius); box-shadow: 0 6px 24px rgba(0, 0, 0, 0.45); font-size: 13px; }
  .overlay .panel { font-size: 14px; padding: 18px 20px; }
  .panel.bad { border-left-color: var(--highlight); }
  .bar { height: 6px; border-radius: 3px; background: var(--surface); overflow: hidden; }
  .bar > div { height: 100%; background: var(--good); transition: width 0.3s; }
  .bar.busy > div { width: 30%; animation: slide 1.2s ease-in-out infinite; }
  @keyframes slide { from { transform: translateX(-100%); } to { transform: translateX(340%); } }
</style>

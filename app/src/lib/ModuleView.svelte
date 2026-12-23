<script>
  // What a tab shows (a room's module: DESIGN.md 16.53), in the room or
  // filling the screen with nothing else of Eris around it. Then what
  // happens elsewhere still reaches you a little: a new message in the room
  // shows for a moment, whoever speaks with their camera on comes up while
  // they do, and Enter writes to the room.
  import { untrack } from 'svelte'
  import Minimize from '@lucide/svelte/icons/minimize'
  import { voice, attach } from './voice.svelte.js'
  import { plainText } from './format.js'
  import Avatar from './Avatar.svelte'

  let { conn, room, full = $bindable(false), children } = $props()

  const STAYS = 7000 // ms a message is shown
  const AFTER = 2500 // ...and a camera, after its last word
  let bubbles = $state([]) // {id, m}
  let hint = $state(false)
  let writing = $state(false)
  let text = $state('')
  let box = $state(null)
  let noCams = $state(false) // put away until the next time

  // The window itself fills the screen, and this fills the window, so menus
  // and boxes (which Eris draws at its top level) still show over it.
  $effect(() => {
    if (!full) return
    document.documentElement.requestFullscreen?.().catch(() => {}) // (refused: it fills the window)
    noCams = false
    hint = true
    const t = setTimeout(() => (hint = false), 5000)
    const left = () => !document.fullscreenElement && (full = false)
    const key = (e) => {
      if (e.key !== 'Enter' || e.target.closest?.('input, textarea, select, button, [role="dialog"]')) return
      e.preventDefault()
      write()
    }
    document.addEventListener('fullscreenchange', left)
    window.addEventListener('keydown', key)
    return () => {
      clearTimeout(t)
      document.removeEventListener('fullscreenchange', left)
      window.removeEventListener('keydown', key)
      bubbles = []
      writing = false
      if (document.fullscreenElement) document.exitFullscreen()
    }
  })

  // Messages that come while it fills the screen.
  let last = 0
  $effect(() => {
    const ms = conn.chat[room.id]?.messages || []
    const top = ms.at(-1)?.id || 0
    if (!full) return void (last = top)
    untrack(() => {
      for (const m of ms) {
        if (m.id <= last || m.member_id === conn.you?.id) continue
        bubbles = [...bubbles, { id: m.id, m }].slice(-3)
        setTimeout(() => (bubbles = bubbles.filter((b) => b.id !== m.id)), STAYS)
      }
    })
    last = Math.max(last, top)
  })
  const said = (m) => plainText(m.text || '').slice(0, 220) || (m.poll ? 'a poll' : m.files?.length ? `sent ${m.files.length === 1 ? m.files[0].name : m.files.length + ' files'}` : '')

  // Cameras of whoever speaks in our call.
  let spoke = $state({}) // member id -> when they last did
  $effect(() => {
    if (!full) return
    const t = setInterval(() => {
      const now = Date.now()
      for (const p of voice.people) if (!p.local && p.speaking) spoke[p.id] = now
      for (const id of Object.keys(spoke)) if (now - spoke[id] > AFTER) delete spoke[id]
    }, 200)
    return () => clearInterval(t)
  })
  let cams = $derived(full && !noCams ? voice.tiles.filter((t) => !t.local && spoke[t.id]).slice(0, 3) : [])

  function write() {
    writing = true
    queueMicrotask(() => box?.focus())
  }
  function keys(e) {
    e.stopPropagation() // (the module's own keys)
    if (e.key === 'Escape') writing = false
    if (e.key !== 'Enter' || e.shiftKey || e.isComposing) return
    e.preventDefault()
    const t = text.trim()
    if (t) conn.sendMessage(room.id, t)
    text = ''
    writing = false
  }
</script>

<div class="mod" class:full>
  {@render children()}
  {#if full}
    <div class="msgs">
      {#each bubbles as b (b.id)}
        <button class="bubble" title="Write back (Enter)" onclick={write}><Avatar {conn} member={conn.member(b.m.member_id) || { id: b.m.member_id, name: b.m.member }} size={24} dot={false} /> <span><b style={conn.nameStyle(conn.member(b.m.member_id))}>{b.m.member}</b> {said(b.m)}</span></button>
      {/each}
      {#if writing}
        <input class="write" bind:this={box} bind:value={text} maxlength="4000" disabled={!conn.canIn('send', room)} placeholder={`Message ${room.private === 'dm' ? '@' : '#'}${conn.roomName(room)}`} onkeydown={keys} onblur={() => !text.trim() && (writing = false)} />
      {/if}
    </div>
    {#if cams.length}
      <div class="cams">
        {#each cams as t (t.id)}
          <button class="cam" title="Click to put cameras away for now" onclick={() => (noCams = true)}><span class="pic" use:attach={t.track}></span><span class="name">{t.name}</span></button>
        {/each}
      </div>
    {/if}
    {#if hint}<div class="hint">Enter writes to the room, Esc leaves full screen</div>{/if}
    <button class="out" title="Leave full screen (Esc)" onclick={() => (full = false)}><Minimize size={16} /></button>
  {/if}
</div>

<style>
  .mod { flex: 1; min-height: 0; display: flex; flex-direction: column; }
  .full { position: fixed; inset: 0; z-index: 8; background: var(--bg); } /* over all of Eris but its menus, boxes and calls */
  .msgs { position: absolute; left: 14px; top: 90px; z-index: 9; display: grid; gap: 6px; justify-items: start; width: min(380px, 60vw); pointer-events: none; }
  .bubble { pointer-events: auto; display: flex; gap: 8px; align-items: flex-start; text-align: left; padding: 8px 12px; border: none; border-radius: 14px; background: rgba(0, 0, 0, 0.72); color: #fff; font-size: 13.5px; line-height: 1.4; overflow-wrap: anywhere; animation: in 0.18s ease-out; }
  .write { pointer-events: auto; width: 100%; box-sizing: border-box; padding: 9px 12px; border-radius: 14px; border: 1px solid var(--focus); background: rgba(0, 0, 0, 0.8); color: #fff; font: inherit; }
  .cams { position: absolute; right: 14px; top: 90px; z-index: 9; display: grid; gap: 8px; }
  .cam { position: relative; width: 220px; height: 124px; padding: 0; border: 2px solid var(--good); border-radius: 10px; overflow: hidden; background: #000; animation: in 0.18s ease-out; }
  .pic, .pic :global(video) { display: block; width: 100%; height: 100%; object-fit: cover; }
  .name { position: absolute; left: 6px; bottom: 5px; padding: 1px 8px; border-radius: 8px; background: rgba(0, 0, 0, 0.65); color: #fff; font-size: 12px; }
  .hint { position: absolute; left: 50%; top: 45%; transform: translateX(-50%); z-index: 9; padding: 10px 18px; border-radius: 16px; background: rgba(0, 0, 0, 0.75); color: #fff; font-size: 14px; pointer-events: none; }
  .out { position: absolute; right: 12px; bottom: 12px; z-index: 9; display: grid; place-items: center; padding: 7px; background: rgba(0, 0, 0, 0.5); border: none; color: #fff; opacity: 0.5; }
  .out:hover { opacity: 1; }
  @keyframes in { from { opacity: 0; transform: translateY(-6px); } }
</style>

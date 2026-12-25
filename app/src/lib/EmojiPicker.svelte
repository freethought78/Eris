<script>
  // The emoji picker: every standard emoji (the same font on every PC:
  // emoji-font.css), by group, with search, and the server's own emoji
  // first (anyone can add one: + Add; whoever added one, the owner or an
  // admin can right-click it to remove it). onpick gets "😀" or ":name:".
  import { onMount } from 'svelte'
  import { ask, asker } from './ask.svelte.js'
  import { menu } from './menu.svelte.js'
  import { front, confirm } from './windows.js'
  import { myEmoji, keep, keepFromServer, forget, use } from './myemoji.js'

  let { conn, at, onpick, onclose } = $props() // at: {x, y} of the bottom-right corner to open above

  const win = front() // the window it's opened in
  let groups = $state([])
  let tab = $state('custom')
  let q = $state('')
  let err = $state('')
  let search = $state(null)

  let mine = $state([]) // your own emoji (myemoji.js): [{name, url}]
  const loadMine = async () => (mine = await myEmoji())
  onMount(loadMine)
  onMount(() => {
    // (Escape closes this alone, not what's behind it: Settings)
    const key = (e) => e.key === 'Escape' && !menu.at && !asker.at && (e.stopImmediatePropagation(), onclose())
    win.addEventListener('keydown', key, true)
    return () => win.removeEventListener('keydown', key, true)
  })

  onMount(async () => {
    const data = (await import('unicode-emoji-json/data-by-group.json')).default
    groups = data.map((g) => ({ slug: g.slug, name: g.name, emojis: g.emojis.map((e) => ({ e: e.emoji, n: e.name })) }))
    if (!conn.emoji.length) tab = groups[0].slug
    search?.focus()
  })

  const icon = { smileys_emotion: '😀', people_body: '👋', animals_nature: '🐶', food_drink: '🍕', travel_places: '✈️', activities: '⚽', objects: '💡', symbols: '❤️', flags: '🏁' }

  let found = $derived.by(() => {
    const s = q.trim().toLowerCase()
    if (!s) return null
    const custom = conn.emoji.filter((x) => x.name.includes(s)).map((x) => ({ c: x.name }))
    const own = mine.filter((x) => x.name.includes(s) && !conn.emoji.some((c) => c.name === x.name)).map((x) => ({ my: x }))
    const std = groups.flatMap((g) => g.emojis).filter((x) => x.n.includes(s)).slice(0, 160)
    return [...custom, ...own, ...std]
  })

  function pick(v) {
    onpick(v)
    onclose()
  }

  async function add() {
    err = ''
    const file = await new Promise((resolve) => {
      const input = Object.assign(win.document.createElement('input'), { type: 'file', accept: 'image/png,image/jpeg,image/webp,image/gif' })
      input.onchange = () => resolve(input.files[0] || null)
      input.oncancel = () => resolve(null)
      input.click()
    })
    if (!file) return
    const base = file.name.replace(/\.[^.]+$/, '').toLowerCase().replace(/[^a-z0-9_]+/g, '_').replace(/^_+|_+$/g, '').slice(0, 32)
    const name = await ask('Name it (letters, digits and _; used as :name:):', base.length >= 2 ? base : '')
    if (!name) return
    try {
      await conn.addEmoji(name, file)
    } catch (e) {
      err = e.message
    }
  }

  function customMenu(e, x) {
    const may = x.by === conn.you?.id || conn.can('emoji')
    menu.open(e, [
      { label: 'Keep it (use it on any server)', onclick: () => keepFromServer(conn, x).then(loadMine, (er) => (err = er.message)) },
      may ? { label: `Remove :${x.name}: from this server`, danger: true, onclick: () => confirm(`Remove :${x.name}: from this server's emoji?`) && conn.removeEmoji(x.name) } : null,
    ])
  }

  // One of your own: on this server it's :name: (added here first if it
  // isn't here yet).
  async function pickMine(x) {
    err = ''
    try {
      pick(`:${await use(conn, x.name)}:`)
    } catch (e) {
      err = e.message
    }
  }
  function mineMenu(e, x) {
    menu.open(e, [{ label: `Forget :${x.name}: (from this PC)`, danger: true, onclick: () => forget(x.name).then(loadMine) }])
  }
  async function addMine() {
    err = ''
    const file = await new Promise((resolve) => {
      const input = Object.assign(win.document.createElement('input'), { type: 'file', accept: 'image/png,image/jpeg,image/webp,image/gif' })
      input.onchange = () => resolve(input.files[0] || null)
      input.oncancel = () => resolve(null)
      input.click()
    })
    if (!file) return
    if (file.size > 10 * 1024 * 1024) return (err = 'That picture is over 10 MB.')
    const base = file.name.replace(/\.[^.]+$/, '').toLowerCase().replace(/[^a-z0-9_]+/g, '_').replace(/^_+|_+$/g, '').slice(0, 32)
    const name = await ask('Name it (letters, digits and _; used as :name:):', base.length >= 2 ? base : '')
    if (!name) return
    await keep(name, file)
    loadMine()
  }
</script>

<div class="shade" role="presentation" onclick={onclose}></div>
<div class="picker" style="right: {Math.max(8, win.innerWidth - at.x)}px; bottom: {Math.max(8, Math.min(win.innerHeight - at.y + 6, win.innerHeight - 428))}px">
  <input bind:this={search} bind:value={q} placeholder="Search emoji" aria-label="Search emoji" />
  {#if !found}
    <div class="tabs">
      <button class:sel={tab === 'custom'} title="This server's own" onclick={() => (tab = 'custom')}>★</button>
      <button class:sel={tab === 'mine'} title="Your own, for any server (kept on this PC)" onclick={() => (tab = 'mine')}>♥</button>
      {#each groups as g (g.slug)}<button class:sel={tab === g.slug} title={g.name} onclick={() => (tab = g.slug)}>{icon[g.slug] || '•'}</button>{/each}
    </div>
  {/if}
  <div class="grid">
    {#if found}
      {#each found as x (x.c || x.e)}
        {#if x.c}<button title=":{x.c}:" onclick={() => pick(`:${x.c}:`)}><img src={conn.emojiUrl(x.c)} alt=":{x.c}:" /></button>
        {:else if x.my}<button title=":{x.my.name}: (yours)" onclick={() => pickMine(x.my)}><img src={x.my.url} alt=":{x.my.name}:" /></button>
        {:else}<button title={x.n} onclick={() => pick(x.e)}>{x.e}</button>{/if}
      {/each}
      {#if !found.length}<p class="muted small">Nothing by that name.</p>{/if}
    {:else if tab === 'custom'}
      {#each conn.emoji as x (x.name)}
        <button title=":{x.name}:" onclick={() => pick(`:${x.name}:`)} oncontextmenu={(e) => customMenu(e, x)}><img src={conn.emojiUrl(x.name)} alt=":{x.name}:" /></button>
      {/each}
      <button class="add" title="Add a picture as this server's own emoji" onclick={add}>+ Add</button>
      {#if !conn.emoji.length}<p class="muted small">This server's own emoji go here. Anyone can add one, any picture, moving GIFs too.</p>{/if}
    {:else if tab === 'mine'}
      {#each mine as x (x.name)}
        <button title=":{x.name}:" onclick={() => pickMine(x)} oncontextmenu={(e) => mineMenu(e, x)}><img src={x.url} alt=":{x.name}:" /></button>
      {/each}
      <button class="add" title="Add a picture to your own emoji" onclick={addMine}>+ Add</button>
      {#if !mine.length}<p class="muted small">Your own emoji, for every server: right-click a server's emoji and Keep it, or add a picture. Using one on a server that hasn't got it adds it there.</p>{/if}
    {:else}
      {#each groups.find((g) => g.slug === tab)?.emojis || [] as x (x.e)}<button title={x.n} onclick={() => pick(x.e)}>{x.e}</button>{/each}
    {/if}
  </div>
  {#if err}<p class="bad small">{err}</p>{/if}
</div>

<style>
  .shade { position: fixed; inset: 0; z-index: 25; }
  .picker { position: fixed; z-index: 26; width: 352px; max-height: min(420px, calc(100vh - 16px)); display: flex; flex-direction: column; gap: 6px; padding: 8px; background: var(--surface); border: 1px solid var(--border); border-radius: 10px; box-shadow: 0 10px 30px rgba(0, 0, 0, 0.5); }
  input { font: inherit; color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: var(--radius); padding: 6px 8px; }
  .tabs { display: flex; gap: 2px; }
  .tabs button { flex: 1; padding: 4px 0; background: none; border: none; font-size: 17px; border-radius: 4px; opacity: 0.6; }
  .tabs button.sel { background: var(--surface-2); opacity: 1; }
  .grid { display: flex; flex-wrap: wrap; gap: 2px; overflow-y: auto; min-height: 120px; }
  .grid button { width: 36px; height: 36px; padding: 0; background: none; border: none; font-size: 24px; line-height: 1; border-radius: 6px; display: grid; place-items: center; }
  .grid button:hover { background: var(--surface-2); }
  .grid img { width: 28px; height: 28px; object-fit: contain; }
  .grid .add { width: auto; padding: 0 10px; font-size: 13px; border: 1px dashed var(--border); }
  .small { font-size: 12px; margin: 4px; }
  .bad { color: var(--highlight); }
</style>

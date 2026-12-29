<script>
  // A room's files (server/shelf.go, DESIGN.md 16.53): folders and files that
  // stay until someone deletes them. Add with the button or by dropping
  // files here; right-click (or ⋯) for everything else.
  import { untrack } from 'svelte'
  import Folder from '@lucide/svelte/icons/folder'
  import FolderLock from '@lucide/svelte/icons/folder-lock'
  import FolderPlus from '@lucide/svelte/icons/folder-plus'
  import FileIcon from '@lucide/svelte/icons/file'
  import FileText from '@lucide/svelte/icons/file-text'
  import FileImage from '@lucide/svelte/icons/file-image'
  import FileAudio from '@lucide/svelte/icons/file-audio'
  import FileVideo from '@lucide/svelte/icons/file-video'
  import FileArchive from '@lucide/svelte/icons/file-archive'
  import Upload from '@lucide/svelte/icons/upload'
  import { menu } from './menu.svelte.js'
  import { ask } from './ask.svelte.js'
  import { Rate, howFar } from './update.svelte.js'

  let { conn, room } = $props()

  let folder = $state(0)
  let view = $state(null) // what the server says is in it
  let error = $state('')
  let loading = $state(false)
  let going = $state([]) // uploads on the way: {key, name, step, done, total, speed, error}
  let fetching = $state([]) // files being fetched: {key, name, done, total, speed}
  let picker = $state(null)
  let sort = $state('name') // 'name', 'at' or 'size'
  let shown = $state(null) // a picture, sound or video open: {it, src}
  let who = $state(null) // whose a folder is, being chosen: {it, see, put}
  let dropping = $state(false)

  // Loaded when shown, and again when someone changes what's in it.
  let keys = 0 // how often the keys we have were looked at
  async function load(id = folder) {
    loading = true
    const k = keys
    const r = await conn.shelf(room.id, id)
    loading = false
    if (r.error) {
      // A folder that's gone, or not for us any more: back to the top.
      if (id && view) return (error = r.error), (view = null), load(0)
      return (error = r.error)
    }
    if (id !== folder) error = ''
    folder = id
    view = r
    if (r.shut && keys !== k) load()
  }
  $effect(() => {
    room.id
    untrack(() => load(0))
    return conn.on('shelf', (m) => {
      if (m.keys) return keys++, void (view?.shut && load())
      if (m.hello || (m.room_id === room.id && (m.folders.includes(folder) || view?.path.some((p) => m.folders.includes(p.id))))) load()
    })
  })

  async function act(body) {
    error = ''
    const r = await conn.shelfDo(room.id, body)
    if (r.error) error = r.error
    return r
  }

  let items = $derived.by(() => {
    const by = { name: (a, b) => a.name.localeCompare(b.name, undefined, { numeric: true, sensitivity: 'base' }), at: (a, b) => b.at - a.at, size: (a, b) => (b.file?.size || 0) - (a.file?.size || 0) }[sort]
    return [...(view?.items || [])].sort((a, b) => !!b.folder - !!a.folder || by(a, b))
  })

  const size = (n) => (n >= 2 ** 30 ? (n / 2 ** 30).toFixed(1) + ' GB' : n >= 2 ** 20 ? (n / 2 ** 20).toFixed(1) + ' MB' : Math.max(1, Math.round(n / 1024)) + ' KB')
  const when = (s) => new Date(s * 1000).toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' })
  const kind = (f) => f.type.split('/')[0]
  const icon = (it) => (it.folder ? (it.see.length ? FolderLock : Folder) : { image: FileImage, audio: FileAudio, video: FileVideo, text: FileText }[kind(it.file)] || (/zip|compressed|7z|rar|tar/.test(it.file.type) ? FileArchive : FileIcon))

  // add: checked first, so nothing is sent for nothing: whether they fit,
  // and whether the oldest chat files have to go for them.
  async function add(files) {
    files = files.filter((f) => f.size > 0 || f.type) // (a dropped folder has neither)
    if (!files.length) return (error = 'Drop files, not folders: make the folder here and drop its files in it.')
    const big = files.find((f) => f.size > conn.maxFileMB * 2 ** 20)
    if (big) return (error = `${big.name} is over this server's ${conn.maxFileMB} MB limit for a file.`)
    const into = folder
    const fit = await act({ op: 'fit', folder: into, sizes: files.map((f) => f.size) })
    if (fit.error) return
    let push = false
    if (fit.push?.files) {
      push = confirm(`The server's storage is nearly full. To make room, the oldest files in its chats go: ${fit.push.files} (${size(fit.push.bytes)}). Add ${files.length === 1 ? files[0].name : files.length + ' files'} anyway?`)
      if (!push) return
    }
    // A few at a time, each in the folder as soon as it's there.
    const list = files.map((f) => ({ key: Math.random(), f }))
    going = [...going.filter((g) => !g.error), ...list.map(({ key, f }) => ({ key, name: f.name, step: 'waiting', done: 0, total: f.size, speed: 0, error: '' }))]
    const set = (key, more) => (going = going.map((g) => (g.key === key ? { ...g, ...more } : g)))
    const one = async () => {
      for (let x; (x = list.shift()); ) {
        const rate = new Rate()
        let last = 0
        try {
          const info = await conn.upload(x.f, (step, done, total) => {
            if (step === 'sending') rate.sample(done)
            const now = performance.now()
            if (now - last < 250 && done < total) return
            last = now
            set(x.key, { step, done, total, speed: rate.speed })
          }, { room: room.id, folder: into })
          const r = await conn.shelfDo(room.id, { op: 'add', folder: into, files: [info.id], push })
          if (r.error) throw new Error(r.error)
          going = going.filter((g) => g.key !== x.key)
        } catch (err) {
          set(x.key, { error: String(err.message || err) })
        }
      }
    }
    await Promise.all([one(), one(), one()])
  }

  // save, open: from outside storage a file is fetched and decrypted first:
  // how far along it is shows below.
  async function fetched(it, then) {
    if (!it.file.key) return then()
    const key = Math.random()
    const rate = new Rate()
    fetching = [...fetching, { key, name: it.name, done: 0, total: it.file.size, speed: 0 }]
    try {
      await conn.fileBlob(it.file, (done) => {
        rate.sample(done)
        fetching = fetching.map((f) => (f.key === key ? { ...f, done, speed: rate.speed } : f))
      })
      await then()
    } catch (err) {
      error = `${it.name}: ${err.message || err}`
    } finally {
      fetching = fetching.filter((f) => f.key !== key)
    }
  }
  const save = (it) => fetched(it, () => conn.saveFile(it.file))
  function open(it) {
    if (it.folder) return load(it.id)
    if (!['image', 'audio', 'video'].includes(kind(it.file)) || it.file.type === 'image/svg+xml') return save(it)
    fetched(it, async () => (shown = { it, src: await conn.fileSrc(it.file) }))
  }

  async function newFolder() {
    const name = await ask('Name the folder')
    if (name?.trim()) act({ op: 'folder', folder, name })
  }
  async function rename(it) {
    const name = await ask(`A new name for ${it.name}`, it.name)
    if (name?.trim() && name !== it.name) act({ op: 'rename', id: it.id, name, in: folder })
  }
  function remove(it) {
    if (confirm(it.folder ? `Delete the folder ${it.name} with everything in it? It can't be brought back.` : `Delete ${it.name}? It can't be brought back.`)) act({ op: 'remove', id: it.id })
  }

  // Moving: cut here, put down in another folder; or dragged onto one.
  let cut = $state(null)
  const putDown = async (to) => {
    const it = cut
    cut = null
    if (it) await act({ op: 'move', id: it.id, folder: to })
  }
  const dragType = 'application/x-eris-shelf'
  function dragOnto(e, to) {
    if (!e.dataTransfer.types.includes(dragType)) return
    e.preventDefault()
    e.stopPropagation()
    const id = Number(e.dataTransfer.getData(dragType))
    if (id !== to) act({ op: 'move', id, folder: to })
  }
  const overRow = (e) => e.dataTransfer.types.includes(dragType) && e.preventDefault()

  function rowMenu(e, it) {
    e.stopPropagation()
    menu.open(e, [
      it.folder ? { label: 'Open', onclick: () => load(it.id) } : { label: 'Save to this PC', onclick: () => save(it) },
      ...(it.mine ? ['sep', { label: 'Rename...', onclick: () => rename(it) }, { label: 'Move', onclick: () => (cut = it) }] : []),
      it.folder && view.manage ? { label: 'Who it is for...', onclick: () => (who = { it, see: still(it.see), put: still(it.put), goneSee: it.see.length > 0 && !still(it.see).length, gonePut: it.put.length > 0 && !still(it.put).length }) } : null,
      ...(it.mine ? ['sep', { label: 'Delete', onclick: () => remove(it) }] : []),
    ])
  }

  // Dropping files from outside.
  let seen = 0
  function over(e) {
    if (!e.dataTransfer?.types?.includes('Files') || !view?.put) return
    e.preventDefault()
    e.stopPropagation()
    dropping = true
    clearTimeout(seen)
    seen = setTimeout(() => (dropping = false), 400)
  }
  function drop(e) {
    if (e.dataTransfer.types.includes(dragType)) return
    e.preventDefault()
    e.stopPropagation()
    dropping = false
    if (view?.put && e.dataTransfer.files.length) add([...e.dataTransfer.files])
  }

  let roles = $derived(conn.roles.filter((r) => !r.everyone))
  const still = (list) => list.filter((id) => roles.some((r) => r.id === id)) // (a role that's been deleted: server/shelf.go)
  const flip = (list, id) => (list.includes(id) ? list.filter((x) => x !== id) : [...list, id])
  async function saveWho() {
    const r = await act({ op: 'perms', id: who.it.id, see: [...who.see], put: [...who.put] })
    if (!r.error) who = null
  }
</script>

<div class="files" role="region" aria-label="Files" ondragover={over} ondrop={drop}>
  <div class="bar">
    <nav class="path" aria-label="Where you are">
      <button class="crumb" class:here={!folder} onclick={() => load(0)} ondragover={overRow} ondrop={(e) => dragOnto(e, 0)}>Files</button>
      {#each view?.path || [] as p (p.id)}
        <span class="muted">›</span><button class="crumb" class:here={p.id === folder} onclick={() => load(p.id)} ondragover={overRow} ondrop={(e) => dragOnto(e, p.id)}>{p.name}</button>
      {/each}
    </nav>
    <span class="grow"></span>
    {#if cut}<button onclick={() => putDown(folder)} disabled={!view?.put}>Put {cut.name} here</button><button title="Leave it where it is" onclick={() => (cut = null)}>×</button>{/if}
    <select aria-label="Order" title="Order" bind:value={sort}><option value="name">By name</option><option value="at">Newest first</option><option value="size">Biggest first</option></select>
    {#if view?.put}
      <button class="with" onclick={newFolder}><FolderPlus size={16} /> New folder</button>
      <button class="primary with" onclick={() => picker.click()}><Upload size={16} /> Add files</button>
      <input type="file" multiple hidden bind:this={picker} onchange={(e) => (add([...e.target.files]), (e.target.value = ''))} />
    {/if}
  </div>

  {#if error}<p class="error" role="alert">{error} <button class="x" title="Close" onclick={() => (error = '')}>×</button></p>{/if}
  {#each going as g (g.key)}
    <p class="going" class:bad={g.error}>{g.error ? '⚠' : '↑'} <b>{g.name}</b>
      <span class="muted">{g.error || (g.step === 'waiting' ? 'waits its turn' : g.step === 'encrypting' ? `encrypting ${Math.round((g.done / (g.total || 1)) * 100)}%` : howFar(g.done, g.total, g.speed))}</span>
      {#if g.error}<button class="x" title="Close" onclick={() => (going = going.filter((x) => x.key !== g.key))}>×</button>{/if}</p>
  {/each}
  {#each fetching as f (f.key)}<p class="going">↓ <b>{f.name}</b> <span class="muted">{howFar(f.done, f.total, f.speed)}</span></p>{/each}

  <div class="list">
    {#each items as it (it.id)}
      {@const Icon = icon(it)}
      <div class="row" class:cut={cut?.id === it.id} role="button" tabindex="0" draggable={it.mine}
        title={it.folder && it.see.length ? 'Only for some roles' : undefined}
        ondragstart={(e) => e.dataTransfer.setData(dragType, String(it.id))}
        ondragover={it.folder ? overRow : undefined} ondrop={it.folder ? (e) => dragOnto(e, it.id) : undefined}
        onclick={() => open(it)} onkeydown={(e) => e.key === 'Enter' && e.target === e.currentTarget && open(it)} oncontextmenu={(e) => rowMenu(e, it)}>
        <span class="ic" class:fold={it.folder}><Icon size={20} /></span>
        <span class="name">{it.name}</span>
        <span class="muted small sz">{it.folder ? (it.count ? `${it.count} inside` : 'empty') : size(it.file.size)}</span>
        <span class="muted small by">{conn.member(it.by)?.name || 'someone who left'}</span>
        <span class="muted small at">{when(it.at)}</span>
        <button class="more" title="More" aria-label={`More for ${it.name}`} onclick={(e) => rowMenu(e, it)}>⋯</button>
      </div>
    {:else}
      {#if view}<p class="empty muted">{folder ? 'This folder is empty.' : 'Nothing here yet.'}{view.put ? ' Drop files here, or press Add files. They stay until someone deletes them.' : ''}</p>
      {:else if loading}<p class="empty muted">Looking...</p>{/if}
    {/each}
  </div>

  {#if view}<p class="space muted small">{size(view.space.kept)} kept on this server of {size(view.space.limit)} for all files{view.space.chat ? `; chat files take ${size(view.space.chat)}, and make room when it's needed` : ''}</p>{/if}
  {#if dropping}<div class="dropzone">Drop files to keep them in {view.path.at(-1)?.name || 'Files'}</div>{/if}
</div>

{#if shown}
  <div class="show" role="dialog" tabindex="-1" aria-label={shown.it.name} onclick={(e) => e.target === e.currentTarget && (shown = null)} onkeydown={(e) => e.key === 'Escape' && (shown = null)}>
    {#if kind(shown.it.file) === 'image'}<img src={shown.src} alt={shown.it.name} />
    {:else if kind(shown.it.file) === 'video'}<!-- svelte-ignore a11y_media_has_caption --><video src={shown.src} controls autoplay></video>
    {:else}<audio src={shown.src} controls autoplay></audio>{/if}
    <p>{shown.it.name} <button onclick={() => save(shown.it)}>Save to this PC</button> <button onclick={() => (shown = null)}>Close</button></p>
  </div>
{/if}

{#if who}
  <div class="shade" role="presentation" onclick={(e) => e.target === e.currentTarget && (who = null)}>
    <div class="who" role="dialog" aria-label="Who the folder is for">
      <h3>Who {who.it.name} is for</h3>
      {#if who.goneSee || who.gonePut}<p class="small">The role that could {who.goneSee ? 'see it' : 'add to it'} has been deleted, so now only those who manage files can. Tick whom it's for: with none ticked, Save opens it to everyone who has the folder above.</p>{/if}
      {#if roles.length}
        <p class="muted small">With no role ticked it's as the folder it's in. Those who manage files always see and add to all of them.</p>
        <div class="grid">
          <span></span><b class="small">See it</b><b class="small">Add to it</b>
          {#each roles as r (r.id)}
            <span style:color={r.color || undefined}>{r.name}</span>
            <input type="checkbox" aria-label={`${r.name} see it`} checked={who.see.includes(r.id)} onchange={() => (who.see = flip(who.see, r.id))} />
            <input type="checkbox" aria-label={`${r.name} add to it`} checked={who.put.includes(r.id)} onchange={() => (who.put = flip(who.put, r.id))} />
          {/each}
        </div>
        <p class="muted small">{who.see.length ? `Only ${roles.filter((r) => who.see.includes(r.id)).map((r) => r.name).join(', ')} see it.` : 'Everyone who sees the folder above sees it.'} {who.put.length ? `Only ${roles.filter((r) => who.put.includes(r.id)).map((r) => r.name).join(', ')} add to it.` : ''}</p>
      {:else}<p class="muted">This server has no roles yet: make some in the server's settings, Roles, then choose here which ones a folder is for.</p>{/if}
      {#if error}<p class="bad small">{error}</p>{/if}
      <div class="acts"><button onclick={() => (who = null)}>Cancel</button>{#if roles.length || who.goneSee || who.gonePut}<button class="primary" onclick={saveWho}>Save</button>{/if}</div>
    </div>
  </div>
{/if}

<style>
  .files { flex: 1; min-height: 0; display: flex; flex-direction: column; position: relative; padding: 10px 18px; gap: 6px; zoom: var(--z, 1); }
  .bar { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
  .grow { flex: 1; }
  .path { display: flex; align-items: center; gap: 2px; flex-wrap: wrap; min-width: 0; }
  .crumb { background: none; border: none; padding: 4px 6px; color: var(--muted); font-size: 14px; }
  .crumb:hover { color: var(--text); box-shadow: none; }
  .crumb.here { color: var(--text); font-weight: 600; }
  .bar button, .bar select { font-size: 13px; }
  .bar select { background: var(--surface); color: var(--text); border: 1px solid var(--border); border-radius: var(--radius); padding: 5px 8px; }
  .with { display: flex; align-items: center; gap: 6px; }
  .list { flex: 1; min-height: 0; overflow-y: auto; }
  .row { display: grid; grid-template-columns: 24px minmax(120px, 1fr) 84px minmax(60px, 130px) 104px 32px; align-items: center; gap: 10px; padding: 7px 8px; border-radius: var(--radius); cursor: pointer; }
  .row:hover, .row:focus-visible { background: var(--surface); }
  .row.cut { opacity: 0.5; }
  .ic { display: grid; color: var(--muted); }
  .ic.fold { color: var(--focus); }
  .name, .by { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .sz { text-align: right; }
  .more { background: none; border: none; padding: 0 6px; font-size: 16px; line-height: 20px; opacity: 0.6; }
  .more:hover { opacity: 1; }
  .small { font-size: 12px; }
  .empty { padding: 34px 0; text-align: center; }
  .space { margin: 0; }
  .going, .error { margin: 0; font-size: 13px; padding: 5px 10px; border-radius: var(--radius); background: var(--surface); }
  .error, .going.bad, .bad { color: var(--warn); }
  .x { background: none; border: none; padding: 0 6px; }
  .dropzone { position: absolute; inset: 0; background: rgba(15, 52, 96, 0.85); display: grid; place-items: center; font-size: 18px; border: 2px dashed var(--muted); pointer-events: none; }
  .show { position: fixed; inset: 0; z-index: 10; display: grid; place-content: center; justify-items: center; gap: 10px; background: rgba(0, 0, 0, 0.86); color: #fff; }
  .show img, .show video { max-width: 92vw; max-height: 82vh; }
  .show p { margin: 0; display: flex; gap: 10px; align-items: center; }
  .shade { position: fixed; inset: 0; z-index: 15; display: grid; place-items: center; background: rgba(0, 0, 0, 0.5); }
  .who { width: min(420px, 92vw); max-height: 84vh; overflow: auto; background: var(--surface); border: 1px solid var(--border); border-radius: 10px; padding: 18px; display: grid; gap: 10px; }
  .who h3, .who p { margin: 0; }
  .grid { display: grid; grid-template-columns: 1fr auto auto; gap: 8px 22px; align-items: center; justify-items: center; }
  .grid > span { justify-self: start; }
  .grid input { width: auto; margin: 0; }
  .acts { display: flex; justify-content: flex-end; gap: 8px; }
  @media (max-width: 900px) { .row { grid-template-columns: 24px 1fr 84px 32px; } .by, .at { display: none; } }
</style>

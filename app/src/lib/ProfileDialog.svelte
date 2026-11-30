<script>
  // Your profile on this server (DESIGN.md 15): About me, a banner, the
  // card's accent colour, and your name's colour or gradient.
  import Avatar from './Avatar.svelte'

  let { conn, onclose } = $props()
  const p0 = conn.you?.profile || {}
  let about = $state(p0.about || '')
  let accent = $state(p0.accent || '')
  let c1 = $state(p0.name_color || '')
  let c2 = $state(p0.name_color2 || '')
  let error = $state('')
  let busy = $state(false)
  let picker
  let me = $derived({ ...conn.you, profile: { name_color: c1, name_color2: c1 ? c2 : '' } })

  function save(e) {
    e.preventDefault()
    conn.setProfile({ about: about.trim(), accent, name_color: c1, name_color2: c1 ? c2 : '' })
    onclose()
  }
  async function banner(file) {
    busy = true
    error = ''
    try {
      await conn.setBanner(file)
    } catch (err) {
      error = err.message
    }
    busy = false
  }
</script>

<div class="backdrop">
  <form class="dialog" onsubmit={save}>
    <h3>Your profile on {conn.serverName || 'this server'}</h3>
    <div class="preview" style:border-color={accent || null}>
      {#if conn.bannerUrl(conn.you)}<img class="banner" src={conn.bannerUrl(conn.you)} alt="" />{:else}<div class="banner" style:background={accent || 'var(--surface-2)'}></div>{/if}
      <div class="who"><Avatar {conn} member={conn.you} size={48} /> <b style={conn.nameStyle(me)}>{conn.you?.name}</b></div>
    </div>
    <div class="line">
      <span>Banner</span>
      <button type="button" disabled={busy} onclick={() => picker.click()}>{conn.you?.banner ? 'Change' : 'Choose a picture'}</button>
      {#if conn.you?.banner}<button type="button" disabled={busy} onclick={() => banner(null)}>Remove</button>{/if}
      <span class="muted small">{busy ? 'Sending...' : 'Its middle is used, wide like the preview'}</span>
      <input type="file" accept="image/png,image/jpeg,image/webp,image/gif" hidden bind:this={picker} onchange={(e) => (banner(e.target.files[0]), (e.target.value = ''))} />
    </div>
    <label>About me <textarea bind:value={about} maxlength="400" rows="4" placeholder="A few words about you (everyone on this server sees it)"></textarea></label>
    <div class="line">
      <span>Card colour</span>
      <input type="color" value={accent || '#5b7fe0'} oninput={(e) => (accent = e.target.value)} />
      {#if accent}<button type="button" onclick={() => (accent = '')}>None</button>{/if}
    </div>
    <div class="line">
      <span>Name colour</span>
      <input type="color" value={c1 || '#e0e0e0'} oninput={(e) => (c1 = e.target.value)} />
      {#if c1}
        <label class="small"><input type="checkbox" checked={!!c2} onchange={(e) => (c2 = e.target.checked ? '#e94560' : '')} /> fading into</label>
        {#if c2}<input type="color" value={c2} oninput={(e) => (c2 = e.target.value)} />{/if}
        <button type="button" onclick={() => ((c1 = ''), (c2 = ''))}>Your role's colour</button>
      {:else}<span class="muted small">your role's colour now</span>{/if}
    </div>
    {#if error}<p class="err">{error}</p>{/if}
    <div class="acts"><button type="button" onclick={onclose}>Cancel</button><button class="primary">Save</button></div>
  </form>
</div>

<style>
  .backdrop { position: fixed; inset: 0; z-index: 30; background: rgba(0, 0, 0, 0.55); display: grid; place-items: center; }
  .dialog { width: min(480px, calc(100vw - 32px)); max-height: calc(100vh - 32px); overflow-y: auto; background: var(--surface); border: 1px solid var(--border); border-radius: 10px; padding: 18px; display: grid; gap: 12px; }
  h3 { margin: 0; }
  .preview { border: 2px solid var(--border); border-radius: 10px; overflow: hidden; background: var(--bg); }
  .banner { display: block; width: 100%; aspect-ratio: 17 / 6; object-fit: cover; }
  .who { display: flex; align-items: center; gap: 10px; padding: 8px 12px; }
  .who b { font-size: 17px; }
  .line { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
  .line > span:first-child { width: 96px; }
  label { display: grid; gap: 4px; }
  label.small { display: flex; align-items: center; gap: 4px; }
  textarea { resize: vertical; font: inherit; color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: var(--radius); padding: 6px 8px; }
  label.small { white-space: nowrap; }
  label.small input { width: auto; margin: 0; }
  input[type='color'] { width: 40px; height: 28px; padding: 0; border: none; background: none; }
  .small { font-size: 12px; }
  .err { color: var(--highlight); margin: 0; }
  .acts { display: flex; justify-content: flex-end; gap: 8px; }
</style>

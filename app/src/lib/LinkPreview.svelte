<script>
  // A link's preview under its message: the site, the page's title, a few
  // words about it and its picture, read by this app itself (conn.preview).
  let { conn, url } = $props()
  let p = $state(null)
  $effect(() => {
    let live = true
    conn.preview(url).then((v) => live && (p = v))
    return () => (live = false)
  })
</script>

{#if p}
  <a class="lp" class:solo={!p.title && !p.description} href={url} target="_blank" rel="noreferrer" style:border-left-color={p.color || null} title={url}>
    {#if p.title || p.description}
      <span class="words">
        {#if p.site}<span class="site">{p.site}</span>{/if}
        {#if p.title}<span class="title">{p.title}</span>{/if}
        {#if p.description}<span class="desc">{p.description}</span>{/if}
      </span>
    {/if}
    {#if p.image}<img src={p.image} alt="" loading="lazy" onerror={(e) => e.currentTarget.remove()} />{/if}
  </a>
{/if}

<style>
  .lp { display: flex; gap: 12px; max-width: 460px; margin: 4px 0; padding: 8px 10px; background: var(--surface-2); border: 1px solid var(--border); border-left: 4px solid var(--focus); border-radius: var(--radius); color: var(--text); text-decoration: none; }
  .lp:hover { border-color: var(--focus); }
  .words { display: grid; gap: 3px; min-width: 0; flex: 1; align-content: start; }
  .site { font-size: 11px; color: var(--muted); }
  .title { font-weight: 600; color: var(--focus); overflow-wrap: anywhere; }
  .desc { font-size: 13px; color: var(--muted); display: -webkit-box; -webkit-line-clamp: 3; line-clamp: 3; -webkit-box-orient: vertical; overflow: hidden; }
  img { width: 96px; height: 96px; object-fit: cover; border-radius: 4px; flex: none; }
  .solo { padding: 4px; border-left-width: 1px; }
  .solo img { width: auto; height: auto; max-width: 400px; max-height: 300px; object-fit: contain; }
</style>

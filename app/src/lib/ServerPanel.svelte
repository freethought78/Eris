<script>
  // A server's controls (server/control.go): is it running, who's on, its
  // version and updates, its recent log; Stop, Restart, Check for updates,
  // and (for the server on this PC) Start. Used for the server on this PC
  // (Host) and by owners for their server from anywhere (Server).
  //
  // api: {status(), log(), action(what), start?()}; local: it's this PC's.
  import { onDestroy } from 'svelte'
  import { update } from './update.svelte.js'

  let { api, local = false, title, onjoin = null, listed = () => true, appVersion = '' } = $props()

  let st = $state(null) // what the server reports, or {running: false}
  let lines = $state([])
  let busy = $state('')
  let error = $state('')
  let copied = $state(false)
  let logBox = $state(null)

  async function refresh() {
    try {
      st = await api.status()
      if (st.running) {
        const l = await api.log()
        const atEnd = !logBox || logBox.scrollTop + logBox.clientHeight >= logBox.scrollHeight - 8
        lines = l
        if (atEnd) queueMicrotask(() => logBox && (logBox.scrollTop = logBox.scrollHeight))
      }
    } catch (err) {
      st = { running: false }
    }
  }
  refresh()
  const timer = setInterval(refresh, 3000)
  onDestroy(() => clearInterval(timer))

  async function run(what) {
    error = ''
    if (what === 'stop') {
      const again = local ? 'Start it again here when you want.' : 'It can only be started again on the PC it runs on.'
      if (!confirm(`Stop the server? Everyone is disconnected until it's started again. ${again}`)) return
    }
    busy = what
    const r = what === 'start' ? await api.start() : await api.action(what)
    if (!r?.ok) error = r?.error || 'That didn\'t work.'
    // Updating: the server checks now (and restarts into a newer one); the
    // app checks too, so both end up on the same version.
    if (what === 'update') window.eris.checkUpdate()
    setTimeout(() => (busy = ''), what === 'update' ? 4000 : 1500)
    setTimeout(refresh, 800)
  }

  let iconPicker = $state(null)

  async function setIcon(file) {
    error = ''
    if (file && file.size > 1024 * 1024) return (error = 'The icon can be up to 1 MB.')
    const r = await api.setIcon(file)
    if (!r.ok) error = r.error
  }

  async function addIcon() {
    const r = await window.eris.hostAddIcon()
    if (!r?.ok) error = r?.error || "Couldn't add the icon."
    refresh()
  }

  function copy(text) {
    navigator.clipboard.writeText(text)
    copied = true
    setTimeout(() => (copied = false), 1500)
  }

  const ago = (ms) => {
    if (!ms) return ''
    const m = Math.round((Date.now() - ms) / 60000)
    return m < 1 ? 'just now' : m < 60 ? `${m} min ago` : `${Math.floor(m / 60)} h ago`
  }

  function uptime(ms) {
    const m = Math.floor((Date.now() - ms) / 60000)
    return m < 60 ? `${m} min` : m < 2880 ? `${Math.floor(m / 60)} h ${m % 60} min` : `${Math.floor(m / 1440)} days`
  }

  let upd = $derived.by(() => {
    const u = st?.update
    if (!u) return ''
    return {
      checking: 'checking for a newer server...',
      latest: `up to date (checked ${ago(u.checked)})`,
      available: `${u.latest} is out: Check for updates installs it (everyone reconnects)`,
      downloaded: `${u.latest} downloaded; it goes in as soon as nobody is streaming`,
      error: `the last check failed: ${u.error || ''}`,
      off: 'update checks are off',
      idle: 'not checked yet',
    }[u.state]
  })

  // The join link's address (Dev Notes #93): a name of your own, or empty
  // for the internet address the router gives.
  let pubDraft = $state('')
  let pubLoaded = false
  $effect(() => {
    if (st?.settings && !pubLoaded) {
      pubDraft = st.settings.public || ''
      pubLoaded = true
    }
  })
  async function savePublic() {
    const v = await api.setPublic(pubDraft)
    pubDraft = v
    if (st?.settings) st.settings.public = v
    if (st?.running && confirm('Restart the server now, so the join link uses it?')) run('restart')
  }

  // Renaming (Dev Notes #122): the owner, from any PC.
  let nameDraft = $state('')
  let nameError = $state('')
  let nameLoaded = false
  $effect(() => {
    if (st?.name && !nameLoaded) {
      nameDraft = st.name
      nameLoaded = true
    }
  })
  // Storage limits and the daily check (DESIGN.md 16.5, 16.12): the owner,
  // from any PC. The machine's own ceilings (-limits) can't be exceeded.
  let sto = $state(null) // drafts: message_retention_days, file_retention_days, max_file_mb, max_storage_gb
  let stoError = $state('')
  let stoSaved = $state(false)
  let checking = $state(false)
  let checkError = $state('')
  $effect(() => {
    if (st?.storage && !sto) sto = { ...st.storage }
  })
  const gb = (b) => (b / 2 ** 30).toFixed(b < 2 ** 30 ? 2 : 1)
  async function saveStorage() {
    stoError = ''
    const n = (v) => Number(v)
    const r = await api.saveSettings({ message_retention_days: n(sto.message_retention_days), file_retention_days: n(sto.file_retention_days), max_file_mb: n(sto.max_file_mb), max_storage_gb: n(sto.max_storage_gb) })
    if (!r.ok) return (stoError = r.error)
    st.storage = r.storage
    sto = { ...r.storage }
    stoSaved = true
    setTimeout(() => (stoSaved = false), 1500)
  }
  async function saveCheck(body) {
    checkError = ''
    const r = await api.saveSettings(body)
    if (!r.ok) return (checkError = r.error)
    st.checks = r.checks
  }
  async function checkNow() {
    checking = true
    checkError = ''
    const r = await api.check()
    checking = false
    if (!r.ok) return (checkError = r.error)
    st.checks = r
  }
  const today = () => {
    const d = new Date()
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
  }
  const daysSince = (ymd) => (ymd ? Math.floor((Date.now() - new Date(ymd + 'T00:00').getTime()) / 86400000) : null)

  async function saveName() {
    nameError = ''
    const r = await api.setName(nameDraft)
    if (!r.ok) return (nameError = r.error)
    nameDraft = r.name
    st.name = r.name
  }
</script>

<section class="panel">
  <header>
    <h2>{title}</h2>
    {#if st}
      <span class="pill" class:on={st.running}><span class="dot"></span>{st.running ? 'Running' : 'Not running'}</span>
    {/if}
    <span class="grow"></span>
    {#if st?.running && !st.legacy}
      <button onclick={() => run('update')} disabled={!!busy}>{busy === 'update' ? 'Checking...' : 'Check for updates'}</button>
      <button onclick={() => run('restart')} disabled={!!busy}>Restart</button>
      <button class="stop" onclick={() => run('stop')} disabled={!!busy}>Stop server</button>
    {:else if st && local && st.canHost && !st.running}
      <button class="primary" onclick={() => run('start')} disabled={!!busy}>{busy === 'start' ? 'Starting...' : 'Start server'}</button>
    {/if}
  </header>

  {#if error}<p class="error">{error}</p>{/if}
  {#if local && st?.canAddIcon && !st?.serverIcon}
    <p class="note">
      Want to start the server without opening Eris?
      <button class="mini" onclick={addIcon}>Add a desktop icon for the server</button>
    </p>
  {/if}

  {#if !st}
    <p class="muted">Looking...</p>
  {:else if !st.running}
    {#if local}
      {#if st.canHost}
        <p>Your server isn't running. <b>Start server</b> opens it in its own window, which stays open as long as it
          runs; close that window (or press Stop here) to stop it. It keeps running when you close Eris.</p>
        <p class="muted small">Its data: {st.settings?.data}. It listens on {st.settings?.addr}. Settings: host.json beside the data.</p>
      {:else}
        <p class="muted">This copy of Eris doesn't include the server program (it's in the Linux app for now).</p>
      {/if}
    {:else}
      <p class="muted">Can't reach the server's controls. It may be stopped (it can only be started on the PC it runs on),
        or this copy of Eris isn't its owner.</p>
    {/if}
  {:else if st.legacy}
    <p>This server runs Eris <b>{st.version}</b>, from before it could be controlled from the app. It updates itself
      within the hour (or {local ? 'type update in its window' : 'its owner can type update in its window'}); after that,
      everything here works.{#if local}{' '}To stop it now, close its window.{/if}</p>
  {:else}
    <div class="facts">
      <span class="muted">Name</span>
      {#if api.setName}
        <b class="pubrow">
          <input bind:value={nameDraft} maxlength="48" aria-label="Server name" />
          <button class="mini" onclick={saveName} disabled={!nameDraft.trim() || nameDraft.trim() === st.name}>Rename</button>
          {#if nameError}<span class="bad small">{nameError}</span>{/if}
        </b>
      {:else}<b>{st.name}</b>{/if}
      <span class="muted">Version</span><b>{st.version}{#if appVersion && st.version !== appVersion}<span class="muted"> (this app is {appVersion})</span>{/if}</b>
      <span class="muted">Updates</span><b>{upd}</b>
      <span class="muted">This app</span>
      <b>
        {#if update.state === 'available'}{update.version} is out <button class="mini primary" onclick={() => update.download()}>Update the app</button>
        {:else if update.state === 'downloading'}downloading {update.version}... {update.percent}%
        {:else if update.state === 'ready'}{update.version} is ready <button class="mini primary" onclick={() => update.install()}>Restart and update</button>
        {:else if update.state === 'latest'}up to date
        {:else if update.state === 'dev'}a dev build (doesn't update itself)
        {:else if update.state === 'checking'}checking...
        {:else}{appVersion}{/if}
      </b>
      <span class="muted">Up</span><b>{uptime(st.started)}</b>
      <span class="muted">Online</span><b>{st.online?.length ? st.online.join(', ') : 'nobody'}{st.live ? ` · ${st.live} streaming` : ''}</b>
      {#if api.setIcon}
        <span class="muted">Icon</span>
        <b class="iconrow">
          {#if api.icon()}<img src={api.icon()} alt="" />{:else}<span class="muted">none: the list shows its first letters</span>{/if}
          <button class="mini" onclick={() => iconPicker.click()}>{api.icon() ? 'Change' : 'Choose a picture'}</button>
          {#if api.icon()}<button class="mini" onclick={() => setIcon(null)}>Remove</button>{/if}
          <input type="file" accept="image/png,image/jpeg,image/webp,image/gif" hidden bind:this={iconPicker} onchange={(e) => (setIcon(e.target.files[0]), (e.target.value = ''))} />
        </b>
      {/if}
      <span class="muted">Join link</span>
      <b class="link">{st.join_link} <button class="mini" onclick={() => copy(st.join_link)}>{copied ? 'Copied' : 'Copy'}</button></b>
      {#if st.vpn}
        <span class="muted">VPN</span>
        <b class="bad">This PC's internet goes through a VPN ({st.vpn}): friends outside your home can't reach your server while it's on. Turn the VPN off while you host (or, if your VPN can, leave eris-server out of it: split tunnelling).</b>
      {/if}
      {#if st.router}
        <span class="muted">Router</span>
        <b>
          {#if !st.router.on}not asked (forward the ports by hand)
          {:else if st.router.ports?.length}{st.router.kind} forwards {st.router.ports.join(' and ')}: friends can join without port forwarding{#if st.router.error}<span class="bad"> · {st.router.error}</span>{/if}
          {:else}<span class="bad">{st.router.error || 'no answer'}</span><span class="muted"> · forward TCP and UDP ports to this PC by hand, or turn on UPnP in the router</span>{/if}
        </b>
      {/if}
      {#if local && api.setPublic}
        <span class="muted">Address</span>
        <b class="pubrow">
          <input bind:value={pubDraft} placeholder={st.router?.ip ? `${st.router.ip} (from your router)` : 'your internet address or a dynamic DNS name'} />
          <button class="mini" onclick={savePublic} disabled={pubDraft === (st.settings?.public || '')}>Save</button>
          <span class="muted small">What the join link points to. Leave it empty for your internet address (from the router), or give a dynamic DNS name (like myname.ddns.net) that keeps working when the address changes. Takes effect when the server restarts.</span>
        </b>
      {/if}
      {#if st.owner_code}
        <span class="muted">Owner code</span><b>{st.owner_code} <span class="muted">(the first to join with it becomes the owner)</span></b>
      {/if}
      {#if local}<span class="muted">Data</span><b>{st.data}</b>{/if}
    </div>
    {#if api.saveSettings && sto}
      <h3>Storage</h3>
      <div class="facts">
        <span class="muted">Messages kept</span>
        <b class="numrow"><input type="number" min="0" bind:value={sto.message_retention_days} /> days <span class="muted small">(0: not stored)</span></b>
        <span class="muted">Files kept</span>
        <b class="numrow"><input type="number" min="0" bind:value={sto.file_retention_days} /> days <span class="muted small">(0: no age limit)</span></b>
        <span class="muted">Largest file</span>
        <b class="numrow"><input type="number" min="1" max={st.storage.limits?.max_file_mb || undefined} bind:value={sto.max_file_mb} /> MB{#if st.storage.limits?.max_file_mb}<span class="muted small">&nbsp;(this server's limit: {st.storage.limits.max_file_mb} MB)</span>{/if}</b>
        <span class="muted">Files in total</span>
        <b class="numrow"><input type="number" min="1" max={st.storage.limits?.max_storage_gb || undefined} bind:value={sto.max_storage_gb} /> GB{#if st.storage.limits?.max_storage_gb}<span class="muted small">&nbsp;(this server's limit: {st.storage.limits.max_storage_gb} GB)</span>{/if}
          <span class="muted small">&nbsp;· {gb(st.storage.used_bytes)} GB used; past the total, the oldest files go first</span></b>
        <span></span>
        <b><button class="mini primary" onclick={saveStorage}>{stoSaved ? 'Saved' : 'Save'}</button>{#if stoError}<span class="bad small"> {stoError}</span>{/if}</b>
      </div>
    {/if}
    {#if api.check && st.checks}
      <h3>Daily check</h3>
      <div class="facts">
        <span class="muted">Reports go to</span>
        <b><select value={st.checks.report_room} onchange={(e) => saveCheck({ report_room: Number(e.target.value) })}>
          <option value={0}>nowhere (the log only)</option>
          {#each api.rooms() as r}<option value={r.id}>{r.name}</option>{/each}
        </select> <span class="muted small">Once a day the server checks its name, disk, voice, updates and backups, and posts there when something goes wrong, and when it's fixed.</span></b>
        {#if st.checks.no_ip}
          <span class="muted">Name confirmed</span>
          <b>{#if st.checks.name_confirmed}{st.checks.name_confirmed} ({daysSince(st.checks.name_confirmed)} days ago){:else}<span class="bad">not marked yet</span>{/if}
            <button class="mini" onclick={() => saveCheck({ name_confirmed: today() })}>I confirmed it today</button>
            <span class="muted small">{st.checks.name} is a free No-IP name: confirm it at noip.com every 30 days (from day 23 there's a Confirm button); a reminder is posted from day 23.</span></b>
        {/if}
        <span class="muted">Last check</span>
        <b>{#if st.checks.last?.ran}{ago(st.checks.last.ran)}: {st.checks.last.problems?.length ? st.checks.last.problems.map((p) => p.text).join(' · ') : 'all well'}{:else}not run yet{/if}
          <button class="mini" disabled={checking} onclick={checkNow}>{checking ? 'Checking...' : 'Check now'}</button>
          {#if checkError}<span class="bad small"> {checkError}</span>{/if}</b>
      </div>
    {/if}
    {#if onjoin && !listed(st)}
      <p class="note">This server isn't in your list yet. <button class="mini primary" onclick={() => onjoin(st)}>Join it</button></p>
    {/if}
    <h3>Log</h3>
    <pre bind:this={logBox}>{lines.join('\n')}</pre>
  {/if}
</section>

<style>
  .panel { flex: 1; display: flex; flex-direction: column; gap: 12px; padding: 16px 22px; min-width: 0; overflow-y: auto; }
  header { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
  h2 { margin: 0; font-size: 18px; text-transform: none; letter-spacing: 0; color: var(--text); }
  h3 { margin: 4px 0 0; font-size: 12px; text-transform: uppercase; letter-spacing: 0.06em; color: var(--muted); }
  .grow { flex: 1; }
  .pill { display: inline-flex; align-items: center; gap: 6px; font-weight: 600; color: var(--muted); }
  .pill .dot { width: 10px; height: 10px; border-radius: 50%; background: var(--muted); }
  .pill.on { color: var(--text); }
  .pill.on .dot { background: var(--good); box-shadow: 0 0 8px var(--good); }
  .stop { background: var(--highlight); border-color: var(--highlight); font-weight: 600; }
  .facts { display: grid; grid-template-columns: max-content 1fr; gap: 6px 16px; background: var(--surface); border-radius: var(--radius); padding: 12px 16px; }
  .facts b { font-weight: 600; user-select: text; word-break: break-all; }
  .iconrow { display: flex; align-items: center; gap: 6px; }
  .iconrow img { width: 40px; height: 40px; border-radius: 12px; object-fit: cover; }
  .link { font-family: ui-monospace, monospace; font-size: 12px; }
  .mini { padding: 2px 8px; font-size: 12px; margin-left: 6px; font-family: system-ui, sans-serif; }
  .note { background: var(--surface-2); border-left: 3px solid var(--good); padding: 8px 12px; border-radius: var(--radius); margin: 0; }
  .small { font-size: 12px; }
  p { margin: 0; line-height: 1.5; }
  pre { flex: 1; min-height: 120px; overflow: auto; margin: 0; background: #10101f; border: 1px solid var(--border); border-radius: var(--radius); padding: 10px 12px; font: 12px ui-monospace, monospace; white-space: pre-wrap; user-select: text; }
  .pubrow { display: grid; grid-template-columns: 1fr auto; gap: 6px; align-items: center; }
  .pubrow input { font: inherit; font-weight: 400; }
  .pubrow .small { grid-column: 1 / -1; font-weight: 400; font-size: 12px; }
  .bad { color: var(--highlight); }
  .numrow { font-weight: 400; word-break: normal; }
  .numrow input { width: 90px; font: inherit; }
  select { font: inherit; font-weight: 400; color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: var(--radius); padding: 2px 6px; }
</style>

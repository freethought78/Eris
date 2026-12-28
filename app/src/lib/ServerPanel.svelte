<script>
  // A server's controls (server/control.go): is it running, who's on, its
  // version and updates, its recent log; Stop, Restart, Check for updates,
  // and (for the server on this PC) Start. Used for the server on this PC
  // (Host) and by owners for their server from anywhere (Server).
  //
  // api: {status(), log(), action(what), start?()}; local: it's this PC's.
  import { onDestroy } from 'svelte'
  import { front, confirm } from './windows.js'
  import { bridge } from './bridge.js'
  import { update } from './update.svelte.js'
  import { introducer } from './conn.svelte.js'

  let { api, local = false, title, onjoin = null, listed = () => true, appVersion = '', linkOf = null } = $props()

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
    if (what === 'update') bridge.checkUpdate?.()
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
    const r = await bridge.hostAddIcon?.()
    if (!r?.ok) error = r?.error || "Couldn't add the icon."
    refresh()
  }

  function copy(text) {
    front().navigator.clipboard.writeText(text)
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

  // Usage (server usage.go): what this server used, day by day.
  let use = $state(null)
  let useLoaded = false
  $effect(() => {
    if (st && api.usage && !useLoaded) {
      useLoaded = true
      api.usage().then((u) => (use = u && Array.isArray(u.days) ? u : null))
    }
  })
  const sumUsage = (ds) => ds.reduce((a, d) => ({ messages: a.messages + d.messages, file_up: a.file_up + d.file_up, file_down: a.file_down + d.file_down, voice_min: a.voice_min + d.voice_min, peak: Math.max(a.peak, d.peak_online) }), { messages: 0, file_up: 0, file_down: 0, voice_min: 0, peak: 0 })
  const mb = (b) => (b >= 1e9 ? (b / 1e9).toFixed(1) + ' GB' : (b / 1e6).toFixed(b >= 1e7 ? 0 : 1) + ' MB')
  const hours = (min) => (min >= 120 ? Math.round(min / 60) + ' person-hours' : min + ' person-minutes')

  // The join link with its secret, from our own connection to that server
  // (the server itself doesn't have it: vault.mjs). null: only by invite.
  let joinLink = $state('')
  let webLink = $state('') // the same for a browser, straight into the server
  $effect(() => {
    const base = String(st?.join_link || '')
    joinLink = base
    webLink = ''
    if (base && linkOf) linkOf(st).then((l) => ((joinLink = l === undefined ? base : l?.app || null), (webLink = l?.web || '')))
  })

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
  // Modules (server/modules.go): what the server has besides chat and voice.
  let modError = $state('')
  async function setModule(key, on) {
    modError = ''
    const want = st.modules.filter((m) => (m.key === key ? on : m.on)).map((m) => m.key)
    const r = await api.saveSettings({ modules: want })
    if (!r.ok) modError = r.error
    if (r.modules) st.modules = r.modules
  }
  // Members long gone (server/leave.go): days are counted since 1970.
  let inactiveError = $state('')
  const dayText = (d) => new Date(d * 86400000).toLocaleDateString([], { timeZone: 'UTC' })
  async function setInactive(e) {
    const days = Number(e.target.value)
    inactiveError = ''
    if (days && !confirm(`Clear out members who haven't been here for ${days} days?\n\nNobody goes in the first week: until then this page shows who would.`)) return (e.target.value = String(st.inactive.days))
    const r = await api.saveSettings({ inactive_days: days })
    if (!r.ok) return (inactiveError = r.error), (e.target.value = String(st.inactive.days))
    st.inactive = r.inactive
  }
  const gb = (b) => (b / 2 ** 30).toFixed(b < 2 ** 30 ? 2 : 1)
  // push: chat files may go for a lower total (asked once we know how many).
  async function saveStorage(push = false) {
    stoError = ''
    const n = (v) => Number(v)
    const r = await api.saveSettings({ message_retention_days: n(sto.message_retention_days), file_retention_days: n(sto.file_retention_days), max_file_mb: n(sto.max_file_mb), max_storage_gb: n(sto.max_storage_gb), push })
    if (r.push) {
      const g = r.push.bytes / 2 ** 30
      const many = r.push.files === 1 ? 'the oldest file' : `the ${r.push.files} oldest files`
      if (confirm(`To get below ${sto.max_storage_gb} GB, ${many} in the chats would be deleted now (${g >= 0.1 ? g.toFixed(1) + ' GB' : Math.max(1, Math.round(r.push.bytes / 2 ** 20)) + ' MB'}). They can't be brought back. Go on?`)) return saveStorage(true)
      return (stoError = 'Not changed.')
    }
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
        {#if update.state === 'available'}{update.version} is out: updating...
        {:else if update.state === 'downloading'}downloading {update.version}... {update.percent}%
        {:else if update.state === 'ready'}{update.version} is ready: restarting to update...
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
      {#if joinLink === null}<b>Private: people join by an invite (see Joining and invites).</b>{:else}<b class="link">{joinLink} <button class="mini" onclick={() => copy(joinLink)}>{copied ? 'Copied' : 'Copy'}</button></b>{/if}
      {#if webLink}<span class="muted">Join link for a browser</span><b class="link">{webLink} <button class="mini" onclick={() => copy(webLink)}>Copy</button></b>{/if}
      {#if st.vpn}
        <span class="muted">VPN</span>
        <b class="bad">This PC's internet goes through a VPN ({st.vpn}): friends outside your home can't reach your server while it's on. Turn the VPN off while you host (or, if your VPN can, leave eris-server out of it: split tunnelling).</b>
      {/if}
      {#if st.router}
        {@const r = st.router}
        <!-- Can friends get in? One line per step, each with what to do
             (DESIGN.md 16.23). -->
        <span class="muted">Friends getting in</span>
        <div class="checks">
          {#if !r.on}
            <div class="ck"><span class="x">–</span> The router isn't asked to open ports (turned off). Forward {(r.need || []).join(', ') || 'the ports'} to this PC by hand.</div>
          {:else}
            <div class="ck">
              {#if r.ports?.length === r.need?.length}<span class="ok">✓</span> {r.kind} opened {r.ports.join(', ')} on your router.
              {:else if r.ports?.length}<span class="warn">!</span> {r.kind} opened {r.ports.join(', ')}; {r.error}
              {:else}<span class="x">✗</span> The router didn't open the ports: {r.error || 'no answer'}. Turn on UPnP (sometimes called "UPnP IGD" or "NAT-PMP/PCP") in the router's settings, or forward {(r.need || []).join(', ')} to this PC{r.lan ? ` (${r.lan})` : ''} by hand.{/if}
            </div>
            <div class="ck">
              {#if r.ip}<span class="ok">✓</span> Your internet address is {r.ip}, one friends can reach.
              {:else if r.behind === 'provider'}<span class="x">✗</span> Your provider shares one internet address among many homes, so no router setting can let friends in over IPv4. {r.ip6 ? 'IPv6 can (below).' : 'Ask your provider for a public IPv4 address (often free or cheap), or host on a rented server.'}
              {:else if r.behind === 'router'}<span class="x">✗</span> Another router sits in front of yours (often the provider's box). Turn on UPnP on that one too, or set it to bridge mode, or forward the ports on both.
              {:else}<span class="warn">?</span> The router didn't say your internet address.{/if}
            </div>
            {#if st.link?.on}
              <div class="ck">
                {#if st.link.registered}<span class="ok">✓</span> Registered with the introducer {st.link.via}: friends who can't reach you straight get in through it (chat, files, tables and voice), with no router setup.
                {:else}<span class="warn">!</span> Not registered with the introducer {st.link.via}{st.link.error ? ` (${st.link.error})` : ''}: trying again every 20 seconds.{/if}
              </div>
            {/if}
            {#if !st.link?.on && local && !introducer.on}
              <div class="ck"><span class="x">–</span> No introducer: it's turned off (Settings, Network). Friends need one of the other ways in.</div>
            {/if}
            {#if r.ip6}
              <div class="ck">
                {#if r.open6?.length === r.need?.length}<span class="ok">✓</span> IPv6: {r.ip6}, and the router's firewall lets the server through. Friends with IPv6 can join even without the ports above.
                {:else}<span class="warn">!</span> IPv6: {r.ip6}, but {r.error6 || 'the router was not asked'}. Friends with IPv6 get in only if the router's IPv6 firewall allows it (look for "IPv6 firewall" or "inbound IPv6" in its settings).{/if}
              </div>
            {/if}
          {/if}
        </div>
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
    {#if api.saveSettings && st.modules?.length}
      <h3>Modules</h3>
      <p class="muted small">What this server has besides chat, voice and video. Each room is then given the ones it wants (its ⚙), as a tab beside Chat. One that's off isn't seen anywhere; what rooms had in it is kept.</p>
      {#each st.modules as m (m.key)}
        <label class="module"><input type="checkbox" checked={m.on} onchange={(e) => setModule(m.key, e.target.checked)} /> <span><b>{m.name}</b> <span class="muted small">{m.help}</span></span></label>
      {/each}
      {#if modError}<span class="bad small">{modError}</span>{/if}
    {/if}
    {#if api.saveSettings && sto}
      <h3>Storage</h3>
      <div class="facts">
        <span class="muted">Messages kept</span>
        <b class="numrow"><input type="number" min="0" bind:value={sto.message_retention_days} /> days <span class="muted small">(0: not stored)</span></b>
        <span class="muted">Chat files kept</span>
        <b class="numrow"><input type="number" min="0" bind:value={sto.file_retention_days} /> days <span class="muted small">(0: no age limit)</span></b>
        <span class="muted">Largest file</span>
        <b class="numrow"><input type="number" min="1" max={st.storage.limits?.max_file_mb || undefined} bind:value={sto.max_file_mb} /> MB{#if st.storage.limits?.max_file_mb}<span class="muted small">&nbsp;(this server's limit: {st.storage.limits.max_file_mb} MB)</span>{/if}</b>
        <span class="muted">Files in total</span>
        <b class="numrow"><input type="number" min="1" max={st.storage.limits?.max_storage_gb || undefined} bind:value={sto.max_storage_gb} /> GB{#if st.storage.limits?.max_storage_gb}<span class="muted small">&nbsp;(this server's limit: {st.storage.limits.max_storage_gb} GB)</span>{/if}
          <span class="muted small">&nbsp;· {gb(st.storage.used_bytes)} GB used{st.storage.kept_bytes ? `, ${gb(st.storage.kept_bytes)} GB of it in rooms' Files, which stay` : ''}; past the total, the oldest chat files go first</span></b>
        <span></span>
        <b><button class="mini primary" onclick={() => saveStorage()}>{stoSaved ? 'Saved' : 'Save'}</button>{#if stoError}<span class="bad small"> {stoError}</span>{/if}</b>
      </div>
    {/if}
    {#if api.saveSettings && st.inactive}
      <h3>Members long gone</h3>
      <p class="muted small">Eris can let go of members nobody has seen for a long time, by itself, whenever an administrator's Eris is online. Their profile, roles and chips go, and the files they sent in chat; what they wrote stays, and so does what's in rooms' Files. They can join again. Never the owner or administrators.</p>
      <div class="facts">
        <span class="muted">Clear out members not here for</span>
        <b><select value={st.inactive.days} onchange={(e) => setInactive(e)}>
          {#each [...new Set([0, 90, 180, 365, 730, st.inactive.days])].sort((a, b) => a - b) as d (d)}<option value={d}>{d ? (d % 365 ? `${d} days` : d === 365 ? 'a year' : `${d / 365} years`) : 'never'}</option>{/each}
        </select>{#if inactiveError}<span class="bad small"> {inactiveError}</span>{/if}</b>
        {#if st.inactive.days}
          <span class="muted">Within a week</span>
          <b>{#each st.inactive.soon as q (q.id)}<span class="quiet">{q.name}: last here {dayText(q.last)}, goes {dayText(q.goes)}{q.bytes ? ` (frees ${mb(q.bytes)})` : ''}</span>{:else}nobody{/each}</b>
        {/if}
      </div>
    {/if}
    {#if api.usage && use}
      <h3>Usage</h3>
      <div class="facts">
        {#each [['Today', use.days.slice(0, 1)], ['Last 7 days', use.days.slice(0, 7)], ['Last 30 days', use.days]] as [label, ds] (label)}
          {@const t = sumUsage(ds)}
          <span class="muted">{label}</span>
          <b class="usage">{t.messages} messages · {mb(t.file_up)} sent up, {mb(t.file_down)} fetched · {hours(t.voice_min)} in calls · up to {t.peak} online</b>
        {/each}
        <span class="muted">Files stored</span><b>{mb(use.stored_bytes)}</b>
      </div>
    {/if}
    {#if api.check && st.checks}
      <h3>Daily check</h3>
      <div class="facts">
        <span class="muted">Reports go to</span>
        <b><select value={st.checks.report_room} onchange={(e) => saveCheck({ report_room: Number(e.target.value) })}>
          <option value={0}>nowhere (the log only)</option>
          {#each api.rooms() as r}<option value={r.id}>{r.name}</option>{/each}
        </select> <span class="muted small">Once a day the server checks its name, disk, voice, updates and backups, and posts there when something goes wrong, and when it's fixed.</span>
          {#if !st.checks.report_room}<span class="bad small">Pick a room (a private one for you and your admins is best): until then problems go only to the server's log, where nobody sees them.</span>{/if}</b>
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
  .quiet { display: block; font-weight: normal; }
  select { font: inherit; color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: var(--radius); padding: 4px 6px; }
  .usage { font-weight: normal; }
  .invmake { display: flex; gap: 6px; flex-wrap: wrap; align-items: center; font-weight: normal; }
  .inl { display: inline-flex; gap: 6px; align-items: center; font-weight: normal; }
  .checks { display: grid; gap: 4px; font-weight: normal; }
  .ck { line-height: 1.4; }
  .ck .ok { color: var(--good); font-weight: 700; }
  .ck .x { color: var(--danger, #e66); font-weight: 700; }
  .ck .warn { color: #e6b450; font-weight: 700; }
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
  .module { display: flex; gap: 10px; align-items: baseline; justify-content: flex-start; font-size: 13px; background: var(--surface); border-radius: var(--radius); padding: 10px 16px; }
  .module input { width: auto; flex: none; margin: 0; }
</style>

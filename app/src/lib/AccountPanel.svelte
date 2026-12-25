<script>
  import { front, confirm } from './windows.js'
  // Your account (DESIGN.md 16.36): the same account on every device and
  // client, moved by one-time links; replacing its key; a recovery file.
  import { renderSVG } from 'uqr'
  import { account } from './account.svelte.js'

  let link = $state('')
  let made = $state(0) // when the link was made (it runs out after 10 minutes)
  let now = $state(Date.now())
  let busy = $state('')
  let said = $state('')
  let bad = $state(false)
  let paste = $state('')
  let file = $state(null)

  $effect(() => {
    if (!link) return
    const t = setInterval(() => (now = Date.now()), 1000)
    return () => clearInterval(t)
  })
  let left = $derived(link ? Math.max(0, 600 - Math.floor((now - made) / 1000)) : 0)
  let qr = $derived(link && left > 0 ? renderSVG(link, { border: 2 }) : '')

  const report = (r) => {
    bad = !r.joined.length
    said = r.joined.length
      ? `Signed in as your account on ${r.joined.length} server${r.joined.length > 1 ? 's' : ''}.${r.failed.length ? ' Not on: ' + r.failed.join('; ') : ''}`
      : `Not signed in anywhere: ${r.failed.join('; ') || 'it had no servers'}`
  }
  async function run(what, fn) {
    busy = what
    said = ''
    bad = false
    try {
      await fn()
    } catch (err) {
      bad = true
      said = String(err.message || err)
    } finally {
      busy = ''
    }
  }

  const makeLink = () => run('link', async () => ((link = await account.makeLink()), (made = Date.now()), (now = made)))
  const useLink = () => run('use', async () => (report(await account.useLink(paste)), (paste = '')))
  const copy = () => front().navigator.clipboard.writeText(link).then(() => (said = 'Copied.'))
  const save = () =>
    run('save', async () => {
      const a = front().document.createElement('a')
      a.href = URL.createObjectURL(await account.recoveryFile())
      a.download = 'eris-account.json'
      a.click()
      setTimeout(() => URL.revokeObjectURL(a.href), 10000)
      said = 'Saved. Keep the file somewhere only you can get to: it is your account.'
    })
  const restore = () => run('file', async () => report(await account.useFile(file)))
  const replace = () => {
    if (!confirm('Replace your account key?\n\nEvery other device and browser signed in as you is signed out, on every server, until you link it again with a new link. Recovery files saved before stop working.')) return
    run('replace', async () => {
      const r = await account.replaceKey()
      bad = !r.done.length
      said = r.done.length ? `Replaced on ${r.done.join(', ')}.${r.failed.length ? ' Not on: ' + r.failed.join('; ') : ''}` : `Not replaced: ${r.failed.join('; ') || 'no servers are connected'}`
    })
  }
</script>

<div class="pane">
  <h2>Your account</h2>
  <p class="muted small">You are one account on every device and in the browser: the same name, history and rooms everywhere, online on several at once.</p>

  <h3>Sign in on another device or in a browser</h3>
  <button class="primary" disabled={!!busy} onclick={makeLink}>{busy === 'link' ? 'Making a link...' : 'Make a sign-in link'}</button>
  {#if link && left > 0}
    <p class="warn small">Anyone who opens this link in the next {Math.floor(left / 60)}:{String(left % 60).padStart(2, '0')} becomes you. It works once. Open it yourself, never send it to anyone.</p>
    <div class="qr">{@html qr}</div>
    <div class="row"><input readonly value={link} onfocus={(e) => e.target.select()} /><button onclick={copy}>Copy</button></div>
  {:else if link}
    <p class="muted small">That link has run out: make a new one.</p>
  {/if}

  <h3>Use a link from another device</h3>
  <div class="row">
    <input bind:value={paste} placeholder="https://app.erischat.net/#link=..." spellcheck="false" />
    <button disabled={!paste.trim() || !!busy} onclick={useLink}>{busy === 'use' ? 'Signing in...' : 'Sign in'}</button>
  </div>
  <p class="muted small">This device then becomes that account, on its servers.</p>

  <h3>Recovery file</h3>
  <p class="muted small">If you lose every device you're signed in on, this file brings your account back. Anyone with it can be you: keep it safe.</p>
  <div class="row">
    <button disabled={!!busy} onclick={save}>Save a recovery file</button>
    <input type="file" accept=".json,application/json" onchange={(e) => (file = e.target.files?.[0] || null)} />
    <button disabled={!file || !!busy} onclick={restore}>{busy === 'file' ? 'Restoring...' : 'Restore'}</button>
  </div>

  <h3>Replace your key</h3>
  <p class="muted small">If a link or recovery file may have got out: a new key for your account, and every other device is signed out until you link it again.</p>
  <button class="danger" disabled={!!busy} onclick={replace}>{busy === 'replace' ? 'Replacing...' : 'Replace my key'}</button>

  {#if said}<p class={bad ? 'error' : 'muted'}>{said}</p>{/if}
</div>

<style>
  h3 { margin: 18px 0 6px; font-size: 14px; }
  .row { display: flex; gap: 8px; align-items: center; margin: 6px 0; }
  .row input:not([type='file']) { flex: 1; }
  .qr { width: 200px; background: #fff; padding: 6px; border-radius: 6px; margin: 8px 0; }
  .qr :global(svg) { width: 100%; height: auto; display: block; }
  .warn { color: var(--warn, #e0a030); }
</style>

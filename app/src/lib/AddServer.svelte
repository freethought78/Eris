<script>
  import { bridge, isWeb } from './bridge.js'
  import { join, parseLink, startPrivate, webLink } from './conn.svelte.js'

  let { onadded, oncancel, onhost = null, initial = {} } = $props()

  let address = $state(initial.address || '')
  let name = $state(initial.name || '')
  let password = $state('')
  let ownerCode = $state(initial.ownerCode || '')
  let priv = $state(false) // a new server of ours: only by invite
  let busy = $state(false)
  let error = $state('')

  async function submit(e) {
    e?.preventDefault()
    error = ''
    // The web version reaches a server by its name (port 443, server -web).
    const link = isWeb ? webLink(address, initial.invite) : parseLink(address)
    if (initial.secret && !link.secret) link.secret = initial.secret
    if (!link.address) return (error = 'Paste the join link the server owner gave you.')
    if (!name.trim()) return (error = 'Enter the name others will see.')
    busy = true
    try {
      // The link's fingerprint says which certificate is really this server's.
      await bridge.pin(link.address, link.pin)
      if (ownerCode.trim()) startPrivate(link.address, priv)
      const r = await join(link, name.trim(), password, ownerCode.trim())
      onadded({ address: link.address, pin: link.pin, token: r.token, name: r.member.name, role: r.member.role })
    } catch (err) {
      error = String(err.message || err)
    } finally {
      busy = false
    }
  }
</script>

<div class="backdrop">
  <form class="dialog" onsubmit={submit}>
    <h3>Join a server</h3>
    {#if isWeb}<label>Server <input bind:value={address} placeholder="ft.example.net" spellcheck="false" autofocus /></label>{:else}<label>Join link <input bind:value={address} placeholder="eris://myname.example.net:7300#..." spellcheck="false" autofocus /></label>{/if}
    <label>Your name <input bind:value={name} maxlength="32" /></label>
    <label>Server password <span class="muted">(if it has one)</span><input bind:value={password} type="password" /></label>
    <label>Owner code <span class="muted">(only the first time, on your own server)</span><input bind:value={ownerCode} /></label>
    {#if ownerCode.trim()}
      <fieldset>
        <legend class="muted">Who can join your server (you can change it any time)</legend>
        <label class="opt"><input type="radio" name="who" checked={!priv} onchange={() => (priv = false)} /> Public: anyone with the link</label>
        <label class="opt"><input type="radio" name="who" checked={priv} onchange={() => (priv = true)} /> Private: only people you invite</label>
      </fieldset>
    {/if}
    {#if onhost && !initial.address}<p class="muted">Or <button type="button" class="linklike" onclick={onhost}>host a server on this PC</button></p>{/if}
    {#if error}<p class="error">{error}</p>{/if}
    <div class="row">
      <button type="button" onclick={oncancel}>Cancel</button>
      <button class="primary" disabled={busy}>{busy ? 'Joining...' : 'Join'}</button>
    </div>
  </form>
</div>

<style>
  .backdrop { position: fixed; inset: 0; background: rgba(0, 0, 0, 0.55); display: grid; place-items: center; }
  .dialog { background: var(--surface); border: 1px solid var(--border); border-radius: 10px; padding: 20px; width: 380px; display: grid; gap: 12px; }
  h3 { margin: 0 0 4px; }
  label { display: grid; gap: 4px; font-size: 13px; }
  .row { display: flex; justify-content: flex-end; gap: 8px; }
  fieldset { border: 1px solid var(--border); border-radius: var(--radius); display: grid; gap: 6px; padding: 8px 10px; }
  legend { font-size: 12px; padding: 0 4px; }
  .opt { display: flex; align-items: center; }
  .opt input { width: auto; }
  p { margin: 0; font-size: 13px; }
  .linklike { background: none; border: none; padding: 0; color: var(--text); text-decoration: underline; }
</style>

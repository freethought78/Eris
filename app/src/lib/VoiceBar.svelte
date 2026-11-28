<script>
  // The panel under the rooms, like Discord's: while in a room's voice, the
  // call's controls (mute, deafen, camera, share your screen, leave); always,
  // who you are, Go Live (Play Together, on Linux) and ⚙ for settings.
  import { voice } from './voice.svelte.js'
  import { stream } from './stream.svelte.js'
  import Mic from '@lucide/svelte/icons/mic'
  import MicOff from '@lucide/svelte/icons/mic-off'
  import Headphones from '@lucide/svelte/icons/headphones'
  import HeadphoneOff from '@lucide/svelte/icons/headphone-off'
  import Video from '@lucide/svelte/icons/video'
  import VideoOff from '@lucide/svelte/icons/video-off'
  import MonitorUp from '@lucide/svelte/icons/monitor-up'
  import PhoneOff from '@lucide/svelte/icons/phone-off'
  import Gamepad from '@lucide/svelte/icons/gamepad-2'
  import Settings from '@lucide/svelte/icons/settings'
  import { menu } from './menu.svelte.js'
  import Avatar from './Avatar.svelte'

  const I = 18 // icon size

  // conn: the server shown; canHost: this PC can go live (Linux, for now).
  let { onsettings, conn, canHost = false } = $props()

  let roomName = $derived(voice.conn?.room(voice.roomId)?.name || '')

  // Your status and picture (on this server), from your name.
  let picker = $state(null)
  function meMenu(e) {
    if (!conn?.you) return
    const pick = (s) => ({ label: (conn.you.status === s ? '● ' : '') + s[0].toUpperCase() + s.slice(1) + (s === 'invisible' ? ' (look offline)' : ''), onclick: () => conn.setStatus(s) })
    menu.open(e, [pick('online'), pick('away'), pick('busy'), pick('invisible'), 'sep',
      { label: 'Change picture...', onclick: () => picker.click() },
      conn.you.avatar ? { label: 'Remove picture', onclick: () => conn.setAvatar(null).catch((err) => (voice.error = err.message)) } : null])
  }
  // A picture is shown small: anything bigger is cut square and made 256
  // pixels across before it's sent (moving GIFs go as they are).
  async function shrink(f) {
    if (f.type === 'image/gif') return f
    try {
      const img = await createImageBitmap(f)
      const side = Math.min(img.width, img.height)
      if (side <= 256 && f.size < 300_000) return f
      const c = Object.assign(document.createElement('canvas'), { width: 256, height: 256 })
      c.getContext('2d').drawImage(img, (img.width - side) / 2, (img.height - side) / 2, side, side, 0, 0, 256, 256)
      const blob = await new Promise((r) => c.toBlob(r, 'image/webp', 0.9))
      return new File([blob], 'picture.webp', { type: 'image/webp' })
    } catch {
      return f
    }
  }

  async function picked(e) {
    const f = e.target.files[0]
    e.target.value = ''
    if (f) conn.setAvatar(await shrink(f)).catch((err) => (voice.error = err.message))
  }
</script>

<div class="bar">
  {#if voice.error}<p class="err" title={voice.error}>{voice.error} <button onclick={() => (voice.error = '')}>×</button></p>{/if}
  {#if voice.state}
    <div class="call">
      <div class="where">
        <span class="status" class:ok={voice.state === 'connected'}>
          {voice.state === 'connected' ? 'In voice' : voice.state === 'connecting' ? 'Connecting...' : 'Reconnecting...'}
        </span>
        <span class="room">#{roomName} · {voice.conn?.serverName || ''}</span>
      </div>
      <div class="buttons">
        <button class:on={voice.muted} class:talk={voice.sending && !voice.muted} title={voice.muted ? 'Unmute' : voice.inputMode === 'ptt' ? 'Mute (push-to-talk: hold your key to talk)' : 'Mute'} onclick={() => voice.toggleMute()}>
          {#if voice.muted}<MicOff size={I} />{:else}<Mic size={I} />{/if}
          {#if voice.inputMode === 'ptt' && !voice.muted}<span class="ptt" class:down={voice.pttDown}>PTT</span>{/if}
        </button>
        <button class:on={voice.deafened} title={voice.deafened ? 'Undeafen' : 'Deafen (hear nobody, and mute)'} onclick={() => voice.toggleDeafen()}>
          {#if voice.deafened}<HeadphoneOff size={I} />{:else}<Headphones size={I} />{/if}
        </button>
        <button class:lit={voice.camera} title={voice.camera ? 'Turn your camera off' : 'Turn your camera on'} onclick={() => voice.toggleCamera()}>
          {#if voice.camera}<Video size={I} />{:else}<VideoOff size={I} />{/if}
        </button>
        <button class:lit={voice.sharing && !voice.game} title={voice.game ? 'Share a screen or window instead of your game' : voice.sharing ? 'Stop sharing your screen' : 'Share your screen or a window (people in the room choose to watch it)'} onclick={() => voice.toggleShare()}>
          <MonitorUp size={I} />
        </button>
        <button class="leave" title="Leave the voice" onclick={() => voice.leave()}><PhoneOff size={I} /></button>
      </div>
    </div>
  {/if}
  <div class="me">
    {#if conn?.you}
      <button class="mebtn" title="Your status and picture" onclick={meMenu} oncontextmenu={meMenu}>
        <Avatar {conn} member={{ ...conn.you, online: conn.status === 'online' && conn.you.status !== 'invisible' }} size={26} />
        <span class="name">{conn.you.name}</span>
      </button>
      <input type="file" accept="image/png,image/jpeg,image/webp,image/gif" hidden bind:this={picker} onchange={picked} />
    {/if}
    {#if canHost && conn}
      {#if stream.hosting}
        <button class="lit" title="Stop Play Together" onclick={() => stream.stopLive()}><Gamepad size={I} /></button>
      {:else}
        <button title="Go live for Play Together: low-latency game streaming; players join with their controllers" disabled={conn.status !== 'online'} onclick={() => stream.goLive(conn)}><Gamepad size={I} /></button>
      {/if}
    {/if}
    <button title="Settings: voice & video, your server, this server" onclick={onsettings}><Settings size={I} /></button>
  </div>
</div>

<style>
  .bar { margin: 8px -8px 0; padding: 8px; background: var(--bg); border-top: 1px solid var(--border); display: grid; gap: 8px; }
  .call { display: grid; gap: 6px; padding-bottom: 8px; border-bottom: 1px solid var(--border); }
  .where { display: grid; font-size: 12px; min-width: 0; }
  .status { color: var(--warn); font-weight: 600; }
  .status.ok { color: var(--good); }
  .room { color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .buttons { display: grid; grid-template-columns: repeat(5, 1fr); gap: 4px; }
  button { padding: 0; height: 32px; display: grid; place-items: center; background: var(--surface-2); min-width: 0; }
  button.on { background: var(--highlight); }
  button.lit { background: var(--good); }
  .leave { background: var(--highlight); }
  .me { display: flex; align-items: center; gap: 4px; }
  .mebtn { flex: 1; display: flex; align-items: center; gap: 8px; background: none; border: none; padding: 2px 4px; min-width: 0; width: auto !important; text-align: left; }
  .mebtn:hover { background: var(--surface-2); }
  .me .name { flex: 1; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 13px; }
  .me button { width: 34px; }
  .err { margin: 0; font-size: 12px; color: var(--highlight); display: flex; gap: 4px; align-items: flex-start; }
  .err button { background: none; padding: 0 4px; width: auto; }
  /* The mic button lights while your voice goes out; push-to-talk shows PTT. */
  .buttons button.talk { box-shadow: inset 0 -3px 0 var(--good); }
  .buttons button { position: relative; }
  .ptt { position: absolute; top: -6px; right: -6px; font-size: 8px; font-weight: 800; padding: 1px 3px; border-radius: 4px; background: var(--surface-2); color: var(--muted); }
  .ptt.down { background: var(--good); color: #102; }
</style>

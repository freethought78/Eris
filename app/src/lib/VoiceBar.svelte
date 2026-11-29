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
  import { setPicture } from './picture.svelte.js'

  const I = 18 // icon size

  // conn: the server shown; canHost: this PC can go live (Linux, for now).
  let { onsettings, conn, canHost = false } = $props()

  let roomName = $derived(voice.conn?.room(voice.roomId)?.name || '')

  // Your status and picture (on this server), from your name.
  function meMenu(e) {
    if (!conn?.you) return
    const pick = (s) => ({ label: (conn.you.status === s ? '● ' : '') + s[0].toUpperCase() + s.slice(1) + (s === 'invisible' ? ' (look offline)' : ''), onclick: () => conn.setStatus(s) })
    menu.open(e, [pick('online'), pick('away'), pick('busy'), pick('invisible'), 'sep',
      { label: 'Change picture...', onclick: async () => (voice.error = await setPicture(conn)) },
      conn.you.avatar ? { label: 'Remove picture', onclick: () => conn.setAvatar(null).catch((err) => (voice.error = err.message)) } : null])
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
        <button class:on={voice.muted} class:talk={voice.sending && !voice.muted} title={voice.muted ? 'Unmute' : voice.inputMode === 'ptt' ? 'Mute (push to talk: your key talks)' : voice.inputMode === 'ptm' ? 'Mute (push to mute: your key mutes)' : 'Mute'} onclick={() => voice.toggleMute()}>
          {#if voice.muted}<MicOff size={I} />{:else}<Mic size={I} />{/if}
          {#if voice.inputMode === 'ptt' && !voice.muted}<span class="ptt" class:down={voice.pttDown}>PTT</span>{/if}
          {#if voice.inputMode === 'ptm' && !voice.muted}<span class="ptt" class:muting={voice.pttDown}>PTM</span>{/if}
        </button>
        <button class:on={voice.deafened} title={voice.deafened ? 'Undeafen' : 'Deafen (hear nobody, and mute)'} onclick={() => voice.toggleDeafen()}>
          {#if voice.deafened}<HeadphoneOff size={I} />{:else}<Headphones size={I} />{/if}
        </button>
        <button class:lit={voice.camera} title={voice.camera ? 'Turn your camera off' : 'Turn your camera on'} onclick={() => voice.toggleCamera()}>
          {#if voice.camera}<Video size={I} />{:else}<VideoOff size={I} />{/if}
        </button>
        <button class:lit={voice.sharing} title={voice.sharing ? 'Stop sharing (controllers too)' : 'Share your screen or a window (people in the room choose to watch it)'} onclick={() => (voice.sharing && stream.hosting ? (stream.stopLive(), voice.stopGame()) : voice.toggleShare())}>
          <MonitorUp size={I} />
        </button>
        {#if canHost && conn}
          <!-- Controllers (Dev Notes #134): on a share already going, just switched on or off; otherwise Go Live (a share with controllers on). -->
          <button class:lit={stream.controllers} disabled={conn.status !== 'online'}
            title={stream.controllers ? 'Controllers off (your share goes on)' : voice.sharing ? 'Controllers on: people can ask to play what you share' : 'Go live for Play Together: share your screen with controllers on'}
            onclick={() => (stream.controllers ? stream.controllersOff() : stream.goLive(voice.conn || conn))}><Gamepad size={I} /></button>
        {/if}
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
    {/if}
    {#if canHost && conn && !voice.state}
      <!-- Outside a call: Go Live for players on the direct link (in a call, it's next to Share). -->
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
  .buttons { display: grid; grid-auto-flow: column; grid-auto-columns: 1fr; gap: 4px; }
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
  .ptt.muting { background: var(--highlight); color: #fff; }
</style>

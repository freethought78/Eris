<script>
  // The panel under the rooms, always there (Dev Notes #309, DESIGN.md 16.44):
  // mute, deafen, camera, share your screen and the phone (join the room
  // you're looking at, or leave the call), each in its own place; above them,
  // where you are or what the phone would join; below, who you are and ⚙.
  // How a button looks: faint and dashed, not now (pressing it says why);
  // solid, ready; green, on or go; red, muted or leave. Mute and deafen work
  // before joining too. PC sound and taking controllers back show only when
  // they apply.
  import ProfileDialog from './ProfileDialog.svelte'
  import { voice } from './voice.svelte.js'
  import { stream } from './stream.svelte.js'
  import Mic from '@lucide/svelte/icons/mic'
  import MicOff from '@lucide/svelte/icons/mic-off'
  import Headphones from '@lucide/svelte/icons/headphones'
  import HeadphoneOff from '@lucide/svelte/icons/headphone-off'
  import Video from '@lucide/svelte/icons/video'
  import MonitorUp from '@lucide/svelte/icons/monitor-up'
  import Phone from '@lucide/svelte/icons/phone'
  import PhoneOff from '@lucide/svelte/icons/phone-off'
  import Gamepad from '@lucide/svelte/icons/gamepad-2'
  import Music from '@lucide/svelte/icons/disc-3'
  import Settings from '@lucide/svelte/icons/settings'
  import { menu } from './menu.svelte.js'
  import { ask } from './ask.svelte.js'
  import Avatar from './Avatar.svelte'
  import { setPicture } from './picture.svelte.js'
  import { notes } from './notes.svelte.js'

  const I = 18 // icon size

  // conn: the server shown; room: the room looked at; canHost: this PC can go
  // live (Linux, for now).
  let { onsettings, conn, room = null, canHost = false } = $props()

  // A room's name with its sign: #Lobby, or the person for a direct message.
  const called = (c, r) => (!r ? '' : r.private === 'dm' ? c.roomName(r) : '#' + c.roomName(r))
  let dm = $derived(room?.private === 'dm')
  let there = $derived(room ? Object.values(conn?.voice || {}).filter((id) => id === room.id).length : 0)

  // Why the room looked at can't be joined now ('' when it can).
  let cannot = $derived(
    conn?.status !== 'online' ? "Not connected to this server: voice waits until it's back."
      : !room ? 'Open a room to join its voice.'
      : !conn.voiceOn ? 'Voice is off on this server.'
      : !room.access ? "This room is private: you can't join its voice until you're let in."
      : !conn.canIn('connect', room) ? "You can't join calls in this room: your roles here don't allow it."
      : voice.privateMode ? 'Private mode is on, and calls go straight between PCs. Turn it off in Settings, Voice & video.'
      : '')

  // What's said above the buttons.
  let here = $derived(called(voice.conn, voice.conn?.room(voice.roomId)) + (voice.conn && voice.conn !== conn ? ` · ${voice.conn.serverName}` : ''))
  let where = $derived(
    voice.state ? `${voice.state === 'connected' ? 'In voice' : voice.state === 'connecting' ? 'Connecting' : 'Reconnecting'}: ${here}${noSpeak ? ' · listening only' : ''}`
      : cannot ? (room && !room.access ? `No voice for you in ${called(conn, room)}` : 'Voice not available now')
      : dm ? `Call ${called(conn, room)}${there ? ' · in the call now' : ''}`
      : `Voice in ${called(conn, room)} · ${there ? `${there} there` : 'empty'}`)

  // A button that can't be used now still answers: why, in the corner.
  const first = (what) => `Join voice first ${what}.`
  const why = (key, what) => (!voice.state ? first(what) : voice.mayNot(key).replace(/^./, (c) => c.toUpperCase()))
  let noSpeak = $derived(voice.state ? why('speak', '') : '')
  let noCam = $derived(why('video', 'to use your camera'))
  let noShare = $derived(why('share', 'to share your screen'))
  const orSay = (why, act) => (why ? () => notes.say(why) : act)

  // A call that takes turns (Dev Notes #60): your place in the line, your
  // hand, and passing on.
  let qRoom = $derived(voice.conn?.room(voice.roomId))
  let turns = $derived(!!qRoom?.mic_queue && voice.state === 'connected')
  let line = $derived(turns ? voice.conn.queue(voice.roomId) : [])
  let place = $derived(line.indexOf(voice.conn?.you?.id)) // -1: hand down
  let runs = $derived(turns && voice.conn.runsRoom(qRoom))
  // PC sound (Dev Notes #220): in rooms that allow it, on the desktop app.
  // The server's owner can always (the owner's word, 2026-12-05).
  let pcSoundHere = $derived((!!qRoom?.pc_sound || voice.conn?.you?.role === 'owner') && voice.state !== '' && canHost)
  $effect(() => {
    if (!pcSoundHere && voice.pcSound) voice.setPcSound(false) // the room stopped allowing it
  })
  const nth = (n) => n + (n % 10 === 1 && n % 100 !== 11 ? 'st' : n % 10 === 2 && n % 100 !== 12 ? 'nd' : n % 10 === 3 && n % 100 !== 13 ? 'rd' : 'th')

  let editProfile = $state(false)

  // Your status and picture (on this server), from your name.
  function meMenu(e) {
    if (!conn?.you) return
    const names = { dnd: 'Do not disturb (no calls, no notification sounds)', invisible: 'Invisible (look offline)' }
    const pick = (s) => ({ label: (conn.you.status === s ? '● ' : '') + (names[s] || s[0].toUpperCase() + s.slice(1)), onclick: () => conn.setStatus(s) })
    menu.open(e, [pick('online'), pick('away'), pick('busy'), pick('dnd'), pick('invisible'), 'sep',
      { label: conn.you.status_text ? `Status message: ${conn.you.status_text}...` : 'Set a status message...', onclick: async () => { const t = await ask('Your status message (empty clears it):', conn.you.status_text || ''); if (t != null) conn.send({ type: 'status-text', text: t }) } },
      { label: 'Edit profile...', onclick: () => (editProfile = true) },
      { label: 'Change picture...', onclick: async () => (voice.error = await setPicture(conn)) },
      conn.you.avatar ? { label: 'Remove picture', onclick: () => conn.setAvatar(null).catch((err) => (voice.error = err.message)) } : null])
  }
</script>

{#if editProfile && conn?.you}<ProfileDialog {conn} onclose={() => (editProfile = false)} />{/if}
<div class="bar">
  <div class="call">
    <span class="where" class:ok={voice.state === 'connected'} class:wait={voice.state && voice.state !== 'connected'} title={voice.state ? where : cannot || where}>{where}</span>
    {#if voice.state && room && !cannot && !voice.isIn(conn, room.id)}
      <!-- In one room's voice, looking at another: the phone hangs up, this moves. -->
      <button class="switch" title="Leave {here} and {dm ? 'call' : 'join the voice of'} {called(conn, room)}" onclick={() => voice.join(conn, room.id)}>{dm ? 'Call' : 'Switch to'} {called(conn, room)}</button>
    {/if}
    {#if turns}
      <div class="turns">
        <span class="where-q" title="This room's call takes turns: raise your hand, and speak when you're first in line">
          {place === 0 ? "✋ You're speaking" : place > 0 ? `✋ ${nth(place + 1)} in line` : runs ? 'Taking turns (you can always speak)' : 'Taking turns'}
          {#if line.length && place !== 0} · {voice.conn.member(line[0])?.name || '?'} speaking{/if}
        </span>
        {#if place === 0}<button title="Done: the next in line speaks" onclick={() => voice.conn.queueNext(voice.roomId)}>Done</button>
        {:else if place > 0}<button title="Lower your hand" onclick={() => voice.conn.lowerHand(voice.roomId)}>Lower</button>
        {:else}<button class:off={!!noSpeak} aria-disabled={!!noSpeak} title={noSpeak || 'Raise your hand to speak'} onclick={orSay(noSpeak, () => voice.conn.raiseHand(voice.roomId))}>✋ Raise</button>{/if}
        {#if runs && line.length && place !== 0}<button title="Pass the turn on to the next in line" onclick={() => voice.conn.queueNext(voice.roomId)}>Next</button>{/if}
      </div>
    {/if}
    <div class="buttons">
      <button class:on={voice.muted && !noSpeak} class:off={!!noSpeak} aria-disabled={!!noSpeak} class:talk={voice.sending && !voice.muted} title={noSpeak ? noSpeak : voice.muted ? 'Unmute' : voice.inputMode === 'ptt' ? 'Mute (push to talk: your key talks)' : voice.inputMode === 'ptm' ? 'Mute (push to mute: your key mutes)' : 'Mute'} onclick={orSay(noSpeak, () => voice.toggleMute())}>
        {#if voice.muted || noSpeak}<MicOff size={I} />{:else}<Mic size={I} />{/if}
        {#if voice.inputMode === 'ptt' && !voice.muted && !noSpeak}<span class="ptt" class:down={voice.pttDown}>PTT</span>{/if}
        {#if voice.inputMode === 'ptm' && !voice.muted && !noSpeak}<span class="ptt" class:muting={voice.pttDown}>PTM</span>{/if}
      </button>
      <button class:on={voice.deafened} title={voice.deafened ? 'Undeafen' : 'Deafen (hear nobody, and mute)'} onclick={() => voice.toggleDeafen()}>
        {#if voice.deafened}<HeadphoneOff size={I} />{:else}<Headphones size={I} />{/if}
      </button>
      <button class:lit={voice.camera} class:off={!!noCam} aria-disabled={!!noCam} title={noCam ? noCam : voice.camera ? 'Turn your camera off' : 'Turn your camera on'} onclick={orSay(noCam, () => voice.toggleCamera())}>
        <Video size={I} /><!-- no slash when off: the button's colour says it (Dev Notes #169) -->
      </button>
      <button class:lit={voice.sharing} class:off={!!noShare} aria-disabled={!!noShare} title={noShare ? noShare : voice.sharing ? 'Stop sharing (controllers too)' : 'Share your screen or a window (people in the room choose to watch it)'} onclick={orSay(noShare, () => (voice.sharing && stream.hosting ? (stream.stopLive(), voice.stopGame()) : voice.toggleShare()))}>
        <MonitorUp size={I} />
      </button>
      {#if pcSoundHere || voice.pcSound}
        <button class:lit={voice.pcSound}
          title={voice.pcSound ? "Stop mixing your PC's sound into your voice" : "Mix your PC's sound (music, a video) into your voice. Eris's own sound is left out; it goes when your voice goes (muting stops both)."}
          onclick={() => voice.setPcSound(!voice.pcSound)}><Music size={I} /></button>
      {/if}
      {#if canHost && conn && (stream.players.length || stream.offered.length)}
        <!-- Controllers (Dev Notes #188): offered by right-clicking someone in the call; this only takes them back. -->
        <button class="lit" title={`Take your controller back from ${[...stream.players.map((p) => p.name), ...stream.offered.map((id) => conn.member(id)?.name || '?')].join(', ')} (your share goes on)`}
          onclick={() => stream.controllersOff()}><Gamepad size={I} /></button>
      {/if}
      {#if voice.state}
        <button class="leave" title="Leave the voice (your share and stream end too)" onclick={() => (stream.hosting && stream.stopLive(), voice.leave())}><PhoneOff size={I} /></button>
      {:else}
        <button class="join" class:lit={!cannot} class:off={!!cannot} aria-disabled={!!cannot} title={cannot || (dm ? `Call ${called(conn, room)}` : `Join the voice of ${called(conn, room)}`)} onclick={orSay(cannot, () => voice.join(conn, room.id))}><Phone size={I} /></button>
      {/if}
    </div>
  </div>
  <div class="me">
    {#if conn?.you}
      <button class="mebtn" title="Your status and picture" onclick={meMenu} oncontextmenu={meMenu}>
        <Avatar {conn} member={{ ...conn.you, online: conn.status === 'online' && conn.you.status !== 'invisible' }} size={26} />
        <span class="name">{conn.you.name}</span>
      </button>
    {/if}
    <button title="Settings: voice & video, your server, this server" onclick={onsettings}><Settings size={I} /></button>
  </div>
</div>

<style>
  .bar { zoom: var(--z, 1); flex: none; padding: 8px; background: var(--bg); border-top: 1px solid var(--border); display: grid; grid-template-columns: minmax(0, 1fr); gap: 8px; }
  .call { display: grid; grid-template-columns: minmax(0, 1fr); gap: 6px; padding-bottom: 8px; border-bottom: 1px solid var(--border); }
  .turns { display: flex; align-items: center; gap: 4px; font-size: 12px; }
  .where-q { flex: 1; min-width: 0; color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .turns button { height: 24px; padding: 0 8px; width: auto; font-size: 12px; }
  .where { font-size: 12px; color: var(--muted); min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .where.ok { color: var(--good); font-weight: 600; }
  .where.wait { color: var(--warn); font-weight: 600; }
  .switch { display: block; height: 26px; padding: 0 8px; font-size: 12px; text-align: left; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  /* One row while they fit; a narrow panel or a big size (Shift+wheel) makes
     more rows, never wider than the panel (Dev Notes #320). */
  .buttons { display: grid; grid-template-columns: repeat(auto-fit, minmax(26px, 1fr)); gap: 4px; }
  button { padding: 0; height: 32px; display: grid; place-items: center; background: var(--surface-2); min-width: 0; }
  button.on { background: var(--highlight); }
  button.lit { background: var(--good); color: #102; }
  button.off { background: none; border: 1px dashed var(--border); color: color-mix(in srgb, var(--muted) 60%, transparent); cursor: default; }
  button.off:hover { filter: none; }
  .leave { background: var(--highlight); }
  .me { display: flex; align-items: center; gap: 4px; }
  .mebtn { flex: 1; display: flex; align-items: center; gap: 8px; background: none; border: none; padding: 2px 0 2px 1px; min-width: 0; width: auto !important; text-align: left; }
  .mebtn:hover { background: var(--surface-2); }
  .me .name { flex: 1; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 13px; }
  .me button { width: 34px; flex: 0 1 34px; }
  .me .mebtn { flex: 1 1 0; overflow: hidden; }
  /* The mic button lights while your voice goes out; push-to-talk shows PTT. */
  .buttons button.talk { box-shadow: inset 0 -3px 0 var(--good); }
  .buttons button { position: relative; }
  .ptt { position: absolute; top: -6px; right: -6px; font-size: 8px; font-weight: 800; padding: 1px 3px; border-radius: 4px; background: var(--surface-2); color: var(--muted); }
  .ptt.down { background: var(--good); color: #102; }
  .ptt.muting { background: var(--highlight); color: #fff; }
</style>

<script module>
  const drafts = new Map() // server#room -> unsent text
  const pendings = new Map() // server#room -> files attached but not sent (Dev Notes #201)
  const tabOpen = new Map() // server#room -> the tab shown, when it isn't the chat (while the app runs)
  const tableWindows = new Map() // server#room -> when its own window last said it's open
  const tableChannel = new BroadcastChannel('eris-tables')
</script>

<!-- Plain text with its links, join links, @mentions and server emoji. -->
{#snippet seg(t)}{#each parts(t) as p}{#if p.link && ytTitle(ytId(p.link))}{@const yi = ytInfo[ytId(p.link)]}<a class="ytlink" href={p.link} target="_blank" rel="noreferrer" title={p.link}><b>{yi.title}</b>{#if yi.description}<span class="ytch">{yi.description}</span>{/if}</a>{:else if p.link}<a href={p.link} target="_blank" rel="noreferrer">{p.link}</a>{:else if p.join}<a href={p.join} title="Add this server to your list" onclick={(e) => (e.preventDefault(), window.dispatchEvent(new CustomEvent('eris-join-link', { detail: p.join })))}>{p.join}</a>{:else if p.mention}<span class="mention" class:me={p.me}>{p.mention}</span>{:else if p.emoji}<img class="cemoji" src={conn.emojiUrl(p.emoji)} alt=":{p.emoji}:" title=":{p.emoji}:" />{:else}{p.text}{/if}{/each}{/snippet}

<script>
  import { sizes, sizer } from './sizes.svelte.js'
  import { bridge } from './bridge.js'
  // A room's text chat (DESIGN.md 4.3): history that loads as you scroll up,
  // sending with Enter (Shift+Enter for a new line), files by button, drag
  // and drop or paste (pictures show in place, others as a download card),
  // and editing or deleting your own messages. A private room you can't go
  // in asks for its password, or says it's for listed members.
  import { onDestroy, tick, untrack } from 'svelte'
  import { Rate, howFar } from './update.svelte.js'
  import { watchers } from './peer.svelte.js'
  import ModuleView from './ModuleView.svelte'
  import FilesTab from './FilesTab.svelte'
  import { voice, attach } from './voice.svelte.js'
  import { notes } from './notes.svelte.js'
  import { stream } from './stream.svelte.js'
  import { menu, QUICK_EMOJI } from './menu.svelte.js'
  import { mediaInfo } from './mediainfo.js'
  import Avatar from './Avatar.svelte'
  import StreamQuality from './StreamQuality.svelte'
  import { memberActions, controllerAction } from './memberMenu.js'
  import MicOff from '@lucide/svelte/icons/mic-off'
  import EmojiPicker from './EmojiPicker.svelte'
  import { keepPack } from './packstore.js'
  import { blocks, inline, plainText } from './format.js'
  import { go } from './goto.js'
  import PollCard from './PollCard.svelte'
  import LinkPreview from './LinkPreview.svelte'
  import Volume2 from '@lucide/svelte/icons/volume-2'
  import VolumeX from '@lucide/svelte/icons/volume-x'
  import Maximize from '@lucide/svelte/icons/maximize'
  import Vote from '@lucide/svelte/icons/vote'

  let { conn, room } = $props()
  let dm = $derived(room.private === 'dm')
  // The room's tabs (DESIGN.md 16.53): the chat, and one for each module it
  // has; none at all in a room with only chat. The table's (DESIGN.md 12)
  // shows instead of the messages; the message box stays, to talk while playing.
  let tabs = $derived([['chat', 'Chat'], ...(room.access && room.table ? [['table', 'Table']] : []), ...(room.access && room.files ? [['files', 'Files']] : [])])
  let tab = $state(tabOpen.get(conn.entry.address + '#' + room.id) || 'chat')
  let showTable = $derived(tab === 'table')
  let tabFull = $state(false) // the module fills the screen (ModuleView.svelte)
  function openTab(key) {
    if (key === tab) return
    if (key === 'chat') comeIn() // what came meanwhile is under "New"
    tab = key
    if (key === 'chat') tabOpen.delete(tableKey)
    else tabOpen.set(tableKey, key)
  }
  // Tables are put in by the room's owner (Dev Notes #78); one taken away closes.
  let canChangeRoom = $derived(conn.can('rooms') || conn.canIn('tables', room) || room.owner === conn.you?.id)
  $effect(() => {
    if (!tabs.some(([k]) => k === tab)) openTab('chat')
  })
  // Files from a server's outside storage come encrypted (f.key): each is
  // fetched and decrypted once it's in view (conn.fileSrc). Big sound and
  // video wait for a click instead of downloading as you scroll past.
  const BIG = 40 * 1024 * 1024
  let wanted = $state({}) // file id -> asked for (big ones)
  function filesrc(el, f) {
    if (!f.key) {
      el.src = conn.fileUrl(f.id)
      return
    }
    let gone = false
    const io = new IntersectionObserver((seen) => {
      if (!seen.some((e) => e.isIntersecting)) return
      io.disconnect()
      conn.fileSrc(f).then(
        (u) => !gone && (el.src = u),
        (err) => !gone && (el.title = `${f.name}: ${err.message || err}`),
      )
    })
    io.observe(el)
    return { destroy: () => ((gone = true), io.disconnect()) }
  }
  const fileText = async (f) => (f.key ? (await conn.fileBlob(f)).text() : (await fetch(conn.fileUrl(f.id))).text())

  // A game pack attached to a message, kept in your own games (packstore.js).
  async function keepGame(f) {
    try {
      const pack = JSON.parse(await fileText(f))
      if (!Array.isArray(pack?.items)) throw new Error("it isn't an Eris game pack")
      pack.name ||= f.name.replace(/\.eris-game\.json$/i, '')
      await keepPack(pack)
      alert(`${pack.name} is in your own games now (a table's + Add, Set out a game).`)
    } catch (err) {
      alert(`That game pack couldn't be kept: ${err.message || err}`)
    }
  }

  // The table in a window of its own (TableWindow.svelte): as big as you like.
  // While it's open the room says so; closing it brings the table back here.
  let tableKey = $derived(conn.entry.address + '#' + room.id)
  let poppedTable = $state(false)
  // The window is a separate page (opened without a link back), so the two
  // talk over a channel: it says it's open every second, and when it closes;
  // we can ask it to show itself or close.
  const winName = () => 'eris-table-' + tableKey.replace(/[^a-z0-9]/gi, '-')
  function popTable() {
    if (tableWindows.get(tableKey) > Date.now() - 2500) return tableChannel.postMessage({ to: tableKey, do: 'focus' })
    const url = location.href.split('#')[0] + '#table?' + new URLSearchParams({ a: conn.entry.address, r: String(room.id) })
    window.open(url, winName(), 'noopener')
    tableWindows.set(tableKey, Date.now())
    poppedTable = true
    openTab('table')
  }
  function tableBack() {
    tableChannel.postMessage({ to: tableKey, do: 'close' })
    tableWindows.delete(tableKey)
    poppedTable = false
  }
  $effect(() => {
    const key = tableKey
    const hear = (e) => {
      if (e.data?.from !== key) return
      if (e.data.open) tableWindows.set(key, Date.now())
      else tableWindows.delete(key)
      poppedTable = tableWindows.has(key)
    }
    tableChannel.addEventListener('message', hear)
    // Gone quiet (closed, or it crashed): the table comes back here.
    const t = setInterval(() => {
      if (tableWindows.has(key) && tableWindows.get(key) < Date.now() - 6000) tableWindows.delete(key)
      poppedTable = tableWindows.has(key)
    }, 1000)
    poppedTable = tableWindows.has(key)
    return () => {
      tableChannel.removeEventListener('message', hear)
      clearInterval(t)
    }
  })
  let title = $derived(dm ? '@' + conn.roomName(room) : '#' + room.name)

  let text = $state('')
  let pending = $state([]) // files uploading or ready: {key, name, info, error}
  let editing = $state(null) // message id
  let editText = $state('')
  let replying = $state(null) // the message being answered
  let suggest = $state({ list: [], at: -1, i: 0 }) // @name and :emoji suggestions while typing: {key, label, img?, put}
  let emojiAt = $state(null) // {at: {x, y}, onpick}: the emoji picker open
  let password = $state('')
  let dragging = $state(false)
  let list = $state(null)
  let input = $state(null)
  let picker = $state(null)

  // The media area (Dev Notes #189, as Discord does): while you're in this
  // room's call, everyone in it has a tile (their picture, ringed green
  // while they speak, or their camera), and every share has one beside
  // them, all the same size: Watch on a share's tile shows it there, and
  // several can be watched at once. Click a tile to see only it, click
  // again (or the minimise button) to see them all. The area's height is
  // dragged and kept on this PC.
  let playingId = $derived(stream.playing?.state === 'playing' ? String(stream.playing.hostId) : '')
  const whatOf = (s) => (s.game ? 'game' : s.kind === 'window' ? 'window' : 'screen')
  let tiles = $derived(
    voice.isIn(conn, room.id)
      ? [
          ...voice.shares.map((s) => ({
            key: 's:' + s.id, kind: 'share', id: s.id, name: s.name, local: s.local, game: s.game, helper: s.helper, what: whatOf(s),
            label: s.local ? `Your ${whatOf(s)}` : `${s.name}'s ${whatOf(s)}`,
            watching: s.local || voice.isWatching(s.id),
            note: watchers.get(s.id)?.note || '',
            playingHere: s.id === playingId,
            // (Not while we play it: the game view shows it, and drawing it twice costs time.)
            track: s.local ? voice.myShare?.track || null : s.id === playingId ? null : voice.stageOf(s.id)?.track || null,
          })),
          // Only people the server has in this call: someone the voice
          // server knows of but whose sound never connected isn't in it.
          ...voice.people.filter((p) => p.local || conn.voice[Number(p.id)] === room.id).map((p) => {
            const cam = voice.tiles.find((t) => t.id === p.id)
            return { key: 'p:' + p.id, kind: 'person', id: p.id, name: p.name, local: p.local, speaking: p.speaking, muted: p.muted, label: p.local ? `${p.name} (You)` : p.name, track: cam?.track || null, mirror: !!cam?.local, camNote: p.local ? '' : voice.camNote(p.id), voiceNote: p.voiceNote || '' }
          }),
        ]
      : [],
  )
  // The videos among them (for popping out and Media info).
  let videos = $derived(tiles.filter((t) => t.track))
  let focus = $state('') // the tile shown alone ('' = all of them)
  let focused = $derived(tiles.find((t) => t.key === focus) || null)
  let shown = $derived(focused ? [focused] : tiles)
  // The tiles' size: the biggest 16:9 tiles that fit the area, all alike.
  let gridW = $state(0)
  let gridH = $state(0)
  let tileW = $derived.by(() => {
    const n = shown.length
    if (!n || !gridW || !gridH) return 0
    const gap = 8
    let best = 0
    for (let c = 1; c <= n; c++) {
      const r = Math.ceil(n / c)
      best = Math.max(best, Math.min((gridW - (c - 1) * gap) / c, ((gridH - (r - 1) * gap) / r) * (16 / 9)))
    }
    return Math.floor(best)
  })
  // A tile waiting for something says what, and for how long (DESIGN.md
  // 16.40): connecting to the sharer's PC, or the first picture.
  let liveTiles = $state({}) // tile key -> its first picture is showing
  let waitSince = $state({}) // tile key -> when its wait began
  let now = $state(Date.now())
  let waiting = $derived(tiles.filter((t) => t.kind === 'share' && !t.local && !t.playingHere && t.watching && !(t.track && liveTiles[t.key])))
  $effect(() => {
    for (const t of waiting) if (!waitSince[t.key]) waitSince[t.key] = Date.now()
    for (const k of Object.keys(waitSince)) if (!waiting.some((t) => t.key === k)) delete waitSince[k]
    if (!waiting.length) return
    const i = setInterval(() => (now = Date.now()), 1000)
    return () => clearInterval(i)
  })
  const waitedFor = (t) => Math.max(0, Math.round((now - (waitSince[t.key] || now)) / 1000))
  function watchTile(t) {
    voice.watch(t.id)
    focus = t.key // a share just watched is shown alone, as Discord does
  }
  // A share asked for from the rooms list comes to the front (Dev Notes #276).
  $effect(() => {
    const id = voice.showShare
    if (id && tiles.some((t) => t.key === 's:' + id)) {
      focus = 's:' + id
      voice.showShare = ''
    }
  })
  let stageH = $state(Number(localStorage.getItem('eris-stage-height')) || 380)
  // With only people's pictures (no camera, nothing watched), the area is
  // shorter, so the chat keeps its room; each height is dragged and kept.
  let peopleH = $state(Number(localStorage.getItem('eris-people-height')) || 170)
  // The videos above the chat, or in a panel beside it (kept on this PC).
  let side = $state(localStorage.getItem('eris-stage-side') === '1')
  let sideW = $state(Number(localStorage.getItem('eris-stage-width')) || 520)
  let showMedia = $derived(tiles.length > 0)
  function toggleSide() {
    side = !side
    try {
      localStorage.setItem('eris-stage-side', side ? '1' : '0')
    } catch {}
  }
  function startResizeX(e) {
    const x0 = e.clientX
    const w0 = sideW
    const move = (ev) => (sideW = Math.max(240, Math.min(window.innerWidth * 0.5, w0 - (ev.clientX - x0))))
    const up = () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
      try {
        localStorage.setItem('eris-stage-width', String(Math.round(sideW)))
      } catch {}
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
  }

  function startResize(e) {
    const y0 = e.clientY
    const people = !videos.length
    const h0 = people ? peopleH : stageH
    const move = (ev) => {
      const h = Math.max(people ? 100 : 140, Math.min(window.innerHeight * 0.85, h0 + ev.clientY - y0))
      if (people) peopleH = h
      else stageH = h
    }
    const up = () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
      try {
        localStorage.setItem(people ? 'eris-people-height' : 'eris-stage-height', String(Math.round(people ? peopleH : stageH)))
      } catch {}
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
  }

  // Popping a video out: its own window, to move and size apart from Eris
  // (double-click: fullscreen); it closes when that video ends.
  const popped = new Map() // key -> window
  function popOut(v) {
    const old = popped.get(v.key)
    if (old && !old.closed) return old.focus()
    const w = window.open('', 'eris-pop-' + v.key.replace(/[^a-z0-9]/gi, '-'))
    if (!w) return
    const d = w.document
    d.title = v.label + ' - Eris'
    d.body.style.cssText = 'margin:0;background:#000;height:100vh;overflow:hidden'
    const video = d.createElement('video')
    video.autoplay = true
    video.muted = true // the sound keeps playing in Eris
    video.playsInline = true
    video.style.cssText = `width:100%;height:100%;object-fit:contain;display:block${v.mirror ? ';transform:scaleX(-1)' : ''}`
    video.srcObject = new MediaStream([v.track.mediaStreamTrack ?? v.track])
    video.ondblclick = () => (d.fullscreenElement ? d.exitFullscreen() : video.requestFullscreen())
    d.body.appendChild(video)
    popped.set(v.key, w)
  }
  $effect(() => {
    const keys = new Set(videos.map((v) => v.key))
    for (const [k, w] of popped) {
      if (!keys.has(k) || w.closed) {
        if (!w.closed) w.close()
        popped.delete(k)
      }
    }
  })
  $effect(() => () => {
    for (const w of popped.values()) if (!w.closed) w.close() // leaving the room
  })

  // The watched stream's sound panel (Dev Notes #119), closed by clicking elsewhere.
  let soundOpen = $state('') // the share whose panel is open
  $effect(() => {
    if (!soundOpen) return
    const close = () => (soundOpen = '')
    window.addEventListener('click', close)
    return () => window.removeEventListener('click', close)
  })

  // Which encoder our share uses, by its everyday name.
  const encName = (n) => ({ h264_nvenc: 'NVENC', h264_vaapi: 'VA-API', h264_amf: 'AMD AMF', h264_qsv: 'Intel Quick Sync', h264_mf: 'Media Foundation' })[n] || n

  // Media info on a video (right-click it): live figures, once a second.
  let info = $state(null) // {key, lines}
  let infoTimer = 0
  function toggleInfo(v) {
    clearInterval(infoTimer)
    if (info?.key === v.key) return (info = null)
    let prev = null
    const read = async () => {
      const r = await mediaInfo(v.track, prev)
      prev = r
      // Playing this game: how long your input takes to come back (Dev Notes #176).
      const ps = voice.playStats
      if (r && ps?.in != null && v.kind === 'share' && v.id === String(stream.playing?.hostId))
        r.lines.push(['On the host', `${ps.in} ms from your input arriving to the game's controller (95% within ${ps.in95} ms)`])
      if (r && ps?.rt && v.kind === 'share' && v.id === String(stream.playing?.hostId))
        r.lines.push(['Your input to your screen', `about ${ps.rt} ms: ${ps.ping} ms there and back, ${Math.round(ps.rt - ps.ping - ps.processing)} ms for the host's next frame and encoding, ${Math.round(ps.processing)} ms here (not counting the game and your screen)`])
      if (r) info = { key: v.key, lines: r.lines }
      else info = { key: v.key, lines: [['', 'No figures for this video yet.']] }
    }
    info = { key: v.key, lines: [] }
    read()
    infoTimer = setInterval(read, 1000)
  }
  $effect(() => () => clearInterval(infoTimer))
  $effect(() => {
    if (info && !videos.some((v) => v.key === info.key)) {
      clearInterval(infoTimer)
      info = null
    }
  })
  // Right-click a tile: your own share's opens your stream's settings
  // (Dev Notes #191); a person's is their menu; a video's has Media info.
  let qualityAt = $state(null) // {x, y, key}: your stream's settings, open
  function openQuality(e, key = 's:' + conn.you?.id) {
    e.preventDefault()
    e.stopPropagation()
    qualityAt = { x: Math.max(8, Math.min(e.clientX, window.innerWidth - 400)), y: Math.max(8, Math.min(e.clientY, window.innerHeight - 260)), key }
  }
  $effect(() => {
    if (!qualityAt) return
    const close = () => (qualityAt = null)
    const t = setTimeout(() => window.addEventListener('pointerdown', close))
    return () => (clearTimeout(t), window.removeEventListener('pointerdown', close))
  })
  function tileMenu(e, t) {
    if (t.kind === 'share' && t.local) return openQuality(e, t.key)
    const m = conn.member(Number(t.id))
    menu.open(e, [
      ...(t.track ? [{ label: info?.key === t.key ? 'Hide media info' : 'Media info', onclick: () => toggleInfo(t) }, { label: 'Pop out', onclick: () => popOut(t) }] : []),
      t.kind === 'share' && t.watching ? { label: voice.streamMuted[t.id] ? 'Unmute the stream' : 'Mute the stream', onclick: () => voice.muteStream(t.id) } : null,
      t.kind === 'share' && t.watching ? { label: 'Stop watching', onclick: () => voice.unwatch(t.id) } : null,
      ...(t.kind === 'person' && m ? [t.track ? 'sep' : null, ...memberActions(conn, m)] : []),
    ])
  }

  // Which tile is fullscreen, if any: no hover hint over it (Dev Notes #204).
  let fullTile = $state(false)
  let fullKey = $state('') // (its key, when it's a tile)
  $effect(() => {
    const f = () => ((fullTile = !!document.fullscreenElement), (fullKey = document.fullscreenElement?.dataset?.tile || ''))
    document.addEventListener('fullscreenchange', f)
    return () => document.removeEventListener('fullscreenchange', f)
  })

  // A tile left without a picture (the stream was left, a camera turned off)
  // mustn't go on filling the screen (Dev Notes #333, DESIGN.md 16.59). One
  // still being watched may be reconnecting: it gets a while.
  $effect(() => {
    const t = fullKey && shown.find((v) => v.key === fullKey)
    if (!fullKey || t?.track) return
    const id = setTimeout(() => document.fullscreenElement?.dataset?.tile && document.exitFullscreen(), t?.watching ? 10000 : 0)
    return () => clearTimeout(id)
  })

  function full(el) {
    if (document.fullscreenElement) document.exitFullscreen()
    else el?.requestFullscreen()
  }

  let preview = $state(null) // image url shown large

  let chat = $derived(conn.chat[room.id])
  let messages = $derived(chat?.messages || [])
  let staff = $derived(conn.canIn('messages', room))
  let uploading = $derived(pending.some((p) => !p.info && !p.error))

  // Entering a room (Dev Notes #147, #148): it opens at the newest message
  // (no remembered scroll position), and messages after the last one you
  // had read get a "New" line above them, until you type, click in the chat
  // or leave.
  let newFrom = $state(0) // the last message read before coming in (0: no line)
  // For the first moments in a room, while pictures and cards load and
  // change its height, it stays at the newest message (and doesn't load
  // older ones), unless you scroll yourself.
  let settleUntil = 0
  const settling = () => Date.now() < settleUntil
  const yours = () => (settleUntil = 0) // you scrolled, clicked or pressed a key in the list
  const seenNew = () => (newFrom = 0)

  // Load the room when it's shown (and after a reconnect cleared it).
  $effect(() => {
    if (room.access && !conn.chat[room.id]) conn.loadMore(room.id).then(() => toBottom())
  })

  // Staying at the bottom (Dev Notes #124): whether you are there is kept
  // as you scroll, and while you are, anything that changes the chat's
  // height (a new message, a picture, video or YouTube card loading, a
  // reaction, the videos or the typing line resizing it) keeps you
  // there. Scrolled up, a "Newest" button takes you back down.
  let atBottom = $state(true)
  let pinning = 0
  // Coming into a room (each room has its own chat: App keys it by room).
  $effect.pre(() => {
    room.id
    untrack(comeIn)
  })
  function comeIn() {
    newFrom = conn.read[room.id] || 0
    atBottom = true
    settleUntil = Date.now() + 2000
    toBottom()
  }
  function pin() {
    if (!list || pinning) return
    pinning = requestAnimationFrame(() => {
      pinning = 0
      if (list && atBottom) list.scrollTop = list.scrollHeight
    })
  }
  $effect(() => {
    messages.length
    if (atBottom) toBottom()
    if (document.hasFocus() && tab === 'chat') conn.markRead(room.id)
  })
  $effect(() => {
    if (!list) return
    const el = list
    const again = () => {
      if (settling()) atBottom = true
      if (atBottom) pin()
    }
    // Each message is watched for growing too: a picture gets its height
    // when its size is known, before its load event, with nothing else said.
    const ro = new ResizeObserver(again)
    ro.observe(el)
    for (const c of el.children) ro.observe(c)
    const mo = new MutationObserver((list) => {
      for (const m of list) for (const n of m.addedNodes) if (n.parentNode === el && n.nodeType === 1) ro.observe(n)
      again()
    })
    mo.observe(el, { childList: true, subtree: true }) // messages and their parts coming and going
    el.addEventListener('load', again, true) // pictures (load doesn't bubble: caught on the way down)
    el.addEventListener('loadedmetadata', again, true) // videos and audio players
    return () => {
      ro.disconnect()
      mo.disconnect()
      el.removeEventListener('load', again, true)
      el.removeEventListener('loadedmetadata', again, true)
    }
  })

  // Shift+wheel sizes the chat (sizes.svelte.js): at the bottom it stays
  // there; scrolled up, what's at the top of the view stays in view. (Runs
  // before the new size is drawn.)
  $effect.pre(() => {
    const z = sizes.chat
    untrack(() => {
      if (!list) return
      if (atBottom) return void toBottom()
      const top = list.getBoundingClientRect().top
      const kept = [...list.children].find((c) => c.getBoundingClientRect().bottom > top)
      const was = kept?.getBoundingClientRect().top
      tick().then(() => list && kept && (list.scrollTop += (kept.getBoundingClientRect().top - was) / z))
    })
  })

  async function toBottom() {
    await tick()
    atBottom = true
    if (list) list.scrollTop = list.scrollHeight
    if (tab === 'chat') conn.markRead(room.id) // (not while another tab hides them)
  }

  // Only scrolling up leaves the bottom: content growing under us (a picture
  // posted, its size arriving) also fires this, and must keep us there.
  let lastTop = 0
  async function scrolled() {
    if (settling()) return pin()
    if (list) {
      if (list.scrollTop + list.clientHeight >= list.scrollHeight - 40) atBottom = true
      else if (list.scrollTop < lastTop - 2) atBottom = false
      lastTop = list.scrollTop
    }
    if (!list || list.scrollTop > 60 || chat?.done || chat?.loading) return
    const before = list.scrollHeight
    await conn.loadMore(room.id)
    await tick()
    list.scrollTop += list.scrollHeight - before
  }

  function send() {
    if (uploading) return
    const files = pending.filter((p) => p.info).map((p) => p.info.id)
    if (!text.trim() && files.length === 0) return
    const why = conn.cantSay(room) // (nothing is sent that couldn't be locked; what's typed stays)
    if (why) return (conn.error = why)
    conn.sendMessage(room.id, text, files, replying?.id)
    text = ''
    replying = null
    for (const p of pending) if (p.thumb) URL.revokeObjectURL(p.thumb)
    pending = []
    atBottom = true
  }

  function keydown(e) {
    if (suggest.list.length) {
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault()
        const n = suggest.list.length
        suggest.i = (suggest.i + (e.key === 'ArrowDown' ? 1 : n - 1)) % n
        return
      }
      if (e.key === 'Enter' || e.key === 'Tab') {
        e.preventDefault()
        choose(suggest.list[suggest.i])
        return
      }
      if (e.key === 'Escape') {
        suggest = { list: [], at: -1, i: 0 }
        return
      }
    }
    if (e.key === 'Escape' && replying) {
      replying = null
      return
    }
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault()
      send()
    } else if (e.key === 'ArrowUp' && !text) {
      const mine = [...messages].reverse().find((m) => m.member_id === conn.you?.id)
      if (mine) startEdit(mine)
    }
  }

  // addFiles uploads files and keeps them above the box (pictures with a
  // small preview) until you send, so you can add words first (Dev Notes
  // #66: a pasted picture used to go at once). Enter or Send sends them
  // with whatever is typed; × takes one off. A file that fails stays shown
  // with its error.
  const NO_FILES = "You can't attach files in this room: your roles here don't allow it."
  let mayAttach = $derived(conn.canIn('attach', room))
  async function addFiles(files) {
    if (!mayAttach) return notes.say(NO_FILES)
    const batch = files.map((f) => ({ key: Math.random(), name: f.name, info: null, error: '', thumb: /^image\//.test(f.type) ? URL.createObjectURL(f) : '' }))
    pending = [...pending, ...batch]
    input?.focus()
    await Promise.all(
      files.map(async (f, i) => {
        try {
          const rate = new Rate()
          let last = 0
          const info = await conn.upload(f, (step, done, total) => {
            if (step === 'sending') rate.sample(done)
            const now = performance.now()
            if (now - last < 250 && done < total) return // (a few updates a second)
            last = now
            pending = pending.map((x) => (x.key === batch[i].key ? { ...x, step, done, total, speed: rate.speed } : x))
          }, null, room.id)
          pending = pending.map((x) => (x.key === batch[i].key ? { ...x, info } : x))
        } catch (err) {
          console.error(`upload failed: ${f.name} (${f.size} bytes): ${err.message}`)
          pending = pending.map((x) => (x.key === batch[i].key ? { ...x, error: err.message } : x))
        }
      }),
    )
  }

  // The drop overlay (Dev Notes #200): shown only while files from outside
  // are dragged over the chat, and gone as soon as they aren't: a drop, a
  // drag back out of the window, or no drag seen for a moment (a drag can
  // end without telling the page, when it's quick or goes back to where it
  // came from).
  let dragSeen = 0
  function dragOver(e) {
    if (!e.dataTransfer?.types?.includes('Files')) return
    e.preventDefault()
    if (!room.access || tab === 'files') return // (the Files tab takes its own)
    dragging = true
    clearTimeout(dragSeen)
    dragSeen = setTimeout(() => (dragging = false), 400)
  }
  function dragLeave(e) {
    if (!e.relatedTarget || !e.currentTarget.contains(e.relatedTarget)) {
      clearTimeout(dragSeen)
      dragging = false
    }
  }

  function drop(e) {
    e.preventDefault()
    clearTimeout(dragSeen)
    dragging = false
    if (room.access && tab !== 'files' && e.dataTransfer?.files?.length) addFiles([...e.dataTransfer.files])
  }

  // Pasting files: pictures come with the paste itself; files copied in a
  // file manager arrive as file:// links, which the main process reads
  // (main/contextmenu.js). The right-click menu's Paste adds them too.
  const asFiles = (list) => list.map((f) => new File([f.data], f.name, { type: f.type }))
  function paste(e) {
    const files = [...(e.clipboardData?.files || [])]
    if (files.length) {
      e.preventDefault()
      addFiles(files)
      return
    }
    const types = [...(e.clipboardData?.types || [])]
    const plain = e.clipboardData?.getData('text/plain') || ''
    if ((types.includes('text/uri-list') || /^file:\/\//m.test(plain))) {
      e.preventDefault()
      bridge.clipboardFiles().then((list) => {
        if (list.length) addFiles(asFiles(list))
        else if (plain) document.execCommand('insertText', false, plain)
      })
    }
  }
  $effect(() =>
    bridge.onPasteFiles?.((list) => {
      if (document.activeElement === input) addFiles(asFiles(list))
    }),
  )

  // What's typed but not sent stays with its room (on this PC, while the
  // app runs) when you look at another room and come back. This chat is
  // made afresh for each room (App.svelte), so it's kept as it's typed and
  // put back when the room's chat is made again.
  const draftKey = conn.entry.address + '#' + room.id
  text = drafts.get(draftKey) || ''
  const keepDraft = () => (text ? drafts.set(draftKey, text) : drafts.delete(draftKey))
  $effect(() => {
    text // (saved whenever it changes)
    keepDraft()
  })
  // Files attached but not sent stay with the room too (Dev Notes #201),
  // uploads already made included.
  pending = pendings.get(draftKey) || []
  $effect(() => {
    if (pending.length) pendings.set(draftKey, pending)
    else pendings.delete(draftKey)
  })
  onDestroy(keepDraft) // and as the chat closes, however soon after typing

  // Who's typing here, for the line above the box (names, while fresh).
  let typingNow = $state(Date.now())
  $effect(() => {
    const t = setInterval(() => (typingNow = Date.now()), 1000)
    return () => clearInterval(t)
  })
  let typers = $derived(
    Object.entries(conn.typing[room.id] || {})
      .filter(([, until]) => until > typingNow)
      .map(([id]) => conn.member(Number(id))?.name)
      .filter(Boolean),
  )

  // @mentions: typing @ and the start of a name offers the members it fits;
  // Enter, Tab or a click puts the name in.
  function typed() {
    seenNew()
    if (text.trim()) conn.sendTyping(room.id)
    const caret = input?.selectionStart ?? text.length
    if (/(^|\s):[a-z0-9_+-]{2,32}$/i.test(text.slice(0, caret))) return void emojiSuggest(caret)
    // After @: the start of a name, spaces included (names can have them).
    const m = /(^|\s)@([^@\n]{0,32})$/u.exec(text.slice(0, caret))
    if (!m || (m[2].includes(' ') && !conn.members.some((x) => x.name.toLowerCase().startsWith(m[2].toLowerCase())))) {
      suggest = { list: [], at: -1, i: 0 }
      return
    }
    const q = m[2].toLowerCase()
    const list = [...conn.members.filter((x) => x.id !== conn.you?.id && x.name.toLowerCase().startsWith(q)).map((x) => x.name), ...('everyone'.startsWith(q) && !dm ? ['everyone'] : [])].slice(0, 6)
    suggest = { list: list.map((n) => ({ key: n, label: '@' + n, put: '@' + n + ' ' })), at: caret - m[2].length - 1, i: 0 }
  }

  // Emoji by name: ":" and two or more letters offer the emoji they fit
  // (the server's own first); a pick puts the emoji in.
  let emojiNames = null
  const ALIAS = { smile: '😄', heart: '❤️', '+1': '👍', thumbsup: '👍', '-1': '👎', thumbsdown: '👎', joy: '😂', lol: '😂', laughing: '😆', rofl: '🤣', fire: '🔥', ok: '👌', cry: '😢', sob: '😭', thinking: '🤔', eyes: '👀', tada: '🎉', wave: '👋', pray: '🙏', clap: '👏', skull: '💀', shrug: '🤷', wink: '😉', sweat_smile: '😅', heart_eyes: '😍', sunglasses: '😎', poop: '💩', check: '✅', x: '❌', rocket: '🚀', party: '🥳', hug: '🤗', facepalm: '🤦' }
  async function emojiSuggest(caret) {
    const m = /(^|\s):([a-z0-9_+-]{2,32})$/i.exec(text.slice(0, caret))
    if (!m) return false
    if (!emojiNames) {
      // (the same emoji data as the picker's: one copy in the app, not two)
      const data = (await import('unicode-emoji-json/data-by-group.json')).default
      emojiNames = [...Object.entries(ALIAS).map(([slug, e]) => ({ e, slug })), ...data.flatMap((g) => g.emojis.map((v) => ({ e: v.emoji, slug: v.slug })))]
    }
    const q = m[2].toLowerCase()
    const custom = conn.emoji.filter((x) => x.name.includes(q)).sort((a, b) => b.name.startsWith(q) - a.name.startsWith(q))
    const starts = emojiNames.filter((x) => x.slug.startsWith(q))
    const has = emojiNames.filter((x) => !x.slug.startsWith(q) && x.slug.includes(q))
    const seen = new Set()
    const std = [...starts, ...has].filter((x) => !seen.has(x.e) && seen.add(x.e))
    const list = [...custom.map((x) => ({ key: 'c:' + x.name, label: `:${x.name}:`, img: conn.emojiUrl(x.name), put: `:${x.name}: ` })), ...std.map((x) => ({ key: x.e, label: `${x.e}  :${x.slug}:`, put: x.e + ' ' }))].slice(0, 8)
    // Still the same text? (the data loads the first time)
    if (text.slice(0, input?.selectionStart ?? text.length) !== text.slice(0, caret)) return true
    suggest = { list, at: caret - m[2].length - 1, i: 0 }
    return true
  }

  function choose(item) {
    const caret = input?.selectionStart ?? text.length
    const at = suggest.at >= 0 ? suggest.at : caret
    text = text.slice(0, at) + item.put + text.slice(caret)
    suggest = { list: [], at: -1, i: 0 }
    const pos = at + item.put.length
    requestAnimationFrame(() => (input?.focus(), input?.setSelectionRange(pos, pos)))
  }

  // Mention from elsewhere (a member's right-click menu).
  $effect(() => {
    const h = (e) => {
      text = (text && !text.endsWith(' ') ? text + ' ' : text) + '@' + e.detail + ' '
      requestAnimationFrame(() => input?.focus())
    }
    window.addEventListener('eris-mention', h)
    return () => window.removeEventListener('eris-mention', h)
  })

  function reply(m) {
    replying = m
    requestAnimationFrame(() => input?.focus())
  }

  function react(m, emoji) {
    const mine = m.reactions?.find((r) => r.emoji === emoji)?.members.includes(conn.you?.id)
    conn.react(m.id, emoji, !mine)
  }

  // Going to a message (a link, a search result, a pin, a reply): older
  // messages load until it's there.
  async function goto(id) {
    settleUntil = 0
    for (let n = 0; n < 60 && !document.getElementById('msg-' + id); n++) {
      const c = conn.chat[room.id]
      if (c?.loading) {
        await new Promise((r) => setTimeout(r, 100))
        continue
      }
      if (c?.done) break
      await conn.loadMore(room.id)
      await tick()
    }
    if (!document.getElementById('msg-' + id)) return (conn.error = "That message isn't there any more.")
    atBottom = false
    jump(id)
  }
  function takeGo() {
    if (go.msg && go.room === room.id) {
      const id = go.msg
      go.msg = 0
      goto(id)
    }
  }
  $effect(() => {
    untrack(takeGo)
    window.addEventListener('eris-goto', takeGo)
    return () => window.removeEventListener('eris-goto', takeGo)
  })

  // Search and pins: a panel beside the messages.
  let finder = $state(null) // {kind: 'search' | 'pins', q, all, list, busy, done}
  async function find() {
    const f = finder
    if (!f) return
    if (f.kind === 'search' && !f.q.trim()) return (f.list = [], (f.done = false))
    f.busy = true
    const list = f.kind === 'pins' ? await conn.pins(room.id) : await conn.search(f.q, f.all ? 0 : room.id)
    if (finder !== f) return
    f.list = list
    f.busy = false
    f.done = true
  }
  function openFinder(kind) {
    if (finder?.kind === kind) return (finder = null)
    finder = { kind, q: '', all: false, list: [], busy: false, done: false }
    if (kind === 'pins') find()
  }
  $effect(() => {
    conn.pinsChanged
    if (untrack(() => finder?.kind === 'pins')) untrack(find)
  })
  function openResult(r) {
    if (r.room_id === room.id) goto(r.id)
    else window.dispatchEvent(new CustomEvent('eris-join-link', { detail: conn.messageLink(r.room_id, r.id) }))
  }
  let canPin = $derived(dm || conn.canIn('messages', room) || canChangeRoom)

  function jump(id) {
    const el = document.getElementById('msg-' + id)
    if (!el) return
    el.scrollIntoView({ block: 'center', behavior: 'smooth' })
    el.classList.add('flash')
    setTimeout(() => el.classList.remove('flash'), 1200)
  }

  function msgMenu(e, m) {
    if (!m.id) return
    const mine = m.member_id === conn.you?.id
    const sel = window.getSelection()?.toString()
    menu.open(e, [
      { emojis: QUICK_EMOJI, onpick: (em) => react(m, em) },
      { label: 'More reactions...', onclick: () => moreReactions(e, m) },
      { label: 'Reply', onclick: () => reply(m) },
      sel ? { label: 'Copy selection', onclick: () => navigator.clipboard.writeText(sel) } : null,
      m.text ? { label: 'Copy text', onclick: () => navigator.clipboard.writeText(m.text) } : null,
      mine ? { label: 'Edit', onclick: () => startEdit(m) } : null,
      { label: 'Copy message link', onclick: () => navigator.clipboard.writeText(conn.messageLink(room.id, m.id)) },
      canPin ? { label: m.pinned ? 'Unpin' : 'Pin to the room', onclick: () => conn.pin(m.id, !m.pinned) } : null,
      mine || staff ? 'sep' : null,
      mine || staff ? { label: 'Delete message...', danger: true, onclick: () => remove(m) } : null,
    ])
  }

  function moreReactions(e, m) {
    emojiAt = { at: { x: e.clientX + 176, y: e.clientY }, onpick: (em) => react(m, em) }
  }

  // The emoji button beside Send: the picker, putting the emoji where you type.
  function emojiButton(e) {
    const r = e.currentTarget.getBoundingClientRect()
    const caret = input?.selectionStart ?? text.length
    emojiAt = {
      at: { x: r.right, y: r.top },
      onpick: (em) => {
        text = text.slice(0, caret) + em + text.slice(caret)
        const pos = caret + em.length
        requestAnimationFrame(() => (input?.focus(), input?.setSelectionRange(pos, pos)))
      },
    }
  }

  const who = (ids) => ids.map((id) => conn.member(id)?.name || '?').join(', ')

  // The edit box gets the cursor, at the end (Dev Notes #150).
  function focusEnd(el) {
    requestAnimationFrame(() => {
      el.focus()
      el.selectionStart = el.selectionEnd = el.value.length
    })
  }

  function startEdit(m) {
    editing = m.id
    editText = m.text
  }

  function saveEdit(m) {
    if (editText.trim() !== m.text) conn.editMessage(m.id, editText)
    editing = null
  }

  function remove(m) {
    if (confirm('Delete this message' + (m.files.length ? ' and its files' : '') + '?')) conn.deleteMessage(m.id)
  }

  function unlock(e) {
    e.preventDefault()
    conn.error = ''
    if (password) conn.unlock(room.id, password)
    password = ''
  }

  // Text with web links made clickable (they open in the browser).
  function parts(t) {
    const out = []
    let last = 0
    // Names after @ are matched whole, longest first (they can have spaces).
    const names = [...conn.members.map((x) => x.name), 'everyone'].sort((a, b) => b.length - a.length)
    for (const m of t.matchAll(/https?:\/\/[^\s<>"]+[^\s<>".,;:!?)\]]|eris:\/\/[^\s<>"]+[^\s<>".,;:!?)\]]|@|:[a-z0-9_]{2,32}:/gu)) {
      if (m[0][0] === ':' && m[0].length > 1) {
        // The server's own emoji, :name:
        const name = m[0].slice(1, -1)
        if (m.index < last || !conn.emoji.some((x) => x.name === name)) continue
        if (m.index > last) out.push({ text: t.slice(last, m.index) })
        out.push({ emoji: name })
        last = m.index + m[0].length
        continue
      }
      if (m[0] === '@') {
        if (m.index < last) continue
        const rest = t.slice(m.index + 1).toLowerCase()
        const name = names.find((n) => rest.startsWith(n.toLowerCase()) && !/[\p{L}\p{N}_]/u.test(rest[n.length] || ''))
        if (!name) continue
        const me = (conn.you && name.toLowerCase() === conn.you.name.toLowerCase()) || name === 'everyone'
        if (m.index > last) out.push({ text: t.slice(last, m.index) })
        out.push({ mention: '@' + t.slice(m.index + 1, m.index + 1 + name.length), me })
        last = m.index + 1 + name.length
        continue
      }
      if (m.index > last) out.push({ text: t.slice(last, m.index) })
      // A server's join link: clicking it offers to add that server (Dev Notes #92).
      out.push(m[0].startsWith('eris:') ? { join: m[0] } : { link: m[0] })
      last = m.index + m[0].length
    }
    if (last < t.length) out.push({ text: t.slice(last) })
    return out
  }

  // A message line by line: a line of nothing but emoji (and spaces) is
  // shown three times as big; emoji among words stay the text's size.
  const EMOJI_ONLY = /^(?:\p{Extended_Pictographic}|\p{Emoji_Modifier}|\p{Regional_Indicator}|[\u200D\uFE0F\u20E3]|[#*0-9]\uFE0F?\u20E3|\s)+$/u
  const HAS_EMOJI = /\p{Extended_Pictographic}|\p{Regional_Indicator}|\u20E3/u
  // With formatting (format.js): code blocks and quotes are blocks of their
  // own; nl says a line break goes before a line.
  function lines(t) {
    const bs = blocks(t)
    const block = (b) => b && (b.code !== undefined || b.quote)
    return bs.map((b, i) => {
      if (b.code !== undefined) return b
      const own = b.text.replace(/:([a-z0-9_]{2,32}):/g, (m, n) => (conn.emoji.some((x) => x.name === n) ? '\u{1F600}' : m)) // the server's own emoji count too
      const big = !b.quote && !!b.text.trim() && EMOJI_ONLY.test(own) && HAS_EMOJI.test(own)
      const gap = !b.quote && !b.text && (block(bs[i - 1]) || block(bs[i + 1]))
      return { ...b, big, gap, nl: i > 0 && !b.quote && !block(bs[i - 1]) }
    })
  }
  // A spoiler shows what it hides when clicked.
  const reveal = (e) => e.currentTarget.classList.contains('sp') && e.currentTarget.classList.add('shown')

  // YouTube links: a preview (its picture and ▶) that plays in the chat
  // when clicked (YouTube's privacy-enhanced player).
  function youtube(t) {
    const out = []
    for (const m of (t || '').matchAll(/https?:\/\/(?:www\.|m\.)?(?:youtube\.com\/(?:watch\?(?:[^\s]*&)?v=|shorts\/|live\/|embed\/)|youtu\.be\/)([A-Za-z0-9_-]{11})([^\s]*)/g)) {
      const start = /[?&#]t=(\d+)/.exec(m[2])?.[1]
      if (!out.some((x) => x.id === m[1])) out.push({ id: m[1], start: start ? Number(start) : 0 })
    }
    return out.slice(0, 3)
  }
  let playing = $state({}) // message id + video id -> playing
  // A video's title and channel (Dev Notes #228), read by this app from
  // YouTube itself like any link preview, and only when previews are on.
  // Shown in place of the link's address in the message (Dev Notes #228).
  // (Asked once each; state isn't changed while drawing, only when it comes.)
  let ytInfo = $state({}) // video id -> {title, description}
  const ytAsked = new Set()
  function ytId(url) {
    return /^https?:\/\/(?:www\.|m\.)?(?:youtube\.com\/(?:watch\?(?:[^\s]*&)?v=|shorts\/|live\/|embed\/)|youtu\.be\/)([A-Za-z0-9_-]{11})/.exec(url || '')?.[1] || ''
  }
  function ytTitle(id) {
    if (!showPreviews || !id) return null
    if (!ytAsked.has(id)) {
      ytAsked.add(id)
      conn.preview('https://www.youtube.com/watch?v=' + id).then((p) => p?.title && (ytInfo[id] = p))
    }
    return ytInfo[id]
  }

  // Link previews (not YouTube's: those play here), up to two a message,
  // unless switched off in Settings, Appearance. A link in <angle brackets>
  // gets none, as on Discord.
  const showPreviews = (() => {
    try {
      return localStorage.getItem('eris-previews') !== 'off'
    } catch {
      return true
    }
  })()
  function previewLinks(t) {
    if (!showPreviews || !t) return []
    const out = []
    const bare = blocks(t).filter((b) => b.code === undefined).map((b) => b.text.replace(/`[^`\n]+`|\|\|.+?\|\|/g, '')).join('\n')
    for (const m of bare.matchAll(/(<)?(https?:\/\/[^\s<>"]+[^\s<>".,;:!?)\]])(>)?/g)) {
      if (m[1] && m[3]) continue
      if (/^https?:\/\/(?:www\.|m\.)?(?:youtube\.com|youtu\.be)\//.test(m[2])) continue
      if (!out.includes(m[2])) out.push(m[2])
    }
    return out.slice(0, 2)
  }

  // Making a poll: the ballot box button beside the message box (Dev Notes #157).
  let pollDraft = $state(null) // {question, options, multi}
  function sendPoll() {
    const p = pollDraft
    const options = p.options.map((o) => o.trim()).filter(Boolean)
    if (!p.question.trim() || options.length < 2) return (conn.error = 'A poll needs a question and at least two answers.')
    conn.sendPoll(room.id, { question: p.question.trim(), options, multi: p.multi, hidden: !!p.hidden })
    pollDraft = null
    atBottom = true
  }

  const isImage = (f) => /^image\/(png|jpeg|gif|webp)$/.test(f.type)
  const isAudio = (f) => /^audio\/(mpeg|mp3|ogg|wav|x-wav|wave|mp4|x-m4a|aac|flac|x-flac|webm|opus)$/.test(f.type)
  const isVideo = (f) => /^video\/(mp4|webm|ogg)$/.test(f.type)
  const size = (n) => (n < 1024 ? `${n} B` : n < 1 << 20 ? `${(n / 1024).toFixed(0)} KB` : `${(n / (1 << 20)).toFixed(1)} MB`)

  function when(ms) {
    const d = new Date(ms)
    const t = d.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })
    return d.toDateString() === new Date().toDateString() ? t : `${d.toLocaleDateString()} ${t}`
  }

  // A message starts a new group when someone else wrote the one before, or
  // it was more than 5 minutes ago.
  const starts = (i) => i === 0 || messages[i - 1].member_id !== messages[i].member_id || messages[i].at - messages[i - 1].at > 5 * 60 * 1000
</script>

{#snippet infoBox()}
  <div class="info" role="presentation" onclick={() => toggleInfo({ key: info.key })}>
    {#each info.lines as [k, val]}<div><span class="k">{k}</span> {val}</div>{/each}
  </div>
{/snippet}

{#snippet tileBar(t)}
  <div class="stagebar" role="presentation" onclick={(e) => e.stopPropagation()} ondblclick={(e) => e.stopPropagation()}>
    {#if t.kind !== 'person'}<span class="tlabel">{t.label}</span>{/if}
    <span class="grow"></span>
    {#if t.kind === 'share' && !t.local && t.watching}
      <button title={voice.streamMuted[t.id] ? 'Unmute this stream' : 'Mute this stream'} aria-label={voice.streamMuted[t.id] ? 'Unmute this stream' : 'Mute this stream'} class:on={voice.streamMuted[t.id]} onclick={() => voice.muteStream(t.id)}>{#if voice.streamMuted[t.id]}<VolumeX size={15} />{:else}<Volume2 size={15} />{/if}</button>
      <button title="The stream's sound: volume and evening-out" class:on={soundOpen === t.id} onclick={() => (soundOpen = soundOpen === t.id ? '' : t.id)}>{voice.streamMuted[t.id] ? 'Muted' : `${Math.round(voice.streamVolume(t.id) * 100)}%`}</button>
      <button title="Stop watching" onclick={() => (voice.unwatch(t.id), focus === t.key && (focus = ''))}>Stop watching</button>
    {/if}
    {#if t.kind === 'share' && t.local}
      <button title="Your stream's settings (or right-click your preview)" onclick={(e) => openQuality(e)}>⚙</button>
      <button onclick={() => (t.game ? voice.stopGame() : voice.toggleShare())}>Stop sharing</button>
    {/if}
    {#if t.track}<button title="Pop out into its own window" onclick={() => popOut(t)}>⧉</button>{/if}
    <!-- Fullscreen rightmost (Dev Notes #189). No "back to everyone": a click on the tile does it (#205). -->
    {#if t.track}<button title="Fullscreen (or double-click)" onclick={(e) => full(e.currentTarget.closest('.mtile'))}><Maximize size={15} /></button>{/if}
  </div>
  {#if soundOpen === t.id}
    <div class="streamsound" role="presentation" onclick={(e) => e.stopPropagation()} ondblclick={(e) => e.stopPropagation()}>
      <input type="range" min="0" max="3" step="0.05" value={voice.streamVolume(t.id)} oninput={(e) => voice.setStreamVolume(t.id, Number(e.target.value))} aria-label="Stream volume" title="Up to 300%; a limiter keeps loud moments from crackling" />
      <label><input type="checkbox" checked={!!voice.streamEven[t.id]} onchange={(e) => voice.setStreamEven(t.id, e.target.checked)} /> Even out (quiet and loud parts closer together)</label>
    </div>
  {/if}
{/snippet}

{#snippet media()}
    <div class="media" class:inside={side}>
      <button class="sidebtn" title={side ? 'Put the media above the chat' : 'Put the media beside the chat'} onclick={toggleSide}>{side ? '⬒' : '◨'}</button>
      <div class="grid" style={side ? '' : `height: ${videos.length ? stageH : peopleH}px`} bind:clientWidth={gridW} bind:clientHeight={gridH}>
        {#each shown as t (t.key)}
          {@const member = conn.member(Number(t.id))}
          <div class="mtile {t.kind}" data-tile={t.key} class:speaking={t.kind === 'person' && t.speaking} class:solo={!!focused}
            style={tileW ? `width: ${tileW}px; height: ${Math.floor((tileW * 9) / 16)}px` : ''}
            role="button" tabindex="0"
            title={t.track && !fullTile ? (focused ? 'Click to see everyone, double-click for fullscreen' : 'Click to see only this, double-click for fullscreen') : undefined}
            onclick={() => (t.kind === 'share' && !t.watching ? watchTile(t) : (focus = focused ? '' : t.key))}
            onkeydown={(e) => e.key === 'Enter' && (focus = focused ? '' : t.key)}
            ondblclick={(e) => (t.track || fullKey) && full(e.currentTarget)}
            oncontextmenu={(e) => tileMenu(e, t)}>
            {#if t.track}
              <div class="screen" class:mirror={t.mirror} use:attach={t.track} onerislive={() => (liveTiles[t.key] = true)} oneriswait={() => delete liveTiles[t.key]}></div>
              {#if t.kind === 'share' && !t.local && !liveTiles[t.key]}
                <div class="waitpic"><span>Waiting for the first picture from {t.name}'s PC... {waitedFor(t)} s</span>{#if waitedFor(t) >= 15}<span class="muted small">Still nothing: the first share after an update can take longer while their PC gets its video tools.</span>{/if}</div>
              {/if}
            {:else if t.kind === 'person'}
              <div class="who"><span class="ring"><Avatar {conn} member={member || { name: t.name }} size={Math.max(28, Math.min(96, Math.round(tileW * 0.28)))} dot={false} /></span></div>
            {:else if t.playingHere}
              <div class="noprev"><span class="muted">You're playing this: it's in the game view.</span></div>
            {:else if t.local}
              <div class="noprev"><button onclick={(e) => (e.stopPropagation(), voice.previewOwn(true))}>Show preview</button><span class="muted small">Off to spare your graphics card; others see it either way.</span></div>
            {:else if t.watching}
              <div class="noprev"><span class="muted">{t.note || `Connecting to ${t.name}'s PC`}... {waitedFor(t)} s</span>{#if waitedFor(t) >= 15 && !t.note}<span class="muted small">Taking a while: the first share after an update can wait while their PC gets its video tools.</span>{/if}</div>
            {:else}
              <!-- A small tile keeps only what fits: the Watch button must show (Dev Notes #298). -->
              <div class="noprev offer" class:small={tileW && tileW < 240} title="Click to watch">
                {#if !(tileW && tileW < 240)}<Avatar {conn} member={member || { name: t.name }} size={40} dot={false} />{/if}
                <span>{#if tileW && tileW < 240}<b>{t.name}</b>'s {t.what}{:else}<b>{t.name}</b> is sharing their {t.what}{/if}</span>
                <button class="primary" onclick={(e) => (e.stopPropagation(), watchTile(t))}>Watch</button>
              </div>
            {/if}
            {#if info?.key === t.key}{@render infoBox()}{/if}
            {#if t.kind === 'person'}
              {@const ca = controllerAction(conn, conn.member(Number(t.id)))}
              {#if ca}<button class="padbtn" disabled={ca.disabled} title={ca.label} onclick={(e) => (e.stopPropagation(), ca.onclick?.())}>🎮 {ca.disabled ? 'Offered' : /back/.test(ca.label) ? 'Take back' : 'Share controller'}</button>{/if}
              <span class="tname">{#if t.muted}<MicOff size={12} />{/if}{t.label}</span>
              <!-- A camera has the shares' buttons: pop out, fullscreen (Dev Notes #249). -->
              {#if t.track}{@render tileBar(t)}{/if}
            {/if}
            {#if t.kind === 'person'}
              {#if t.voiceNote}<span class="tinfo bad" title={t.voiceNote}>Can't hear each other</span>{:else if t.camNote}<span class="tinfo" title={t.camNote}>Camera can't reach you directly</span>{/if}
            {:else}
              {@render tileBar(t)}
              {#if t.local && (stream.encoder || stream.settled)}
                <span class="tinfo" title="What encodes your share, and the settings worked out when the first person started watching (held until nobody watches)">{#if stream.settled}{stream.settled.h}p, {stream.settled.fps} fps, {(stream.settled.kbps / 1000).toFixed(1)} Mbps{stream.settled.line ? ` (line ${(stream.settled.line / 1000).toFixed(0)} Mbps)` : ''} · {/if}{#if stream.encoder}{stream.encoder.gpu ? `${encName(stream.encoder.name)} (graphics card)` : `the processor (${stream.encoder.name})`}{/if}</span>
              {/if}
            {/if}
          </div>
        {/each}
      </div>
      {#if !side}<div class="resize" title="Drag to resize" onpointerdown={startResize} role="separator" aria-orientation="horizontal"></div>{/if}
      {#if qualityAt}
        <div class="qpop" style="left: {qualityAt.x}px; top: {qualityAt.y}px" role="dialog" tabindex="-1" aria-label="Your stream's settings" onpointerdown={(e) => e.stopPropagation()} onkeydown={(e) => e.key === 'Escape' && (qualityAt = null)}>
          <div class="qhead"><b>Your stream</b><span class="grow"></span><button class="x" title="Close" onclick={() => (qualityAt = null)}>×</button></div>
          <StreamQuality compact />
          <div class="qacts">
            {#if videos.some((v) => v.key === qualityAt.key)}<button onclick={() => (toggleInfo(videos.find((v) => v.key === qualityAt.key)), (qualityAt = null))}>{info?.key === qualityAt.key ? 'Hide media info' : 'Media info'}</button>{/if}
          </div>
        </div>
      {/if}
    </div>
{/snippet}

<section
  class="chat"
  aria-label={title}
  style:--z={sizes.chat}
  onwheel={sizer('chat')}
  ondragover={dragOver}
  ondragleave={dragLeave}
  ondrop={drop}
>
  <header>
    <span class="mark">{dm ? '@' : room.private ? (room.access ? '🔓' : '🔒') : '#'}</span>
    <h2>{dm ? conn.roomName(room) : room.name}</h2>
    {#if dm}<span class="muted">direct messages: only the two of you</span>{:else if room.private}<span class="muted">{room.private === 'password' ? 'private, with a password' : 'private, for listed members'}</span>{/if}
    {#if room.topic && !dm}<span class="topic muted" title={room.topic}>{#each parts(room.topic) as p}{#if p.link}<a href={p.link} target="_blank" rel="noreferrer">{p.link}</a>{:else if p.join}{p.join}{:else if p.mention}{p.mention}{:else if p.emoji}:{p.emoji}:{:else}{p.text}{/if}{/each}</span>{/if}
    <span class="grow"></span>
    {#if room.access}
      <button class="hbtn" class:on={finder?.kind === 'pins'} onclick={() => openFinder('pins')} title="Pinned messages">📌</button>
      <button class="hbtn" class:on={finder?.kind === 'search'} onclick={() => openFinder('search')} title="Search messages">🔍</button>
    {/if}
  </header>
  {#if tabs.length > 1}
    <div class="tabs" role="tablist" aria-label="What to see of this room">
      {#each tabs as [key, name] (key)}
        <button role="tab" class="tab {key}tab" class:on={tab === key} aria-selected={tab === key} onclick={() => openTab(key)}>{name}{#if key === 'chat' && tab !== 'chat' && conn.unread(room)}<span class="new" title="New messages"></span>{/if}</button>
      {/each}
      {#if tab !== 'chat'}<span class="grow"></span><button class="tabact" onclick={() => (showTable && poppedTable ? tableChannel.postMessage({ to: tableKey, do: 'focus' }) : (tabFull = true))} title={showTable ? 'Fill the screen with the table' : 'Fill the screen with the files'}><Maximize size={14} /></button>{/if}
      {#if showTable}<button class="tabact" onclick={popTable} title="Open the table in a window of its own, as big as you like">⧉</button>{/if}
    </div>
  {/if}
  {#if finder}
    <div class="finder" role="dialog" aria-label={finder.kind === 'pins' ? 'Pinned messages' : 'Search'}>
      <div class="fhead">
        {#if finder.kind === 'pins'}<b>📌 Pinned in {dm ? 'this conversation' : '#' + room.name}</b>
        {:else}
          <!-- svelte-ignore a11y_autofocus -->
          <input placeholder="Words, from:name, before:2026-11-30, on:..." bind:value={finder.q} autofocus onkeydown={(e) => (e.key === 'Enter' && find(), e.key === 'Escape' && (finder = null))} />
          <button onclick={find}>Search</button>
        {/if}
        <button class="x" title="Close" onclick={() => (finder = null)}>×</button>
      </div>
      {#if finder.kind === 'search'}<label class="muted small"><input type="checkbox" bind:checked={finder.all} onchange={find} /> Every room I can read</label>{/if}
      <div class="flist">
        {#if finder.busy}<p class="muted">Looking...</p>
        {:else if finder.done && !finder.list.length}<p class="muted">{finder.kind === 'pins' ? (canPin ? 'Nothing pinned yet. Right-click a message, Pin to the room.' : 'Nothing pinned yet.') : 'Nothing found.'}</p>{/if}
        {#each finder.list as r (r.id)}
          <div class="fitem" role="button" tabindex="0" onclick={() => openResult(r)} onkeydown={(e) => e.key === 'Enter' && openResult(r)}>
            <div class="muted small"><b style={conn.nameStyle(conn.member(r.member_id))}>{conn.nameOf(r.member_id, r.member)}</b>{#if r.room_id !== room.id} in {conn.room(r.room_id) ? (conn.room(r.room_id).private === 'dm' ? '@' : '#') + conn.roomName(conn.room(r.room_id)) : '?'}{/if} · {new Date(r.at).toLocaleString()}</div>
            <div class="ftext">{plainText(r.text || '').slice(0, 300) || (r.files?.length ? '📎 ' + r.files.map((f) => f.name).join(', ') : '')}</div>
            {#if finder.kind === 'pins' && canPin}<button class="unpin" title="Take the pin off" onclick={(e) => (e.stopPropagation(), conn.pin(r.id, false))}>Unpin</button>{/if}
          </div>
        {/each}
      </div>
    </div>
  {/if}
  <div class="body">
  <div class="main">
  {#if !side && showMedia}{@render media()}{/if}

  {#if !room.access}
    <div class="locked">
      {#if room.private === 'password'}
        <p>This room has a password. Give it once and you're in from then on.</p>
        <form onsubmit={unlock}>
          <input type="password" bind:value={password} placeholder="Room password" autofocus />
          <button class="primary">Go in</button>
        </form>
      {:else}
        <p>{conn.can('admin') ? "This room is private: only those in it can read it. You can delete it (right-click it in the list), not go in." : 'This room is for the members its maker picked. Ask them to add you.'}</p>
      {/if}
    </div>
  {:else}
    {#if showTable && poppedTable}
      <div class="tableaway">
        <p>The table is open in its own window.</p>
        <button onclick={() => tableChannel.postMessage({ to: tableKey, do: 'focus' })}>Show that window</button>
        <button onclick={tableBack}>Bring it back here</button>
      </div>
    {:else if showTable}
      <!-- (loaded the first time a table is opened: it carries the drawing engine) -->
      {#await import('./Table.svelte')}<div class="tableload muted">Setting out the table...</div>{:then { default: Table }}<ModuleView {conn} {room} bind:full={tabFull}><Table {conn} {room} /></ModuleView>{/await}
    {:else if tab === 'files'}
      <ModuleView {conn} {room} bind:full={tabFull}><FilesTab {conn} {room} /></ModuleView>
    {:else}
    <div class="messages" role="log" bind:this={list} onscroll={scrolled} onpointerdown={() => (seenNew(), yours())} onwheel={(e) => e.shiftKey || yours()} onkeydown={yours}>
      {#if chat?.done}
        <p class="start muted">This is the start of {title}.</p>
      {:else if chat?.loading}
        <p class="start muted">Loading...</p>
      {/if}
      {#each messages as m, i (m.id || i)}
        {#if newFrom && m.id > newFrom && (i === 0 || messages[i - 1].id <= newFrom) && m.member_id !== conn.you?.id}
          <div class="newline" role="separator"><span>New</span></div>
        {/if}
        <div class="msg" class:first={starts(i)} class:forme={conn.forYou(m)} class:pinned={m.pinned} title={m.pinned ? 'Pinned' : undefined} id={m.id ? 'msg-' + m.id : undefined} oncontextmenu={(e) => msgMenu(e, m)} role="article">
          {#if starts(i)}
            <div class="who"><Avatar {conn} member={conn.member(m.member_id) || { id: m.member_id, name: m.member }} size={22} dot={false} /> <b style={conn.nameStyle(conn.member(m.member_id))}>{conn.nameOf(m.member_id, m.member)}</b>{#if conn.roleIcon(conn.member(m.member_id))}<span class="ricon" title={conn.roleIconTitle(conn.member(m.member_id))}>{conn.roleIcon(conn.member(m.member_id))}</span>{/if} <span class="muted">{when(m.at)}</span></div>
          {/if}
          {#if m.reply}
            <button class="quote" onclick={() => goto(m.reply.id)} title="Go to the message">↪ <b>{m.reply.member}</b> {plainText(m.reply.text || '') || (m.reply.files ? '(a file)' : '')}</button>
          {:else if m.reply_to}
            <div class="quote muted">↪ a message that's gone</div>
          {/if}
          {#if editing === m.id}
            <textarea
              class="edit"
              bind:value={editText}
              onkeydown={(e) => (e.key === 'Enter' && !e.shiftKey ? (e.preventDefault(), saveEdit(m)) : e.key === 'Escape' && (editing = null))}
              use:focusEnd
            ></textarea>
            <div class="muted small">Enter to save, Escape to cancel</div>
          {:else if m.sealed}
            <div class="muted small">🔒 {m.wrong ? `Not shown: ${m.wrong}.` : "Can't be opened yet: the key is on its way."}</div>
          {:else if m.poll}
            <PollCard {conn} {m} />
          {:else if m.text}
            <div class="text">
              {#each lines(m.text) as l}{#if l.nl}{'\n'}{/if}{#if l.code !== undefined}<pre class="codeblock">{l.code}</pre>{:else}<span class:bigemoji={l.big} class:bq={l.quote} class:gap={l.gap}>{#each inline(l.text) as r}{#if r.code}<code class="icode" class:sp={r.sp} onclick={reveal}>{r.text}</code>{:else}<span class:fb={r.b} class:fi={r.i} class:fu={r.u} class:fs={r.s} class:sp={r.sp} onclick={r.sp ? reveal : undefined}>{@render seg(r.text)}</span>{/if}{/each}</span>{/if}{/each}{#if m.edited}<span class="edited muted small" title={`Edited ${new Date(m.edited).toLocaleString()}`}>(edited {when(m.edited)})</span>{/if}
            </div>
          {/if}
          {#if m.plain}<div class="notlocked" title="Everything members write here is locked by their Eris. This wasn't, so it's from the server itself, or someone put it there.">⚠ not locked: it may not be from them</div>{/if}
          {#if m.copy}<div class="notlocked" title="The same message was shown before. Someone may be showing an old one again.">⚠ a copy of an earlier message</div>{/if}
          {#if !m.poll}{#each previewLinks(m.text) as u (u)}<LinkPreview {conn} url={u} />{/each}{/if}
          {#each youtube(m.text) as y (y.id)}
            {#if playing[m.id + y.id]}
              <iframe class="yt" src={`https://www.youtube-nocookie.com/embed/${y.id}?autoplay=1${y.start ? '&start=' + y.start : ''}`} title="YouTube video" allow="autoplay; encrypted-media; picture-in-picture; fullscreen" allowfullscreen></iframe>
            {:else}
              <button class="ytcard" title="Play it here" onclick={() => (playing[m.id + y.id] = true)}>
                <img src={`https://i.ytimg.com/vi/${y.id}/hqdefault.jpg`} alt="" loading="lazy" />
                <span class="ytplay">▶</span>
              </button>
            {/if}
          {/each}
          {#each m.files as f (f.id)}
            {#if isImage(f)}
              <button class="pic" onclick={async () => (preview = await conn.fileSrc(f))} title={f.name}>
                <img use:filesrc={f} alt={f.name} loading="lazy" />
              </button>
            {:else if isAudio(f)}
              <div class="file media">
                <div class="fname">{f.name} <span class="muted small">{size(f.size)}</span></div>
                <div class="row2">
                  {#if f.key && f.size > BIG && !wanted[f.id]}
                    <button onclick={() => (wanted[f.id] = true)}>▶ Load to play</button>
                  {:else}
                    <audio controls preload="metadata" use:filesrc={f}></audio>
                  {/if}
                  <button onclick={() => conn.saveFile(f)}>Save</button>
                </div>
              </div>
            {:else if isVideo(f)}
              <div class="file media">
                {#if f.key && f.size > BIG && !wanted[f.id]}
                  <button class="loadvid" onclick={() => (wanted[f.id] = true)}>▶ Load the video ({size(f.size)})</button>
                {:else}
                  <video controls preload="metadata" use:filesrc={f}><track kind="captions" /></video>
                {/if}
                <div class="row2"><span class="fname">{f.name} <span class="muted small">{size(f.size)}</span></span>
                  <button onclick={() => conn.saveFile(f)}>Save</button></div>
              </div>
            {:else}
              <div class="file">
                <span class="icon">📄</span>
                <div><div class="fname">{f.name}</div><div class="muted small">{size(f.size)}</div></div>
                {#if conn.hasModule('table') && /\.eris-game\.json$/i.test(f.name)}
                  <!-- A game pack: set out on this room's table, or kept in your own games (Table.svelte). -->
                  {#if room.table && room.access}<button title="Set it out on this room's table" onclick={async () => { openTab('table'); const url = await conn.fileSrc(f); setTimeout(() => window.dispatchEvent(new CustomEvent('eris-table-pack', { detail: { room: room.id, url } })), 600) }}>Set out on the table</button>{/if}
                  <button title="Keep it in your own games, for any table" onclick={() => keepGame(f)}>Add to my games</button>
                {/if}
                <button onclick={() => conn.saveFile(f)}>Save</button>
              </div>
            {/if}
          {/each}
          {#each m.lost || [] as name, n (n)}<div class="quote muted">{name}: this file isn't kept here any more</div>{/each}
          {#if m.reactions?.length}
            <div class="reacts">
              {#each m.reactions as r (r.emoji)}
                <button class:mine={r.members.includes(conn.you?.id)} title={who(r.members)} onclick={() => react(m, r.emoji)}>{#if /^:[a-z0-9_]+:$/.test(r.emoji) && conn.emojiUrl(r.emoji.slice(1, -1))}<img class="remoji" src={conn.emojiUrl(r.emoji.slice(1, -1))} alt={r.emoji} />{:else}{r.emoji}{/if} {r.members.length}</button>
              {/each}
            </div>
          {/if}
          {#if m.id && editing !== m.id}
            <div class="tools">
              <button onclick={(e) => menu.open(e, [{ emojis: QUICK_EMOJI, onpick: (em) => react(m, em) }, { label: 'More reactions...', onclick: () => moreReactions(e, m) }])} title="React">☺</button>
              <button onclick={() => reply(m)} title="Reply">↩</button>
              {#if m.member_id === conn.you?.id}<button onclick={() => startEdit(m)} title="Edit">✎</button>{/if}
              {#if m.member_id === conn.you?.id || staff}<button onclick={() => remove(m)} title="Delete">🗑</button>{/if}
            </div>
          {/if}
        </div>
      {/each}
      {#if !atBottom}<button class="jump" title="Back to the newest messages" onclick={() => toBottom()}>↓ Newest</button>{/if}
    </div>
    {/if}

    <div class="compose" class:away={tab === 'files'}>
      <div class="typing muted small">{#if typers.length}{typers.length === 1 ? `${typers[0]} is typing...` : typers.length === 2 ? `${typers[0]} and ${typers[1]} are typing...` : 'Several people are typing...'}{/if}</div>
      {#if suggest.list.length}
        <div class="suggest" role="listbox">
          {#each suggest.list as it, i (it.key)}
            <button role="option" aria-selected={i === suggest.i} class:sel={i === suggest.i} onmousedown={(e) => (e.preventDefault(), choose(it))}>{#if it.img}<img class="cemoji" src={it.img} alt="" /> {/if}{it.label}</button>
          {/each}
        </div>
      {/if}
      {#if replying}
        <div class="replying">↪ Replying to <b>{replying.member}</b> <span class="muted">{(plainText(replying.text || '') || '(a file)').slice(0, 80)}</span>
          <button title="Cancel (Escape)" onclick={() => (replying = null)}>×</button></div>
      {/if}
      {#if pending.length}
        <div class="pending">
          {#each pending as p (p.key)}
            <span class="chip" class:bad={p.error} title={p.error}>
              {#if p.thumb}<img class="thumb" src={p.thumb} alt="" />{/if}
              {p.error ? '⚠ ' : p.info ? '' : '⏳ '}{p.name}
              <!-- How far along a file being sent is (never a silent wait: DESIGN.md 16.40). -->
              {#if !p.info && !p.error && p.total}<span class="upprog">{p.step === 'encrypting' ? `encrypting ${Math.round((p.done / p.total) * 100)}%` : howFar(p.done, p.total, p.speed)}</span>{/if}
              <button onclick={() => (pending = pending.filter((x) => x.key !== p.key))}>×</button>
            </span>
          {/each}
        </div>
      {/if}
      {#if pollDraft}
        <div class="polldraft">
          <!-- svelte-ignore a11y_autofocus -->
          <input class="pq" placeholder="Ask a question" maxlength="300" bind:value={pollDraft.question} autofocus />
          {#each pollDraft.options as _, i (i)}
            <div class="po"><input placeholder={`Answer ${i + 1}`} maxlength="100" bind:value={pollDraft.options[i]} oninput={() => i === pollDraft.options.length - 1 && pollDraft.options.length < 10 && pollDraft.options[i].trim() && pollDraft.options.push('')} />
              {#if pollDraft.options.length > 2}<button title="Take this answer away" onclick={() => pollDraft.options.splice(i, 1)}>×</button>{/if}</div>
          {/each}
          <div class="pa"><label><input type="checkbox" bind:checked={pollDraft.multi} /> People can choose more than one</label>
            <label title="Until it ends, each person sees only their own choice and how many have voted"><input type="checkbox" bind:checked={pollDraft.hidden} /> Hide the results until it ends</label>
            <span class="grow"></span><button onclick={() => (pollDraft = null)}>Cancel</button><button class="primary" onclick={sendPoll}>Post poll</button></div>
        </div>
      {/if}
      <div class="row">
        <button class="attach" class:off={!mayAttach} aria-disabled={!mayAttach} title={mayAttach ? `Attach files (up to ${conn.maxFileMB} MB each)` : NO_FILES} onclick={() => (mayAttach ? picker.click() : notes.say(NO_FILES))}>+</button>
        <input type="file" multiple hidden bind:this={picker} onchange={(e) => (addFiles([...e.target.files]), (e.target.value = ''))} />
        <textarea bind:this={input} bind:value={text} onkeydown={keydown} onpaste={paste} rows="1" oninput={typed} onclick={typed} disabled={!conn.canIn('send', room)} placeholder={conn.canIn('send', room) ? `Message ${title}` : "You can't send messages in this room"}></textarea>
        <button class="emojibtn" title="Emoji (this server's own too)" onclick={emojiButton}>😀</button>
        {#if conn.canIn('send', room)}<button class="emojibtn icon" title="Make a poll" onclick={() => (pollDraft = pollDraft ? null : { question: '', options: ['', ''], multi: false, hidden: false })}><Vote size={19} /></button>{/if}
        <button class="primary" onclick={send} disabled={uploading || (!text.trim() && !pending.some((p) => p.info))}>Send</button>
      </div>
    </div>
  {/if}

  </div>
  {#if side && showMedia}
    <div class="resize-x" title="Drag to resize" onpointerdown={startResizeX} role="separator" aria-orientation="vertical"></div>
    <aside class="sidepane" style="width: {sideW}px">{@render media()}</aside>
  {/if}
  </div>
  {#if emojiAt}<EmojiPicker {conn} at={emojiAt.at} onpick={emojiAt.onpick} onclose={() => (emojiAt = null)} />{/if}
  {#if dragging}<div class="dropzone">Drop files to send them to {title}</div>{/if}
  {#if preview}
    <button class="lightbox" onclick={() => (preview = null)}><img src={preview} alt="" /></button>
  {/if}
</section>

<style>
  .notlocked { font-size: 11px; color: var(--warn); }
  .chat { flex: 1; display: flex; flex-direction: column; min-width: 0; position: relative; }
  /* Shift+wheel's size: the words and their pictures. Not the videos (their
     dividers size those), a table (its own zoom) or anything that pops up. */
  .chat > header, .tabs, .finder, .locked, .messages, .compose { zoom: var(--z, 1); }
  header { display: flex; align-items: baseline; gap: 8px; padding: 12px 18px; border-bottom: 1px solid var(--border); }
  .grow { flex: 1; }
  .tabs { display: flex; gap: 2px; padding: 0 14px; border-bottom: 1px solid var(--border); }
  .tab { position: relative; padding: 7px 14px; font-size: 13px; background: none; border: none; border-radius: 0; border-bottom: 2px solid transparent; color: var(--muted); }
  .tab:hover { color: var(--text); box-shadow: none; }
  .tab.on { color: var(--text); font-weight: 600; border-bottom-color: var(--focus); }
  .tab .new { display: inline-block; width: 8px; height: 8px; margin-left: 6px; border-radius: 50%; background: var(--text); }
  .compose.away { display: none; }
  .tabact { align-self: center; padding: 3px 9px; font-size: 13px; }
  .tableaway { flex: 1; display: grid; place-content: center; gap: 10px; justify-items: center; color: var(--muted); background: #1e5a3c; }
  .hbtn { flex: none; padding: 4px 8px; font-size: 13px; }
  .hbtn.on { border-color: var(--focus); }
  .media { padding: 10px 18px 0; display: grid; gap: 6px; position: relative; }
  .media.inside { padding: 10px 12px; }
  .sidebtn { position: absolute; top: 14px; right: 22px; z-index: 2; padding: 1px 6px; font-size: 13px; background: rgba(0, 0, 0, 0.55); border: none; opacity: 0.7; }
  .media.inside .sidebtn { right: 16px; }
  .sidebtn:hover { opacity: 1; }
  .body { flex: 1; display: flex; min-height: 0; }
  .main { flex: 1 1 0; display: flex; flex-direction: column; min-width: 300px; }
  /* Its dragged width, but it gives way before the chat gets narrow. */
  .sidepane { flex: 0 1 auto; min-width: 240px; overflow-y: auto; border-left: 1px solid var(--border); }
  .resize-x { width: 6px; margin-right: -6px; cursor: ew-resize; flex: none; z-index: 1; }
  .resize-x:hover { background: var(--surface-2); }
  /* The media area (Dev Notes #189): equal 16:9 tiles, as big as fit. */
  .grid { display: flex; flex-wrap: wrap; gap: 8px; align-content: center; justify-content: center; min-height: 100px; overflow: hidden; }
  .inside .grid { flex: 1; min-height: 240px; height: calc(100vh - 160px); }
  .mtile { position: relative; flex: none; width: 320px; aspect-ratio: 16 / 9; background: var(--surface); border-radius: 8px; overflow: hidden; cursor: pointer; outline: none; }
  .mtile.share { background: #000; }
  .mtile:focus-visible { box-shadow: inset 0 0 0 2px var(--focus); }
  /* Speaking (as Discord does): a green ring round the tile and their picture. */
  .mtile.person::after { content: ''; position: absolute; inset: 0; border-radius: 8px; pointer-events: none; transition: box-shadow 0.08s; }
  .mtile.speaking::after { box-shadow: inset 0 0 0 2px var(--good); }
  .mtile .ring { display: inline-flex; border-radius: 50%; transition: box-shadow 0.08s; }
  .mtile.speaking .ring { box-shadow: 0 0 0 3px var(--surface), 0 0 0 5px var(--good); }
  .mtile .who { position: absolute; inset: 0; display: grid; place-items: center; }
  .mtile .screen { position: absolute; inset: 0; }
  /* The whole picture always shows, with bars where its shape differs. */
  .mtile .screen :global(video) { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: contain; display: block; }
  .mtile.person .screen :global(video) { object-fit: cover; }
  .mtile:fullscreen { width: 100vw !important; height: 100vh !important; border-radius: 0; }
  .mtile:fullscreen .screen :global(video) { object-fit: contain; }
  .mirror :global(video) { transform: scaleX(-1); }
  .tname { position: absolute; left: 6px; bottom: 6px; display: inline-flex; align-items: center; gap: 4px; background: rgba(0, 0, 0, 0.6); color: #fff; padding: 1px 6px; border-radius: 4px; font-size: 12px; pointer-events: none; max-width: calc(100% - 12px); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .stagebar { position: absolute; left: 0; right: 0; bottom: 0; display: flex; gap: 6px; align-items: center; padding: 4px 6px; background: linear-gradient(transparent, rgba(0, 0, 0, 0.7)); color: #fff; font-size: 12px; opacity: 0; transition: opacity 0.12s; cursor: default; }
  .mtile:hover .stagebar, .mtile:focus-within .stagebar, .mtile.solo .stagebar { opacity: 1; }
  .tlabel { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }
  .stagebar button { padding: 3px 8px; font-size: 12px; display: inline-grid; place-items: center; background: rgba(0, 0, 0, 0.55); border-color: rgba(255, 255, 255, 0.15); color: #fff; }
  .tinfo.bad { color: #ffb0b0; }
  .padbtn { position: absolute; top: 6px; right: 6px; z-index: 2; padding: 3px 8px; font-size: 12px; background: rgba(0, 0, 0, 0.6); color: #fff; border-color: rgba(255, 255, 255, 0.2); opacity: 0; transition: opacity 0.12s; }
  .mtile:hover .padbtn, .padbtn:focus-visible, .padbtn:disabled { opacity: 1; }
  .tinfo { position: absolute; left: 6px; top: 6px; background: rgba(0, 0, 0, 0.6); color: #ddd; padding: 1px 6px; border-radius: 4px; font-size: 11px; pointer-events: none; max-width: calc(100% - 12px); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .noprev.offer { cursor: pointer; background: var(--surface); }
  .noprev.offer span { font-size: 13px; text-align: center; padding: 0 8px; }
  .noprev.offer.small { gap: 4px; }
  .noprev.offer.small span { font-size: 12px; }
  .noprev.offer.small button { padding: 3px 10px; font-size: 12px; }
  .resize { height: 8px; margin: -3px 0; cursor: ns-resize; border-radius: 4px; background: linear-gradient(var(--border), var(--border)) center / 40px 3px no-repeat; }
  .resize:hover { background-color: var(--surface-2); }
  /* Your stream's settings, on a right-click of your preview (Dev Notes #191). */
  .qpop { position: fixed; z-index: 20; display: grid; gap: 10px; width: 390px; max-width: calc(100vw - 16px); padding: 12px; background: var(--surface); border: 1px solid var(--border); border-radius: 8px; box-shadow: 0 8px 24px rgba(0, 0, 0, 0.45); cursor: default; }
  .qhead { display: flex; align-items: center; }
  .qhead .x { background: none; border: none; padding: 0 6px; }
  .qacts { display: flex; gap: 8px; }
  .qacts:empty { display: none; }
  .qacts button { padding: 3px 10px; font-size: 12px; }
  header .topic { min-width: 0; flex: 0 1 auto; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 13px; border-left: 1px solid var(--border); padding-left: 8px; }
  header .topic a { color: var(--focus); }
  header h2 { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; margin: 0; font-size: 16px; text-transform: none; letter-spacing: 0; color: var(--text); }
  .mark { color: var(--muted); }
  .messages { flex: 1; overflow-y: auto; padding: 8px 18px 12px; }
  .tableload { flex: 1; display: grid; place-content: center; }
  .upprog { color: var(--muted); font-size: 11px; margin-left: 4px; }
  .jump { position: sticky; bottom: 8px; display: block; margin: 6px 0 0 auto; padding: 4px 12px; border-radius: 14px; background: var(--accent); border: 1px solid var(--border); font-size: 12px; box-shadow: 0 4px 12px rgba(0, 0, 0, 0.4); z-index: 2; }
  .start { text-align: center; margin: 12px 0; }
  .msg { position: relative; padding: 2px 60px 2px 0; border-radius: var(--radius); }
  .msg.first { margin-top: 12px; }
  .msg:hover { background: color-mix(in srgb, var(--text) 3%, transparent); }
  .who { margin-bottom: 2px; display: flex; align-items: center; gap: 7px; }
  .who .muted { font-size: 12px; margin-left: 6px; }
  .text { white-space: pre-wrap; word-wrap: break-word; line-height: 1.4; user-select: text; }
  .text a { color: var(--focus); }
  .polldraft { display: grid; gap: 6px; max-width: 480px; padding: 10px; margin-bottom: 6px; background: var(--surface); border: 1px solid var(--border); border-radius: var(--radius); }
  .polldraft .pq { font-weight: 600; }
  .po { display: flex; gap: 6px; }
  .po input { flex: 1; }
  .pa { display: flex; gap: 8px; align-items: center; font-size: 13px; }
  .ricon { font-size: 14px; line-height: 1; margin-left: -3px; }
  .msg.pinned { box-shadow: inset 3px 0 0 var(--warn); border-top-left-radius: 0; border-bottom-left-radius: 0; }
  header button { white-space: nowrap; }
  .finder label { display: flex; align-items: center; gap: 6px; }
  .finder label input { width: auto; flex: none; margin: 0; }
  .finder { position: absolute; z-index: 20; right: 12px; top: 50px; width: min(400px, calc(100% - 24px)); max-height: min(560px, calc(100% - 70px)); display: flex; flex-direction: column; gap: 6px; padding: 10px; background: var(--surface); border: 1px solid var(--border); border-radius: var(--radius); box-shadow: 0 8px 24px rgba(0, 0, 0, 0.4); }
  .fhead { display: flex; gap: 6px; align-items: center; }
  .fhead input { flex: 1; min-width: 0; }
  .fhead b { flex: 1; }
  .fhead .x { background: none; border: none; font-size: 18px; padding: 0 4px; }
  .flist { overflow-y: auto; display: grid; gap: 4px; }
  .flist p { margin: 6px 2px; }
  .fitem { position: relative; padding: 6px 8px; border-radius: 4px; background: var(--surface-2); cursor: pointer; }
  .fitem:hover { outline: 1px solid var(--focus); }
  .ftext { white-space: pre-wrap; word-wrap: break-word; font-size: 13px; max-height: 5.6em; overflow: hidden; }
  .unpin { position: absolute; right: 6px; top: 4px; font-size: 11px; padding: 1px 6px; }
  .fb { font-weight: 700; }
  .fi { font-style: italic; }
  .fu { text-decoration: underline; }
  .fs { text-decoration: line-through; }
  .fu.fs { text-decoration: underline line-through; }
  .icode { font-family: ui-monospace, 'Cascadia Mono', Consolas, monospace; font-size: 0.9em; background: var(--surface-2); border: 1px solid var(--border); border-radius: 4px; padding: 0 4px; }
  .codeblock { font-family: ui-monospace, 'Cascadia Mono', Consolas, monospace; font-size: 13px; background: var(--surface-2); border: 1px solid var(--border); border-radius: 6px; padding: 8px 10px; margin: 4px 0; white-space: pre-wrap; overflow-x: auto; max-width: 100%; user-select: text; }
  .bq { display: block; border-left: 3px solid var(--muted); padding-left: 10px; }
  .gap { display: block; height: 0.7em; }
  .sp { background: var(--muted); color: transparent; border-radius: 3px; cursor: pointer; }
  .sp :global(*) { visibility: hidden; }
  .sp.shown { background: color-mix(in srgb, var(--text) 10%, transparent); color: inherit; cursor: auto; }
  .sp.shown :global(*) { visibility: visible; }
  .small { font-size: 11px; }
  .tools { position: absolute; right: 4px; top: 0; display: none; gap: 2px; }
  .msg:hover .tools { display: flex; }
  .tools button { padding: 2px 6px; font-size: 12px; background: var(--surface-2); }
  .msg.forme { background: rgba(240, 165, 0, 0.08); box-shadow: inset 2px 0 var(--warn); }
  :global(.msg.flash) { background: rgba(91, 127, 224, 0.25) !important; transition: background 0.3s; }
  .quote { display: block; max-width: 100%; text-align: left; background: none; border: none; padding: 0 0 2px; font-size: 12px; color: var(--muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; cursor: pointer; }
  .quote b { color: var(--text); }
  .mention { background: rgba(91, 127, 224, 0.25); border-radius: 3px; padding: 0 2px; }
  .mention.me { background: rgba(240, 165, 0, 0.3); }
  .ytcard { position: relative; display: block; padding: 0; border: none; background: #000; border-radius: 8px; overflow: hidden; width: min(400px, 100%); aspect-ratio: 16 / 9; margin-top: 4px; }
  .ytcard img { width: 100%; height: 100%; object-fit: cover; display: block; }
  .ytplay { position: absolute; inset: 0; margin: auto; width: 64px; height: 44px; border-radius: 12px; background: rgba(230, 30, 30, 0.9); color: #fff; font-size: 22px; display: grid; place-items: center; }
  .ytcard:hover .ytplay { background: #f00; }
  .ytlink { text-decoration: none; display: inline-block; }
  .ytlink b { font-size: 1.5em; font-weight: 600; color: var(--text); line-height: 1.3; }
  .ytlink:hover b { text-decoration: underline; text-underline-offset: 3px; }
  .ytlink .ytch { display: block; color: var(--muted); font-size: 0.92em; }
  .yt { display: block; width: min(560px, 100%); aspect-ratio: 16 / 9; border: none; border-radius: 8px; margin-top: 4px; background: #000; }
  .newline { display: flex; align-items: center; gap: 8px; margin: 6px 0; color: var(--highlight); font-size: 11px; font-weight: 700; text-transform: uppercase; letter-spacing: 0.06em; }
  .newline::before, .newline::after { content: ''; flex: 1; height: 1px; background: var(--highlight); opacity: 0.6; }
    .cemoji { width: 22px; height: 22px; object-fit: contain; vertical-align: -5px; }
  .bigemoji { font-size: 3em; line-height: 1.2; }
  .bigemoji .cemoji { width: 66px; height: 66px; vertical-align: middle; }
  .remoji { width: 16px; height: 16px; object-fit: contain; vertical-align: -3px; }
  .emojibtn { padding: 4px 6px; font-size: 18px; line-height: 1; background: none; border: none; filter: grayscale(0.4); }
  .emojibtn:hover { filter: none; background: var(--surface-2); }
  .emojibtn.icon { color: var(--muted); display: inline-grid; place-items: center; }
  .emojibtn.icon:hover { color: var(--text); }
  .reacts { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 3px; }
  .reacts button { padding: 1px 7px; font-size: 13px; border-radius: 10px; background: var(--surface-2); border: 1px solid transparent; }
  .reacts button.mine { border-color: var(--focus); background: rgba(91, 127, 224, 0.2); }
  .suggest { display: flex; flex-direction: column; background: var(--surface); border: 1px solid var(--border); border-radius: var(--radius); padding: 4px; margin-bottom: 6px; max-width: 260px; }
  .suggest button { text-align: left; background: none; border: none; padding: 5px 8px; border-radius: 4px; }
  .suggest button.sel { background: var(--surface-2); }
  .replying { display: flex; align-items: center; gap: 6px; font-size: 13px; padding: 4px 8px; margin-bottom: 6px; background: var(--surface); border-left: 3px solid var(--focus); border-radius: 4px; overflow: hidden; white-space: nowrap; }
  .replying .muted { overflow: hidden; text-overflow: ellipsis; flex: 1; }
  .replying button { background: none; border: none; padding: 0 4px; }
  .edited { margin-left: 8px; }
  .edit { width: 100%; min-height: 60px; max-height: calc(60vh / var(--z, 1)); field-sizing: content; resize: vertical; font: inherit; color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: var(--radius); padding: 6px 8px; }
  .pic { display: block; width: fit-content; max-width: 100%; padding: 0; margin: 4px 0; background: none; border: none; } /* the picture's own size, no wider (Dev Notes #199) */
  .pic img { max-width: min(420px, 100%); max-height: 320px; border-radius: var(--radius); display: block; }
  .pic:hover img { outline: 2px solid var(--border); outline-offset: 2px; }
  .file { display: inline-flex; align-items: center; gap: 10px; background: var(--surface); border: 1px solid var(--border); border-radius: var(--radius); padding: 8px 10px; margin: 4px 0; max-width: 420px; }
  .file .icon { font-size: 22px; }
  .file.media { display: grid; gap: 6px; max-width: min(440px, 100%); min-width: 0; }
  .file.media .row2 { display: flex; align-items: center; gap: 8px; min-width: 0; }
  .file.media audio { width: 320px; max-width: 100%; min-width: 0; flex: 1 1 auto; height: 36px; }
  .file.media video { width: 100%; max-height: 320px; border-radius: 4px; background: #000; }
  .fname { font-weight: 600; word-break: break-all; }
  .compose { padding: 0 18px 16px; }
  .pending { display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 6px; }
  .chip { background: var(--surface-2); border-radius: 12px; padding: 2px 4px 2px 10px; font-size: 12px; display: inline-flex; align-items: center; gap: 4px; }
  .chip.bad { border: 1px solid var(--highlight); }
  .chip .thumb { height: 48px; max-width: 96px; object-fit: cover; border-radius: 4px; margin: 2px 2px 2px -6px; }
  .chip button { background: none; border: none; padding: 0 4px; }
  /* Short of room (a narrow chat, or a big size), the buttons go under the words. */
  .row { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px; align-items: flex-end; background: var(--surface); border: 1px solid var(--border); border-radius: 8px; padding: 6px; }
  .row textarea::placeholder { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .row textarea { flex: 1 1 90px; min-width: 0; resize: none; max-height: min(200px, calc(30vh / var(--z, 1))); min-height: 22px; font: inherit; color: var(--text); background: none; border: none; outline: none; padding: 6px 4px; field-sizing: content; }
  .attach { font-size: 18px; line-height: 1; padding: 4px 10px; }
  .attach.off { opacity: 0.45; cursor: default; }
  .locked { margin: 40px auto; max-width: 380px; text-align: center; display: grid; gap: 10px; }
  .locked form { display: flex; gap: 8px; }
  .locked button { white-space: nowrap; }
  .dropzone { position: absolute; inset: 0; background: rgba(15, 52, 96, 0.85); display: grid; place-items: center; font-size: 18px; border: 2px dashed var(--muted); pointer-events: none; }
  .lightbox { position: fixed; inset: 0; background: rgba(0, 0, 0, 0.85); display: grid; place-items: center; border: none; border-radius: 0; z-index: 10; }
  .lightbox img { max-width: 92vw; max-height: 92vh; }
  .lightbox:hover { box-shadow: none; }
  .noprev { width: 100%; height: 100%; display: grid; place-content: center; justify-items: center; gap: 6px; background: #000; text-align: center; padding: 0 10px; }
  .waitpic { position: absolute; inset: 0; display: grid; place-content: center; justify-items: center; gap: 6px; padding: 0 10px; text-align: center; font-size: 13px; color: var(--text); background: #000; pointer-events: none; }
  .info { position: absolute; top: 8px; left: 8px; z-index: 3; background: rgba(0, 0, 0, 0.75); color: #fff; font-size: 12px; padding: 8px 10px; border-radius: 6px; line-height: 1.5; pointer-events: auto; cursor: pointer; }
  .info .k { color: #aaa; display: inline-block; min-width: 96px; }
  .typing { height: 16px; line-height: 16px; font-size: 12px; padding: 0 4px; overflow: hidden; }
  .streamsound { position: absolute; bottom: 44px; right: 8px; z-index: 4; display: grid; gap: 8px; width: min(260px, calc(100% - 16px)); box-sizing: border-box; padding: 10px 12px; background: var(--surface); border: 1px solid var(--border); border-radius: 8px; box-shadow: 0 8px 24px rgba(0, 0, 0, 0.45); font-size: 12px; }
  .streamsound input[type='range'] { width: 100%; }
  .streamsound label { display: flex; gap: 6px; align-items: center; }
  .streamsound label input { width: auto; }
</style>

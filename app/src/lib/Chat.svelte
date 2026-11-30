<script module>
  const drafts = new Map() // server#room -> unsent text
  const tableOpen = new Map() // server#room -> the table is shown (while the app runs)
  const tableWindows = new Map() // server#room -> when its own window last said it's open
  const tableChannel = new BroadcastChannel('eris-tables')
</script>

<script>
  import { isBrowser, platform } from './platform.js'
  // A room's text chat (DESIGN.md 4.3): history that loads as you scroll up,
  // sending with Enter (Shift+Enter for a new line), files by button, drag
  // and drop or paste (pictures show in place, others as a download card),
  // and editing or deleting your own messages. A private room you can't go
  // in asks for its password, or says it's for listed members.
  import { onDestroy, tick } from 'svelte'
  import { voice, attach } from './voice.svelte.js'
  import { stream } from './stream.svelte.js'
  import { menu, QUICK_EMOJI } from './menu.svelte.js'
  import { mediaInfo } from './mediainfo.js'
  import Avatar from './Avatar.svelte'
  import Table from './Table.svelte'
  import EmojiPicker from './EmojiPicker.svelte'
  import { keepPack } from './packstore.js'
  import Maximize from '@lucide/svelte/icons/maximize'
  import Minimize from '@lucide/svelte/icons/minimize'

  let { conn, room } = $props()
  let dm = $derived(room.private === 'dm')
  // The room's table (DESIGN.md 12), shown instead of the messages; the
  // message box stays, to talk while playing.
  let showTable = $state(tableOpen.get(conn.entry.address + '#' + room.id) || false)
  // Tables are put in by the room's owner (Dev Notes #78); one taken away closes.
  let canChangeRoom = $derived(conn.can('rooms') || conn.canIn('tables', room) || room.owner === conn.you?.id)
  $effect(() => {
    if (!room.table && showTable) {
      showTable = false
      tableOpen.set(conn.entry.address + '#' + room.id, false)
    }
  })
  function toggleTable() {
    showTable = !showTable
    tableOpen.set(conn.entry.address + '#' + room.id, showTable)
  }
  // A game pack attached to a message, kept in your own games (packstore.js).
  async function keepGame(f) {
    try {
      const pack = await (await fetch(conn.fileUrl(f.id))).json()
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
    showTable = true
    tableOpen.set(tableKey, true)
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
  let suggest = $state({ list: [], at: -1, i: 0 }) // @name suggestions while typing
  let emojiAt = $state(null) // {at: {x, y}, onpick}: the emoji picker open
  let password = $state('')
  let dragging = $state(false)
  let list = $state(null)
  let input = $state(null)
  let picker = $state(null)
  let stageEl = $state(null)

  // The room's videos: cameras, the share we watch, and our own share's
  // preview. One can be big (clicked, or the share just watched); the rest
  // are tiles. The big one's height is dragged and kept on this PC.
  let videos = $derived([
    ...(voice.stage ? [{ key: 'share:' + voice.stage.id, kind: 'share', label: `${voice.stage.name}'s ${voice.stage.game ? 'game' : 'screen'}`, track: voice.stage.track }] : []),
    ...(voice.myShare ? [{ key: 'share:me', kind: 'share', local: true, label: voice.game ? 'Your game (what spectators see)' : 'Your screen (what others see)', track: voice.myShare.track }] : []),
    ...voice.tiles.map((t) => ({ key: 'cam:' + t.id + (t.local ? ':me' : ''), kind: 'cam', label: t.local ? `${t.name} (You)` : t.name, track: t.track, mirror: t.local })),
  ])
  let focus = $state('') // the big one's key; '' = the watched share; 'none' = none
  let big = $derived(
    focus === 'none' ? null : videos.find((v) => v.key === focus) || (voice.stage ? videos.find((v) => v.key === 'share:' + voice.stage.id) : null),
  )
  $effect(() => {
    if (voice.watching) focus = '' // a share just watched becomes the big one
  })
  let stageH = $state(Number(localStorage.getItem('eris-stage-height')) || 380)
  // The videos above the chat, or in a panel beside it (kept on this PC).
  let side = $state(localStorage.getItem('eris-stage-side') === '1')
  let sideW = $state(Number(localStorage.getItem('eris-stage-width')) || 520)
  let showMedia = $derived(voice.isIn(conn, room.id) && videos.length > 0)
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
    const h0 = stageH
    const move = (ev) => (stageH = Math.max(140, Math.min(window.innerHeight * 0.85, h0 + ev.clientY - y0)))
    const up = () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
      try {
        localStorage.setItem('eris-stage-height', String(Math.round(stageH)))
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
    video.srcObject = new MediaStream([v.track.mediaStreamTrack])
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
  let soundOpen = $state(false)
  $effect(() => {
    if (!soundOpen) return
    const close = () => (soundOpen = false)
    window.addEventListener('click', close)
    return () => window.removeEventListener('click', close)
  })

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
  function videoMenu(e, v) {
    if (!v.track) return
    menu.open(e, [
      { label: info?.key === v.key ? 'Hide media info' : 'Media info', onclick: () => toggleInfo(v) },
      { label: 'Pop out', onclick: () => popOut(v) },
    ])
  }

  function full(el) {
    if (document.fullscreenElement) document.exitFullscreen()
    else el?.requestFullscreen()
  }

  // Members live for Play Together who are in this room's voice (and us).
  let liveHere = $derived(
    Object.keys(conn.live)
      .map(Number)
      .filter((id) => conn.voice[id] === room.id || id === conn.you?.id)
      .map((id) => ({ id, name: conn.member(id)?.name || '?' })),
  )
  let preview = $state(null) // image url shown large

  let chat = $derived(conn.chat[room.id])
  let messages = $derived(chat?.messages || [])
  let staff = $derived(conn.canIn('messages', room))
  let uploading = $derived(pending.some((p) => !p.info && !p.error))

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
    if (document.hasFocus()) conn.markRead(room.id)
  })
  $effect(() => {
    if (!list) return
    const el = list
    const again = () => atBottom && pin()
    const ro = new ResizeObserver(again)
    ro.observe(el)
    const mo = new MutationObserver(again)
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

  async function toBottom() {
    await tick()
    atBottom = true
    if (list) list.scrollTop = list.scrollHeight
    conn.markRead(room.id)
  }

  async function scrolled() {
    if (list) atBottom = list.scrollTop + list.clientHeight >= list.scrollHeight - 40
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
        mention(suggest.list[suggest.i])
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
  async function addFiles(files) {
    const batch = files.map((f) => ({ key: Math.random(), name: f.name, info: null, error: '', thumb: /^image\//.test(f.type) ? URL.createObjectURL(f) : '' }))
    pending = [...pending, ...batch]
    input?.focus()
    await Promise.all(
      files.map(async (f, i) => {
        try {
          const info = await conn.upload(f)
          pending = pending.map((x) => (x.key === batch[i].key ? { ...x, info } : x))
        } catch (err) {
          console.error(`upload failed: ${f.name} (${f.size} bytes): ${err.message}`)
          pending = pending.map((x) => (x.key === batch[i].key ? { ...x, error: err.message } : x))
        }
      }),
    )
  }

  function drop(e) {
    e.preventDefault()
    dragging = false
    if (room.access && e.dataTransfer?.files?.length) addFiles([...e.dataTransfer.files])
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
    if (!isBrowser && (types.includes('text/uri-list') || /^file:\/\//m.test(plain))) {
      e.preventDefault()
      platform.clipboardFiles().then((list) => {
        if (list.length) addFiles(asFiles(list))
        else if (plain) document.execCommand('insertText', false, plain)
      })
    }
  }
  $effect(() =>
    platform.onPasteFiles?.((list) => {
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
    if (text.trim()) conn.sendTyping(room.id)
    const caret = input?.selectionStart ?? text.length
    // After @: the start of a name, spaces included (names can have them).
    const m = /(^|\s)@([^@\n]{0,32})$/u.exec(text.slice(0, caret))
    if (!m || (m[2].includes(' ') && !conn.members.some((x) => x.name.toLowerCase().startsWith(m[2].toLowerCase())))) {
      suggest = { list: [], at: -1, i: 0 }
      return
    }
    const q = m[2].toLowerCase()
    const list = [...conn.members.filter((x) => x.id !== conn.you?.id && x.name.toLowerCase().startsWith(q)).map((x) => x.name), ...('everyone'.startsWith(q) && !dm ? ['everyone'] : [])].slice(0, 6)
    suggest = { list, at: caret - m[2].length - 1, i: 0 }
  }

  function mention(name) {
    const caret = input?.selectionStart ?? text.length
    const at = suggest.at >= 0 ? suggest.at : caret
    text = text.slice(0, at) + '@' + name + ' ' + text.slice(caret)
    suggest = { list: [], at: -1, i: 0 }
    const pos = at + name.length + 2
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
  function lines(t) {
    return t.split('\n').map((text) => {
      const own = text.replace(/:([a-z0-9_]{2,32}):/g, (m, n) => (conn.emoji.some((x) => x.name === n) ? '\u{1F600}' : m)) // the server's own emoji count too
      return { text, big: !!text.trim() && EMOJI_ONLY.test(own) && HAS_EMOJI.test(own) }
    })
  }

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

{#snippet media()}
    <div class="media" class:inside={side}>
      <button class="sidebtn" title={side ? 'Put the videos above the chat' : 'Put the videos beside the chat'} onclick={toggleSide}>{side ? '⬒' : '◨'}</button>
      {#if big}
        <div class="stage" style="height: {stageH}px" bind:this={stageEl} ondblclick={() => full(stageEl)} oncontextmenu={(e) => videoMenu(e, big)} role="presentation">
          {#if big.track}<div class="screen" class:mirror={big.mirror} use:attach={big.track}></div>
          {:else}<div class="noprev"><button onclick={() => voice.previewOwn(true)}>Show preview</button><span class="muted small">Off to spare your graphics card; others see it either way.</span></div>{/if}
          {#if info?.key === big.key}{@render infoBox()}{/if}
          <div class="stagebar">
            <span>{big.label}</span>
            <span class="grow"></span>
            <button title="Fullscreen (or double-click)" onclick={() => full(stageEl)}><Maximize size={15} /></button>
            <button title="Pop out into its own window" onclick={() => popOut(big)}>⧉</button>
            {#if big.kind === 'share' && !big.local && voice.stage}
              <button title="The stream's sound: volume and evening-out" class:on={soundOpen} onclick={(e) => (e.stopPropagation(), (soundOpen = !soundOpen))}>🔊 {Math.round(voice.streamVolume(voice.stage.id) * 100)}%</button>
              {#if soundOpen}
                <div class="streamsound" role="presentation" onclick={(e) => e.stopPropagation()} ondblclick={(e) => e.stopPropagation()}>
                  <input type="range" min="0" max="3" step="0.05" value={voice.streamVolume(voice.stage.id)} oninput={(e) => voice.setStreamVolume(voice.stage.id, Number(e.target.value))} aria-label="Stream volume" title="Up to 300%; a limiter keeps loud moments from crackling" />
                  <label><input type="checkbox" checked={!!voice.streamEven[voice.stage.id]} onchange={(e) => voice.setStreamEven(voice.stage.id, e.target.checked)} /> Even out (quiet and loud parts closer together)</label>
                </div>
              {/if}
            {/if}
            {#if big.kind === 'share' && !big.local}<button onclick={() => voice.unwatch()}>Stop watching</button>{/if}
            <button title="Back to small" onclick={() => (focus = 'none')}><Minimize size={15} /></button>
          </div>
        </div>
        <div class="resize" title="Drag to resize" onpointerdown={startResize} role="separator" aria-orientation="horizontal"></div>
      {/if}
      <div class="tiles">
        {#each videos.filter((v) => v.key !== big?.key) as v (v.key)}
          <div class="tile" class:share={v.kind === 'share'} oncontextmenu={(e) => videoMenu(e, v)} role="presentation">
            {#if v.track}
              <button class="pick" title="Click to enlarge, double-click for fullscreen" onclick={() => (focus = v.key)} ondblclick={(e) => full(e.currentTarget.parentElement)}>
                <div class="video" class:mirror={v.mirror} use:attach={v.track}></div>
              </button>
            {:else}
              <div class="noprev"><button onclick={() => voice.previewOwn(true)}>Show preview</button></div>
            {/if}
            {#if info?.key === v.key}{@render infoBox()}{/if}
            <span class="tname">{v.label}</span>
            <button class="tfull" title="Fullscreen" onclick={(e) => full(e.currentTarget.parentElement)}><Maximize size={13} /></button>
            <button class="tfull tpop" title="Pop out into its own window" onclick={() => popOut(v)}>⧉</button>
          </div>
        {/each}
      </div>
    </div>
{/snippet}

<section
  class="chat"
  aria-label={title}
  ondragover={(e) => (e.preventDefault(), room.access && (dragging = true))}
  ondragleave={(e) => e.currentTarget === e.target && (dragging = false)}
  ondrop={drop}
>
  <header>
    <span class="mark">{dm ? '@' : room.private ? (room.access ? '🔓' : '🔒') : '#'}</span>
    <h2>{dm ? conn.roomName(room) : room.name}</h2>
    {#if dm}<span class="muted">direct messages: only the two of you</span>{:else if room.private}<span class="muted">{room.private === 'password' ? 'private, with a password' : 'private, for listed members'}</span>{/if}
    <span class="grow"></span>
    {#if room.access && room.table}<button class="tablebtn" class:on={showTable} onclick={toggleTable} title={showTable ? 'Back to the messages' : "The room's table: cards, dice and tokens to play with together"}>{showTable ? '💬 Messages' : '🎲 Table'}</button>
      <button class="tablebtn" onclick={popTable} title="Open the table in a window of its own, as big as you like">⧉</button>
    {:else if room.access && !dm && canChangeRoom}<button class="addtable" onclick={() => conn.send({ type: 'table-add', room_id: room.id })} title="Put a table in this room: cards, dice and tokens to play with together (you can take it away again)">＋ Table</button>{/if}
    {#if conn.voiceOn && room.access}
      {#if voice.isIn(conn, room.id)}
        <span class="invoice">In this room's voice</span>
      {:else}
        <button class="primary joinvoice" onclick={() => voice.join(conn, room.id)}>Join voice</button>
      {/if}
    {/if}
  </header>
  <div class="body">
  <div class="main">
  {#if voice.isIn(conn, room.id) && (voice.shares.length || liveHere.length)}
    <div class="cards">
      {#each voice.shares as s (s.id)}
        <div class="card">
          {#if s.game}
            <span>🎮 <b>{s.local ? 'You are' : `${s.name} is`}</b> sharing {s.local ? 'your' : 'their'} game {#if s.local}<span class="muted">for anyone who wants to watch</span>{/if}</span>
          {:else}
            <span>📺 <b>{s.local ? 'You are' : `${s.name} is`}</b> sharing {s.local ? 'your' : 'their'} screen</span>
          {/if}
          {#if s.local && s.game}
            <button onclick={() => voice.stopGame()} title="Stop showing your game in the call (Play Together goes on)">Stop sharing</button>
          {:else if s.local}
            <button onclick={() => voice.toggleShare()}>Stop sharing</button>
          {:else if voice.watching === s.id}
            <button onclick={() => voice.unwatch()}>Stop watching</button>
          {:else}
            <button class="primary" onclick={() => voice.watch(s.id)}>Watch</button>
          {/if}
        </div>
      {/each}
      {#each (isBrowser ? [] : liveHere) as m (m.id)}
        <div class="card">
          <span>🎮 <b>{m.id === conn.you?.id ? 'You are' : `${m.name} is`}</b> live for Play Together <span class="muted">{conn.live[m.id]?.title || ''}</span></span>
          {#if m.id === conn.you?.id}
            <button onclick={() => stream.stopLive()}>Stop</button>
          {:else if stream.playing?.hostId === m.id && stream.playing.state === 'asking'}
            <span class="muted small">Waiting for {m.name} to let you in...</span>
            <button onclick={() => stream.leave()}>Cancel</button>
          {:else if stream.playing?.hostId === m.id}
            <button onclick={() => stream.leave()}>Leave</button>
          {:else}
            <button class="primary" onclick={() => stream.join(conn, m.id)} title="Asks {m.name} to let you play: their game opens on your screen and your controller plays">Ask to play</button>
          {/if}
        </div>
        {#if m.id === conn.you?.id && stream.players.length}
          <div class="card players">
            {#each stream.players as p, i (p.id)}
              <span class="player">🎮 <b>{p.name}</b> <span class="muted small">player {i + 2}</span>
                <button onclick={() => stream.takeBack(p.id)} title="Unplugs their controller and closes their game window">Take controller back</button></span>
            {/each}
          </div>
        {/if}
      {/each}
    </div>
  {/if}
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
        <p>This room is for the members the owner picked. Ask them to add you.</p>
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
      <Table {conn} {room} />
    {:else}
    <div class="messages" bind:this={list} onscroll={scrolled}>
      {#if chat?.done}
        <p class="start muted">This is the start of {title}.</p>
      {:else if chat?.loading}
        <p class="start muted">Loading...</p>
      {/if}
      {#each messages as m, i (m.id || i)}
        <div class="msg" class:first={starts(i)} class:forme={conn.forYou(m)} id={m.id ? 'msg-' + m.id : undefined} oncontextmenu={(e) => msgMenu(e, m)} role="article">
          {#if starts(i)}
            <div class="who"><Avatar {conn} member={conn.member(m.member_id) || { id: m.member_id, name: m.member }} size={22} dot={false} /> <b style:color={conn.colorOf(conn.member(m.member_id)) || null}>{m.member}</b> <span class="muted">{when(m.at)}</span></div>
          {/if}
          {#if m.reply}
            <button class="quote" onclick={() => jump(m.reply.id)} title="Go to the message">↪ <b>{m.reply.member}</b> {m.reply.text || (m.reply.files ? '(a file)' : '')}</button>
          {:else if m.reply_to}
            <div class="quote muted">↪ a message that's gone</div>
          {/if}
          {#if editing === m.id}
            <textarea
              class="edit"
              bind:value={editText}
              onkeydown={(e) => (e.key === 'Enter' && !e.shiftKey ? (e.preventDefault(), saveEdit(m)) : e.key === 'Escape' && (editing = null))}
              autofocus
            ></textarea>
            <div class="muted small">Enter to save, Escape to cancel</div>
          {:else if m.text}
            <div class="text">
              {#each lines(m.text) as l, i}{#if i}{'\n'}{/if}<span class:bigemoji={l.big}>{#each parts(l.text) as p}{#if p.link}<a href={p.link} target="_blank" rel="noreferrer">{p.link}</a>{:else if p.join}<a href={p.join} title="Add this server to your list" onclick={(e) => (e.preventDefault(), window.dispatchEvent(new CustomEvent('eris-join-link', { detail: p.join })))}>{p.join}</a>{:else if p.mention}<span class="mention" class:me={p.me}>{p.mention}</span>{:else if p.emoji}<img class="cemoji" src={conn.emojiUrl(p.emoji)} alt=":{p.emoji}:" title=":{p.emoji}:" />{:else}{p.text}{/if}{/each}</span>{/each}{#if m.edited}<span class="edited muted small" title={`Edited ${new Date(m.edited).toLocaleString()}`}>(edited {when(m.edited)})</span>{/if}
            </div>
          {/if}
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
              <button class="pic" onclick={() => (preview = conn.fileUrl(f.id))} title={f.name}>
                <img src={conn.fileUrl(f.id)} alt={f.name} loading="lazy" />
              </button>
            {:else if isAudio(f)}
              <div class="file media">
                <div class="fname">{f.name} <span class="muted small">{size(f.size)}</span></div>
                <div class="row2">
                  <audio controls preload="metadata" src={conn.fileUrl(f.id)}></audio>
                  <button onclick={() => platform.download(conn.fileUrl(f.id))}>Save</button>
                </div>
              </div>
            {:else if isVideo(f)}
              <div class="file media">
                <video controls preload="metadata" src={conn.fileUrl(f.id)}><track kind="captions" /></video>
                <div class="row2"><span class="fname">{f.name} <span class="muted small">{size(f.size)}</span></span>
                  <button onclick={() => platform.download(conn.fileUrl(f.id))}>Save</button></div>
              </div>
            {:else}
              <div class="file">
                <span class="icon">📄</span>
                <div><div class="fname">{f.name}</div><div class="muted small">{size(f.size)}</div></div>
                {#if /\.eris-game\.json$/i.test(f.name)}
                  <!-- A game pack: set out on this room's table, or kept in your own games (Table.svelte). -->
                  {#if room.table && room.access}<button title="Set it out on this room's table" onclick={() => { showTable = true; tableOpen.set(tableKey, true); setTimeout(() => window.dispatchEvent(new CustomEvent('eris-table-pack', { detail: { room: room.id, url: conn.fileUrl(f.id) } })), 600) }}>Set out on the table</button>{/if}
                  <button title="Keep it in your own games, for any table" onclick={() => keepGame(f)}>Add to my games</button>
                {/if}
                <button onclick={() => platform.download(conn.fileUrl(f.id))}>Save</button>
              </div>
            {/if}
          {/each}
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

    <div class="compose">
      <div class="typing muted small">{#if typers.length}{typers.length === 1 ? `${typers[0]} is typing...` : typers.length === 2 ? `${typers[0]} and ${typers[1]} are typing...` : 'Several people are typing...'}{/if}</div>
      {#if suggest.list.length}
        <div class="suggest" role="listbox">
          {#each suggest.list as name, i (name)}
            <button role="option" aria-selected={i === suggest.i} class:sel={i === suggest.i} onmousedown={(e) => (e.preventDefault(), mention(name))}>@{name}</button>
          {/each}
        </div>
      {/if}
      {#if replying}
        <div class="replying">↪ Replying to <b>{replying.member}</b> <span class="muted">{(replying.text || '(a file)').slice(0, 80)}</span>
          <button title="Cancel (Escape)" onclick={() => (replying = null)}>×</button></div>
      {/if}
      {#if pending.length}
        <div class="pending">
          {#each pending as p (p.key)}
            <span class="chip" class:bad={p.error} title={p.error}>
              {#if p.thumb}<img class="thumb" src={p.thumb} alt="" />{/if}
              {p.error ? '⚠ ' : p.info ? '' : '⏳ '}{p.name}
              <button onclick={() => (pending = pending.filter((x) => x.key !== p.key))}>×</button>
            </span>
          {/each}
        </div>
      {/if}
      <div class="row">
        <button class="attach" title={`Attach files (up to ${conn.maxFileMB} MB each)`} onclick={() => picker.click()}>+</button>
        <input type="file" multiple hidden bind:this={picker} onchange={(e) => (addFiles([...e.target.files]), (e.target.value = ''))} />
        <textarea bind:this={input} bind:value={text} onkeydown={keydown} onpaste={paste} rows="1" oninput={typed} onclick={typed} disabled={!conn.canIn('send', room)} placeholder={conn.canIn('send', room) ? `Message ${title}` : "You can't send messages in this room"}></textarea>
        <button class="emojibtn" title="Emoji (this server's own too)" onclick={emojiButton}>😀</button>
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
  .chat { flex: 1; display: flex; flex-direction: column; min-width: 0; position: relative; }
  header { display: flex; align-items: baseline; gap: 8px; padding: 12px 18px; border-bottom: 1px solid var(--border); }
  .grow { flex: 1; }
  .invoice { color: var(--good); font-size: 12px; font-weight: 600; }
  .joinvoice { padding: 4px 12px; font-size: 13px; }
  .tablebtn { padding: 4px 12px; font-size: 13px; }
  .tableaway { flex: 1; display: grid; place-content: center; gap: 10px; justify-items: center; color: var(--muted); background: #1e5a3c; }
  .tablebtn.on { border-color: var(--focus); }
  .cards { display: grid; gap: 6px; padding: 10px 18px 0; }
  .card { display: flex; align-items: center; gap: 10px; justify-content: space-between; background: var(--surface); border: 1px solid var(--border); border-radius: var(--radius); padding: 6px 10px; }
  .card button { padding: 4px 12px; font-size: 13px; }
  .card.players { justify-content: flex-start; flex-wrap: wrap; gap: 14px; }
  .player { display: inline-flex; align-items: center; gap: 6px; }
  .media { padding: 10px 18px 0; display: grid; gap: 6px; position: relative; }
  .media.inside { padding: 10px 12px; }
  .sidebtn { position: absolute; top: 14px; right: 22px; z-index: 2; padding: 1px 6px; font-size: 13px; background: rgba(0, 0, 0, 0.55); border: none; opacity: 0.7; }
  .media.inside .sidebtn { right: 16px; }
  .sidebtn:hover { opacity: 1; }
  .body { flex: 1; display: flex; min-height: 0; }
  .main { flex: 1 1 0; display: flex; flex-direction: column; min-width: 300px; }
  /* Its dragged width, but it gives way before the chat gets narrow. */
  .sidepane { flex: 0 1 auto; min-width: 240px; overflow-y: auto; border-left: 1px solid var(--border); }
  .sidepane .tiles { flex-wrap: wrap; }
  .resize-x { width: 6px; margin-right: -6px; cursor: ew-resize; flex: none; z-index: 1; }
  .resize-x:hover { background: var(--surface-2); }
  .stage { position: relative; background: #000; border-radius: var(--radius); overflow: hidden; display: flex; flex-direction: column; min-height: 140px; }
  /* The whole picture always shows, with bars where its shape differs from
     the space (Discord-style): the video fills the area exactly and fits
     the picture inside it. (As a grid item it took the picture's own
     height and the bottom got cut off.) */
  .stage .screen { flex: 1; min-height: 0; position: relative; }
  .stage .screen :global(video) { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: contain; display: block; }
  .stage:fullscreen { height: 100vh !important; }
  .stagebar { display: flex; gap: 6px; align-items: center; padding: 4px 8px; background: rgba(255, 255, 255, 0.06); font-size: 13px; }
  .stagebar button { padding: 3px 8px; font-size: 12px; display: inline-grid; place-items: center; }
  .resize { height: 8px; margin: -3px 0; cursor: ns-resize; border-radius: 4px; background: linear-gradient(var(--border), var(--border)) center / 40px 3px no-repeat; }
  .resize:hover { background-color: var(--surface-2); }
  .mirror :global(video) { transform: scaleX(-1); }
  .tiles { display: flex; gap: 8px; overflow-x: auto; }
  .tile { position: relative; width: 220px; aspect-ratio: 16 / 9; background: #000; border-radius: var(--radius); overflow: hidden; flex: none; }
  .tile.share { outline: 1px solid var(--border); }
  .tile .pick { position: absolute; inset: 0; padding: 0; border: none; background: none; cursor: zoom-in; }
  .tile .video { width: 100%; height: 100%; position: relative; }
  .tile :global(video) { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; display: block; }
  .tile.share :global(video) { object-fit: contain; }
  .tile:fullscreen :global(video) { object-fit: contain; }
  .tname { position: absolute; left: 6px; bottom: 6px; background: rgba(0, 0, 0, 0.6); padding: 1px 6px; border-radius: 4px; font-size: 12px; pointer-events: none; }
  .tfull { position: absolute; right: 4px; top: 4px; padding: 3px; display: none; place-items: center; background: rgba(0, 0, 0, 0.6); border: none; }
  .tile:hover .tfull { display: grid; }
  .tpop { right: 32px !important; font-size: 13px; line-height: 1; }
  header h2 { margin: 0; font-size: 16px; text-transform: none; letter-spacing: 0; color: var(--text); }
  .mark { color: var(--muted); }
  .messages { flex: 1; overflow-y: auto; padding: 8px 18px 12px; }
  .jump { position: sticky; bottom: 8px; display: block; margin: 6px 0 0 auto; padding: 4px 12px; border-radius: 14px; background: var(--accent); border: 1px solid var(--border); font-size: 12px; box-shadow: 0 4px 12px rgba(0, 0, 0, 0.4); z-index: 2; }
  .start { text-align: center; margin: 12px 0; }
  .msg { position: relative; padding: 2px 60px 2px 0; border-radius: var(--radius); }
  .msg.first { margin-top: 12px; }
  .msg:hover { background: rgba(255, 255, 255, 0.03); }
  .who { margin-bottom: 2px; display: flex; align-items: center; gap: 7px; }
  .who .muted { font-size: 12px; margin-left: 6px; }
  .text { white-space: pre-wrap; word-wrap: break-word; line-height: 1.4; user-select: text; }
  .text a { color: #6cb4ff; }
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
  .yt { display: block; width: min(560px, 100%); aspect-ratio: 16 / 9; border: none; border-radius: 8px; margin-top: 4px; background: #000; }
  .cemoji { width: 22px; height: 22px; object-fit: contain; vertical-align: -5px; }
  .bigemoji { font-size: 3em; line-height: 1.2; }
  .bigemoji .cemoji { width: 66px; height: 66px; vertical-align: middle; }
  .remoji { width: 16px; height: 16px; object-fit: contain; vertical-align: -3px; }
  .emojibtn { padding: 4px 6px; font-size: 18px; line-height: 1; background: none; border: none; filter: grayscale(0.4); }
  .emojibtn:hover { filter: none; background: var(--surface-2); }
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
  .edit { width: 100%; min-height: 60px; max-height: 60vh; field-sizing: content; resize: vertical; font: inherit; color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: var(--radius); padding: 6px 8px; }
  .pic { display: block; padding: 0; margin: 4px 0; background: none; border: none; }
  .pic img { max-width: min(420px, 100%); max-height: 320px; border-radius: var(--radius); display: block; }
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
  .row { display: flex; gap: 8px; align-items: flex-end; background: var(--surface); border: 1px solid var(--border); border-radius: 8px; padding: 6px; }
  .row textarea { flex: 1; resize: none; max-height: 200px; min-height: 22px; font: inherit; color: var(--text); background: none; border: none; outline: none; padding: 6px 4px; field-sizing: content; }
  .attach { font-size: 18px; line-height: 1; padding: 4px 10px; }
  .locked { margin: 40px auto; max-width: 380px; text-align: center; display: grid; gap: 10px; }
  .locked form { display: flex; gap: 8px; }
  .locked button { white-space: nowrap; }
  .dropzone { position: absolute; inset: 0; background: rgba(15, 52, 96, 0.85); display: grid; place-items: center; font-size: 18px; border: 2px dashed var(--muted); pointer-events: none; }
  .lightbox { position: fixed; inset: 0; background: rgba(0, 0, 0, 0.85); display: grid; place-items: center; border: none; border-radius: 0; z-index: 10; }
  .lightbox img { max-width: 92vw; max-height: 92vh; }
  .noprev { width: 100%; height: 100%; display: grid; place-content: center; justify-items: center; gap: 6px; background: #000; }
  .info { position: absolute; top: 8px; left: 8px; z-index: 3; background: rgba(0, 0, 0, 0.75); color: #fff; font-size: 12px; padding: 8px 10px; border-radius: 6px; line-height: 1.5; pointer-events: auto; cursor: pointer; }
  .info .k { color: #aaa; display: inline-block; min-width: 96px; }
  .typing { height: 16px; line-height: 16px; font-size: 12px; padding: 0 4px; overflow: hidden; }
  .addtable { font-size: 12px; padding: 4px 10px; opacity: 0.8; }
  .streamsound { position: absolute; bottom: 44px; right: 8px; z-index: 4; display: grid; gap: 8px; width: min(260px, calc(100% - 16px)); box-sizing: border-box; padding: 10px 12px; background: var(--surface); border: 1px solid var(--border); border-radius: 8px; box-shadow: 0 8px 24px rgba(0, 0, 0, 0.45); font-size: 12px; }
  .streamsound input[type='range'] { width: 100%; }
  .streamsound label { display: flex; gap: 6px; align-items: center; }
  .streamsound label input { width: auto; }
</style>

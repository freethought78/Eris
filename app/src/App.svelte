<script>
  import { bridge, isWeb } from './lib/bridge.js'
  import { mount, onMount, tick, unmount, untrack } from 'svelte'
  import { Conn, join, parseLink, webLink } from './lib/conn.svelte.js'
  import { stream, setQuality } from './lib/stream.svelte.js'
  import { watchers, statsFor } from './lib/peer.svelte.js'
  import { update, videoTools } from './lib/update.svelte.js'
  import ProgressPanel from './lib/ProgressPanel.svelte'
  import AddServer from './lib/AddServer.svelte'
  import { DEV_SERVER, WEB_SERVER, TEST } from './lib/defaults.js'
  import Rooms from './lib/Rooms.svelte'
  import Chat from './lib/Chat.svelte'
  import Grip from './lib/Grip.svelte'
  import { sizesBack } from './lib/sizes.svelte.js'
  import { IDLE_AFTER } from './lib/status.js'
  import Members from './lib/Members.svelte'
  import RoomDialog from './lib/RoomDialog.svelte'
  import Settings from './lib/Settings.svelte'
  import SettingsWindow from './lib/SettingsWindow.svelte'
  import ServerSettings, { sectionsOf } from './lib/ServerSettings.svelte'
  import InviteBox from './lib/InviteBox.svelte'
  import { inviting } from './lib/invites.svelte.js'
  import { openSettingsWindow, here, serverWindow } from './lib/windows.js'
  import Gear from '@lucide/svelte/icons/settings'
  import PanelLeft from '@lucide/svelte/icons/panel-left'
  import PanelRight from '@lucide/svelte/icons/panel-right'
  import MenuIcon from '@lucide/svelte/icons/menu'
  import UsersIcon from '@lucide/svelte/icons/users'
  import PhoneIcon from '@lucide/svelte/icons/phone'
  import SharePicker from './lib/SharePicker.svelte'
  import GameView from './lib/GameView.svelte'
  import { relay } from './lib/relay.svelte.js'
  import MemberRoles from './lib/MemberRoles.svelte'
  import { voice } from './lib/voice.svelte.js'
  import { notes } from './lib/notes.svelte.js'
  import { account } from './lib/account.svelte.js'
  import ErisInbox from './lib/ErisInbox.svelte'
  import { menu } from './lib/menu.svelte.js'
  import ContextMenu from './lib/ContextMenu.svelte'
  import AskBox from './lib/AskBox.svelte'
  import RoomRemove from './lib/RoomRemove.svelte'
  import PictureCrop from './lib/PictureCrop.svelte'
  import { ring, play, setQuiet, setDnd } from './lib/sounds.js'
  import { watchCallSounds } from './lib/callsounds.svelte.js'
  import { diag } from './lib/diag.svelte.js'
  import { httpBase } from './lib/conn.svelte.js'
  import { plainText } from './lib/format.js'
  import { goToMessage } from './lib/goto.js'
  import { savePalette } from './lib/palette.js'
  import logo from '../build/icon.svg'
  import { netState } from './lib/netstate.svelte.js'

  let servers = $state([]) // saved: {address, token, name, role}
  let conns = $state({}) // address -> Conn
  let selected = $state(null) // address
  let adding = $state(false)
  let addInitial = $state({})
  let info = $state({ canHost: false, version: '' })
  let testNotes = $state(0) // notifications logged instead of shown (automated tests)
  // The server list (left) and the members list (right) can be hidden
  // (Dev Notes #133), remembered on this PC.
  const shown = (k) => localStorage.getItem(k) !== '0'
  let showServers = $state(shown('eris-show-servers'))
  let showMembers = $state(shown('eris-show-members'))
  // The rooms' and the members' widths, dragged at their edges (Grip.svelte,
  // Dev Notes #308), kept on this PC; 0: their own.
  const keptWidth = (key) => Number(localStorage.getItem(key)) || 0
  let roomsW = $state(keptWidth('eris-rooms-width'))
  let membersW = $state(keptWidth('eris-members-width'))
  function togglePanel(which) {
    if (which === 'servers') showServers = !showServers
    else showMembers = !showMembers
    try {
      localStorage.setItem('eris-show-' + which, (which === 'servers' ? showServers : showMembers) ? '1' : '0')
    } catch {}
  }
  // Phones (the web client on a phone, or a narrow window): the chat fills
  // the screen, and the servers with the rooms, or the members, slide over
  // it from a button in the header, one at a time.
  const phoneQuery = typeof matchMedia === 'function' ? matchMedia('(max-width: 700px)') : null
  let narrow = $state(!!phoneQuery?.matches)
  let phonePanel = $state(null) // null, 'rooms' or 'members'
  phoneQuery?.addEventListener('change', (e) => ((narrow = e.matches), (phonePanel = null)))
  const phoneToggle = (p) => (phonePanel = phonePanel === p ? null : p)
  let incoming = $state(null) // {c, address, room, from, at}: a call ringing for us
  let autoAnswer = false // automated tests: accept calls
  let stopRing = null
  // Passing news goes by itself (Dev Notes #170): a call note, the stream's
  // latest word, and an error that isn't about the connection itself.
  function answer(accept) {
    const i = incoming
    stopRing?.()
    stopRing = null
    incoming = null
    if (!i) return
    if (accept) {
      selected = i.address
      roomSel[i.address] = i.room
      voice.join(i.c, i.room)
    } else i.c.declineCall(i.room, i.from)
  }
  // This PC's network changed, or it woke up: is every server still there?
  // (One that isn't is connected to again at once: conn.svelte.js check.)
  // Asked as soon as anything moves, and again once it has settled.
  const stillThere = () => Object.values(conns).forEach((c) => c.check())
  bridge.onNetMoved?.(stillThere)
  bridge.onNetChange?.(stillThere)

  // The connection to a server dropping, and coming back: a sound each, and a
  // note from Eris saying when and why, for whoever wasn't looking. Only when
  // it's gone for 15 seconds: a short break is mended without a word
  // (DESIGN.md 16.52). Being removed from a server is told at once.
  const drops = {} // address -> {at, told, timer}, while a server that was connected isn't
  const wasOn = new Set()
  $effect(() => {
    for (const [addr, c] of Object.entries(conns)) {
      const now = c.status
      const d = drops[addr]
      if (now === 'online') {
        wasOn.add(addr)
        if (!d) continue
        clearTimeout(d.timer)
        delete drops[addr]
        const s = Math.round((Date.now() - d.at) / 1000)
        console.info(`server ${addr}: connected again after ${s} s`)
        if (!d.told) continue
        play('connection', true)
        const clock = (t) => new Date(t).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })
        untrack(() => notes.post(`Lost the connection to ${c.serverName || addr} at ${clock(d.at)}, back at ${clock(Date.now())} (${s < 90 ? `${s} seconds` : `${Math.round(s / 60)} minutes`}). ${c.lost}`.trim(), { key: 'drop:' + addr, server: addr }))
      } else if (wasOn.has(addr) && !d && now !== 'outdated') {
        const n = (drops[addr] = { at: Date.now(), told: false })
        const tell = () => {
          if (conns[addr] !== c || drops[addr] !== n || c.status === 'outdated') return
          n.told = true
          play('connection', false)
        }
        if (now === 'rejected') tell()
        else n.timer = setTimeout(tell, 15000)
      }
    }
  })

  // Do Not Disturb on any server: no notification sounds (Dev Notes #151);
  // they come back when it ends.
  $effect(() => {
    setDnd(Object.values(conns).some((c) => c.you?.status === 'dnd'))
  })

  // A call stops ringing when we join its room's voice ourselves (not with
  // Accept: Dev Notes #86), when the caller hangs up, or after 30 seconds.
  $effect(() => {
    if (incoming && voice.isIn(incoming.c, incoming.room)) {
      stopRing?.()
      stopRing = null
      incoming = null
    }
  })
  $effect(() => {
    const t = setInterval(() => {
      if (!incoming) return
      const age = Date.now() - incoming.at
      const gone = age > 5000 && incoming.c.voice[incoming.from] !== incoming.room
      if (age > 30000 || gone) {
        const { c, from } = incoming
        notes.post(`📞 Missed call from ${c.member(from)?.name || 'someone'}.`, {
          server: c.entry.address,
          actions: [{ label: 'Call back', primary: true, run: () => (c.call(from), 'Called back') }],
        })
        stopRing?.()
        stopRing = null
        incoming = null
      }
    }, 1000)
    return () => clearInterval(t)
  })

  let conn = $derived(selected ? conns[selected] : null)
  diag.looking = () => conn
  // Opening a server that's off tries it at once (between tries it may be
  // waiting up to a minute: conn.svelte.js).
  // (Only which server is open counts here, not its status changing.)
  $effect(() => {
    const c = conn
    untrack(() => c?.retryNow())
  })
  // Passing news goes to the corner as a small line that goes by itself
  // (Dev Notes #188); a connection's trouble stays while it's offline.
  $effect(() => {
    if (!stream.notice) return
    notes.say(stream.notice)
    stream.notice = ''
  })
  $effect(() => {
    if (!voice.error) return
    notes.say(voice.error, { bad: true })
    voice.error = ''
  })
  $effect(() => {
    if (!conn?.error || conn.status !== 'online') return
    notes.say(conn.error, { bad: true })
    conn.error = ''
  })
  let roomSel = $state({}) // server address -> the room shown
  let roomDialog = $state(null) // {room} while adding or changing a room
  let settings = $state(null) // the section open in Settings, or null
  let settingsOver = $state(false) // Settings over Eris: on a phone, or where it can't have its own window
  // openSettings: already open, it comes forward as it is (or on the section asked for).
  function openSettings(section = '') {
    if (!settings || section) settings = section || 'voice'
    bridge.frontSettings?.()
  }
  const settingsProps = {
    get table() { return !servers.length || Object.values(conns).some((c) => c.hasModule('table')) },
    get info() { return info },
    get section() { return settings },
    onclose: () => (settings = null),
  }
  // One server's settings (DESIGN.md 16.65), a window for each. 'host': this
  // PC's server before it's in the list.
  const HOST = 'host'
  let serverWins = $state({}) // address (or HOST) -> {section, over: drawn over Eris}
  const hostsHere = (address) => !!hostInfo?.canHost && (address === HOST || (!!conns[address] && isLocalServer(conns[address])))
  const serverSections = (address) => sectionsOf(conns[address] || null, hostsHere(address))
  const serverProps = (address) => ({
    get conn() { return conns[address] || null },
    get host() { return hostsHere(address) },
    get info() { return info },
    get section() { return serverWins[address]?.section || '' },
    get localApi() { return localApi },
    get remoteApi() { return remoteApi },
    onjoin: (st) => (closeServerSettings(address), joinOwn(st)),
    listed: (st) => !!ownListed(st),
    // The link people join by, with its secret (undefined: we aren't in it, or it's from before).
    linkOf: async (st) => {
      const { pin } = parseLink(st.join_link)
      const c = Object.values(conns).find((c) => c.entry.pin && c.entry.pin === pin)
      return c?.locked && c.vaultState === 'open' ? c.publicLink() : undefined
    },
    onclose: () => (closeServerSettings(address), checkHost()),
  })
  const serverParts = {} // address -> closes its window
  // openServerSettings: a window for that server, or its own brought forward.
  function openServerSettings(address, section = '') {
    if (serverWins[address]) {
      if (section) serverWins[address].section = section
      bridge.frontSettings?.(serverWindow(address))
      return
    }
    const props = serverProps(address)
    serverWins[address] = { section, over: false }
    const w = narrow ? null : openSettingsWindow(props.onclose, serverWindow(address), `${conns[address]?.serverName || 'Your server'}: settings - Eris`)
    if (!w) return (serverWins[address].over = true)
    const part = mount(SettingsWindow, { target: w.target, props: { win: w.win, rest: props, server: true } })
    voice.hearKeys?.(w.win)
    serverParts[address] = () => (unmount(part), w.close())
  }
  function closeServerSettings(address) {
    delete serverWins[address]
    const end = serverParts[address]
    delete serverParts[address]
    end?.()
  }
  // serverItems: a right-click's choices about a server: on its icon, a room,
  // or the empty space in the rooms list.
  function serverItems(address, e) {
    const c = conns[address]
    return [
      c?.status === 'online' && c.locked && c.inviteRule.any && { label: 'Invite someone...', onclick: () => inviting.open(c, e.clientX, e.clientY) },
      serverSections(address).length && { label: 'Server settings...', onclick: () => openServerSettings(address) },
    ].filter(Boolean)
  }
  const dayOf = (on) => new Date(on * 1000).toLocaleDateString([], { weekday: 'long', day: 'numeric', month: 'long' })
  function serverMenu(e, address) {
    const c = conns[address]
    const items = serverItems(address, e)
    if (items.length) items.push('sep')
    if (c?.mayLeave()) {
      if (c.you?.role === 'owner') items.push({ label: 'Leave (make someone else the owner first)', disabled: true })
      else if (c.leavingOn) items.push({ label: `Stay (you leave on ${dayOf(c.leavingOn)})`, onclick: () => c.stay() })
      else items.push({ label: 'Leave server...', danger: true, onclick: () => leave(address) })
    }
    items.push({ label: 'Take off my list...', onclick: () => remove(address) })
    menu.open(e, items)
  }
  function leave(address) {
    const c = conns[address]
    const back = c.privateServer ? 'you need a new invite' : 'you join again, as a new member'
    if (confirm(`Leave ${c.serverName || 'this server'}?\n\nYou leave in 7 days, on all your devices; until then you can still choose to stay. Then your profile, roles and place in its rooms go, and to come back ${back}. What you wrote stays, marked (left).`)) c.leave()
  }
  // Left, or let go: off the list by itself.
  $effect(() => {
    for (const [address, c] of Object.entries(conns))
      if (c.gone) untrack(() => (notes.say(`You left ${c.serverName || address}.`), drop(address)))
  })
  // A window of its own (DESIGN.md 16.57), drawn from here: windows.js.
  let settingsOpen = $derived(!!settings)
  $effect(() => {
    if (!settingsOpen) return
    return untrack(() => {
      const w = narrow ? null : openSettingsWindow(settingsProps.onclose)
      settingsOver = !w
      if (!w) return
      w.win.addEventListener('keydown', sizeKey)
      voice.hearKeys?.(w.win)
      const part = mount(SettingsWindow, { target: w.target, props: { win: w.win, rest: settingsProps } })
      return () => {
        unmount(part)
        w.close()
      }
    })
  })
  let hostInfo = $state(null) // this PC's server (main/host.js status)

  // This PC's server: is it running, and which saved server is it?
  // Screenshots of this update's screens (test only: ERIS_SHOTS).
  async function moreShots(c) {
    const until = (f) => new Promise((res) => { const t = setInterval(() => { if (f()) { clearInterval(t); res() } }, 200) })
    const r0 = c.roomList[0]
    c.sendMessage(r0.id, '**Bold**, *italic*, ~~struck~~, `code` and ||a spoiler||\n> a quote from someone\n```\nlet board = setup("go")\n```', [])
    c.sendPoll(r0.id, { question: 'Game night: what do we play?', options: ['Chess', 'Go', 'Backgammon'], multi: false })
    c.setProfile({ about: 'Plays board games on Fridays.', accent: '#4ecca3', name_color: '#ff7a59', name_color2: '#b48cff' })
    const cv = Object.assign(document.createElement('canvas'), { width: 680, height: 240 })
    const g = cv.getContext('2d')
    const gr = g.createLinearGradient(0, 0, 680, 240)
    gr.addColorStop(0, '#0f3460')
    gr.addColorStop(1, '#4ecca3')
    g.fillStyle = gr
    g.fillRect(0, 0, 680, 240)
    await c.setBanner(new File([await new Promise((r) => cv.toBlob(r, 'image/png'))], 'b.png', { type: 'image/png' }))
    c.saveRole({ id: 0, name: 'Mods', color: '#3fa7d6', icon: '🛡️', perms: 0 })
    await until(() => c.roles.some((x) => x.name === 'Mods'))
    c.setMemberRoles(c.you.id, [c.roles.find((x) => x.name === 'Mods').id])
    c.updateRoom(r0.id, { name: r0.name, private: '', password: '', allowed: [], temporary: !!r0.temporary, mic_queue: !!r0.mic_queue, pc_sound: !!r0.pc_sound, topic: 'Board games, card games and the odd chat' })
    await until(() => c.chat[r0.id]?.messages.some((m) => m.poll))
    const pm = c.chat[r0.id].messages.find((m) => m.poll)
    c.vote(pm.id, 1, true)
    c.pin(pm.id, true)
    await until(() => c.chat[r0.id].messages.find((m) => m.id === pm.id)?.pinned)
    await settled()
    await bridge.testShot('chat2')
    document.querySelector('.hbtn[title="Search messages"]')?.click()
    await settled()
    const inp = document.querySelector('.finder input')
    inp.value = 'went'
    inp.dispatchEvent(new Event('input', { bubbles: true }))
    document.querySelector('.finder .fhead button')?.click()
    await settled()
    await bridge.testShot('search')
    document.querySelector('.finder .x')?.click()
    document.querySelector('.members .m')?.click()
    await settled()
    await bridge.testShot('card')
    document.querySelector('.shade')?.click()
    savePalette({ preset: 'light' })
    await settled()
    await bridge.testShot('light')
    savePalette({ preset: 'nord' })
    await settled()
    await bridge.testShot('nord')
    savePalette({ preset: 'classic' })
    await settled()
    document.querySelector('.mebtn')?.click()
    await settled()
    ;[...document.querySelectorAll('.menu button')].find((b) => b.textContent.includes('Edit profile'))?.click()
    await settled()
    await bridge.testShot('profile')
    document.querySelector('.dialog .acts button')?.click()
    settings = 'look'
    await settled()
    await bridge.testShot('appearance', true)
    settings = null
  }

  async function checkHost() {
    try {
      hostInfo = await bridge.hostStatus()
      relay.hosting = !!hostInfo?.running
    } catch {}
  }
  checkHost()
  setInterval(checkHost, 15000)

  function isLocalServer(c) {
    if (!hostInfo?.settings || !c) return false
    const port = String(hostInfo.settings.addr).split(':').pop() || '7300'
    const names = [hostInfo.settings.public, '127.0.0.1', 'localhost'].filter(Boolean)
    return names.some((h) => c.entry.address === `${h}:${port}`)
  }

  // Our own server on this PC, and it isn't running: no tries until it is
  // (checkHost looks every 15 s, and at once when it's started here). Only at
  // this PC's own address: a public name may lead to another machine.
  $effect(() => {
    const off = !!hostInfo && !hostInfo.running
    for (const c of Object.values(conns)) {
      const parked = off && /^(127\.0\.0\.1|localhost):/.test(c.entry.address) && isLocalServer(c)
      untrack(() => c.park(parked))
    }
  })

  let startingLocal = $state(false)
  async function startLocal() {
    startingLocal = true
    const r = await bridge.hostStart()
    startingLocal = false
    await checkHost()
    if (!r.ok) conn.error = r.error
    else conn.connect()
  }
  // Live for Play Together and in a voice room on the same server: the game
  // goes to the call too, for spectators (voice.setGameShare).
  $effect(() => {
    voice.setGameShare(stream.live && !!stream.hostConn && voice.conn === stream.hostConn && !!voice.state && voice.state !== 'connecting')
  })
  // A call that takes turns: your microphone stays closed until you're
  // first in line, unless you run the room (Dev Notes #60). Only switched on
  // once the call is connected (voice.setHeld), never while it connects. Nor
  // is it open in a room where you may not speak.
  $effect(() => {
    const c = voice.conn
    const r = c?.room(voice.roomId)
    const line = c?.queues?.[voice.roomId] || []
    voice.setHeld(!!(voice.state === 'connected' && (voice.mayNot('speak') || (r?.mic_queue && !c.runsRoom(r) && line[0] !== c.you?.id))))
  })
  const cap = (w) => (w ? w[0].toUpperCase() + w.slice(1) : w)
  let room = $derived(conn ? conn.rooms.find((r) => r.id === roomSel[conn.entry.address]) || conn.rooms[0] : null)
  // Another room or server shown (clicked, a call, a link): the Eris view closes.
  $effect(() => {
    selected
    if (conn) roomSel[conn.entry.address]
    notes.show(false)
  })

  // A server that moved to another name (DESIGN.md 16.13): it gives its
  // own address; if that isn't the one saved here, and the server answers
  // there with the same key (the pin moves with it, so nothing else can),
  // the new address is saved for the next start. Read markers and
  // notification choices go with it.
  const movedTo = new Map() // old address -> new
  async function followMove(c) {
    const to = c.homeAddress
    const from = c.entry.address
    if (!to || to === from || movedTo.get(from) === to) return
    if (!(await bridge.pinMove?.({ from, to }))) return
    const r = await bridge.api({ method: 'GET', url: 'https://' + to + '/api/info' })
    if (r.status !== 200) return console.info(`server ${from} gives ${to} as its address, but it doesn't answer there yet (${r.json?.error || r.status}): staying on ${from}`)
    movedTo.set(from, to)
    try {
      for (const k of Object.keys(localStorage)) if (k.endsWith(':' + from)) localStorage.setItem(k.slice(0, -from.length) + to, localStorage.getItem(k))
    } catch {}
    await saveList()
    console.info(`server ${from} lives at ${to} now: saved, used from the next start`)
  }
  async function saveList() {
    await bridge.saveServers($state.snapshot(servers).map((s) => (movedTo.has(s.address) ? { ...s, address: movedTo.get(s.address) } : s)))
  }

  // A server whose certificate no longer matches its join link (it was set
  // up again, or the address now leads to another server): the app refuses
  // it (main.js) and says so, instead of trying in silence.
  bridge.onCertRefused?.((host) => {
    for (const [address, c] of Object.entries(conns)) {
      if (address.replace(/^\w+:\/\//, '').replace(/[/#].*$/, '').replace(/:\d+$/, '').replace(/^\[|\]$/g, '') !== host) continue
      c.identityNote = c.error = `This server's identity has changed: it isn't the server your join link was made for (it was set up again, or ${host} now leads to another one). Ask its owner for a new join link, or remove it from your list (right-click its icon).`
    }
  })

  function connect(entry) {
    const c = new Conn(entry)
    stream.attach(c)
    c.on('hello', () => (voice.rejoined(c), followMove(c), netState.watch(c)))
    c.on('device', (m) => notes.say(m.text)) // the account signed in on another device
    // Calls: ours starts (we join its voice), someone's rings, a decline.
    c.on('call', (m) => {
      if (m.type === 'call-started') {
        selected = entry.address
        roomSel[entry.address] = m.room_id
        notes.show(false)
        voice.join(c, m.room_id)
        notes.say(`Calling ${c.member(m.to)?.name || '?'}...`)
      } else if (m.type === 'call-incoming') {
        stopRing?.()
        stopRing = info?.test ? null : ring()
        incoming = { c, address: entry.address, room: m.room_id, from: m.from, at: Date.now() }
        if (info?.test) console.info(`auto test: call from ${c.member(m.from)?.name} ringing`)
        if (autoAnswer) setTimeout(() => answer(true), 1000)
      } else if (m.type === 'voice-moved') {
        // Someone with Move members moved us to another room's call (Dev
        // Notes #102): we join it the ordinary way, as a double-click would.
        if (voice.conn !== c || !voice.state) return // this window isn't in the call
        const shared = voice.sharing
        voice.join(c, m.room_id)
        notes.say(`${m.by} moved you to #${c.room(m.room_id)?.name || '?'}.` + (shared ? ' Your share ended with the move: start it again here.' : ''))
      } else if (m.type === 'voice-out') {
        // We may not be in that call (any more): out of it, and told why.
        if (voice.conn !== c || !voice.state || voice.roomId !== m.room_id) return
        if (stream.hosting) stream.stopLive()
        voice.leave()
        notes.say(m.why)
      } else if (m.type === 'call-declined') notes.say(`${c.member(m.from)?.name || 'They'} declined the call.`)
    })
    // A direct message opened (from a member's menu): show it.
    c.on('dm', (roomId) => (notes.show(false), (selected = entry.address), (roomSel[entry.address] = roomId)))
    // A message for you (@mention, direct message): a desktop notification,
    // unless it's in the room you're looking at now.
    c.on('notify', (m) => {
      const here = document.hasFocus() && selected === entry.address && room?.id === m.room_id
      if (here || c.you?.status === 'dnd') return // Do Not Disturb: no sound, no pop-up (the count still shows)
      const r = c.room(m.room_id)
      const where = r?.private === 'dm' ? '' : ` in #${r?.name || '?'}`
      const body = plainText(m.text || '') || (m.files?.length ? '(a file)' : '')
      play(r?.private === 'dm' ? 'dm' : 'mention')
      if (info?.test) {
        testNotes++
        console.info(`auto test: notification: ${m.member}${where}: ${body}`)
        return
      }
      try {
        const n = new Notification(`${m.member}${where}`, { body: body.slice(0, 200), silent: false })
        n.onclick = () => {
          bridge.focusWindow()
          selected = entry.address
          roomSel[entry.address] = m.room_id
        }
      } catch {}
    })
    diag.attach(c)
    conns[entry.address] = c
    return c
  }

  // Ctrl with + or - makes everything bigger or smaller; kept on this PC.
  // Scrolling never does (the owner, 2026-12-19): Shift+wheel sizes only the
  // panel under the mouse (sizes.svelte.js). Ctrl+0 puts it all back.
  function sizeKey(e) {
    if (!e.ctrlKey || e.altKey) return
    if (e.key === '=' || e.key === '+') setZoom(zoom + 0.1)
    else if (e.key === '-') setZoom(zoom - 0.1)
    else if (e.key === '0') (setZoom(1), sizesBack())
    else return
    e.preventDefault()
  }
  let zoom = Number(localStorage.getItem('eris-zoom')) || 1
  bridge.zoom?.(zoom)
  function setZoom(z) {
    zoom = Math.round(Math.min(2, Math.max(0.6, z)) * 100) / 100
    bridge.zoom?.(zoom)
    try {
      localStorage.setItem('eris-zoom', String(zoom))
    } catch {}
  }
  $effect(() => {
    window.addEventListener('keydown', sizeKey)
    return () => window.removeEventListener('keydown', sizeKey)
  })

  // The tray icon (and Windows' taskbar button) shows your voice.
  $effect(() => {
    bridge.voiceState?.({ inCall: !!voice.state, sending: voice.sending, muted: voice.muted || voice.deafened })
  })

  // Shown as Away after 10 minutes without keyboard, mouse, controller or your
  // voice going out in a call (Dev Notes #83: talking is being there) on this
  // device (never while live or playing Play Together), and back as soon as you
  // return. Each server is only told whether this device is idle: your own
  // status is never changed, so there's nothing to put back (DESIGN.md 16.48:
  // remembering that here left people on Away after a restart).
  let lastSpoke = 0
  $effect(() => {
    if (voice.sending) lastSpoke = Date.now()
  })
  $effect(() => {
    const t = setInterval(async () => {
      let idle = await bridge.idleSeconds?.()
      if (idle == null) return
      if (voice.sending) lastSpoke = Date.now()
      if (lastSpoke) idle = Math.min(idle, Math.floor((Date.now() - lastSpoke) / 1000))
      if (stream.hosting || stream.playing) idle = 0 // playing together: not away
      for (const c of Object.values(conns)) c.sayIdle(idle > IDLE_AFTER)
    }, 5000)
    return () => clearInterval(t)
  })

  // A server newer than this app: Eris updates itself at once, with no way
  // round it, so everyone stays on the newest version (DESIGN.md 16.14).
  let mustUpdate = $derived(Object.values(conns).some((c) => c.status === 'outdated'))
  // What an update is doing, always shown (DESIGN.md 16.40): what, how far,
  // how long. One a server requires covers the window while it downloads and
  // restarts (seconds for a code update); a wait for it to be published, or a
  // failure, is a card, so the other servers stay usable.
  let outdatedConn = $derived(Object.values(conns).find((c) => c.status === 'outdated'))
  let updateView = $derived.by(() => {
    const v = update.version || outdatedConn?.serverVersion || ''
    const title = `Updating Eris${v ? ' to ' + v : ''}`
    const why = outdatedConn ? `${outdatedConn.serverName || outdatedConn.entry.address} runs Eris ${outdatedConn.serverVersion}, and this is ${info.version}. ` : ''
    if (isWeb) return { title, line: why + 'This page loads the new version by itself within a minute.', busy: true }
    switch (update.state) {
      case 'downloading':
        return {
          title,
          line: update.stage === 'video tools' ? "Getting the new version's video tools, so screen sharing is ready straight away"
            : update.kind === 'installer' ? "Downloading the new Eris: the program it's built on changed, so this one is bigger than usual"
            : "Downloading Eris's new code",
          done: update.done, total: update.total, speed: update.rate.speed, busy: true,
        }
      case 'ready':
        return {
          title,
          line: update.kind === 'installer' && info.platform === 'win32'
            ? 'Installing: Eris closes, the installer shows its progress, and Eris opens again by itself.'
            : `Restarting into Eris ${update.version}...`,
          busy: true,
        }
      case 'error':
        return { title, line: `Couldn't update: ${update.error}`, note: 'Trying again every minute.', bad: true }
      case 'latest':
        return { title, line: why + "The new version isn't published yet (it may still be uploading).", note: 'Looking again every minute.', busy: true }
      case 'dev':
        return { title: "This copy can't update itself", line: why + 'It runs from the source folder: update the folder.', bad: true }
      default:
        return { title, line: why + 'Looking for the update...', busy: true }
    }
  })
  let updateCovers = $derived(mustUpdate && ['idle', 'checking', 'available', 'downloading', 'ready'].includes(update.state))
  // Any update found goes ahead by itself (the owner's rule, 2026-12-07):
  // forced by a newer server, or found by Check for updates; there are no
  // buttons to press, only what's happening.
  $effect(() => {
    if (info?.test) return
    if (update.state === 'available') update.download()
    else if (update.state === 'ready') update.install()
  })
  // Nothing found yet (the release may still be uploading): look again every minute.
  // The web client can't update itself: it loads the newest from the web
  // again, which is there once the release is (tools/release.sh).
  $effect(() => {
    if (!mustUpdate) return
    const t = setInterval(() => (isWeb ? location.reload() : ['idle', 'latest', 'error'].includes(update.state) && update.check()), 60000)
    return () => clearInterval(t)
  })

  // Nothing is dragged out of the app: pictures, links and videos stay put
  // (Dev Notes #198). Files can still be dragged in; selected text is the
  // system's own business.
  $effect(() => {
    const no = (e) => e.target?.closest?.('img, a, video') && e.preventDefault()
    window.addEventListener('dragstart', no)
    return () => window.removeEventListener('dragstart', no)
  })

  onMount(async () => {
    info = await bridge.info()
    setQuiet(!!info.test) // tests never make a sound
    watchCallSounds()
    diag.setInfo(info)
    Conn.appVersion = info.version
    servers = dedupe(await bridge.loadServers())
    for (const s of servers) connect(s)
    selected = servers[0]?.address || null
    // On no server yet: nobody tells it that it's old, so it asks by itself.
    // (An installer can be months old, and not know today's join links.)
    if (!servers.length && !isWeb && !info.test && !info.auto) bridge.checkUpdate?.()
    // A fresh install: the development server, ready to join with a name.
    if (!servers.length && !info.test && !info.auto) {
      addInitial = { address: isWeb ? WEB_SERVER : DEV_SERVER }
      adding = true
    }
    // One account everywhere (DESIGN.md 16.36): the account's key, and a
    // one-time link opened here (#link=...) signs this device in as it.
    account.attach({ list: () => servers, conns: () => conns, add: added })
    account.ready().catch((err) => console.error(`account: ${err.message || err}`))
    if (isWeb && /#link=/.test(location.hash)) {
      const link = location.hash
      history.replaceState(null, '', location.pathname + location.search) // used once: gone from the address
      adding = false
      account.useLink(link).then(
        (r) => notes.say(r.joined.length ? `Signed in as your account on ${r.joined.length} server${r.joined.length > 1 ? 's' : ''}.${r.failed.length ? ' Not on: ' + r.failed.join('; ') : ''}` : `Not signed in anywhere: ${r.failed.join('; ') || 'the link had no servers'}`, { bad: !r.joined.length }),
        (err) => notes.say(`That link didn't work: ${err.message || err}`, { bad: true }),
      )
    }
    // The web client's own link (from the website, or shared): straight to a
    // server, ?server=NAME, with &invite=CODE when it takes members by invite.
    if (isWeb) {
      const q = new URLSearchParams(location.search)
      const name = (q.get('server') || '').toLowerCase()
      if (name && servers.some((s) => s.address === name)) selected = name
      else if (name) {
        // (#k=: an invite's secret, behind the "#", which browsers never send)
        const secret = (/[#&]k=([A-Za-z0-9_-]{43})/.exec(location.hash) || [])[1] || ''
        if (secret) history.replaceState(null, '', location.pathname + location.search)
        addInitial = { address: name, invite: q.get('invite') || '', secret }
        adding = true
      }
    }
    if (info.auto) runAuto(info.auto).catch((e) => console.error('auto test:', e))
  })

  // dedupe: each server once (by its certificate's fingerprint), keeping the
  // owner's entry, else one at this PC's own address, else the first. Two
  // entries meant two connections to one server, and every message twice
  // (0.16.0: direct voice links torn down, a member unable to send).
  function dedupe(list) {
    const keep = new Map()
    const rank = (s) => (s.role === 'owner' ? 2 : 0) + (/^(127\.|localhost|\[::1\])/.test(s.address) ? 1 : 0)
    for (const s of list) {
      const k = s.pin || s.address
      const had = keep.get(k)
      if (!had || rank(s) > rank(had)) keep.set(k, s)
    }
    const out = list.filter((s) => keep.get(s.pin || s.address) === s)
    if (out.length < list.length) {
      console.info(`servers: ${list.length - out.length} listed twice, kept once`)
      bridge.saveServers?.($state.snapshot(out))
    }
    return out
  }

  async function added(entry) {
    adding = false
    for (const s of servers.filter((s) => s.address !== entry.address && entry.pin && s.pin === entry.pin)) conns[s.address]?.close()
    servers = [...servers.filter((s) => s.address !== entry.address && !(entry.pin && s.pin === entry.pin)), entry]
    await saveList()
    conns[entry.address]?.close()
    connect(entry)
    selected = entry.address
  }

  async function remove(address) {
    const name = conns[address]?.serverName || servers.find((s) => s.address === address)?.name || 'this server'
    const owner = conns[address]?.you?.role === 'owner'
    if (!confirm(`Take ${name} off this PC's list?\n\nYou stay a member${owner ? ' and its owner' : ''}: any link to it signs you back in as yourself.${owner ? '' : ' To give up your membership, choose Leave server instead.'}`)) return
    await drop(address)
  }
  async function drop(address) {
    closeServerSettings(address)
    if (conns[address]) diag.detach(conns[address])
    conns[address]?.close()
    delete conns[address]
    servers = servers.filter((s) => s.address !== address)
    await saveList()
    selected = servers[0]?.address || null
  }

  // Tests wait for what they need, never a fixed time (the owner's rule,
  // 2026-12-06). settled: the window has finished drawing what just
  // changed (before a screenshot): fonts and pictures loaded, nothing in the
  // page changed for a quarter second, and two frames drawn.
  function settled(quiet = 250) {
    const pictures = () => Promise.all([...document.images].filter((i) => !i.complete).map((i) => new Promise((r) => (i.onload = i.onerror = r))))
    return new Promise((res) => {
      let t = 0
      const done = () => {
        ob.disconnect()
        document.fonts.ready.then(pictures).then(() => requestAnimationFrame(() => requestAnimationFrame(res)))
      }
      const ob = new MutationObserver(() => (clearTimeout(t), (t = setTimeout(done, quiet))))
      ob.observe(document.body, { subtree: true, childList: true, attributes: true, characterData: true })
      t = setTimeout(done, quiet)
    })
  }
  // tableAnswer: the server's next word on a room's table (after an op).
  const tableAnswer = (c) => new Promise((res) => { const off = c.on('table', () => (off(), res())) })

  // Automated tests start the app with --auto='{...}' (see app/README.md).
  async function runAuto(a) {
    console.info(`auto test: Eris ${info.version}`, JSON.stringify(a))
    if (a.settings) settings = a.settings // open a Settings section (for screenshots)
    if (a.hearSelf) {
      // How you sound (hearself.svelte.js): live for 2 s, then recorded and
      // played back. (The fake microphone beeps; tests are silent.)
      const { hearSelf } = await import('./lib/hearself.svelte.js')
      const is = async (s, ms) => { for (const end = performance.now() + ms; performance.now() < end; await new Promise((r) => setTimeout(r, 50))) if (hearSelf.state === s) return true; return false }
      const had = voice.noise
      await voice.setNoise('off') // (noise reduction takes the fake microphone's beeps out)
      const said = []
      hearSelf.live()
      said.push(`live ${await is('live', 5000)}`)
      await new Promise((r) => setTimeout(r, 2000))
      let loud = -200
      for (let i = 0; i < 30; i++) (loud = Math.max(loud, voice.micLevel)), await new Promise((r) => setTimeout(r, 50))
      voice.setNoise(had)
      await new Promise((r) => setTimeout(r, 600))
      said.push(`still there with noise reduction back on ${!!voice.ownSound() && hearSelf.state === 'live'}`)
      said.push(`voice there ${!!voice.ownSound()}, loudest ${loud} dB`)
      document.querySelector('.self')?.scrollIntoView({ block: 'center' })
      hearSelf.record()
      said.push(`recording ${await is('recording', 5000)}`)
      await new Promise((r) => setTimeout(r, 2500))
      hearSelf.played()
      said.push(`playing ${await is('playing', 3000)}`)
      const t = performance.now()
      said.push(`over ${await is('', 15000)} after ${((performance.now() - t) / 1000).toFixed(1)} s, microphone off ${!voice.testing}`)
      console.info(`auto test: hearing yourself: ${said.join('; ')}${hearSelf.error ? `; ERROR ${hearSelf.error}` : ''}`)
    }
    if (a.stageSide) localStorage.setItem('eris-stage-side', '1') // videos beside the chat
    if (a.update) {
      // Accept an update as soon as one is offered (testing updates).
      bridge.checkUpdate()
      const t = setInterval(() => {
        if (update.state === 'available') update.download()
        if (update.state === 'ready') {
          clearInterval(t)
          console.info(`auto test: installing ${update.version}`)
          update.install()
        }
      }, 500)
    }
    if (a.relay) (relay.choice = a.relay.off ? '0' : ''), (relay.kbps = a.relay.kbps || 0)
    if (a.unlocked) Conn.unlocked = true
    if (!a.join) return
    const { address, pin, secret } = parseLink(a.join.link || a.join.address)
    if (!servers.some((s) => s.address === address)) {
      await bridge.pin(address, pin)
      const link = { address, pin, secret }
      const r = await join(link, a.join.name, a.join.password || '', a.join.ownerCode || '')
      await added({ address, pin, token: r.token, name: r.member.name, role: r.member.role })
    }
    const c = conns[address]
    const until = (f) => new Promise((res) => { const t = setInterval(() => { if (f()) { clearInterval(t); res() } }, 200) })
    await until(() => c.status === 'online')
    if (a.draft) {
      // Unsent text stays with its room: type in the first room, look at a
      // second one (made here), come back, and check the text is still there.
      await until(() => c.rooms.length > 0)
      if (c.rooms.length < 2) c.createRoom({ name: 'Second' })
      await until(() => c.rooms.length > 1)
      const box = () => document.querySelector('textarea[placeholder^="Message #"]') // the room's message box
      const [r1, r2] = c.rooms
      roomSel[c.entry.address] = r1.id
      await until(() => box())
      const t = box()
      t.value = 'half-written message'
      t.dispatchEvent(new Event('input', { bubbles: true })) // as typing does
      const typed = t.value
      await new Promise((r) => setTimeout(r, 300)) // as a person would, before clicking another room
      roomSel[c.entry.address] = r2.id
      await new Promise((r) => setTimeout(r, 500))
      const elsewhere = box()?.value || ''
      roomSel[c.entry.address] = r1.id
      await new Promise((r) => setTimeout(r, 500))
      console.info(`auto test: draft kept: ${!!typed && box()?.value === typed}; other room empty: ${elsewhere === ''}`)
    }
    if (a.say || a.expect) {
      // Chat: send a message (and a small file) to the first room, and wait
      // for the other copy's.
      await until(() => c.rooms.length > 0)
      const r = c.rooms[0]
      await until(() => c.chat[r.id])
      if (a.say) {
        const f = await c.upload(new File([`file from ${a.join.name}`], `${a.join.name}.txt`, { type: 'text/plain' }))
        // and a small picture, to see pictures show in place
        const cv = Object.assign(document.createElement('canvas'), { width: 160, height: 90 })
        const g = cv.getContext('2d')
        g.fillStyle = '#e94560'
        g.fillRect(0, 0, 160, 90)
        g.fillStyle = '#fff'
        g.font = 'bold 28px sans-serif'
        g.fillText(a.join.name, 12, 56)
        const png = await new Promise((res) => cv.toBlob(res, 'image/png'))
        const p = await c.upload(new File([png], `${a.join.name}.png`, { type: 'image/png' }))
        // and a second of silence as a WAV, to see audio play in the chat
        const wav = new DataView(new ArrayBuffer(44 + 16000))
        const str = (o, t) => [...t].forEach((ch, i) => wav.setUint8(o + i, ch.charCodeAt(0)))
        str(0, 'RIFF'); wav.setUint32(4, 36 + 16000, true); str(8, 'WAVEfmt '); wav.setUint32(16, 16, true)
        wav.setUint16(20, 1, true); wav.setUint16(22, 1, true); wav.setUint32(24, 8000, true); wav.setUint32(28, 16000, true)
        wav.setUint16(32, 2, true); wav.setUint16(34, 16, true); str(36, 'data'); wav.setUint32(40, 16000, true)
        const w = await c.upload(new File([wav.buffer], `${a.join.name}.wav`, { type: 'audio/wav' }))
        c.sendMessage(r.id, a.say, [f.id, p.id, w.id])
        if (a.previewCheck) {
          // The link in it gets a preview this app read itself.
          await until(() => document.querySelector('.lp .title'))
          const lp = document.querySelector('.lp')
          console.info(`auto test: link preview "${lp.querySelector('.title')?.textContent}" from ${lp.querySelector('.site')?.textContent}`)
        }
      }
      if (a.expect) {
        await until(() => c.chat[r.id]?.messages.some((m) => m.text === a.expect && m.files.length === 3))
        console.info(`auto test: got "${a.expect}" with its file`)
      }
    }
    if (a.filesOut) {
      // Files in outside storage (DESIGN.md 16.28, app/test-files.sh): a file
      // of several pieces and a picture go up, encrypted, straight to it.
      const r = c.roomList[0]
      const big = Uint8Array.from({ length: 2621445 }, (_, i) => i % 251)
      const cv = Object.assign(document.createElement('canvas'), { width: 64, height: 48 })
      cv.getContext('2d').fillRect(0, 0, 64, 48)
      const png = await new Promise((res) => cv.toBlob(res, 'image/png'))
      const ids = []
      for (const f of [new File([big], 'big.bin', { type: 'application/octet-stream' }), new File([png], 'pic.png', { type: 'image/png' })]) {
        const info = await c.upload(f)
        ids.push(info.id)
        console.info(`auto test: uploaded ${f.name}: ${info.key ? 'encrypted' : 'as it is'}`)
      }
      c.sendMessage(r.id, a.filesOut, ids)
    }
    if (a.filesIn) {
      // ...and the other app gets them back whole, and the picture shows.
      const r = c.roomList[0]
      await until(() => c.chat[r.id]?.messages.some((m) => m.text === a.filesIn))
      const m = c.chat[r.id].messages.find((m) => m.text === a.filesIn)
      let ok = 0
      for (const f of m.files) {
        try {
          // (encrypted ones through the storage; ones the server keeps from the server)
          const blob = f.key ? await c.fileBlob(f) : await (await fetch(c.fileUrl(f.id))).blob()
          const bytes = new Uint8Array(await blob.arrayBuffer())
          if ((f.key || a.filesLocal) && bytes.length === f.size && (f.name !== 'big.bin' || bytes.every((x, i) => x === i % 251))) ok++
        } catch (err) {
          console.info(`auto test: ${f.name} didn't open: ${err.message || err}`)
        }
      }
      console.info(`auto test: encrypted files opened ${ok} of ${m.files.length}`)
      await until(() => [...document.querySelectorAll('.pic img')].some((i) => (a.filesLocal || i.src.startsWith('blob:')) && i.naturalWidth === 64))
      console.info('auto test: the picture shows in the chat')
    }
    if (a.social) {
      // Everyday chat, the sending side: answer the other copy's message
      // with an @mention, react to it, and write in a direct message.
      const r = c.roomList[0]
      await until(() => c.chat[r.id]?.messages.some((m) => m.member === a.social))
      const theirs = c.chat[r.id].messages.find((m) => m.member === a.social)
      c.sendMessage(r.id, `@${a.social} a reply`, [], theirs.id)
      c.react(theirs.id, '👍', true)
      await until(() => c.members.some((m) => m.name === a.social))
      c.openDM(c.members.find((m) => m.name === a.social).id)
      await until(() => c.dms.length > 0)
      c.sendMessage(c.dms[0].id, 'just between us', [])
      console.info('auto test: social sent')
      // Profiles: a status and a picture; then wait to be made an admin.
      c.setStatus('busy')
      const cv = Object.assign(document.createElement('canvas'), { width: 64, height: 64 })
      const g = cv.getContext('2d')
      g.fillStyle = '#4ecca3'
      g.fillRect(0, 0, 64, 64)
      const png = await new Promise((r) => cv.toBlob(r, 'image/png'))
      await c.setAvatar(new File([png], 'me.png', { type: 'image/png' }))
      await until(() => c.you?.role === 'admin')
      console.info('auto test: made admin')
      // Roles: the other copy gives us a coloured role; and it types.
      await until(() => c.you?.roles?.some((id) => c.roles.find((x) => x.id === id && x.name === 'Testers')))
      console.info(`auto test: role Testers seen (colour ${c.colorOf(c.you)})`)
      await until(() => Object.values(c.typing[r.id] || {}).some((until) => until > Date.now()))
      console.info('auto test: someone typing seen')
      c.sendMessage(r.id, 'typing seen', [])
      // A direct message closed goes off the list; opening it brings it back.
      const dm = c.dms[0]
      c.closeDM(dm.id)
      await until(() => !c.dms.some((x) => x.id === dm.id))
      c.openDM(c.members.find((m) => m.name === a.social).id)
      await until(() => c.dms.some((x) => x.id === dm.id))
      console.info('auto test: DM closed and opened again')
      // This update's chat (DESIGN.md 15): formatting, a poll, profile extras;
      // the other copy votes and pins the poll.
      c.sendMessage(r.id, '**bold** and ||a secret|| `code`', [])
      c.sendPoll(r.id, { question: 'Tonight?', options: ['Chess', 'Go'], multi: false })
      c.setProfile({ about: 'Testing Eris', accent: '#4ecca3', name_color: '#ff0000', name_color2: '#00ff00' })
      await until(() => c.chat[r.id]?.messages.some((m) => m.poll?.question === 'Tonight?' && m.pinned && m.poll.options[0].votes.length === 1))
      console.info('auto test: poll voted and pinned')
    }
    if (a.expectSocial) {
      // ...and the receiving side.
      const r = c.roomList[0]
      await until(() => c.chat[r.id]?.messages.some((m) => m.reply?.member === c.you.name && c.forYou(m)))
      console.info('auto test: reply with mention seen')
      await until(() => c.chat[r.id]?.messages.some((m) => m.member_id === c.you.id && m.reactions?.some((x) => x.emoji === '👍')))
      console.info('auto test: reaction seen')
      await until(() => c.dms.length > 0 && c.dms[0].last_id > 0)
      console.info(`auto test: direct message from ${c.roomName(c.dms[0])} seen`)
      // The mention came in the room on screen (no notification for that);
      // the direct message, in another, notifies.
      await until(() => testNotes >= 1)
      console.info(`auto test: notifications: ${testNotes}`)
      // Profiles: the other copy's status and picture come through; make it an admin.
      await until(() => c.members.some((m) => m.name === 'Player' && m.status === 'busy' && m.avatar))
      const p = c.members.find((m) => m.name === 'Player')
      // As the app shows it: an image (fetching is for the server's own API).
      const pic = await new Promise((r) => Object.assign(new Image(), { onload: () => r(200), onerror: () => r(0), src: c.avatarUrl(p) }))
      console.info(`auto test: profile seen (busy, picture ${pic})`)
      c.setRole(p.id, 'admin')
      // Roles (Dev Notes #81): a coloured role for the other copy; then type.
      c.saveRole({ id: 0, name: 'Testers', color: '#3fa7d6', perms: 0 })
      await until(() => c.roles.some((x) => x.name === 'Testers'))
      c.setMemberRoles(p.id, [c.roles.find((x) => x.name === 'Testers').id])
      // Typing, said again every 3 s as typing does, until the other copy says it saw it.
      const sawTyping = () => c.chat[r.id]?.messages.some((m) => m.text === 'typing seen')
      while (!sawTyping()) {
        c.sendTyping(r.id)
        const at = Date.now()
        await until(() => sawTyping() || Date.now() - at > 3000)
      }
      // This update's chat: vote in and pin the other copy's poll, see the
      // formatting drawn, search, and see its profile extras.
      await until(() => c.chat[r.id]?.messages.some((m) => m.poll?.question === 'Tonight?'))
      const pid = c.chat[r.id].messages.find((m) => m.poll?.question === 'Tonight?').id
      c.vote(pid, 0, true)
      c.pin(pid, true)
      await until(() => c.chat[r.id].messages.find((m) => m.id === pid)?.pinned)
      await until(() => document.querySelector('.text .fb') && document.querySelector('.text .sp') && document.querySelector('.text .icode') && document.querySelector('.poll'))
      console.info('auto test: formatting and poll shown')
      const found = await c.search('secret')
      const byName = await c.search('from:player tonight')
      const pins = await c.pins(r.id)
      console.info(`auto test: search found ${found.length} and ${byName.length}, pins ${pins.length}`)
      await until(() => c.members.some((m) => m.name === 'Player' && m.profile?.about === 'Testing Eris' && c.nameStyle(m).includes('gradient')))
      console.info('auto test: profile extras seen')
    }
    // For screenshots: a message to post, a private room to make.
    if (a.post) {
      await until(() => c.roomList.length > 0)
      c.sendMessage(c.roomList[0].id, a.post)
      if (a.shotChat && bridge.testShot) {
        await until(() => c.chat[c.roomList[0].id]?.messages.some((m) => m.text === a.post))
        await settled()
        await bridge.testShot('chat')
        if (a.shotMore) await moreShots(c)
        console.info('auto test: shots taken')
      }
    }
    if (a.privateRoom) c.createRoom({ name: a.privateRoom, private: 'list', allowed: [], temporary: false })
    if (a.answerCalls || a.call) {
      // Calls (app/test-calls.sh): one copy calls the other, which accepts;
      // both end up in the call's own room, in its voice.
      autoAnswer = !!a.answerCalls
      if (a.privateMode) await voice.setPrivate(true) // DESIGN.md 16.10
      if (a.call) {
        await until(() => c.members.some((m) => m.name === a.call && m.online))
        c.call(c.members.find((m) => m.name === a.call).id)
      }
      const other = () => c.members.find((m) => m.id !== c.you.id)?.id
      await until(() => {
        const r = c.rooms.find((r) => r.name.startsWith('Call:'))
        return r && voice.isIn(c, r.id) && c.voice[other()] === r.id
      })
      const r = c.rooms.find((r) => r.name.startsWith('Call:'))
      console.info(`auto test: in the call "${r.name}" (private: ${r.private}, vanishes: ${!!r.temporary})`)
      if (a.devices) {
        // Settings' device lists, and speakers picked there and back again.
        const d = await voice.listDevices()
        const sp = d.audiooutput.find((x) => x.deviceId !== 'default')
        const before = voice.speakersInUse
        if (sp) await voice.setDevice('audiooutput', sp.deviceId)
        const moved = !!sp && voice.speakersInUse === sp.deviceId
        await voice.setDevice('audiooutput', 'default')
        console.info(`auto test: devices: microphones ${d.audioinput.length > 0}, speakers ${d.audiooutput.length > 0}, cameras ${d.videoinput.length > 0}; speakers default ${before === ''}, picked ${moved}, back ${voice.speakersInUse === ''}`)
      }
      // Private mode (DESIGN.md 16.10): the other's camera is on, and nothing
      // direct happens either way.
      if (a.camOn || a.privateMode) {
        if (a.camOn) await voice.toggleCamera()
        else await until(() => Object.keys(c.cameras).length > 0)
        if (a.privateMode) {
          // The call has seen the other's camera come on (asking for it, or
          // in private mode not, happens as it does); then ours is refused.
          await tick()
          await voice.toggleCamera()
          console.info(`auto test: private mode: cameras received ${voice.cams.size}, own camera refused: ${!voice.camera}`)
          c.sendMessage(r.id, 'private mode checked', [])
        }
        if (a.camOn) {
          // Until the other side has done with our camera: receiving it, or
          // (in private mode) having checked it never asked.
          const checked = () => c.chat[r.id]?.messages.some((m) => m.text === 'private mode checked')
          let sending = 0
          for (;;) {
            sending = (await voice.stats())?.cameras?.sending_to || 0
            if (sending > 0 || checked()) break
            await new Promise((res) => setTimeout(res, 200))
          }
          console.info(`auto test: camera on: ${voice.camera}, sending to ${sending}`)
        }
      }
      // A network change (DESIGN.md 16.3 B, app/test-netchange.sh): once the
      // cameras are flowing both ways, this side acts as if its VPN had been
      // switched; both sides must reconnect by themselves.
      if (a.netChange) {
        // Both ways first: we receive theirs, and they say they receive ours.
        await until(() => voice.cams.size > 0 && [...voice.cams.values()].every((p) => p.state === 'on'))
        await until(() => c.chat[r.id]?.messages.some((m) => m.text === 'receiving your camera'))
        voice.netChanged()
        console.info('auto test: network change simulated')
      }
      // The other side's network-change step waits for our word that its
      // camera reaches us.
      // (In the background: in some tests no camera ever comes.)
      if (a.camOn && !a.netChange && !a.privateMode) {
        until(() => voice.cams.size > 0 && [...voice.cams.values()].every((p) => p.state === 'on')).then(() => c.sendMessage(r.id, 'receiving your camera', []))
      }
      // PC sound (Dev Notes #220): the host mixes its PC's sound into its
      // microphone.
      if (a.pcSound === 'send') {
        // The Host owns the server, so it may use PC sound in any room (no
        // room change: changing the call's room raced the other side's checks).
        await voice.setPcSound(true)
        console.info(`auto test: pc sound: mixed ${voice.pcSound}${voice.error ? ' (' + voice.error + ')' : ''}`)
      }
    }
    if (a.shots && bridge.testShot) {
      // Screenshots of the table's games and panels (for checking by eye).
      const r = c.roomList[0]
      roomSel[c.entry.address] = r.id
      if (!r.table) c.send({ type: 'table-add', room_id: r.id })
      await until(() => document.querySelector('.tabletab'))
      if (!document.querySelector('.tabletab.on')) document.querySelector('.tabletab').click()
      await until(() => document.querySelector('.pixi'))
      await settled()
      const centre = () => document.querySelector('.pixi')?.dispatchEvent(new KeyboardEvent('keydown', { key: 'c', bubbles: true }))
      // The table draws on a canvas, which the page doesn't see change: wait
      // for the server's answer to each step, then two frames.
      const frames = () => new Promise((res) => requestAnimationFrame(() => requestAnimationFrame(res)))
      for (const g of a.shots) {
        let answer = tableAnswer(c)
        c.tableOp(r.id, { op: 'clear' })
        await answer
        answer = tableAnswer(c)
        c.tableOp(r.id, { op: 'setup', pack: g, x: 0, y: 0, color: g === 'poker' ? 'red' : '' })
        await answer
        if (g === 'poker') {
          answer = tableAnswer(c)
          c.tableOp(r.id, { op: 'sit', n: 0 })
          await answer
        }
        centre()
        await settled()
        await frames()
        await bridge.testShot('table-' + g)
      }
      document.querySelector('button[title^="The rules"]')?.click()
      await settled()
      await bridge.testShot('rules')
      document.querySelector('.rules .x')?.click()
      document.querySelector('button[title^="Set out cards or dice"]')?.click()
      await settled()
      ;[...document.querySelectorAll('.menu button, [role=menuitem]')].find((b) => b.textContent.includes('Set out a game'))?.click()
      await settled()
      await bridge.testShot('picker')
      console.info('auto test: shots taken')
    }
    if (a.files) {
      // A room's files, with two people (app/test-shelf.sh, DESIGN.md 16.53).
      const r = c.rooms[0]
      const rows = () => [...document.querySelectorAll('.files .row')].map((x) => x.querySelector('.name').textContent + ' ' + x.querySelector('.sz').textContent)
      const row = (name) => [...document.querySelectorAll('.files .row')].find((x) => x.querySelector('.name').textContent === name)
      const button = (root, text) => [...document.querySelectorAll(`${root} button`)].find((b) => b.textContent.includes(text))
      const answer = async (text) => { await until(() => document.querySelector('.box input')); const i = document.querySelector('.box input'); i.value = text; i.dispatchEvent(new Event('input', { bubbles: true })); await new Promise((res) => setTimeout(res, 50)); i.form ? i.form.requestSubmit() : i.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true })) }
      const give = (list) => { const d = new DataTransfer(); for (const f of list) d.items.add(f); const i = document.querySelector('.files input[type=file]'); i.files = d.files; i.dispatchEvent(new Event('change', { bubbles: true })) }
      const pic = async (color) => { const cv = Object.assign(document.createElement('canvas'), { width: 640, height: 360 }); const g = cv.getContext('2d'); g.fillStyle = color; g.fillRect(0, 0, 640, 360); return new Blob([await new Promise((res) => cv.toBlob((b) => b.arrayBuffer().then(res), 'image/png'))], { type: 'image/png' }) }
      if (a.files === 'host') {
        await until(() => c.members.length > 1)
        const before = !document.querySelector('.tabs') && !c.shownPerms(c.permList).some((p) => p.key === 'addfiles')
        const r1 = await remoteApi(c).saveSettings({ modules: ['files'] })
        c.send({ type: 'room-files', room_id: r.id, on: true })
        await until(() => document.querySelector('.filestab'))
        document.querySelector('.filestab').click()
        await until(() => button('.files', 'New folder'))
        button('.files', 'New folder').click()
        await answer('Maps')
        await until(() => row('Maps'))
        give([new File([await pic('#2a7')], 'island.png', { type: 'image/png' }), new File(['hello '.repeat(50000)], 'notes.txt', { type: 'text/plain' }), new File([new Uint8Array(3e6)], 'big one.zip', { type: 'application/zip' })])
        await until(() => rows().length === 4)
        console.info(`auto test: files: nothing of them before ${before}, on ${r1.ok}; added: ${rows().join(', ')}`)
        // Into the folder, by Move in its menu; the picture opens.
        row('island.png').querySelector('.more').click()
        await until(() => button('.menu', 'Move'))
        button('.menu', 'Move').click()
        row('Maps').click()
        await until(() => button('.files', 'Put island.png here'))
        await until(() => document.querySelector('.crumb.here')?.textContent === 'Maps')
        button('.files', 'Put island.png here').click()
        await until(() => row('island.png'))
        row('island.png').click()
        await until(() => document.querySelector('.show img')?.naturalWidth === 640)
        await bridge.testShot('files-picture')
        button('.show', 'Close').click()
        document.querySelector('.crumb').click()
        await until(() => row('Maps'))
        await new Promise((res) => setTimeout(res, 300))
        await bridge.testShot('files')
        console.info(`auto test: files: moved into a folder, its picture opened; now: ${rows().join(', ')}`)
        // A folder for a role only, once the other has seen it.
        await until(() => row('from Player.txt'))
        c.saveRole({ id: 0, name: 'Crew', color: '#e0a030', perms: 0 })
        await until(() => c.roles.length > 1)
        row('Maps').querySelector('.more').click()
        await until(() => button('.menu', 'Who it is for'))
        button('.menu', 'Who it is for').click()
        await until(() => document.querySelector('.who input'))
        document.querySelector('.who input').click()
        await new Promise((res) => setTimeout(res, 200))
        await bridge.testShot('files-who')
        button('.who', 'Save').click()
        await until(() => !document.querySelector('.who'))
        console.info(`auto test: files: the other's came by itself: ${rows().join(', ')}; may I change it: ${!!c.can('managefiles')}`)
      } else {
        await until(() => document.querySelector('.filestab'))
        document.querySelector('.filestab').click()
        await until(() => rows().length === 3 && row('Maps') && !row('island.png'))
        const saw = rows().join(', ')
        give([new File(['mine'], 'from Player.txt', { type: 'text/plain' })])
        await until(() => row('from Player.txt'))
        await until(() => !row('Maps')) // (for a role we haven't got, now)
        const may = async (name) => { row(name).querySelector('.more').click(); await until(() => document.querySelector('.menu')); const l = [...document.querySelectorAll('.menu button')].map((b) => b.textContent.trim()); document.querySelector('.shade')?.click(); await until(() => !document.querySelector('.menu')); return l.join('/') }
        const theirs = await may('notes.txt')
        const mine = await may('from Player.txt')
        console.info(`auto test: files: saw ${saw}; then the folder went; with theirs I may: ${theirs}; with mine: ${mine}`)
      }
    }
    if (a.table) {
      // The room's table, two players: the host sets out cards, deals 5 each
      // and rolls a die; the other checks its hand, the host's count and the
      // roll, and that no face it shouldn't see ever reached it.
      const r = c.roomList[0]
      roomSel[c.entry.address] = r.id
      let say = '', rolled = '', hands = {}, players = [], deck = 0, die = 0, leaks = 0, board = 0
      const pieces = new Map()
      let seatsNow = [], turnNow = 0, chipsNow = null
      c.on('table', (m) => {
        if (m.seats) (seatsNow = m.seats), (turnNow = m.turn || 0)
        if ('chips' in m) chipsNow = m.chips
        if (m.say) say = m.say
        if (m.say?.includes('rolled')) rolled = m.say
        if (m.hands) hands = m.hands
        if (m.players) players = m.players
        for (const v of m.objs || []) {
          if (v.kind === 'deck') deck = v.id
          if (v.kind === 'die') die = v.id
          if (v.kind === 'board') board = v.id
          if (v.kind === 'piece') pieces.set(v.id, v)
          if (v.face && !v.up && !v.hand) leaks++
        }
      })
      // The host (the server's owner) puts a table in the room first (Dev Notes #78).
      if (a.table === 'host' && !c.hasModule('table')) {
        // A new server has no modules: no tabs, nothing of the table anywhere;
        // its owner puts the table on (DESIGN.md 16.53).
        const none = !document.querySelector('.tabs') && !c.shownPerms(c.permList).some((p) => p.key === 'tables')
        openServerSettings(c.entry.address, 'server')
        const at = () => here(serverWindow(c.entry.address)).document
        await until(() => at().querySelector('.module input'))
        const r1 = { ok: !at().querySelector('.module input').checked }
        at().querySelector('.module input').click()
        await until(() => c.hasModule('table'))
        at().querySelector('.module').scrollIntoView({ block: 'center' })
        await new Promise((res) => setTimeout(res, 300))
        await bridge.testShot('modules', true)
        closeServerSettings(c.entry.address)
        console.info(`auto test: modules: nothing of the table before ${none}, put on ${r1.ok}, permission listed ${c.shownPerms(c.permList).some((p) => p.key === 'tables')}, tabs still none ${!document.querySelector('.tabs')}`)
      }
      if (a.table === 'host' && !r.table) c.send({ type: 'table-add', room_id: r.id })
      if (a.tabs && a.table === 'host') {
        c.sendMessage(r.id, 'an earlier message', [])
        await until(() => c.chat[r.id]?.messages.length && !c.unread(c.room(r.id)))
      }
      await until(() => document.querySelector('.tabletab'))
      if (!document.querySelector('.tabletab.on')) document.querySelector('.tabletab').click()
      if (a.tabs && a.table !== 'host') {
        await until(() => players.length >= 2)
        c.sendMessage(r.id, 'psst, over here', [])
        // (one more once the host, back at the table, fills the screen with it)
        await until(() => c.chat[r.id]?.messages.length)
        const again = setInterval(() => c.chat[r.id].messages.some((m) => m.text === 'saw that') ? clearInterval(again) : c.sendMessage(r.id, 'your move! 🎲', []), 2500)
      }
      if (a.table === 'host') {
        await until(() => players.length >= 2)
        c.tableOp(r.id, { op: 'setup', pack: 'cards', x: 0, y: 0 })
        await until(() => deck)
        c.tableOp(r.id, { op: 'deal', id: deck, n: 5 })
        c.tableOp(r.id, { op: 'add', kind: 'die', sides: 6, x: 180, y: 0 })
        await until(() => die)
        c.tableOp(r.id, { op: 'roll', ids: [die] })
        console.info('auto test: table set out, dealt and rolled')
        // The table in a window of its own, and back.
        document.querySelector('button[title^="Open the table in a window"]').click()
        await until(() => document.querySelector('.tableaway'))
        await new Promise((r) => setTimeout(r, 4000))
        ;[...document.querySelectorAll('.tableaway button')].find((b) => b.textContent.includes('Bring it back')).click()
        await until(() => !document.querySelector('.tableaway') && document.querySelector('.table'))
        console.info('auto test: table popped out and brought back')
        // The tabs: back to the chat and to the table; a message that comes
        // while the table's open marks the Chat tab, and is under "New".
        if (a.tabs) {
          const names = [...document.querySelectorAll('.tab')].map((b) => b.textContent.trim()).join(', ')
          await until(() => c.chat[r.id]?.messages.some((m) => m.text === 'psst, over here'))
          await until(() => document.querySelector('.chattab .new'))
          await bridge.testShot('tab-table')
          document.querySelector('.chattab').click()
          await until(() => document.querySelector('.messages'))
          await until(() => !document.querySelector('.chattab .new'))
          await new Promise((res) => setTimeout(res, 300))
          await bridge.testShot('tab-chat')
          console.info(`auto test: tabs: ${names}; the message marked the Chat tab, and shows under New ${!!document.querySelector('.newline')}; read now ${!c.unread(c.room(r.id))}`)
          document.querySelector('.tabletab').click()
          await until(() => document.querySelector('.table'))
          // Filling the screen: a message shows for a moment, Enter writes.
          document.querySelector('.tabact').click()
          await until(() => document.querySelector('.mod.full'))
          console.info('auto test: tabs: full screen')
          await until(() => document.querySelector('.bubble'))
          const box = document.querySelector('.mod.full').getBoundingClientRect()
          window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }))
          await until(() => document.querySelector('.write'))
          await new Promise((res) => setTimeout(res, 600))
          await bridge.testShot('tab-full')
          const w = document.querySelector('.write')
          w.value = 'saw that'
          w.dispatchEvent(new Event('input', { bubbles: true }))
          w.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
          await until(() => c.chat[r.id].messages.some((m) => m.text === 'saw that'))
          const fills = box.width === innerWidth && box.height === innerHeight
          document.querySelector('.out').click()
          await until(() => !document.querySelector('.mod.full') && !document.fullscreenElement)
          console.info(`auto test: tabs: full screen fills it ${fills}, a message seen, one sent, and back`)
        }
        // Games step 2: chess set out, a piece moved and the move undone, a
        // game pack (as from a file) set out.
        c.tableOp(r.id, { op: 'setup', pack: 'chess', x: 0, y: 700 })
        await until(() => board && pieces.size >= 32)
        const p = [...pieces.values()].find((v) => v.text === '♟')
        const x0 = p.x
        c.tableOp(r.id, { op: 'move', ids: [p.id], pos: [x0, p.y - 128], on: true })
        await until(() => pieces.get(p.id).y !== p.y)
        c.tableOp(r.id, { op: 'undo' })
        await until(() => say.includes('undid') && pieces.get(p.id).y === p.y && pieces.get(p.id).x === x0)
        const undid = say
        c.tableOp(r.id, { op: 'pack', set: { name: 'Test pack', items: [{ kind: 'card', face: 'text:Go to jail', up: true }, { kind: 'note', x: 160, text: 'hi' }] }, x: 0, y: -400 })
        await until(() => say.includes('Test pack'))
        console.info(`auto test: games: chess set out (${pieces.size} pieces), a move undone ("${undid === 'Host undid their move'}"), a game pack set out`)
        // Seats and turns: we sit in seat 1, wait for the player, make turns
        // strict, move a piece and end our turn.
        c.tableOp(r.id, { op: 'sit', n: 0 })
        await until(() => seatsNow.filter((st) => st.member).length >= 2)
        c.tableOp(r.id, { op: 'turns-lock', on: true })
        await until(() => seatsNow.length && seatsNow[turnNow]?.member === c.you.id)
        const q = [...pieces.values()].find((v) => v.text === '♟')
        const to = q.y - 64
        c.tableOp(r.id, { op: 'move', ids: [q.id], pos: [q.x, to], on: true })
        await until(() => pieces.get(q.id)?.y === to)
        c.tableOp(r.id, { op: 'turn-end' })
        await until(() => seatsNow[turnNow]?.member && seatsNow[turnNow].member !== c.you.id)
        console.info('auto test: turns: sat, moved with strict turns, ended my turn')
        // Chips: 500 each at this table; the player bets 50; we put the bets
        // in the pot and pay it to the player.
        c.tableOp(r.id, { op: 'chips', text: 'table', n: 500 })
        await until(() => chipsNow?.bets?.[seatsNow.find((st) => st.member && st.member !== c.you.id)?.member])
        c.tableOp(r.id, { op: 'collect' })
        await until(() => chipsNow?.pot === 50)
        c.tableOp(r.id, { op: 'win', to: seatsNow.find((st) => st.member && st.member !== c.you.id).member })
        await until(() => chipsNow?.pot === 0)
        console.info('auto test: chips: bets collected and the pot paid')
      } else {
        const host = () => c.members.find((m) => m.name !== c.you.name)?.id
        await until(() => document.querySelectorAll('.hand img').length === 5 && hands[host()] === 5 && rolled)
        console.info(`auto test: table: 5 cards in my hand, the other holds ${hands[host()]}; "${rolled}"; faces seen that shouldn't be: ${leaks}`)
        // Seats and turns: once the host sits, we sit too, and wait for our turn.
        await until(() => seatsNow.some((st) => st.member === host()))
        c.tableOp(r.id, { op: 'sit', n: -1 })
        await until(() => seatsNow[turnNow]?.member === c.you.id)
        console.info('auto test: turns: my turn came')
        await until(() => chipsNow?.balances?.[c.you.id] === 500)
        c.tableOp(r.id, { op: 'bet', n: 50 })
        await until(() => chipsNow?.balances?.[c.you.id] === 450)
        await until(() => chipsNow?.balances?.[c.you.id] === 500 && chipsNow.pot === 0) // the pot of 50 came back to us
        console.info('auto test: chips: bet 50 and won the pot of 50')
      }
    }
    if (a.voice) {
      // Voice and cameras: join the first room's voice, and wait to hear
      // (and, with camera, see) the other copy.
      await until(() => c.rooms.length > 0)
      if (a.muteKey) {
        // Push-to-mute on a key, pressed outside the window (the test
        // presses it on this display): each press switches once.
        voice.setInputMode('ptm')
        voice.setKeyStyle('toggle')
        voice.setPttKey(a.muteKey)
      }
      if (a.privateMode) await voice.setPrivate(true) // (direct voice test: its pairs fall back to the server)
      await voice.join(c, c.rooms[0].id)
      if (voice.error) console.error('auto test: voice:', voice.error)
      // How the voices we hear come, whenever that changes (direct voice).
      $effect.root(() => {
        let was = ''
        $effect(() => {
          voice.hearing
          const r = voice.routes()
          const now = `direct ${r.direct}, through the server ${r.server}`
          if (now !== was) console.info(`auto test: voices: ${now}`)
          was = now
        })
      })
      if (a.camera) await voice.toggleCamera()
      if (!a.unheard) await until(() => voice.hearing > 0) // (simulated members have no voice: test-relay.sh)
      console.info(`auto test: hearing ${voice.people.filter((p) => !p.local).map((p) => p.name).join(', ')}`)
      // After a drop (a server restart), say when we hear them again.
      $effect.root(() => {
        let was = true
        $effect(() => {
          const now = voice.hearing > 0
          if (now && !was) console.info(`auto test: hearing again ${voice.people.filter((p) => !p.local).map((p) => p.name).join(', ')}`)
          was = now
        })
      })
      // Direct calls often carry on through a server restart (nothing to
      // hear again): each time the server is back, say whether we hear them.
      c.on('hello', async () => {
        await until(() => voice.hearing > 0)
        console.info(`auto test: hearing after the server came back ${voice.people.filter((p) => !p.local).map((p) => p.name).join(', ')}`)
      })
      if (a.muteKey) {
        await until(() => voice.keyWatched || voice.keyProblem)
        console.info(`auto test: mute key ${voice.keyWatched ? 'watched' : 'not watched: ' + voice.keyProblem}`)
        // The key works the one mute, the Mute button's (toggle style).
        let was = voice.muted
        $effect.root(() => {
          $effect(() => {
            const d = voice.muted
            if (d !== was) console.info(`auto test: mute key ${d ? 'muted' : 'unmuted'}`)
            was = d
          })
        })
      }
      if (a.seeMute) {
        // Someone's push-to-mute shows here as muted (Dev Notes #167).
        let was = false
        $effect.root(() => {
          $effect(() => {
            const m = !!voice.people.find((p) => p.name === a.seeMute)?.muted
            if (m !== was) console.info(`auto test: sees ${a.seeMute} ${m ? 'muted' : 'unmuted'}`)
            was = m
          })
        })
      }
      if (!a.unheard) await until(() => voice.people.some((p) => !p.local && p.speaking))
      console.info(`auto test: speaking light on for ${voice.people.filter((p) => !p.local && p.speaking).map((p) => p.name).join(', ')}`)
      if (a.camera) {
        await until(() => voice.tiles.some((t) => !t.local))
        console.info(`auto test: seeing ${voice.tiles.filter((t) => !t.local).map((t) => t.name).join(', ')}`)
        // ...straight from their PC, and nothing but voices in the call (DESIGN.md 16.1).
        const st = await voice.stats()
        const callVideo = (st?.tracks || []).filter((t) => t.kind === 'video').length
        const direct = (st?.cameras?.receiving || []).filter((x) => x.state === 'on').length
        console.info(`auto test: cameras peer to peer: ${direct} received directly, sending to ${st?.cameras?.sending_to || 0}; video in the call: ${callVideo}`)
      }
      // The media area (Dev Notes #189): a tile for each person, for checking by eye.
      if (a.shotMedia && bridge.testShot) {
        await until(() => document.querySelectorAll('.mtile').length >= 2)
        await new Promise((r) => setTimeout(r, 3000))
        await bridge.testShot('media')
        notes.say('A passing note, as the corner shows it.')
        notes.post('🎮 Host offers you their controller: you play what they share, from your own controller.', { actions: [{ label: 'Accept', primary: true, run: () => 'Accepted' }, { label: 'Decline', run: () => 'Declined' }] })
        await new Promise((r) => setTimeout(r, 600))
        await bridge.testShot('media-notes')
        notes.show(true, c.entry.address)
        await new Promise((r) => setTimeout(r, 600))
        await bridge.testShot('eris-inbox')
        notes.show(false)
        console.info('auto test: media shots taken')
      }
      // Invisible (Dev Notes #151): still shown in the call they're in.
      // The player goes invisible; the host sees it still in the call and
      // says so in the chat; the player is back online after that.
      if (a.queue === 'player') {
        c.setStatus('invisible')
        await until(() => c.chat[c.rooms[0].id]?.messages.some((m) => m.text === 'seen you invisible in the call'))
        c.setStatus('online')
      }
      if (a.queue === 'host') {
        const p = c.members.find((m) => m.id !== c.you.id)
        await until(() => c.members.find((m) => m.id === p.id)?.online === false && c.voice[p.id] === c.rooms[0].id)
        console.info('auto test: invisible, still in the call')
        c.sendMessage(c.rooms[0].id, 'seen you invisible in the call', [])
        await until(() => c.members.find((m) => m.id === p.id)?.online)
      }
      // The mic queue (Dev Notes #60): the host (the owner) makes the call
      // take turns; the player's microphone closes until its hand is up
      // and it's first in line, then it passes on.
      const qr = c.rooms[0]
      if (a.queue === 'host') {
        // The player was made admin earlier (admins can always speak): a member again.
        const p = c.members.find((m) => m.id !== c.you.id)
        if (p?.role === 'admin') c.setRole(p.id, 'member')
        await until(() => c.members.find((m) => m.id === p.id)?.role === 'member')
        c.updateRoom(qr.id, { name: qr.name, private: qr.private, password: '', allowed: qr.allowed || [], temporary: !!qr.temporary, mic_queue: true, pc_sound: !!qr.pc_sound })
        await until(() => c.room(qr.id)?.mic_queue)
        console.info('auto test: mic queue on')
      } else if (a.queue === 'player') {
        await until(() => c.room(qr.id)?.mic_queue && c.you.role === 'member' && voice.held)
        await until(() => !voice.micOpen()) // the hold closes the microphone itself, not just the light
        const held = voice.held && !voice.sending && !voice.micOpen()
        c.raiseHand(qr.id)
        await until(() => c.queue(qr.id)[0] === c.you.id && !voice.held && voice.micOpen())
        console.info(`auto test: mic queue: closed while waiting: ${held}, open when up: ${!voice.held}`)
        c.queueNext(qr.id)
      }
      if (a.share) {
        await voice.toggleShare()
        console.info(`auto test: sharing ${voice.sharing}`)
      }
      if (a.shareScreen) {
        // The whole screen through the streaming helper, as the desktop
        // app's picker does (app/test-share-loss.sh).
        await voice.shareScreen(undefined)
        console.info(`auto test: sharing the screen through the helper: ${voice.sharing}`)
      }
      if (a.watch) {
        // Opt-in: a share is offered but nothing comes until Watch.
        await until(() => voice.shares.some((s) => !s.local))
        const s = voice.shares.find((s) => !s.local)
        await new Promise((r) => setTimeout(r, 3000))
        console.info(`auto test: ${s.name}'s share offered; received before Watch: ${voice.receivingShare(s.id)}`)
        voice.watch(s.id)
        const stage = () => voice.stageOf(s.id)
        await until(() => stage()?.track)
        await until(() => ((stage().track.mediaStreamTrack ?? stage().track).getSettings?.().width || 0) > 0 || document.querySelector('.mtile.share video')?.videoWidth > 0)
        console.info(`auto test: watching ${s.name}'s screen, peer to peer (${watchers.get(s.id)?.route})`)
        // The stream's own volume (Dev Notes #119): the control opens, and a
        // new volume sticks.
        await until(() => [...document.querySelectorAll('.stagebar button')].some((b) => b.title.startsWith("The stream's sound")))
        ;[...document.querySelectorAll('.stagebar button')].find((b) => b.title.startsWith("The stream's sound")).click()
        await until(() => document.querySelector('.streamsound'))
        voice.setStreamVolume(s.id, 2)
        console.info(`auto test: stream sound control: shown, volume ${Math.round(voice.streamVolume(s.id) * 100)}%`)
        voice.setStreamVolume(s.id, 1)
        const mute = () => document.querySelector('.stagebar button[title$="this stream"]')
        mute().click()
        await new Promise((r) => setTimeout(r, 100))
        const quiet = voice.streamOut(s.id)
        mute().click()
        console.info(`auto test: stream muted: ${quiet === 0}, back at ${Math.round(voice.streamOut(s.id) * 100)}%`)
        if (a.watchSeconds) {
          // Just watching for a while (app/test-relay.sh): what was shown each
          // second, and from whom it came.
          const by = []
          const fps = []
          let seen = 0
          const t0 = performance.now()
          const secs = () => (performance.now() - t0) / 1000
          while (secs() < a.watchSeconds) {
            await new Promise((r) => setTimeout(r, 1000))
            const p = watchers.get(s.id)
            const who = p?.via ? c.member(p.via)?.name : p ? 'the sharer' : 'nobody'
            if (by.at(-1)?.who !== who) by.push({ who, at: Math.round(secs() * 10) / 10 })
            const n = document.querySelector('.mtile.share video, .game video')?.getVideoPlaybackQuality?.().totalVideoFrames || 0
            fps.push(n >= seen ? n - seen : n) // (a new connection counts from 0)
            seen = n
            if (a.playAfter && !stream.playing && secs() > a.playAfter) stream.join(c, Number(s.id))
          }
          console.info(`auto test: watched: ${JSON.stringify({ from: by.map((x) => `${x.at} s: ${x.who}`), fps: fps.join(' '), input: stream.playing ? voice.playStats?.rt : undefined })}`)
          if (stream.playing) stream.leave()
        } else if (stage().game) {
          // The game's sound comes from the host helper's capture device,
          // which Chromium's fake devices (tests) hide: then there's none.
          for (let i = 0; i < 25 && !voice.shareSound(s.id); i++) await new Promise((r) => setTimeout(r, 200))
          console.info(`auto test: watching ${s.name}'s game, ${voice.shareSound(s.id) ? 'with' : 'without'} its sound`)
          // The picture should be the host helper's (graphics card, full rate).
          for (let i = 0; i < 40 && !voice.playStats?.fps; i++) await new Promise((r) => setTimeout(r, 250))
          const st = voice.playStats
          console.info(`auto test: game picture from the helper: ${!!stage()?.helper}${st ? `, ${st.w}x${st.h} at ${Math.round(st.fps)} fps, ${st.codec}` : ''}`)
          if (a.playCall) {
            // Playing: asked, let in; the picture and the controller go peer to
            // peer, straight between the two PCs (DESIGN.md 15.6).
            stream.join(c, Number(s.id))
            await until(() => stream.playing?.state === 'playing')
            console.info(`auto test: playing peer to peer: ${watchers.get(s.id)?.state} (${watchers.get(s.id)?.route})`)
            await new Promise((r) => setTimeout(r, (a.playSeconds || 6) * 1000))
            const ps = voice.playStats
            {
              const rep = await statsFor(stage()?.track)
              const v = [...(rep?.values() || [])].find((x) => x.type === 'inbound-rtp' && x.kind === 'video')
              const keys = ['jitterBufferDelay', 'jitterBufferTargetDelay', 'jitterBufferMinimumDelay', 'jitterBufferEmittedCount', 'packetsLost', 'packetsReceived', 'nackCount', 'pliCount', 'framesDropped', 'framesDecoded', 'freezeCount', 'totalInterFrameDelay', 'totalSquaredInterFrameDelay', 'jitter', 'totalProcessingDelay', 'totalAssemblyTime', 'framesAssembledFromMultiplePackets']
              console.info(`auto test: receiver figures: ${JSON.stringify(Object.fromEntries(keys.map((k) => [k, v?.[k]])))}, target ${stage()?.track ? 'set' : '?'}`)
            }
            console.info(`auto test: playing through the call: ${ps ? `${Math.round(ps.fps)} fps, ${ps.w}x${ps.h}, about ${Math.round(ps.rtt / 2 + ps.processing)} ms behind, input back in ${ps.rt} ms (ping ${ps.ping} ms; smoothing ${Math.round(ps.jb)} ms, arrival to decoded ${Math.round(ps.processing)} ms, decoding ${ps.decode.toFixed(1)} ms, ${ps.decoder})` : 'no figures'}`)
            stream.leave()
            if (a.playSeconds) console.info(`auto test: played: ${JSON.stringify(stream.lastSummary?.summary)}`)
          }
        }
      }
    }
    if (a.live) {
      stream.autoAllow = true // players in tests don't wait for a yes
      stream.goLive(c, { extraArgs: a.hostArgs })
    }
    if (a.watch) {
      // Join a member's stream as soon as they're live, by the helpers' direct
      // lane (kept for tests only: players use the call, Dev Notes #174).
      await until(() => c.members.some((m) => m.name === a.watch && c.live[m.id]))
      stream.join(c, c.members.find((m) => m.name === a.watch).id, { extraArgs: [] })
    }
    if (a.testWith) {
      await until(() => c.members.some((m) => m.name === a.testWith && m.online))
      await until(() => stream.hosting && c.live[c.you.id])
      if (a.testDelay) await new Promise((r) => setTimeout(r, a.testDelay * 1000))
      if (a.toggleControllers) {
        // Controllers off and on again (Dev Notes #134): the stream and its
        // share in the call go on; only the live card comes and goes.
        const sharing = () => voice.sharing && stream.hosting && stream.live
        // Turning controllers off takes them back (Dev Notes #188): first let
        // a player who came in finish (a minute at most).
        for (let i = 0; i < 600 && stream.players.length; i++) await new Promise((r) => setTimeout(r, 100))
        stream.controllersOff()
        await until(() => !c.live[c.you.id])
        const kept = sharing()
        stream.controllersOn()
        await until(() => c.live[c.you.id])
        console.info(`auto test: controllers off and on again; the share went on: ${kept && sharing()}`)
        // The stream's settings by hand, then automatic again (Dev Notes #175).
        setQuality({ height: 720, kbps: 3000, fps: 30 })
        await new Promise((r) => setTimeout(r, 4000))
        setQuality({ height: 0, kbps: 0, fps: 0 })
        await new Promise((r) => setTimeout(r, 2000))
        console.info('auto test: stream quality set by hand and back to automatic')
      }
      const m = c.members.find((m) => m.name === a.testWith)
      stream.testWith(c, m.id, a.seconds || 20)
    }
  }


  // This PC's server, through the main process (main/host.js).
  const localApi = {
    status: () => bridge.hostStatus(),
    log: () => bridge.hostLog(),
    action: (what) => bridge.hostAction(what),
    start: () => bridge.hostStart(),
    setPublic: (name) => bridge.hostPublic(name),
  }

  // A server the member owns, wherever it runs (with their member token).
  function remoteApi(c) {
    const call = (method, path) => bridge.api({ method, url: httpBase(c.entry) + path, token: c.entry.token })
    return {
      status: async () => {
        const r = await call('GET', '/api/admin/status')
        if (r.status === 200) return { running: true, ...r.json }
        // A server from before owner controls (0.1.4 and older) answers 404.
        return r.status === 404 ? { running: true, legacy: true, version: c.serverVersion, name: c.serverName } : { running: false }
      },
      log: async () => {
        const r = await call('GET', '/api/admin/log')
        return r.status === 200 ? r.json : []
      },
      action: async (what) => {
        const r = await call('POST', `/api/admin/${what}`)
        return r.status === 200 ? { ok: true } : { ok: false, error: r.json?.error || `the server answered ${r.status}` }
      },
      icon: () => c.iconUrl(),
      setIcon: async (file) => {
        const r = file
          ? await bridge.upload({ url: httpBase(c.entry) + '/api/admin/icon', token: c.entry.token, type: file.type, data: await file.arrayBuffer() })
          : await call('DELETE', '/api/admin/icon')
        return r.status === 200 ? { ok: true } : { ok: false, error: r.json?.error || `the server answered ${r.status}` }
      },
      // Storage limits and the daily check (server/control.go, health.go).
      rooms: () => c.roomList,
      saveSettings: async (body) => {
        const r = await bridge.api({ method: 'POST', url: httpBase(c.entry) + '/api/admin/settings', token: c.entry.token, body })
        return r.status === 200 ? { ok: true, ...r.json } : { ok: false, push: r.json?.push, error: r.json?.error || `the server answered ${r.status}` }
      },
      usage: async () => {
        const r = await bridge.api({ method: 'GET', url: httpBase(c.entry) + '/api/admin/usage', token: c.entry.token })
        return r.status === 200 ? r.json : null
      },
      check: async () => {
        const r = await call('POST', '/api/admin/check')
        return r.status === 200 ? { ok: true, ...r.json } : { ok: false, error: r.json?.error || `the server answered ${r.status}` }
      },
      setName: async (name) => {
        const r = await bridge.api({ method: 'POST', url: httpBase(c.entry) + '/api/admin/name', token: c.entry.token, body: { name } })
        return r.status === 200 ? { ok: true, name: r.json.name } : { ok: false, error: r.json?.error || `the server answered ${r.status}` }
      },
    }
  }

  // The Host view offers to join this PC's server when it isn't listed yet.
  // This PC joins its own server at 127.0.0.1 whatever the link names (its
  // outside address may not lead back in from inside the home).
  function ownLink(st) {
    return String(st.join_link || '').replace(/^(\w+:\/\/)?(\[[^\]]+\]|[^:/?#]+)/, '$1127.0.0.1')
  }

  function ownListed(st) {
    const { address, pin } = parseLink(ownLink(st))
    return servers.find((s) => s.address === address || (pin && s.pin === pin)) || null
  }

  // A join link clicked in chat (Dev Notes #92): a server already on the
  // list is shown; another opens Add a server with the link filled in.
  $effect(() => {
    const h = (e) => {
      const { address, pin, room: r, msg } = parseLink(e.detail)
      const known = servers.find((s) => s.address === address || (pin && s.pin === pin))
      if (known) {
        selected = known.address
        if (r) {
          // A message's link: its room, at the message.
          roomSel[known.address] = r
          goToMessage(r, msg)
        }
        return
      }
      addInitial = { address: e.detail }
      adding = true
    }
    window.addEventListener('eris-join-link', h)
    return () => window.removeEventListener('eris-join-link', h)
  })

  function joinOwn(st) {
    const listed = ownListed(st)
    if (listed) {
      selected = listed.address
      return
    }
    addInitial = { address: ownLink(st), ownerCode: st.owner_code || '' }
    adding = true
  }
</script>

<!-- Updates and first-time downloads: always what, how far, how long (16.40).
     Nothing to press: they go ahead by themselves. -->
{#if updateCovers}
  <ProgressPanel overlay {...updateView} />
{/if}
<div class="cards">
  {#if !updateCovers && (mustUpdate || update.state === 'downloading' || update.state === 'ready')}
    <ProgressPanel {...updateView} />
  {/if}
  {#if videoTools.state === 'downloading' || videoTools.state === 'unpacking'}
    <ProgressPanel
      title="Getting Eris's video tools (first time only)"
      line="For sharing and watching screens: a share started now waits for this to finish."
      done={videoTools.done} total={videoTools.total} speed={videoTools.rate.speed} busy
      note={videoTools.state === 'unpacking' ? 'Unpacking...' : ''} />
  {:else if videoTools.state === 'error'}
    <ProgressPanel bad title="Couldn't get Eris's video tools" line={videoTools.error} note="Eris tries again when you share or watch a screen." />
  {/if}
</div>

<ContextMenu />
<AskBox />
<RoomRemove />
<PictureCrop />

<div class="layout" class:narrow class:drawer={narrow && phonePanel === 'rooms'}>
  {#if (narrow ? phonePanel === 'rooms' : showServers) || !conn}
  <nav class="servers">
    {#each servers as s (s.address)}
      <button class="icon" class:sel={s.address === selected} class:pic={!!conns[s.address]?.icon} title={conns[s.address]?.serverName || s.address} onclick={() => (selected = s.address)}
        oncontextmenu={(e) => serverMenu(e, s.address)}>
        {#if conns[s.address]?.icon}
          <img src={conns[s.address].iconUrl()} alt="" />
        {:else}
          {(conns[s.address]?.serverName || s.address).slice(0, 2)}
        {/if}
        <span class="dot {conns[s.address]?.status}"></span>
      </button>
    {/each}
    <button class="icon add" title="Add a server" onclick={() => { addInitial = {}; adding = true }}>+</button>
  </nav>
  {/if}

  {#if !conn}
    <main class="empty">
      <img src={logo} alt="" width="96" height="96" />
      <h1>Eris</h1>
      <p class="muted">To start, add a server: paste the join link its owner gave you, and your name.</p>
      <button class="primary" onclick={() => ((addInitial = { address: isWeb ? WEB_SERVER : DEV_SERVER }), (adding = true))}>{TEST ? 'Join the Eris test server' : 'Join the Eris development server'}</button>
      <button onclick={() => ((addInitial = {}), (adding = true))}>Add another server</button>
      {#if hostInfo?.canHost}
        <p class="muted">Or host your own: <button onclick={() => openServerSettings(HOST, 'host')}>Host a server on this PC</button></p>
      {/if}
      <!-- With no server open there's no gear by your name (Dev Notes #158). -->
      <button class="emptysettings" onclick={() => openSettings()}><Gear size={16} /> Settings</button>
    </main>
  {:else}
    <div class="server">
      <header>
        <div class="title">
          <h1>{conn.serverName || conn.entry.address}{#if info.dev}<span class="devtag" title="Built from the source folder, not a release">DEV</span>{/if}
            {#if serverSections(conn.entry.address).length}<button class="srvgear" title="This server's settings" onclick={() => openServerSettings(conn.entry.address)}><Gear size={15} /></button>{/if}</h1>
          <span class="muted">You are {conn.you?.name || conn.entry.name}{conn.you?.role === 'owner' ? ' (Owner)' : ''} · {cap(conn.status)}{conn.serverVersion ? ` · Server ${conn.serverVersion}` : ''} · App {info.version}</span>
        </div>
        {#if narrow}
        <div class="panels">
          {#if room && conn.voiceOn && room.access && !voice.isIn(conn, room.id)}<button class="panelbtn" title={room.private === 'dm' ? 'Call them' : "Join this room's voice"} onclick={() => voice.join(conn, room.id)}><PhoneIcon size={20} /></button>{/if}
          <button class="panelbtn" title="Servers and rooms" onclick={() => phoneToggle('rooms')}><MenuIcon size={20} /></button>
          <button class="panelbtn" title="Members" onclick={() => phoneToggle('members')}><UsersIcon size={20} /></button>
        </div>
        {:else}
        <div class="panels">
          <button class="panelbtn" class:off={!showServers} title={showServers ? 'Hide the server list' : 'Show the server list'} onclick={() => togglePanel('servers')}><PanelLeft size={18} /></button>
          <button class="panelbtn" class:off={!showMembers} title={showMembers ? 'Hide the members list' : 'Show the members list'} onclick={() => togglePanel('members')}><PanelRight size={18} /></button>
        </div>
        {/if}
      </header>

      <!-- What the app has to say floats in a corner over the window instead
           of pushing everything down from the top (Dev Notes #170): passing
           news goes by itself after a while (or with ×); questions and
           conditions stay until they're answered or over. -->
      <div class="toasts" aria-live="polite">
        {#if conn.keyNote}
          <div class="banner warn"><p>{conn.keyNote}</p></div>
        {:else if conn.vaultState === 'bad'}
          <div class="banner warn"><p><b>Careful.</b> {conn.vaultNote} Nothing is sent here until this is cleared up: ask whoever runs the server.</p>
            <button onclick={() => confirm('Believe what this server shows now?\n\nOnly do this when whoever runs it has told you, somewhere else than here, that they put it back from a backup.') && conn.vault.forget()}>It was put back from a backup</button></div>
        {:else if conn.vaultWarning}
          <div class="banner warn"><p><b>Careful.</b> {conn.vaultWarning}</p></div>
        {:else if conn.status === 'online' && conn.vaultState === 'waiting'}
          <div class="banner warn"><p>🔒 {conn.vaultNote || 'Waiting for this server\'s key: your Eris gets it as soon as someone else from here is online. Until then, messages stay closed.'}</p></div>
        {/if}
        {#if conn.leavingOn && conn.status === 'online'}
          <div class="banner"><span>You leave this server on <b>{dayOf(conn.leavingOn)}</b>.</span><button onclick={() => conn.stay()}>Stay</button></div>
        {/if}
        {#if conn.status !== 'online' && isLocalServer(conn) && hostInfo && !hostInfo.running}
          <div class="banner warn start">
            <span>This is your server, on this PC, and it isn't running.</span>
            <button class="primary" disabled={startingLocal} onclick={startLocal}>{startingLocal ? 'Starting...' : 'Start server'}</button>
          </div>
        {:else if conn.error && conn.status !== 'online'}
          <div class="banner bad">{conn.error}
            {#if conn.status === 'rejected'}<button class="danger" onclick={() => remove(conn.entry.address)}>Take it off the list</button>{/if}
            <button class="x" onclick={() => (conn.error = '')}>×</button></div>
        {/if}
        {#if incoming}
          <div class="banner ask call">
            <span>📞 <b>{incoming.c.member(incoming.from)?.name || 'Someone'}</b> is calling you</span>
            <button class="primary" onclick={() => answer(true)}>Accept</button>
            <button class="danger" onclick={() => answer(false)}>Decline</button>
          </div>
        {/if}
        {#each stream.requests as r (r.id)}
          <div class="banner ask">
            <span>🎮 <b>{r.name}</b> wants to play on your stream{stream.players.length >= 3 ? ' (all 3 player places are taken: take a controller back first)' : ''}</span>
            <button class="primary" disabled={stream.players.length >= 3} onclick={() => stream.allow(r.id)}>Let them play</button>
            <button onclick={() => stream.decline(r.id)}>Decline</button>
          </div>
        {/each}
        {#each notes.toasts as t (t.id)}
          <button class="note" class:bad={t.bad} title="Click to hide" onclick={() => notes.drop(t.id)}>{t.text}</button>
        {/each}
      </div>

      <div class="body" style:--rooms-w={roomsW ? `${roomsW}px` : null} style:--members-w={membersW ? `${membersW}px` : null}>
        {#if !narrow || phonePanel === 'rooms'}
        <Rooms
          {conn}
          selected={room?.id}
          onselect={(id) => (notes.show(false), (roomSel[conn.entry.address] = id), (phonePanel = null))}
          onedit={(r) => (roomDialog = { room: r })}
          oncreate={() => (roomDialog = { room: null })}
          onsettings={() => openSettings()}
          onserver={(e) => serverItems(conn.entry.address, e)}
          canHost={info.canHost}
        />
        {/if}
        {#if !narrow}<Grip before bind:width={roomsW} min={180} save="eris-rooms-width" label="The rooms panel's width" />{/if}
        {#if notes.open}
          <ErisInbox server={conn?.entry.address || ''} />
        {:else if room}
          {#key room.id}<Chat {conn} {room} />{/key}
        {:else}
          <section class="tests muted">{conn.status === 'online' ? 'No rooms yet.' : 'Connecting...'}</section>
        {/if}
        {#if !narrow && showMembers}<Grip bind:width={membersW} min={150} save="eris-members-width" label="The members panel's width" />{/if}
        {#if narrow ? phonePanel === 'members' : showMembers}<Members {conn} />{/if}
        {#if narrow && phonePanel}<button class="scrim" aria-label="Close" onclick={() => (phonePanel = null)}></button>{/if}
      </div>
    </div>
  {/if}
</div>

{#if !isWeb}<SharePicker />{/if}
<MemberRoles />
{#if stream.playing?.lk && stream.playing.state === 'playing'}<GameView />{/if}

{#if settings && settingsOver}<Settings {...settingsProps} />{/if}
{#each Object.entries(serverWins).filter(([, w]) => w.over) as [address] (address)}<ServerSettings {...serverProps(address)} />{/each}
<InviteBox />

{#if roomDialog}
  <RoomDialog {conn} room={roomDialog.room} onclose={() => (roomDialog = null)} />
{/if}

{#if adding}
  <AddServer initial={addInitial} onadded={added} oncancel={() => (adding = false)} onhost={hostInfo?.canHost ? () => ((adding = false), openServerSettings(HOST, 'host')) : null} />
{/if}

<style>
  .layout { display: flex; height: 100%; }
  .cards { position: fixed; top: 12px; left: 50%; transform: translateX(-50%); z-index: 20; display: grid; gap: 8px; pointer-events: none; }
  .servers { width: 64px; background: var(--bg); border-right: 1px solid var(--border); display: flex; flex-direction: column; align-items: center; gap: 8px; padding: 10px 0; flex: none; }
  .icon { position: relative; width: 44px; height: 44px; border-radius: 14px; padding: 0; text-transform: uppercase; font-weight: 600; }
  .icon.sel { background: var(--highlight); }
  .icon.pic { padding: 0; overflow: visible; }
  .icon.pic img { width: 44px; height: 44px; border-radius: 14px; object-fit: cover; display: block; }
  .icon.pic.sel img { outline: 2px solid var(--highlight); outline-offset: 2px; }
  .icon.add { background: var(--surface-2); font-size: 20px; }
  .icon.host { background: var(--surface-2); font-size: 20px; }
  .grow { flex: 1; }
  .banner.start { display: flex; border-left-color: var(--warn); }
  .dot { display: inline-block; width: 8px; height: 8px; border-radius: 50%; background: var(--muted); }
  .icon .dot { position: absolute; right: -1px; bottom: -1px; border: 2px solid var(--bg); width: 12px; height: 12px; }
  .dot.online { background: var(--good); }
  .dot.connecting { background: var(--warn); }
  .dot.rejected { background: var(--highlight); }
  .server { flex: 1; display: flex; flex-direction: column; min-width: 0; }
  header { display: flex; justify-content: space-between; align-items: center; gap: 12px; padding: 10px 16px; border-bottom: 1px solid var(--border); background: var(--surface); }
  .title { min-width: 0; }
  .panels { display: flex; gap: 4px; flex: none; }
  .panelbtn { background: none; border: none; padding: 4px 6px; border-radius: 6px; color: var(--text); line-height: 0; }
  .panelbtn:hover { background: var(--surface-2); }
  .panelbtn.off { color: var(--muted); }
  h1 { margin: 0 0 2px; font-size: 18px; }
  .srvgear { background: none; border: none; padding: 2px 4px; color: var(--muted); line-height: 0; vertical-align: middle; border-radius: 6px; }
  .srvgear:hover { color: var(--text); background: var(--surface-2); }
  .title .muted { font-size: 12px; }
  .devtag { background: var(--warn); color: #1a1a2e; font-size: 11px; font-weight: 700; padding: 1px 6px; border-radius: 4px; margin-left: 8px; vertical-align: middle; }
  .toasts { position: fixed; right: 16px; bottom: 76px; z-index: 4; width: min(400px, calc(100vw - 32px)); display: flex; flex-direction: column; gap: 8px; pointer-events: none; }
  .banner { pointer-events: auto; background: var(--surface-2); border: 1px solid var(--border); border-left: 3px solid var(--highlight); padding: 10px 12px; border-radius: var(--radius); display: flex; align-items: center; flex-wrap: wrap; gap: 8px; box-shadow: 0 6px 24px rgba(0, 0, 0, 0.45); font-size: 13px; animation: toastin 0.18s ease-out; }
  @keyframes toastin { from { transform: translateY(8px); opacity: 0; } }
  .banner.warn { border-left-color: var(--warn); display: block; }
  .banner.warn p { margin: 0 0 8px; }
  .banner.ask { border-left-color: var(--good); }
  .banner.ask span { flex: 1; }
  .banner.ask button { padding: 4px 12px; font-size: 13px; }
  .banner .x { margin-left: auto; background: none; border: none; padding: 0 6px; }
  /* Passing news (Dev Notes #188): one small line, barely there, gone by itself. */
  .toasts .note { pointer-events: auto; align-self: flex-end; max-width: 100%; text-align: left; font-size: 12px; line-height: 1.35; padding: 5px 10px; color: var(--muted); background: color-mix(in srgb, var(--surface-2) 88%, transparent); border: 1px solid var(--border); border-radius: 12px; box-shadow: none; animation: toastin 0.18s ease-out; overflow-wrap: anywhere; }
  .toasts .note:hover { filter: none; color: var(--text); }
  .toasts .note.bad { color: var(--text); border-color: color-mix(in srgb, var(--highlight) 60%, var(--border)); }
  .body { flex: 1; display: flex; min-height: 0; }
  .layout:not(.narrow) .body > :global(.chat), .layout:not(.narrow) .body > :global(.inbox) { min-width: 360px; } /* (Grip.svelte's CHAT_MIN) */
  .tests { flex: 1; overflow: auto; padding: 16px 24px; }
  .empty { flex: 1; max-width: 420px; margin: 18vh auto; text-align: center; display: grid; gap: 12px; justify-items: center; align-content: start; }
  /* Phones: one thing at a time (the rooms or the members slide over the chat). */
  .narrow header { padding: 8px 10px; }
  .narrow .title .muted { display: none; }
  .narrow.drawer .servers { position: fixed; top: 0; bottom: 0; left: 0; z-index: 6; }
  .narrow :global(.rooms) { position: fixed; top: 0; bottom: 0; left: 64px; width: min(260px, calc(100vw - 64px)); z-index: 6; box-shadow: 0 0 24px rgba(0, 0, 0, 0.5); }
  .narrow :global(.members) { position: fixed; top: 0; bottom: 0; right: 0; width: min(260px, 85vw); z-index: 6; box-shadow: 0 0 24px rgba(0, 0, 0, 0.5); }
  .scrim { position: fixed; inset: 0; z-index: 5; background: rgba(0, 0, 0, 0.5); border: none; border-radius: 0; padding: 0; }
  .scrim:hover { filter: none; }
  .narrow .empty { margin: 8vh auto; padding: 0 16px; }
  .emptysettings { display: inline-flex; align-items: center; gap: 6px; background: none; color: var(--muted); }
</style>

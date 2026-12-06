<script>
  // A room's table (DESIGN.md 12): drawn with PixiJS, run by the server.
  // Everything shown is what the server says this player may see; moves go
  // to the server, which tells everyone. Your hand is along the bottom.
  //
  // Mouse: drag things (and the table itself to look around), wheel to
  // zoom, double-click a card to flip it, a deck to draw a card into your
  // hand, a die to roll it; right-click for everything else. Keys: F flip,
  // R roll, Q/E turn, Delete, WASD look around, + and - zoom. Drag a card
  // onto a deck to put it on top, onto your hand to take it. Pieces dropped
  // on a board land on its squares. Ctrl+Z undoes the last move (anyone's).
  // Game packs: files of things to set out, loaded and saved here.
  import 'pixi.js/unsafe-eval' // the window's security rules don't allow code made at runtime
  import { Application, Assets, Container, Graphics, Sprite, Text, Texture } from 'pixi.js'
  import { onMount } from 'svelte'
  import { cardCanvas, cardImage, setPictureBase, onPictureLoaded, pictureUrl, PP_VALUES, ppSuit } from './cardart.js'
  import { httpBase } from './conn.svelte.js'
  import { platform } from './platform.js'
  import { myPacks, myPack, keepPack, dropPack } from './packstore.js'
  import { menu } from './menu.svelte.js'
  import { ask } from './ask.svelte.js'
  import { play } from './sounds.js'
  import { GAME_GROUPS, NAMES, RULES, DECKS, PAGAT } from './rules.js'

  let { conn, room } = $props()

  const CW = 100 // a card's size on the table
  const CH = 140
  let host = $state(null)
  let topEl = $state(null) // the bar at the top (fit keeps the game below it)
  let handEl = $state(null)
  let objs = new Map() // id -> what the server showed us
  let version = $state(0) // bumped when objs change (for the hand and counts)
  let players = $state([])
  let hands = $state({})
  // Seats and turns (server/seats.go): who sits where, whose turn it is, and
  // whether turns are strict (only that player moves things).
  let seats = $state([])
  let turn = $state(0)
  let strict = $state(false)
  let moved = $state(false) // we moved something since our turn began (the End my turn button glows)
  let games = $state([]) // the built-in games set out (their rules: the Rules panel)
  let packRules = $state({}) // game packs' rules, by the pack's name
  let picker = $state(null) // where to set a game out, while choosing one
  let deckBack = $state('blue') // the back colour for decks set out
  // Chips at this table (server/chips.go): balances, bets, the pot.
  let chips = $state(null)
  let betAmount = $state(10)
  let payTo = $state(0)
  let rulesOpen = $state(false)
  let rulesOf = $state('')
  function showRules(key) {
    rulesOf = key || games[games.length - 1] || (Object.keys(packRules)[0] ? 'pack:' + Object.keys(packRules)[0] : 'chess')
    rulesOpen = true
  }
  const paragraphs = (text) => (text || '').split(/\n\n+/).map((p) => (p.split('\n').every((l) => l.startsWith('- ')) ? { list: p.split('\n').map((l) => l.slice(2)) } : { text: p }))
  let me = $derived(conn.you?.id)
  let mySeat = $derived(seats.findIndex((s) => s.member === me))
  let turnOf = $derived(seats[turn]?.member || 0)
  let myTurn = $derived(!!me && turnOf === me)
  const seatOps = new Set(['sit', 'stand', 'seats', 'turn-end', 'turn-set', 'turns-lock'])
  function seatState(m) {
    if (!m.seats) return
    const was = turnOf
    seats = m.seats
    games = m.games || []
    packRules = m.pack_rules || {}
    chips = m.chips || null
    turn = m.turn || 0
    strict = !!m.lock
    const now = seats[turn]?.member || 0
    if (now !== was) {
      moved = false
      if (now === me && was !== 0) play('turn')
    }
    if (m.type === 'table-update' && m.by === me && now === me && !seatOps.has(m.op)) moved = true
    turnView()
    // Score sheets and clocks show the seats.
    if (world) for (const v of objs.values()) if ((v.kind === 'scores' || v.kind === 'clock') && !dragging?.ids.includes(v.id)) draw(v)
  }
  // The table turns so your seat is at the bottom (seat 0 at the bottom, the
  // others round it).
  let viewSeat = -2
  function turnView() {
    if (!world) return
    const k = seats.length > 1 && mySeat >= 0 ? mySeat : -1
    if (k === viewSeat) return
    viewSeat = k
    world.rotation = k < 0 ? 0 : (-k * 2 * Math.PI) / seats.length
    fit()
  }
  let toast = $state('')
  let failed = $state('')
  let selected = new Set()

  let app, world, marks, pointerLayer
  const nodes = new Map() // id -> Container
  const pointers = new Map() // member id -> {node, at}

  let hand = $derived((version, [...objs.values()].filter((v) => v.hand).sort((a, b) => a.z - b.z)))
  const op = (o) => conn.tableOp(room.id, o)
  // Turning: by this many degrees (kept on this PC).
  let step = $state(Number(localStorage.getItem('eris-table-step')) || 90)
  $effect(() => {
    try {
      localStorage.setItem('eris-table-step', String(step))
    } catch {}
  })
  // Resetting the table: the room's owner, the server's owner and admins.
  // Hidden-information games (DESIGN.md 12.9): a card only you looked at,
  // shown for a few seconds; the moderator, who sees every face-down card
  // (dimmed: still face down for everyone else) and every hand.
  const peeked = new Map() // card id -> face
  let moderator = $state(0)
  let modHands = $state(null) // member id -> faces, for the moderator only
  let canReset = $derived(conn.canIn('tables', room) || conn.can('rooms') || room.owner === conn.you?.id)
  const name = (id) => conn.member(id)?.name || '?'
  const hue = (id) => (id * 137) % 360

  // --- Drawing ---

  const tex = new Map()
  function texture(key) {
    if (!tex.has(key)) tex.set(key, Texture.from(cardCanvas(key)))
    return tex.get(key)
  }

  function label(text, size, color = 0x111111, bold = true) {
    const t = new Text({ text, style: { fontFamily: 'sans-serif', fontSize: size, fill: color, fontWeight: bold ? '700' : '400', wordWrap: true, wordWrapWidth: 150, align: 'center' } })
    t.anchor.set(0.5)
    return t
  }

  function cardSprite(key) {
    const s = new Sprite(texture(key))
    s.anchor.set(0.5)
    s.width = CW
    s.height = CH
    return s
  }

  function draw(v) {
    let n = nodes.get(v.id)
    if (v.hand) {
      if (n) {
        n.destroy({ children: true })
        nodes.delete(v.id)
      }
      return
    }
    if (!n) {
      n = new Container()
      n.eventMode = 'static'
      n.cursor = 'pointer'
      n.on('pointerdown', (e) => down(e, v.id))
      world.addChild(n)
      nodes.set(v.id, n)
    }
    n.removeChildren().forEach((c) => c.destroy())
    if (v.kind === 'card') {
      const shown = !v.up ? peeked.get(v.id) || (v.seen ? v.face : '') : ''
      const sp = cardSprite(v.up && v.face ? v.face : shown || v.back || 'std:back:1')
      if (shown) sp.alpha = 0.78 // seen by you only: still face down for the others
      n.addChild(sp)
    }
    else if (v.kind === 'deck') {
      const layers = Math.min(4, Math.ceil((v.count || 0) / 13))
      for (let i = layers; i > 0; i--) {
        const s = cardSprite(v.back || 'std:back:1')
        s.position.set(i * 2, i * 2)
        n.addChild(s)
      }
      if (!v.count) n.addChild(new Graphics().roundRect(-CW / 2, -CH / 2, CW, CH, 8).stroke({ width: 2, color: 0xffffff, alpha: 0.4 }))
      const badge = new Graphics().roundRect(-22, -12, 44, 24, 12).fill({ color: 0x000000, alpha: 0.65 })
      badge.position.set(0, CH / 2 + 8)
      const t = label(String(v.count || 0), 14, 0xffffff)
      t.position.set(0, CH / 2 + 8)
      n.addChild(badge, t)
    } else if (v.kind === 'die') {
      // A shadow on the table, and the die above it (it hops and tumbles when rolled).
      const shadow = new Graphics().ellipse(0, 26, 26, 8).fill({ color: 0x000000, alpha: 0.25 })
      const body = new Container()
      const g = new Graphics().roundRect(-28, -28, 56, 56, 10).fill(v.color || '#f5f5f5').stroke({ width: 2, color: 0x333333 })
      g.roundRect(-24, -26, 48, 10, 6).fill({ color: 0xffffff, alpha: 0.35 }) // a shine on its top edge
      const pp = v.text?.startsWith('pp') ? ppSuit(v.text[2]) : null // a piecepack die: null, ace, 2-5 in its suit
      const t = pp ? new Text({ text: PP_VALUES[(v.value || 1) - 1], style: { fontFamily: 'serif', fontSize: 26, fill: pp[1], fontWeight: '700' } }) : label(String(v.text === '0/1' ? (v.value || 1) - 1 : v.value || '?'), 26)
      t.anchor?.set(0.5)
      const d = label('d' + v.sides, 10, 0x555555, false)
      d.position.set(0, 18)
      body.addChild(g, t, d)
      n.addChild(shadow, body)
      n.die = { body, shadow, value: t }
    } else if (v.kind === 'board' && v.board) {
      drawSpec(n, v.board)
    } else if (v.kind === 'bag') {
      // A bag: the piece it gives, its name, and how many are left.
      const h = v.holds || {}
      n.addChild(new Graphics().roundRect(-44, -44, 88, 88, 22).fill('#6d4c2f').stroke({ width: 2, color: 0x3b2a14 }))
      n.addChild(new Graphics().circle(0, -6, Math.min(26, h.size || 22)).fill(h.color || '#888').stroke({ width: 2, color: isLight(h.color) ? 0x777777 : 0x000000 }))
      if (h.text) {
        const t = new Text({ text: h.text, style: { fontFamily: 'serif', fontSize: 24, fill: h.ink || (isLight(h.color) ? 0x1a1a1a : 0xf5f5f5) } })
        t.anchor.set(0.5)
        t.position.set(0, -6)
        n.addChild(t)
      }
      const c = label(v.left < 0 ? '∞' : String(v.left || 0), 13, 0xffffff)
      c.position.set(0, 32)
      n.addChild(c)
      const nm = label(v.text || 'Bag', 11, 0xe8d3a8, false)
      nm.position.set(0, 58)
      n.addChild(nm)
    } else if (v.kind === 'board') {
      const k = v.sides || 8
      const s = v.size || 64
      const half = (k * s) / 2
      const light = v.text === 'checkers' ? '#f0d9b5' : '#eeeed2'
      const g = new Graphics().rect(-half - 14, -half - 14, k * s + 28, k * s + 28).fill('#4a2f1b')
      g.rect(-half, -half, k * s, k * s).fill(light)
      for (let r = 0; r < k; r++) for (let c = 0; c < k; c++) if ((r + c) % 2 === 1) g.rect(-half + c * s, -half + r * s, s, s).fill(v.color || '#769656')
      n.addChild(g)
      if (v.text === 'chess') {
        // Files and ranks along the edges.
        for (let i = 0; i < k; i++) {
          const f = label('abcdefghijklmnopqrst'[i], 10, 0xd8c8b0, false)
          f.position.set(-half + (i + 0.5) * s, half + 7)
          const r = label(String(k - i), 10, 0xd8c8b0, false)
          r.position.set(-half - 7, -half + (i + 0.5) * s)
          n.addChild(f, r)
        }
      }
    } else if (v.kind === 'piece') {
      const lightDisc = isLight(v.color)
      const r = v.size || 25
      n.addChild(new Graphics().circle(0, Math.max(1.5, r * 0.12), r).fill({ color: 0x000000, alpha: 0.3 }))
      n.addChild(new Graphics().circle(0, 0, r).fill(v.color || '#f2efe6').stroke({ width: Math.max(1, r / 12), color: lightDisc ? 0x777777 : 0x000000 }))
      if (r >= 12) n.addChild(new Graphics().circle(0, 0, r * 0.72).stroke({ width: Math.max(1, r / 12), color: lightDisc ? 0x000000 : 0xffffff, alpha: 0.18 }))
      if (v.text) {
        const t = new Text({ text: v.text, style: { fontFamily: 'serif', fontSize: Math.round(r * 1.36), fill: v.ink || (lightDisc ? 0x1a1a1a : 0xf5f5f5) } })
        t.anchor.set(0.5, 0.52)
        n.addChild(t)
      }
    } else if (v.kind === 'token') {
      n.addChild(new Graphics().circle(0, 0, 20).fill(v.color || '#e94560').stroke({ width: 2, color: 0x000000, alpha: 0.4 }))
      if (v.text) n.addChild(label(v.text, 12, 0xffffff))
    } else if (v.kind === 'counter') {
      n.addChild(new Graphics().roundRect(-42, -32, 84, 64, 12).fill('#263238').stroke({ width: 2, color: 0x90a4ae }))
      n.addChild(label(String(v.value || 0), 28, 0xffffff))
      if (v.text) {
        const t = label(v.text, 11, 0xb0bec5, false)
        t.position.set(0, 24)
        n.addChild(t)
      }
    } else if (v.kind === 'scores') {
      // Everyone seated (or with points), and their points.
      const rows = [...new Set([...seats.map((st) => st.member).filter(Boolean), ...Object.keys(v.scores || {}).map(Number)])]
      const h = 36 + Math.max(1, rows.length) * 24
      n.addChild(new Graphics().roundRect(-90, -h / 2, 180, h, 8).fill('#fffdf5').stroke({ width: 1, color: 0xb8a53a }))
      const t0 = label('Scores', 13, 0x333333)
      t0.position.set(0, -h / 2 + 15)
      n.addChild(t0)
      rows.forEach((id, i) => {
        const a = new Text({ text: name(id), style: { fontFamily: 'sans-serif', fontSize: 13, fill: 0x333333 } })
        a.position.set(-80, -h / 2 + 30 + i * 24)
        const b = new Text({ text: String((v.scores || {})[id] || 0), style: { fontFamily: 'sans-serif', fontSize: 13, fill: 0x111111, fontWeight: '700' } })
        b.anchor.set(1, 0)
        b.position.set(80, -h / 2 + 30 + i * 24)
        n.addChild(a, b)
      })
    } else if (v.kind === 'clock') {
      const k = v.clock?.left?.length || 2
      const w = k * 96
      n.addChild(new Graphics().roundRect(-w / 2 - 8, -34, w + 16, 68, 10).fill('#212121').stroke({ width: 2, color: 0x616161 }))
      n.clockTexts = []
      for (let i = 0; i < k; i++) {
        const c = seats[i]?.color || '#9e9e9e'
        n.addChild(new Graphics().roundRect(-w / 2 + i * 96 + 4, -28, 88, 56, 8).fill({ color: c, alpha: v.clock?.running === i ? 0.55 : 0.15 }))
        const t = label('', 20, 0xffffff)
        t.position.set(-w / 2 + i * 96 + 48, 0)
        n.addChild(t)
        n.clockTexts.push(t)
      }
      tickClock(n, v)
    } else if (v.kind === 'note') {
      n.addChild(new Graphics().rect(-80, -50, 160, 100).fill('#f7e98e').stroke({ width: 1, color: 0xb8a53a }))
      n.addChild(label(v.text || '(empty note)', 14, 0x333333, false))
    }
    if (v.locked) {
      const l = label('🔒', 14)
      l.position.set(n.width / 2 - 10, -n.height / 2 + 10)
      n.addChild(l)
    }
    n.position.set(v.x, v.y)
    n.angle = v.r || 0
    n.zIndex = v.z
    mark()
  }

  // A board from the server's description (server/boards.go): cells, lines,
  // holes and pits, labels. Pits that count (Mancala) show how many pieces
  // lie in them (recount).
  function drawSpec(n, b) {
    const g = new Graphics()
    g.roundRect(-b.w / 2, -b.h / 2, b.w, b.h, 10).fill(b.fill || '#c8a06a')
    if (b.frame) g.stroke({ width: 4, color: b.frame })
    if (b.img) {
      // A game pack's board picture, under its lines and spots.
      Assets.load({ src: pictureUrl(b.img), loadParser: 'loadTextures', data: { crossOrigin: 'anonymous' } }).then((texture) => {
        if (n.destroyed) return
        const sp = new Sprite(texture)
        sp.anchor.set(0.5)
        sp.width = b.w
        sp.height = b.h
        n.addChildAt(sp, 1)
      }).catch(() => {})
    }
    for (const c of b.cells || []) {
      if (c.s === 'up') g.poly([c.x, c.y + c.h, c.x + c.w, c.y + c.h, c.x + c.w / 2, c.y]).fill(c.c)
      else if (c.s === 'down') g.poly([c.x, c.y, c.x + c.w, c.y, c.x + c.w / 2, c.y + c.h]).fill(c.c)
      else if (c.s === 'round') g.roundRect(c.x, c.y, c.w, c.h, Math.min(c.w, c.h) / 2).fill(c.c)
      else g.rect(c.x, c.y, c.w, c.h).fill(c.c)
    }
    for (const l of b.lines || []) g.moveTo(l.x1, l.y1).lineTo(l.x2, l.y2).stroke({ width: l.w || 1, color: l.c, cap: 'round' })
    for (const sp of b.spots || []) {
      g.circle(sp.x, sp.y, sp.r).fill(sp.c)
      if (sp.ring) g.circle(sp.x, sp.y, sp.r).stroke({ width: 3, color: sp.ring })
    }
    n.addChild(g)
    for (const c of b.cells || []) {
      if (!c.t) continue
      const t = label(c.t, 12, 0xe8d3a8, false)
      t.position.set(c.x + c.w / 2, c.y + 14)
      n.addChild(t)
    }
    for (const l of b.labels || []) {
      const t = new Text({ text: l.t, style: { fontFamily: 'serif', fontSize: l.size || 12, fill: l.c || '#333' } })
      t.anchor.set(0.5)
      t.position.set(l.x, l.y)
      t.angle = l.r || 0
      n.addChild(t)
    }
    n.counts = []
    for (const sp of b.spots || []) {
      if (!sp.count) continue
      const t = label('', 14, 0xffffff)
      t.position.set(sp.x, sp.y + (sp.r > 5 ? sp.r + 12 : -110))
      n.addChild(t)
      n.counts.push({ sp, t })
    }
  }

  // How many pieces lie in each counting pit (Mancala's seeds).
  function recount() {
    for (const [id, n] of nodes) {
      if (!n.counts?.length) continue
      const b = objs.get(id)
      for (const { sp, t } of n.counts) {
        const r = sp.r > 5 ? sp.r : 60
        let k = 0
        for (const v of objs.values()) if (v.kind === 'piece' && !v.hand && Math.hypot(v.x - (b.x + sp.x), v.y - (b.y + sp.y)) <= r) k++
        t.text = String(k)
      }
    }
  }

  // A chess clock's times, counting down while one runs.
  function tickClock(n, v) {
    const c = v.clock
    if (!c || !n.clockTexts) return
    const now = Date.now()
    c.left.forEach((ms, i) => {
      const left = Math.max(0, i === c.running ? ms - (now - c.since) : ms)
      const sec = Math.ceil(left / 1000)
      n.clockTexts[i].text = `${Math.floor(sec / 60)}:${String(sec % 60).padStart(2, '0')}`
    })
  }

  // The selection's outlines.
  function mark() {
    marks.clear()
    for (const id of selected) {
      const n = nodes.get(id)
      if (!n) continue
      const b = n.getLocalBounds()
      marks.rect(n.x + b.x - 4, n.y + b.y - 4, b.width + 8, b.height + 8).stroke({ width: 3, color: 0x5b7fe0 })
    }
  }

  // A light colour (for what goes on it): by its brightness.
  function isLight(c) {
    const m = /^#?([0-9a-f]{6})$/i.exec(c || '#f2efe6')
    if (!m) return true
    const n = parseInt(m[1], 16)
    return ((n >> 16) & 255) * 0.299 + ((n >> 8) & 255) * 0.587 + (n & 255) * 0.114 > 140
  }

  function apply(v, rolled = false) {
    const was = objs.get(v.id)
    objs.set(v.id, v)
    if (dragging?.ids.includes(v.id)) return // ours: keep where the mouse is
    draw(v)
    if (v.kind === 'die' && was && (rolled || was.value !== v.value)) tumble(v.id)
  }

  // A rolled die hops up, tumbles over a few times (its faces flicking past
  // as it turns) and lands on its number.
  function tumble(id) {
    const n = nodes.get(id)
    const die = n?.die
    const v = objs.get(id)
    if (!die || !v) return
    const D = 900
    let t = 0
    let flick = 0
    const dir = Math.random() < 0.5 ? -1 : 1
    const tick = (tk) => {
      if (die.body.destroyed) return app?.ticker.remove(tick)
      t += tk.deltaMS
      const k = Math.min(1, t / D)
      const ease = 1 - Math.pow(1 - k, 3)
      const hop = Math.abs(Math.sin(k * Math.PI * 2.5)) * Math.pow(1 - k, 1.5) * 46 // bounces, each lower
      const turn = (1 - ease) * Math.PI * 5 // its faces turning towards us and away
      die.body.y = -hop
      die.body.scale.set(0.7 + 0.3 * Math.abs(Math.cos(turn)), 0.7 + 0.3 * Math.abs(Math.cos(turn * 0.8 + 0.6)))
      die.body.skew.set(Math.sin(turn) * 0.3 * (1 - k), Math.cos(turn * 0.7) * 0.2 * (1 - k))
      die.body.angle = dir * (1 - ease) * 540
      die.shadow.scale.set(1 - hop / 120)
      die.shadow.alpha = 1 - hop / 90
      if (k < 0.8 && t - flick > 70) {
        flick = t
        die.value.text = String(1 + Math.floor(Math.random() * (v.sides || 6)))
      }
      if (k >= 1) {
        app.ticker.remove(tick)
        die.body.y = 0
        die.body.scale.set(1)
        die.body.skew.set(0, 0)
        die.body.angle = 0
        die.shadow.scale.set(1)
        die.shadow.alpha = 1
        die.value.text = String(objs.get(id)?.value ?? v.value)
      }
    }
    app.ticker.add(tick)
  }

  function remove(id) {
    objs.delete(id)
    selected.delete(id)
    nodes.get(id)?.destroy({ children: true })
    nodes.delete(id)
    mark()
  }

  // --- Messages from the server ---

  function message(m) {
    if (m.room_id !== room.id || !world) return
    if (m.type === 'table') {
      for (const id of [...nodes.keys()]) remove(id)
      objs = new Map()
      for (const v of m.objs) apply(v)
      hands = m.hands || {}
      players = m.players || []
      seatState(m)
      if (!m.keep) fit() // an undo keeps the view
      if (m.say) say(m.say)
    } else if (m.type === 'table-update') {
      for (const id of m.removed || []) remove(id)
      for (const v of m.objs || []) apply(v, m.op === 'roll')
      hands = m.hands || {}
      seatState(m)
      if (m.say) say(m.say)
    } else if (m.type === 'table-pack') savePack(m.pack)
    else if (m.type === 'table-peek') {
      peeked.set(m.id, m.face)
      if (objs.get(m.id)) apply(objs.get(m.id))
      setTimeout(() => {
        peeked.delete(m.id)
        if (objs.get(m.id)) apply(objs.get(m.id))
        version++
      }, 4000)
    }
    if (m.type === 'table' || m.type === 'table-update') {
      moderator = m.moderator || 0
      modHands = m.mod_hands || null
      recount()
    }
    else if (m.type === 'table-players') players = m.players || []
    else if (m.type === 'table-nudge') {
      play('nudge')
      say(`${name(m.by)} nudged you: it's your turn`)
    }
    else if (m.type === 'table-pointer') pointerAt(m.member, m.x, m.y)
    version++
  }
  let toastT = 0
  function say(text) {
    toast = text
    clearTimeout(toastT)
    toastT = setTimeout(() => (toast = ''), 4000)
  }

  // --- Game packs: a file of things to set out (personal packs) ---

  let packInput = $state(null)
  let packAt = null
  function loadPack(at) {
    packAt = at || center()
    packInput.value = ''
    packInput.click()
  }
  async function packChosen() {
    const f = packInput.files?.[0]
    if (!f) return
    try {
      if (f.size > 16 * 1024 * 1024) throw new Error('a game pack is up to 16 MB')
      const pack = JSON.parse(await f.text())
      if (!Array.isArray(pack?.items)) throw new Error("it isn't an Eris game pack")
      pack.name ||= f.name.replace(/\.(eris-game\.)?json$/i, '')
      await setOutPack(pack, packAt)
    } catch (err) {
      say(`That game pack couldn't be loaded: ${err.message || err}`)
    }
  }

  // --- Game packs, version 2: the server's library and your own ---

  const api = (method, path, body) => platform.api({ method, url: httpBase(conn.entry) + path, token: conn.entry.token, body })
  let serverPacks = $state([])
  let mine = $state([])
  async function loadLibraries() {
    const r = await api('GET', '/api/packs')
    serverPacks = r.status === 200 ? r.json.packs : []
    mine = await myPacks()
  }
  $effect(() => {
    if (picker) loadLibraries()
  })
  // A pack from a file or your own library goes up with the request (it can
  // be bigger than the live connection takes); one from the library by its id.
  async function setOutPack(pack, at, id = 0) {
    const q = `?x=${Math.round(at?.x || 0)}&y=${Math.round(at?.y || 0)}${id ? `&id=${id}` : ''}`
    const r = await api('POST', `/api/rooms/${room.id}/table/pack${q}`, id ? {} : pack)
    if (r.status !== 200) say(`That game pack couldn't be set out: ${r.json?.error || r.status}`)
  }
  async function addToServer(pack) {
    const r = await api('POST', '/api/packs', pack)
    say(r.status === 200 ? `Added ${pack.name} to the server's games` : `Couldn't add it: ${r.json?.error || r.status}`)
    loadLibraries()
  }
  async function keepFromServer(p) {
    const r = await api('GET', `/api/packs/${p.id}`)
    if (r.status !== 200) return say("Couldn't get that game pack")
    await keepPack(await withPictures(r.json))
    say(`${p.info.name} is in your own games now`)
    loadLibraries()
  }
  async function removeFromServer(p) {
    if (!confirm(`Take ${p.info.name} out of the server's games?`)) return
    const r = await api('DELETE', `/api/packs/${p.id}`)
    if (r.status !== 200) say(`Couldn't remove it: ${r.json?.error || r.status}`)
    loadLibraries()
  }
  // withPictures puts a pack's pictures (on the server: "img:<hash>") into
  // the pack itself, so it works anywhere as a file.
  async function withPictures(pack) {
    const refs = new Set()
    const note = (v) => typeof v === 'string' && v.startsWith('img:') && refs.add(v)
    for (const it of pack.items || []) {
      note(it.face), note(it.back), note(it.text), note(it.board?.img)
      for (const c of it.cards || []) note(c.face), note(c.back)
    }
    const pictures = {}
    const names = {}
    for (const ref of refs) {
      try {
        const blob = await (await fetch(pictureUrl(ref))).blob()
        const data = await new Promise((res) => {
          const fr = new FileReader()
          fr.onload = () => res(fr.result)
          fr.readAsDataURL(blob)
        })
        const nm = ref.slice(4, 16)
        pictures[nm] = data
        names[ref] = 'pic:' + nm
      } catch {}
    }
    const fix = (v) => names[v] || v
    const items = (pack.items || []).map((it) => ({ ...it, face: fix(it.face), back: fix(it.back), text: fix(it.text), board: it.board ? { ...it.board, img: fix(it.board.img) } : undefined, cards: it.cards?.map((c) => ({ ...c, face: fix(c.face), back: fix(c.back) })) }))
    return { ...pack, pictures, items }
  }

  // Saving the table as a game pack: its details first, then a file, your
  // own games, or the server's.
  let packForm = $state(null) // {name, author, licence, players, description, rules}
  let exported = $state(null) // the pack, once the server has sent it
  function exportPack() {
    packForm = { name: room.name, author: conn.you?.name || '', licence: '', players: '', description: '', rules: '' }
  }
  function packDetailsDone() {
    if (!packForm.name.trim()) return
    op({ op: 'export', text: packForm.name.trim() })
  }
  async function savePack(pack) {
    exported = await withPictures({ ...pack, ...(packForm || {}), name: (packForm?.name || pack.name || 'game').trim() })
    packForm = null
  }
  function packToFile(pack) {
    const file = (pack.name || 'game').replace(/[\\/:*?"<>|]+/g, ' ').trim() + '.eris-game.json'
    const url = URL.createObjectURL(new Blob([JSON.stringify({ eris: 'game-pack', version: 2, ...pack }, null, 1)], { type: 'application/json' }))
    const a = document.createElement('a')
    a.href = url
    a.download = file
    a.click()
    setTimeout(() => URL.revokeObjectURL(url), 10000)
    say(`Saved ${file}`)
  }
  // A game pack attached in a chat message (Chat.svelte asks us to).
  async function packFromChat(e) {
    if (e.detail?.room !== room.id) return
    try {
      const pack = await (await fetch(e.detail.url)).json()
      if (e.detail.keep) {
        await keepPack(pack)
        say(`${pack.name || 'That game'} is in your own games now`)
      } else await setOutPack(pack, center())
    } catch (err) {
      say(`That game pack couldn't be read: ${err.message || err}`)
    }
  }

  function pointerAt(member, x, y) {
    let p = pointers.get(member)
    if (!p) {
      const node = new Container()
      const color = `hsl(${hue(member)} 80% 60%)`
      node.addChild(new Graphics().poly([0, 0, 0, 18, 5, 13, 13, 13]).fill(color).stroke({ width: 1, color: 0x000000 }))
      const t = new Text({ text: name(member), style: { fontFamily: 'sans-serif', fontSize: 12, fill: color, fontWeight: '700' } })
      t.position.set(12, 14)
      node.addChild(t)
      pointerLayer.addChild(node)
      p = { node, at: 0 }
      pointers.set(member, p)
    }
    p.node.position.set(x, y)
    p.node.alpha = 1
    p.at = performance.now()
  }

  // --- Mouse ---

  let dragging = null // {ids, from: {x,y}, orig: Map, moved, sent}
  let panning = null
  let lastClick = { id: 0, at: 0 }
  let lastSend = 0

  function worldAt(e) {
    return world.toLocal(e.global)
  }

  function down(e, id) {
    if (e.button === 2) return
    if (objs.get(id)?.kind === 'board' && objs.get(id).locked && !e.shiftKey && !e.ctrlKey) return downOnTable(e) // a board in place: the table under it
    if (objs.get(id)?.kind === 'bag' && objs.get(id).locked && !e.shiftKey && !e.ctrlKey && e.button === 0) return pullFrom(e, id)
    e.stopPropagation()
    host?.focus()
    const now = performance.now()
    if (lastClick.id === id && now - lastClick.at < 320) {
      lastClick = { id: 0, at: 0 }
      return activate(id)
    }
    lastClick = { id, at: now }
    if (e.shiftKey || e.ctrlKey) selected.has(id) ? selected.delete(id) : selected.add(id)
    else if (!selected.has(id)) selected = new Set([id])
    mark()
    const ids = [...selected].filter((i) => objs.get(i) && !objs.get(i).locked && nodes.get(i))
    if (!ids.length) return
    const p = worldAt(e)
    dragging = { ids, from: { x: p.x, y: p.y }, orig: new Map(ids.map((i) => [i, { x: nodes.get(i).x, y: nodes.get(i).y }])), moved: false, sent: false }
    for (const i of ids) nodes.get(i).zIndex = 1e9 // on top while carried
  }

  // Your wallet (server-wide chips): reset or ask for a refill, as the server allows.
  function walletMenu(e) {
    conn.send({ type: 'wallet-get' })
    const r = conn.wallet?.rules || {}
    menu.open(e, [
      r.self_reset ? { label: `Reset my wallet to ${r.start}`, onclick: () => op({ op: 'rebuy' }) } : null,
      r.ask_admin ? { label: 'Ask an admin for a refill', onclick: () => (conn.send({ type: 'wallet-ask' }), say('Asked the admins for a refill')) } : null,
      { label: 'More in Settings, Chips', onclick: () => {} },
    ])
  }

  // Chips at this table: its own (a starting stack), everyone's wallets, or none.
  async function chipsSetup() {
    const t = await ask("Chips at this table: a starting stack for the table's own chips (gone with the table), or type wallet to play with everyone's server-wide wallet, or none to put them away.", chips?.mode === 'wallet' ? 'wallet' : String(chips?.start || 1000))
    if (t == null) return
    const v = t.trim().toLowerCase()
    if (v === 'wallet') return op({ op: 'chips', text: 'wallet' })
    if (v === 'none' || v === 'off') return op({ op: 'chips', text: 'off' })
    const n = Number(v)
    if (!(n > 0)) return say('A starting stack is a number of chips (or wallet, or none).')
    op({ op: 'chips', text: 'table', n, on: confirm('Let players go back to the starting stack when they run low?') })
  }

  // Pulling a piece out of a bag: a piece follows the pointer, and lands where
  // it's let go (on a board's spot, if near one); let go on the bag, nothing.
  let pulling = null // {bag, ghost}
  function pullFrom(e, id) {
    e.stopPropagation()
    const h = objs.get(id).holds || {}
    const ghost = new Graphics().circle(0, 0, h.size || 22).fill({ color: h.color || '#888', alpha: 0.75 })
    ghost.zIndex = 2e9
    const p = worldAt(e)
    ghost.position.set(p.x, p.y)
    world.addChild(ghost)
    pulling = { bag: id, ghost }
  }
  function pullEnd() {
    const { bag, ghost } = pulling
    pulling = null
    const p = { x: ghost.x, y: ghost.y }
    ghost.destroy()
    const b = objs.get(bag)
    if (b && Math.hypot(p.x - b.x, p.y - b.y) < 45) return // let go on the bag
    const on = boardUnder(p)
    const at = on?.board ? snapSpot(on, p.x, p.y) : null
    op({ op: 'take', id: bag, x: Math.round(at ? at[0] : p.x), y: Math.round(at ? at[1] : p.y) })
  }

  function activate(id) {
    const v = objs.get(id)
    if (!v) return
    if (v.kind === 'card' || (v.kind === 'piece' && v.alt)) op({ op: 'flip', ids: [id] })
    else if (v.kind === 'bag') op({ op: 'take', id, x: Math.round(v.x + 70), y: Math.round(v.y) })
    else if (v.kind === 'counter') op({ op: 'count', id, n: 1 })
    else if (v.kind === 'clock') op({ op: 'clock', id, n: v.clock?.running >= 0 ? (v.clock.running + 1) % (v.clock.left.length || 2) : 0 }) // tap: the next player's time
    else if (v.kind === 'deck') op({ op: 'draw', id, n: 1 })
    else if (v.kind === 'die') op({ op: 'roll', ids: [id] })
  }

  function move(e) {
    const p = worldAt(e)
    const now = performance.now()
    if (now - lastPointer > 100) {
      lastPointer = now
      conn.tablePointer(room.id, Math.round(p.x), Math.round(p.y))
    }
    if (panning) {
      world.position.set(panning.wx + e.global.x - panning.x, panning.wy + e.global.y - panning.y)
      return
    }
    if (pulling) return pulling.ghost.position.set(p.x, p.y)
    if (!dragging) return
    const dx = p.x - dragging.from.x
    const dy = p.y - dragging.from.y
    if (Math.abs(dx) + Math.abs(dy) > 2) dragging.moved = true
    for (const id of dragging.ids) {
      const o = dragging.orig.get(id)
      nodes.get(id)?.position.set(o.x + dx, o.y + dy)
    }
    mark()
    if (dragging.moved && now - lastSend > 60) {
      lastSend = now
      sendMove(!dragging.sent)
      dragging.sent = true
    }
  }
  let lastPointer = 0

  // The board a thing is on.
  function boardUnder(p) {
    for (const b of objs.values()) {
      if (b.kind !== 'board' || b.hand) continue
      const [hw, hh] = b.board ? [b.board.w / 2, b.board.h / 2] : [((b.sides || 8) * (b.size || 64)) / 2, ((b.sides || 8) * (b.size || 64)) / 2]
      if (Math.abs(p.x - b.x) < hw && Math.abs(p.y - b.y) < hh) return b
    }
    return null
  }

  // The nearest spot a piece can sit on, on a described board (null: none near).
  function snapSpot(b, x, y) {
    let best = null
    let d = b.board.reach || 30
    for (const [sx, sy] of b.board.snaps || []) {
      const e = Math.hypot(x - (b.x + sx), y - (b.y + sy))
      if (e < d) (d = e), (best = [b.x + sx, b.y + sy])
    }
    return best
  }

  // Pieces dropped on a board go to the middle of the square or the point they're over.
  function snap(ids) {
    const boards = [...objs.values()].filter((v) => v.kind === 'board' && !v.hand)
    for (const id of ids) {
      const n = nodes.get(id)
      if (objs.get(id)?.kind !== 'piece' || !n) continue
      for (const b of boards) {
        if (b.board) {
          const at = snapSpot(b, n.x, n.y)
          if (at) {
            n.position.set(at[0], at[1])
            break
          }
          continue
        }
        const s = b.size || 64
        const half = ((b.sides || 8) * s) / 2
        const c = Math.floor((n.x - (b.x - half)) / s)
        const r = Math.floor((n.y - (b.y - half)) / s)
        if (c >= 0 && r >= 0 && c < (b.sides || 8) && r < (b.sides || 8)) {
          n.position.set(b.x - half + (c + 0.5) * s, b.y - half + (r + 0.5) * s)
          break
        }
      }
    }
  }

  function sendMove(raise) {
    const pos = dragging.ids.flatMap((id) => [Math.round(nodes.get(id).x), Math.round(nodes.get(id).y)])
    op({ op: 'move', ids: dragging.ids, pos, on: raise })
  }

  function up(e) {
    panning = null
    if (pulling) return pullEnd()
    if (!dragging) return
    const d = dragging
    if (d.moved) {
      // Pieces dropped on a bag go back into it.
      const pieces = d.ids.filter((id) => objs.get(id)?.kind === 'piece')
      const into = pieces.length && [...objs.values()].find((v) => v.kind === 'bag' && Math.hypot(nodes.get(pieces[0]).x - v.x, nodes.get(pieces[0]).y - v.y) < 45)
      if (into) {
        dragging = null
        return op({ op: 'tobag', ids: pieces, to: into.id })
      }
      snap(d.ids)
      sendMove(!d.sent)
      const r = handEl?.getBoundingClientRect()
      const cards = d.ids.filter((id) => objs.get(id)?.kind === 'card')
      if (r && e.client && e.client.y >= r.top && cards.length) op({ op: 'hand', ids: cards })
      else if (d.ids.length === 1 && cards.length === 1) {
        // Dropped on a deck: onto it.
        const c = nodes.get(cards[0])
        for (const [id, v] of objs) {
          if (v.kind !== 'deck' || v.hand) continue
          const n = nodes.get(id)
          if (n && Math.abs(n.x - c.x) < CW * 0.4 && Math.abs(n.y - c.y) < CH * 0.4) {
            op({ op: 'todeck', ids: cards, to: id })
            break
          }
        }
      }
    }
    dragging = null
    for (const id of d.ids) {
      const v = objs.get(id)
      if (v) draw(v)
    }
  }

  function downOnTable(e) {
    if (e.button === 2) return
    host?.focus()
    selected = new Set()
    mark()
    panning = { x: e.global.x, y: e.global.y, wx: world.x, wy: world.y }
  }

  function wheel(e) {
    e.preventDefault()
    const r = host.getBoundingClientRect()
    zoomAt(e.clientX - r.left, e.clientY - r.top, e.deltaY < 0 ? 1.1 : 1 / 1.1)
  }

  function zoomAt(sx, sy, f) {
    const before = world.toLocal({ x: sx, y: sy })
    const s = Math.min(3, Math.max(0.25, world.scale.x * f))
    world.scale.set(s)
    const after = world.toGlobal(before)
    world.position.set(world.x + sx - after.x, world.y + sy - after.y)
  }

  // What's under a point on the screen (the top one).
  function under(sx, sy) {
    const p = world.toLocal({ x: sx, y: sy })
    let best = null
    for (const [id, n] of nodes) {
      const b = n.getLocalBounds()
      if (p.x >= n.x + b.x && p.x <= n.x + b.x + b.width && p.y >= n.y + b.y && p.y <= n.y + b.y + b.height && (!best || n.zIndex > best.z)) best = { id, z: n.zIndex }
    }
    return best?.id || 0
  }

  // --- Menus and keys ---

  const center = () => world.toLocal({ x: app.screen.width / 2, y: app.screen.height / 2 })

  // fit shows everything on the table (Centre, C, and when the table opens).
  function fit() {
    if (!world) return
    const all = [...nodes.values()]
    const W = app.screen.width
    const H = app.screen.height
    if (!all.length) {
      world.scale.set(1)
      world.position.set(W / 2, H / 2)
      return
    }
    let x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity
    for (const n of all) {
      const b = n.getLocalBounds()
      x0 = Math.min(x0, n.x + b.x)
      y0 = Math.min(y0, n.y + b.y)
      x1 = Math.max(x1, n.x + b.x + b.width)
      y1 = Math.max(y1, n.y + b.y + b.height)
    }
    const turned = Math.abs(Math.sin(world.rotation)) > 0.5 // a seat at the side: width and height swap
    const [w, h] = turned ? [y1 - y0, x1 - x0] : [x1 - x0, y1 - y0]
    // Below the bar at the top (seats and buttons), not behind it.
    const bar = Math.min(H * 0.4, (topEl?.offsetHeight || 0) + 12)
    const s = Math.min(1.5, Math.max(0.25, Math.min(W / (w + 80), (H - bar) / (h + 60))))
    world.scale.set(s)
    // The middle of everything to the middle of the space (the table may be turned).
    world.position.set(W / 2, H / 2)
    const g = world.toGlobal({ x: (x0 + x1) / 2, y: (y0 + y1) / 2 })
    world.position.set(world.x + W / 2 - g.x, world.y + bar + (H - bar) / 2 - g.y)
  }

  function tableMenu(e, at) {
    menu.open(e, tableItems(at || center()))
  }

  function tableItems(c) {
    return [
      { label: 'Set out a deck of cards', onclick: () => op({ op: 'setup', pack: 'cards', x: c.x, y: c.y }) },
      { label: 'Set out a deck of cards with jokers', onclick: () => op({ op: 'setup', pack: 'cards-jokers', x: c.x, y: c.y }) },
      { label: 'Set out dice and tokens', onclick: () => op({ op: 'setup', pack: 'dice', x: c.x, y: c.y }) },
      { label: 'Set out a game...', onclick: () => (picker = c) },
      { label: chips ? 'Chips: change...' : 'Chips (play money)...', onclick: chipsSetup },
      { label: 'Load a game pack...', onclick: () => loadPack(c) },
      canReset ? { label: 'Save the table as a game pack...', onclick: exportPack } : null,
      'sep',
      moderator === conn.you?.id
        ? { label: 'Stop being the moderator', onclick: () => op({ op: 'moderator', on: false }) }
        : !moderator
          ? { label: "Be the moderator (see every card and hand; you don't play)", onclick: () => op({ op: 'moderator', on: true }) }
          : canReset ? { label: `Stop ${name(moderator)} moderating`, onclick: () => op({ op: 'moderator', on: false }) } : null,
      'sep',
      { label: 'Undo the last move (Ctrl+Z)', onclick: () => op({ op: 'undo' }) },
      { label: 'Redo (Ctrl+Y)', onclick: () => op({ op: 'redo' }) },
      'sep',
      ...[6, 20, 4, 8, 10, 12].map((s) => ({ label: `Add a d${s}`, onclick: () => op({ op: 'add', kind: 'die', sides: s, x: c.x, y: c.y, color: '#f5f5f5' }) })),
      { label: 'Add a token', onclick: () => op({ op: 'add', kind: 'token', x: c.x, y: c.y, color: `hsl(${Math.floor(Math.random() * 360)} 70% 50%)` }) },
      { label: 'Add a note...', onclick: async () => { const t = await ask('The note says:'); if (t) op({ op: 'add', kind: 'note', text: t, x: c.x, y: c.y }) } },
      { label: 'Add a counter...', onclick: async () => { const t = await ask('What it counts (or leave it empty):', ''); if (t != null) op({ op: 'add', kind: 'counter', text: t, x: c.x, y: c.y }) } },
      { label: 'Add a score sheet', onclick: () => op({ op: 'add', kind: 'scores', x: c.x, y: c.y }) },
      { label: 'Add a chess clock...', onclick: async () => { const n = Number(await ask('Minutes for each player:', '10')); if (n > 0) op({ op: 'add', kind: 'clock', n, x: c.x, y: c.y }) } },
      canReset ? 'sep' : null,
      canReset ? { label: 'Reset the table...', danger: true, onclick: () => confirm('Reset the table for everyone? Everything on it goes, cards in hands too.') && op({ op: 'clear' }) } : null,
      canReset && conn.permList.length ? { label: 'Remove the table from this room...', danger: true, onclick: () => confirm('Take the table out of this room? Everything on it goes; adding a table again gives a fresh one.') && conn.send({ type: 'table-remove', room_id: room.id }) } : null,
    ]
  }

  function objMenu(e, id, at) {
    const v = objs.get(id)
    if (!v) return
    if (!selected.has(id)) {
      selected = new Set([id])
      mark()
    }
    const ids = [...selected]
    const cards = ids.filter((i) => objs.get(i)?.kind === 'card')
    const items = []
    if (v.kind === 'card') {
      if (!v.up && !v.hand) items.push({ label: 'Look at it (only you; the others see that you looked)', onclick: () => op({ op: 'peek', id }) })
      items.push({ label: v.up ? 'Turn face down (F)' : 'Turn face up (F)', onclick: () => op({ op: 'flip', ids: cards }) })
      items.push({ label: 'Take into my hand', onclick: () => op({ op: 'hand', ids: cards }) })
      if (cards.length > 1) items.push({ label: `Stack ${cards.length} cards into a deck`, onclick: () => op({ op: 'stack', ids: cards }) })
    }
    if (v.kind === 'deck') {
      items.push({ label: 'Draw a card into my hand', onclick: () => op({ op: 'draw', id, n: 1 }) })
      items.push({ label: 'Draw a card onto the table', onclick: () => op({ op: 'draw', id, n: 1, on: true, x: v.x + CW + 20, y: v.y }) })
      items.push({ label: 'Deal to everyone at the table...', onclick: async () => { const n = Number(await ask('How many cards each?', '5')); if (n > 0) op({ op: 'deal', id, n }) } })
      items.push({ label: 'Shuffle', onclick: () => op({ op: 'shuffle', id }) })
      items.push({ label: 'Gather every card back in and shuffle', onclick: () => confirm('Bring every card (the table and everyone\'s hands) back into this deck and shuffle it?') && op({ op: 'gather', id }) })
      items.push({ label: 'Name it...', onclick: async () => { const t = await ask('Name this deck:', v.text || ''); if (t != null) op({ op: 'set', id, text: t }) } })
      for (const o of [...objs.values()].filter((o) => o.kind === 'deck' && o.id !== id && !o.hand).slice(0, 6)) {
        items.push({ label: `Put ${o.text || 'the other deck'} into this one`, onclick: () => op({ op: 'merge', ids: [o.id], to: id }) })
      }
      items.push({ label: 'Sort the cards out by their backs', onclick: () => op({ op: 'split', id }) })
      items.push({ label: 'Card game rules at pagat.com', onclick: () => window.open(PAGAT, '_blank') })
    }
    if (v.kind === 'die') {
      items.push({ label: 'Roll (R)', onclick: () => op({ op: 'roll', ids: ids.filter((i) => objs.get(i)?.kind === 'die') }) })
      items.push({ label: 'Set it to...', onclick: async () => { const n = Number(await ask(`A number from 1 to ${v.sides}:`, String(v.value))); if (n) op({ op: 'set', id, n }) } })
    }
    if (v.kind === 'piece') {
      if (!v.text) items.push({ label: 'Crown it (a king)', onclick: () => op({ op: 'set', id, text: '♛' }) })
      else if (v.text === '♛' && boardUnder(v)?.text !== 'chess') items.push({ label: 'Take the crown off', onclick: () => op({ op: 'set', id, text: '' }) })
      items.push({ label: 'Mark it...', onclick: async () => { const t = await ask('What goes on it (a letter, a symbol, or nothing):', v.text || ''); if (t != null) op({ op: 'set', id, text: t }) } })
    }
    if (v.kind === 'counter') {
      for (const d of [1, -1, 5, -5]) items.push({ label: `${d > 0 ? '+' : ''}${d}`, onclick: () => op({ op: 'count', id, n: d }) })
      items.push({ label: 'Set it to...', onclick: async () => { const n = Number(await ask('Set it to:', String(v.value || 0))); if (!Number.isNaN(n)) op({ op: 'count', id, n: n - (v.value || 0) }) } })
      items.push({ label: 'Name it...', onclick: async () => { const t = await ask('What it counts:', v.text || ''); if (t != null) op({ op: 'set', id, text: t }) } })
    }
    if (v.kind === 'scores') {
      for (const st of seats.filter((st) => st.member)) {
        items.push({ label: `Points for ${name(st.member)}...`, onclick: async () => { const n = Number(await ask(`Points to add for ${name(st.member)} (negative takes away):`, '1')); if (n) op({ op: 'score', id, to: st.member, n }) } })
      }
      if (!seats.some((st) => st.member)) items.push({ label: 'Points go to the people sitting at the table: sit down first', onclick: () => {} })
    }
    if (v.kind === 'clock') {
      const k = v.clock?.left?.length || 2
      for (let i = 0; i < k; i++) items.push({ label: `Start ${seats[i]?.member ? name(seats[i].member) + "'s" : `seat ${i + 1}'s`} time`, onclick: () => op({ op: 'clock', id, n: i }) })
      items.push({ label: 'Pause', onclick: () => op({ op: 'clock', id, n: -1 }) })
      items.push({ label: 'Reset to...', onclick: async () => { const n = Number(await ask('Minutes for each player:', '10')); if (n > 0) op({ op: 'clock', id, n, on: true }) } })
    }
    if (v.kind === 'note' || v.kind === 'token') items.push({ label: v.kind === 'note' ? 'Edit...' : 'Label...', onclick: async () => { const t = await ask(v.kind === 'note' ? 'The note says:' : 'Label:', v.text || ''); if (t != null) op({ op: 'set', id, text: t }) } })
    if (ids.length === 2 && ids.every((i) => objs.get(i) && !objs.get(i).hand && !objs.get(i).locked)) items.push({ label: 'Swap these two (face-down cards stay face down)', onclick: () => op({ op: 'swap', ids }) })
    items.push('sep')
    items.push({ label: `Turn left ${step}° (Q)`, onclick: () => op({ op: 'rotate', ids, by: -step }) })
    items.push({ label: `Turn right ${step}° (E)`, onclick: () => op({ op: 'rotate', ids, by: step }) })
    items.push({ label: v.locked ? 'Unlock' : 'Lock in place', onclick: () => op({ op: 'lock', ids, on: !v.locked }) })
    items.push({ label: 'Delete', danger: true, onclick: () => op({ op: 'delete', ids }) })
    // A board fills the table: the table's own menu comes after its own.
    if (v.kind === 'board' && at) items.push('sep', ...tableItems(at))
    menu.open(e, items)
  }

  function contextmenu(e) {
    const r = host.getBoundingClientRect()
    const sx = e.clientX - r.left
    const sy = e.clientY - r.top
    const id = under(sx, sy)
    const at = world.toLocal({ x: sx, y: sy })
    if (id) objMenu(e, id, at)
    else tableMenu(e, at)
  }

  function key(e) {
    if (e.target.closest?.('input, textarea')) return
    const ids = [...selected].filter((i) => objs.has(i))
    const k = e.key.toLowerCase()
    if ((e.ctrlKey || e.metaKey) && (k === 'y' || (k === 'z' && e.shiftKey))) {
      e.preventDefault()
      return op({ op: 'redo' })
    }
    if ((e.ctrlKey || e.metaKey) && k === 'z') {
      e.preventDefault()
      return op({ op: 'undo' })
    }
    const pan = { w: [0, 40], s: [0, -40], a: [40, 0], d: [-40, 0] }[k]
    if (pan) world.position.set(world.x + pan[0], world.y + pan[1])
    else if (k === 'c' || e.key === 'Home') fit()
    else if (k === '+' || k === '=') zoomAt(app.screen.width / 2, app.screen.height / 2, 1.15)
    else if (k === '-') zoomAt(app.screen.width / 2, app.screen.height / 2, 1 / 1.15)
    else if (!ids.length) return
    else if (k === 'f') op({ op: 'flip', ids: ids.filter((i) => objs.get(i).kind === 'card' || (objs.get(i).kind === 'piece' && objs.get(i).alt)) })
    else if (k === 'r') op({ op: 'roll', ids: ids.filter((i) => objs.get(i).kind === 'die') })
    else if (k === 'q') op({ op: 'rotate', ids, by: -step })
    else if (k === 'e') op({ op: 'rotate', ids, by: step })
    else if (e.key === 'Delete') op({ op: 'delete', ids })
    else return
    e.preventDefault()
  }

  // --- Your hand (plain HTML) ---

  let carrying = $state(null) // {id, x, y}: a card from the hand, following the mouse

  function handDown(e, v) {
    if (e.button !== 0) return
    e.preventDefault()
    carrying = { id: v.id, x: e.clientX, y: e.clientY, img: cardImage(v.face || v.back) }
    const mv = (ev) => (carrying = { ...carrying, x: ev.clientX, y: ev.clientY })
    const end = (ev) => {
      window.removeEventListener('pointermove', mv)
      window.removeEventListener('pointerup', end)
      const r = host.getBoundingClientRect()
      const hr = handEl.getBoundingClientRect()
      if (ev.clientY < hr.top && ev.clientX >= r.left && ev.clientX <= r.right && ev.clientY >= r.top) {
        const p = world.toLocal({ x: ev.clientX - r.left, y: ev.clientY - r.top })
        op({ op: 'play', id: v.id, x: Math.round(p.x), y: Math.round(p.y), on: !ev.shiftKey }) // Shift: face down
      }
      carrying = null
    }
    window.addEventListener('pointermove', mv)
    window.addEventListener('pointerup', end)
  }

  function handMenu(e, v) {
    const c = center()
    menu.open(e, [
      { label: 'Play face up', onclick: () => op({ op: 'play', id: v.id, x: c.x, y: c.y, on: true }) },
      { label: 'Play face down', onclick: () => op({ op: 'play', id: v.id, x: c.x, y: c.y, on: false }) },
    ])
  }

  // --- Start and stop ---

  onMount(() => {
    let gone = false
    const off = conn.on('table', message)
    setPictureBase(httpBase(conn.entry) + '/api/packpics/')
    const offPic = onPictureLoaded((key) => {
      tex.get(key)?.source?.update()
      version++
    })
    window.addEventListener('eris-table-pack', packFromChat)
    // The table follows its own panel's size, not just the window's: videos
    // opening beside the chat, or zoom, left the picture cut off (Dev Notes #100).
    const ro = new ResizeObserver(() => app?.resize())
    ro.observe(host)
    const a = new Application()
    a.init({ resizeTo: host, background: '#1e5a3c', antialias: true, resolution: window.devicePixelRatio || 1, autoDensity: true })
      .then(() => {
        if (gone) return a.destroy(true)
        app = a
        host.appendChild(app.canvas)
        world = new Container()
        world.sortableChildren = true
        marks = new Graphics()
        marks.zIndex = 2e9
        pointerLayer = new Container()
        pointerLayer.zIndex = 3e9
        world.addChild(marks, pointerLayer)
        app.stage.addChild(world)
        world.position.set(app.screen.width / 2, app.screen.height / 2)
        // The window or panel changing size keeps the middle where it was.
        let size = { w: app.screen.width, h: app.screen.height }
        app.renderer.on('resize', (w, h) => {
          world.position.set(world.x + (w - size.w) / 2, world.y + (h - size.h) / 2)
          size = { w, h }
        })
        app.stage.eventMode = 'static'
        app.stage.hitArea = app.screen
        app.stage.on('pointerdown', downOnTable)
        app.stage.on('globalpointermove', move)
        app.stage.on('pointerup', up)
        app.stage.on('pointerupoutside', up)
        let clockAt = 0
        app.ticker.add(() => {
          const now = performance.now()
          if (now - clockAt > 250) {
            clockAt = now
            for (const [id, nd] of nodes) if (nd.clockTexts) tickClock(nd, objs.get(id))
          }
          for (const p of pointers.values()) if (now - p.at > 4000) p.node.alpha = Math.max(0, p.node.alpha - 0.05)
        })
        conn.openTable(room.id)
      })
      .catch((err) => {
        failed = `The table couldn't start: ${err.message || err}`
        console.error(failed)
      })
    return () => {
      gone = true
      ro.disconnect()
      off()
      offPic()
      window.removeEventListener('eris-table-pack', packFromChat)
      conn.closeTable(room.id)
      if (app) app.destroy(true, { children: true })
      app = null
      world = null
    }
  })
</script>

<div class="table">
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div class="pixi" bind:this={host} tabindex="0" role="application" aria-label="The table" onwheel={wheel} oncontextmenu={(e) => (e.preventDefault(), contextmenu(e))} onkeydown={key}></div>
  <div class="top" bind:this={topEl}>
    <span class="who">
      {#if seats.length}
        {#each seats as st, i (i)}
          <span class="seat" class:now={i === turn} style:--c={st.color} title={i === turn ? 'Their turn' : ''}>
            <span class="sdot"></span>{#if st.member}<b>{name(st.member)}</b>{#if hands[st.member]} <span class="muted">({hands[st.member]})</span>{/if}{:else}<button class="link" onclick={() => op({ op: 'sit', n: i })}>Sit here</button>{/if}
            {#if canReset}<button class="seatx" title={st.member ? `Take away ${name(st.member)}'s seat (they stand up)` : 'Take this seat away'} onclick={() => (!st.member || confirm(`Take away ${name(st.member)}'s seat?`)) && op({ op: 'seat-remove', n: i })}>×</button>{/if}
          </span>
        {/each}
        <button class="link" title="Add a seat" onclick={() => op({ op: 'seats', n: seats.length + 1 })}>+</button>
        {#if players.some((p) => !seats.some((st) => st.member === p))}<span class="muted"> · watching: {players.filter((p) => !seats.some((st) => st.member === p)).map(name).join(', ')}</span>{/if}
      {:else}
        At the table: {#each players as p, i (p)}{i ? ', ' : ''}<b>{name(p)}</b>{#if hands[p]} <span class="muted">({hands[p]} in hand)</span>{/if}{/each}
        · <button class="link" title="Seats and turns: sit at the table to take turns" onclick={() => op({ op: 'sit', n: -1 })}>Sit down</button>
      {/if}
    </span>
    {#if seats.length}
      {#if myTurn}<button class="endturn" class:glow={moved} title="Pass the turn to the next player" onclick={() => op({ op: 'turn-end' })}>End my turn</button>
      {:else if turnOf}<button title={`Remind ${name(turnOf)} it's their turn`} onclick={() => op({ op: 'nudge' })}>Nudge</button>{/if}
      <button class:on={strict} title={strict ? 'Turns are strict: only the player whose turn it is moves things. Click for free turns.' : 'Turns are free: anyone moves things. Click for strict turns.'} onclick={() => op({ op: 'turns-lock', on: !strict })}>{strict ? 'Turns: strict' : 'Turns: free'}</button>
      {#if mySeat >= 0}<button title="Leave your seat" onclick={() => op({ op: 'stand' })}>Stand up</button>{:else}<button onclick={() => op({ op: 'sit', n: -1 })}>Sit down</button>{/if}
    {/if}
    <button onclick={(e) => tableMenu(e)} title="Set out cards or dice, add pieces (or right-click the table)">+ Add</button>
    <button onclick={fit} title="Show everything on the table (C)">Centre</button>
    <button onclick={() => showRules()} title="The rules of the games on the table">📖 Rules</button>
    <button onclick={() => op({ op: 'undo' })} title="Undo the last move, whoever made it (Ctrl+Z)">Undo</button>
    <button onclick={() => op({ op: 'redo' })} title="Make an undone move again (Ctrl+Y)">Redo</button>
    <input type="file" accept=".json,application/json" bind:this={packInput} onchange={packChosen} hidden />
    <label class="step" title="How far Q and E (and the menu) turn things">Turn by
      <select bind:value={step}>{#each [90, 45, 30, 15, 5] as d (d)}<option value={d}>{d}°</option>{/each}</select></label>
    <span class="help muted" title="Drag things, and the table to look around. Wheel: zoom. Double-click: flip a card, draw from a deck, roll a die. Right-click: everything else. Keys: F flip, R roll, Q/E turn, Delete, WASD look around, + and - zoom, C centre. Drag a card onto a deck to put it on top, onto your hand to take it; drag from your hand to play it (hold Shift: face down). Pieces dropped on a board land on its squares; boards come locked in place (right-click to unlock and move one). Ctrl+Z: undo the last move. Game packs: + Add loads one from a file, and the room's owner can save the table as one.">?</span>
  </div>
  {#if toast}<div class="toast">{toast}</div>{/if}
  {#if modHands}
    <div class="modhands" title="You're the moderator: everyone's hand (only you see this)">
      <b>Hands</b>
      {#each Object.entries(modHands) as [who, faces] (who)}
        <div class="mh"><span>{name(Number(who))}</span>{#each faces as f, i (i)}<img src={cardImage(f)} alt="" />{/each}</div>
      {:else}<div class="muted">Nobody has cards in hand.</div>{/each}
    </div>
  {:else if moderator}<div class="modnote">{name(moderator)} is the moderator</div>{/if}
  {#if chips}
    {@const mine = chips.balances?.[me] ?? null}
    <div class="chips" title={chips.mode === 'wallet' ? "Everyone's server-wide wallet" : "This table's own chips"}>
      <div class="crow"><b>{chips.mode === 'wallet' ? 'Wallets' : 'Chips'}</b> · pot <b>{chips.pot || 0}</b></div>
      {#each Object.entries(chips.balances || {}) as [id, bal] (id)}
        <div class="crow"><span>{name(Number(id))}{chips.rebuys?.[id] ? ` (rebought ${chips.rebuys[id]}x)` : ''}</span><span>{bal}{chips.bets?.[id] ? ` · bet ${chips.bets[id]}` : ''}</span></div>
      {/each}
      {#if mine !== null}
        <div class="crow act">
          <input type="number" min="1" bind:value={betAmount} />
          <button onclick={() => op({ op: 'bet', n: Number(betAmount) })}>Bet</button>
          {#if chips.bets?.[me]}<button title="Take back your bet (before it goes in the pot)" onclick={() => op({ op: 'unbet' })}>Take back</button>{/if}
        </div>
      {:else}
        <div class="crow muted">Sit down to bet.</div>
      {/if}
      <div class="crow act">
        <button title="Put everyone's bets into the pot" onclick={() => op({ op: 'collect' })}>Bets to the pot</button>
        <select bind:value={payTo}><option value={0}>Pay the pot to...</option>{#each seats.filter((st) => st.member) as st (st.member)}<option value={st.member}>{name(st.member)}</option>{/each}</select>
        {#if payTo}<button onclick={() => { op({ op: 'win', to: Number(payTo) }); payTo = 0 }}>Pay</button>{/if}
      </div>
      <div class="crow act">
        {#if mine !== null && seats.some((st) => st.member && st.member !== me)}<button title="Give chips to another player" onclick={async () => { const who = seats.find((st) => st.member && st.member !== me)?.member; const n = Number(await ask(`Chips to give ${name(who)}:`, '10')); if (n > 0) op({ op: 'give', to: who, n }) }}>Give...</button>{/if}
        {#if chips.mode === 'table' && (chips.rebuy || canReset) && mine !== null && mine < chips.start}<button onclick={() => op({ op: 'rebuy' })}>Back to {chips.start}</button>{/if}
        {#if chips.mode === 'wallet' && mine !== null}<button title="Your server-wide wallet: reset or ask for a refill (as the server allows)" onclick={walletMenu}>My wallet...</button>{/if}
        {#if chips.mode === 'table' && canReset}<button title="Everyone back to the starting stack" onclick={() => confirm('Give everyone their starting chips again (bets and the pot go)?') && op({ op: 'chips-reset' })}>Reset chips</button>{/if}
      </div>
    </div>
  {/if}
  {#if picker}
    <div class="overlay" role="dialog" aria-label="Set out a game">
      <div class="panel picker">
        <div class="phead"><b>Set out a game</b><button class="x" onclick={() => (picker = null)}>×</button></div>
        {#each GAME_GROUPS as [group, keys] (group)}
          <h4>{group}</h4>
          <div class="games">
            {#each keys as k (k)}
              <button onclick={() => { op({ op: 'setup', pack: k, x: Math.round(picker.x), y: Math.round(picker.y), color: DECKS.has(k) ? deckBack : '' }); picker = null }}>{NAMES[k]}</button>
            {/each}
          </div>
          {#if group === 'Cards and tiles'}
            <label class="backs">Decks' backs:
              {#each ['blue', 'red', 'green', 'purple', 'black'] as b (b)}<button class="backdot" class:on={deckBack === b} style:--b={{ blue: '#23468f', red: '#a3262b', green: '#1f6b3a', purple: '#5b2a86', black: '#222428' }[b]} title={b} onclick={() => (deckBack = b)}></button>{/each}
            </label>
          {/if}
        {/each}
        <h4>Game packs</h4>
        <div class="packs">
          {#each serverPacks as p (p.id)}
            <div class="pk">
              <button onclick={() => { setOutPack(null, picker, p.id); picker = null }} title={[p.info.description, p.info.author && 'By ' + p.info.author, p.info.licence && 'Licence: ' + p.info.licence].filter(Boolean).join('\n')}>{p.info.name}{p.info.players ? ` (${p.info.players})` : ''}</button>
              <button class="small" title="Keep a copy in your own games" onclick={() => keepFromServer(p)}>Keep</button>
              {#if p.added_by === me || canReset}<button class="small" title="Take it out of the server's games" onclick={() => removeFromServer(p)}>×</button>{/if}
            </div>
          {:else}<span class="muted small">The server has no game packs yet.</span>{/each}
        </div>
        <h4>Your own games</h4>
        <div class="packs">
          {#each mine as p (p.key)}
            <div class="pk">
              <button onclick={async () => { const pk = await myPack(p.key); if (pk) await setOutPack(pk, picker); picker = null }}>{p.name}</button>
              {#if conn.can('packs')}<button class="small" title="Add it to the server's games, for everyone" onclick={async () => addToServer(await myPack(p.key))}>Share</button>{/if}
              <button class="small" title="Forget it" onclick={async () => { if (confirm(`Forget ${p.name}?`)) { await dropPack(p.key); loadLibraries() } }}>×</button>
            </div>
          {:else}<span class="muted small">None yet: keep one from the server's games, or from a file below.</span>{/each}
        </div>
        <div class="packs"><button onclick={() => { const at = picker; picker = null; loadPack(at) }}>Load a game pack from a file...</button>{#if canReset}<button onclick={() => { picker = null; exportPack() }}>Save the table as a game pack...</button>{/if}</div>
        <p class="muted small">Each comes with its rules (📖 Rules). The table doesn't enforce them: play as at a real table.</p>
      </div>
    </div>
  {/if}
  {#if packForm}
    <div class="overlay" role="dialog" aria-label="Save the table as a game pack">
      <form class="panel picker" onsubmit={(e) => (e.preventDefault(), packDetailsDone())}>
        <div class="phead"><b>Save the table as a game pack</b><button type="button" class="x" onclick={() => (packForm = null)}>×</button></div>
        <p class="muted small">Everything on the table goes in (not anyone's hand), with its pictures.</p>
        <label>Name <input bind:value={packForm.name} maxlength="80" required /></label>
        <label>Made by <input bind:value={packForm.author} maxlength="120" /></label>
        <label>Licence (for sharing: CC0, CC BY...) <input bind:value={packForm.licence} maxlength="120" /></label>
        <label>Players <input bind:value={packForm.players} maxlength="30" placeholder="2-4" /></label>
        <label>About it <input bind:value={packForm.description} maxlength="2000" /></label>
        <label>Its rules <textarea rows="6" bind:value={packForm.rules}></textarea></label>
        <div class="packs"><button class="primary">Next</button></div>
      </form>
    </div>
  {/if}
  {#if exported}
    <div class="overlay" role="dialog" aria-label="Your game pack">
      <div class="panel picker">
        <div class="phead"><b>{exported.name}</b><button class="x" onclick={() => (exported = null)}>×</button></div>
        <div class="packs">
          <button onclick={() => { packToFile(exported); exported = null }}>Save as a file</button>
          <button onclick={async () => { await keepPack(exported); say(`${exported.name} is in your own games`); exported = null }}>Keep in my games</button>
          {#if conn.can('packs')}<button onclick={async () => { await addToServer(exported); exported = null }}>Add to the server's games</button>{/if}
        </div>
      </div>
    </div>
  {/if}
  {#if rulesOpen}
    <div class="overlay side" role="dialog" aria-label="Rules">
      <div class="panel rules">
        <div class="phead">
          <select bind:value={rulesOf}>
            {#if games.length}<optgroup label="On the table">{#each games.filter((g) => RULES[g]) as g (g)}<option value={g}>{NAMES[g]}</option>{/each}</optgroup>{/if}
            {#if Object.keys(packRules).length}<optgroup label="Game packs">{#each Object.keys(packRules) as n (n)}<option value={'pack:' + n}>{n}</option>{/each}</optgroup>{/if}
            {#each GAME_GROUPS as [group, keys] (group)}<optgroup label={group}>{#each keys as k (k)}<option value={k}>{NAMES[k]}</option>{/each}</optgroup>{/each}
          </select>
          <button class="x" onclick={() => (rulesOpen = false)}>×</button>
        </div>
        <div class="rtext">
          {#each paragraphs(rulesOf.startsWith('pack:') ? packRules[rulesOf.slice(5)] : RULES[rulesOf]) as p, i (i)}
            {#if p.list}<ul>{#each p.list as l, j (j)}<li>{l}</li>{/each}</ul>{:else}<p>{p.text}</p>{/if}
          {/each}
          {#if DECKS.has(rulesOf)}<p><button onclick={() => window.open(PAGAT, '_blank')}>Card game rules at pagat.com</button></p>{/if}
        </div>
      </div>
    </div>
  {/if}
  {#if failed}<div class="toast bad">{failed}</div>{/if}
  <div class="hand" bind:this={handEl} title="Your hand: only you see these. Drag one onto the table to play it (Shift: face down); right-click for more.">
    {#if !hand.length}<span class="muted small">Your hand is empty. Double-click a deck to draw, or drag cards here.</span>{/if}
    {#each hand as v (v.id)}
      <img src={cardImage(v.face || v.back)} alt="" class:carried={carrying?.id === v.id} onpointerdown={(e) => handDown(e, v)} oncontextmenu={(e) => handMenu(e, v)} draggable="false" />
    {/each}
  </div>
  {#if carrying}<img class="ghost" src={carrying.img} alt="" style="left: {carrying.x - 35}px; top: {carrying.y - 49}px" />{/if}
</div>

<style>
  .table { flex: 1; position: relative; display: flex; flex-direction: column; min-height: 0; background: #1e5a3c; }
  .pixi { flex: 1; min-height: 0; outline: none; overflow: hidden; }
  .pixi :global(canvas) { display: block; }
  .top { position: absolute; top: 8px; left: 10px; right: 10px; display: flex; flex-wrap: wrap; align-items: center; gap: 6px 8px; pointer-events: none; font-size: 13px; z-index: 5; }
  .top button { white-space: nowrap; flex: none; }
  .top > * { pointer-events: auto; }
  .who { background: rgba(0, 0, 0, 0.45); padding: 4px 10px; border-radius: 12px; display: flex; flex-wrap: wrap; align-items: center; gap: 2px 8px; flex: 0 1 auto; max-width: 100%; }
  .seat { display: inline-flex; align-items: center; gap: 4px; padding: 0 4px; border-radius: 8px; white-space: nowrap; }
  .seat.now { background: color-mix(in srgb, var(--c) 35%, transparent); outline: 1px solid var(--c); }
  .seatx { background: none !important; border: none; padding: 0 2px; color: var(--muted); font-size: 13px; line-height: 1; }
  .seatx:hover { color: var(--highlight); }
  .sdot { width: 9px; height: 9px; border-radius: 50%; background: var(--c); }
  .link { background: none !important; border: none; padding: 0; color: #a9bcff; font: inherit; cursor: pointer; text-decoration: underline; text-underline-offset: 2px; }
  .top button.on { border-color: var(--focus); }
  .endturn { background: var(--good); color: #102; font-weight: 600; }
  .endturn.glow { animation: glow 1.2s ease-in-out infinite; }
  @keyframes glow { 50% { box-shadow: 0 0 0 4px color-mix(in srgb, var(--good) 45%, transparent), 0 0 16px var(--good); } }
  .top button { padding: 3px 10px; font-size: 13px; }
  .step { background: rgba(0, 0, 0, 0.45); padding: 2px 4px 2px 10px; border-radius: 12px; display: flex; align-items: center; gap: 6px; }
  .step select { font: inherit; color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: 8px; padding: 1px 4px; }
  .help { cursor: help; background: rgba(0, 0, 0, 0.45); border-radius: 50%; width: 22px; height: 22px; display: grid; place-items: center; }
  .modhands { position: absolute; top: 44px; right: 8px; z-index: 6; max-width: 46%; max-height: 50%; overflow: auto; background: rgba(0, 0, 0, 0.72); padding: 6px 10px; border-radius: 8px; font-size: 12px; }
  .modhands .mh { display: flex; align-items: center; gap: 3px; margin-top: 4px; }
  .modhands .mh span { min-width: 70px; margin-right: 4px; }
  .modhands img { height: 44px; border-radius: 3px; }
  .modnote { position: absolute; top: 44px; right: 8px; z-index: 6; background: rgba(0, 0, 0, 0.6); padding: 3px 10px; border-radius: 10px; font-size: 12px; }
  .toast { position: absolute; bottom: 132px; z-index: 6; left: 50%; transform: translateX(-50%); background: rgba(0, 0, 0, 0.7); padding: 6px 14px; border-radius: 14px; font-size: 13px; pointer-events: none; }
  .toast.bad { background: var(--highlight); }
  .chips { position: absolute; left: 10px; bottom: 128px; z-index: 6; background: rgba(0, 0, 0, 0.62); border-radius: 10px; padding: 8px 10px; font-size: 12.5px; display: grid; gap: 4px; min-width: 230px; max-width: 300px; }
  .crow { display: flex; justify-content: space-between; gap: 6px; align-items: center; }
  .crow.act { justify-content: flex-start; flex-wrap: wrap; }
  .crow input { width: 70px; font: inherit; color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: 6px; padding: 2px 4px; }
  .crow select { font: inherit; color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: 6px; padding: 2px; max-width: 130px; }
  .crow button { padding: 2px 8px; font-size: 12px; }
  .backs { display: flex; align-items: center; gap: 6px; font-size: 12px; color: var(--muted); margin-top: 6px; }
  .backdot { width: 20px; height: 20px; padding: 0; border-radius: 50%; background: var(--b); border: 2px solid transparent; }
  .backdot.on { border-color: var(--text); }
  .overlay { position: absolute; inset: 0; display: grid; place-items: center; background: rgba(0, 0, 0, 0.45); z-index: 20; }
  .overlay.side { place-items: stretch end; background: none; pointer-events: none; }
  .panel { background: var(--surface); border: 1px solid var(--border); border-radius: 10px; padding: 14px 16px; box-shadow: 0 10px 30px rgba(0, 0, 0, 0.5); pointer-events: auto; }
  .picker { width: min(560px, 92%); max-height: 86%; overflow-y: auto; }
  .rules { width: min(420px, 90%); margin: 100px 10px 130px 0; overflow-y: auto; display: flex; flex-direction: column; }
  .phead { display: flex; justify-content: space-between; align-items: center; gap: 8px; margin-bottom: 6px; }
  .phead select { flex: 1; font: inherit; color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: 8px; padding: 4px 6px; }
  .x { background: none; border: none; font-size: 20px; padding: 0 4px; color: var(--muted); }
  .picker h4 { margin: 10px 0 6px; font-size: 11px; text-transform: uppercase; letter-spacing: 0.06em; color: var(--muted); }
  .games { display: flex; flex-wrap: wrap; gap: 6px; }
  .games button { font-size: 13px; padding: 5px 10px; }
  .packs { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; margin-top: 4px; }
  .pk { display: inline-flex; gap: 2px; }
  .pk button { font-size: 13px; padding: 5px 10px; }
  .pk button.small, button.small { font-size: 11px; padding: 3px 6px; }
  .picker label { display: grid; gap: 3px; font-size: 13px; margin-top: 6px; }
  .picker input, .picker textarea { font: inherit; color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: 6px; padding: 4px 6px; }
  .rtext { font-size: 13.5px; line-height: 1.45; overflow-y: auto; }
  .rtext p, .rtext ul { margin: 0 0 8px; }
  .rtext ul { padding-left: 18px; }
  .hand { display: flex; align-items: flex-end; gap: 6px; padding: 8px 12px; min-height: 118px; background: rgba(0, 0, 0, 0.35); border-top: 1px solid color-mix(in srgb, var(--text) 12%, transparent); overflow-x: auto; }
  .hand img { width: 70px; height: 98px; border-radius: 5px; cursor: grab; transition: transform 0.1s; user-select: none; flex: none; }
  .hand img:hover { transform: translateY(-8px); }
  .hand img.carried { opacity: 0.3; }
  .ghost { position: fixed; width: 70px; height: 98px; pointer-events: none; z-index: 30; opacity: 0.9; border-radius: 5px; box-shadow: 0 6px 18px rgba(0, 0, 0, 0.5); }
  .small { font-size: 12px; }
</style>

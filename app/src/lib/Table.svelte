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
  import { Application, Container, Graphics, Sprite, Text, Texture } from 'pixi.js'
  import { onMount } from 'svelte'
  import { cardCanvas, cardImage } from './cardart.js'
  import { menu } from './menu.svelte.js'
  import { ask } from './ask.svelte.js'

  let { conn, room } = $props()

  const CW = 100 // a card's size on the table
  const CH = 140
  let host = $state(null)
  let handEl = $state(null)
  let objs = new Map() // id -> what the server showed us
  let version = $state(0) // bumped when objs change (for the hand and counts)
  let players = $state([])
  let hands = $state({})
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
    if (v.kind === 'card') n.addChild(cardSprite(v.up && v.face ? v.face : v.back || 'std:back:1'))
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
      const t = label(String(v.value || '?'), 26)
      const d = label('d' + v.sides, 10, 0x555555, false)
      d.position.set(0, 18)
      body.addChild(g, t, d)
      n.addChild(shadow, body)
      n.die = { body, shadow, value: t }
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
      n.addChild(new Graphics().circle(0, 3, 25).fill({ color: 0x000000, alpha: 0.3 }))
      n.addChild(new Graphics().circle(0, 0, 25).fill(v.color || '#f2efe6').stroke({ width: 2, color: lightDisc ? 0x777777 : 0x000000 }))
      n.addChild(new Graphics().circle(0, 0, 18).stroke({ width: 2, color: lightDisc ? 0x000000 : 0xffffff, alpha: 0.18 }))
      if (v.text) {
        const t = new Text({ text: v.text, style: { fontFamily: 'serif', fontSize: 34, fill: lightDisc ? 0x1a1a1a : 0xf5f5f5 } })
        t.anchor.set(0.5, 0.52)
        n.addChild(t)
      }
    } else if (v.kind === 'token') {
      n.addChild(new Graphics().circle(0, 0, 20).fill(v.color || '#e94560').stroke({ width: 2, color: 0x000000, alpha: 0.4 }))
      if (v.text) n.addChild(label(v.text, 12, 0xffffff))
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
      if (!m.keep) fit() // an undo keeps the view
      if (m.say) say(m.say)
    } else if (m.type === 'table-update') {
      for (const id of m.removed || []) remove(id)
      for (const v of m.objs || []) apply(v, m.op === 'roll')
      hands = m.hands || {}
      if (m.say) say(m.say)
    } else if (m.type === 'table-pack') savePack(m.pack)
    else if (m.type === 'table-players') players = m.players || []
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
      if (f.size > 800 * 1024) throw new Error('that file is too big for a game pack')
      const pack = JSON.parse(await f.text())
      if (!Array.isArray(pack?.items)) throw new Error("it isn't an Eris game pack")
      op({ op: 'pack', set: { name: pack.name || f.name.replace(/\.(eris-game\.)?json$/i, ''), items: pack.items }, x: Math.round(packAt.x), y: Math.round(packAt.y) })
    } catch (err) {
      say(`That game pack couldn't be loaded: ${err.message || err}`)
    }
  }
  async function exportPack() {
    const name = await ask('Name this game pack:', room.name)
    if (name) op({ op: 'export', text: name })
  }
  function savePack(pack) {
    const file = (pack.name || 'game').replace(/[\\/:*?"<>|]+/g, ' ').trim() + '.eris-game.json'
    const url = URL.createObjectURL(new Blob([JSON.stringify({ eris: 'game-pack', version: 1, ...pack }, null, 1)], { type: 'application/json' }))
    const a = document.createElement('a')
    a.href = url
    a.download = file
    a.click()
    setTimeout(() => URL.revokeObjectURL(url), 10000)
    say(`Saved ${file}`)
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

  function activate(id) {
    const v = objs.get(id)
    if (!v) return
    if (v.kind === 'card') op({ op: 'flip', ids: [id] })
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
      const half = ((b.sides || 8) * (b.size || 64)) / 2
      if (Math.abs(p.x - b.x) < half && Math.abs(p.y - b.y) < half) return b
    }
    return null
  }

  // Pieces dropped on a board go to the middle of the square they're over.
  function snap(ids) {
    const boards = [...objs.values()].filter((v) => v.kind === 'board' && !v.hand)
    for (const id of ids) {
      const n = nodes.get(id)
      if (objs.get(id)?.kind !== 'piece' || !n) continue
      for (const b of boards) {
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
    if (!dragging) return
    const d = dragging
    if (d.moved) {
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
    const s = Math.min(1.5, Math.max(0.25, Math.min(W / (x1 - x0 + 160), H / (y1 - y0 + 160))))
    world.scale.set(s)
    world.position.set(W / 2 - ((x0 + x1) / 2) * s, H / 2 - ((y0 + y1) / 2) * s)
  }

  function tableMenu(e, at) {
    const c = at || center()
    menu.open(e, [
      { label: 'Set out a deck of cards', onclick: () => op({ op: 'setup', pack: 'cards', x: c.x, y: c.y }) },
      { label: 'Set out a deck of cards with jokers', onclick: () => op({ op: 'setup', pack: 'cards-jokers', x: c.x, y: c.y }) },
      { label: 'Set out dice and tokens', onclick: () => op({ op: 'setup', pack: 'dice', x: c.x, y: c.y }) },
      { label: 'Set out checkers', onclick: () => op({ op: 'setup', pack: 'checkers', x: c.x, y: c.y }) },
      { label: 'Set out chess', onclick: () => op({ op: 'setup', pack: 'chess', x: c.x, y: c.y }) },
      { label: 'Load a game pack...', onclick: () => loadPack(c) },
      canReset ? { label: 'Save the table as a game pack...', onclick: exportPack } : null,
      'sep',
      { label: 'Undo the last move (Ctrl+Z)', onclick: () => op({ op: 'undo' }) },
      'sep',
      ...[6, 20, 4, 8, 10, 12].map((s) => ({ label: `Add a d${s}`, onclick: () => op({ op: 'add', kind: 'die', sides: s, x: c.x, y: c.y, color: '#f5f5f5' }) })),
      { label: 'Add a token', onclick: () => op({ op: 'add', kind: 'token', x: c.x, y: c.y, color: `hsl(${Math.floor(Math.random() * 360)} 70% 50%)` }) },
      { label: 'Add a note...', onclick: async () => { const t = await ask('The note says:'); if (t) op({ op: 'add', kind: 'note', text: t, x: c.x, y: c.y }) } },
      canReset ? 'sep' : null,
      canReset ? { label: 'Reset the table...', danger: true, onclick: () => confirm('Reset the table for everyone? Everything on it goes, cards in hands too.') && op({ op: 'clear' }) } : null,
      canReset && conn.permList.length ? { label: 'Remove the table from this room...', danger: true, onclick: () => confirm('Take the table out of this room? Everything on it goes; adding a table again gives a fresh one.') && conn.send({ type: 'table-remove', room_id: room.id }) } : null,
    ])
  }

  function objMenu(e, id) {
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
    if (v.kind === 'note' || v.kind === 'token') items.push({ label: v.kind === 'note' ? 'Edit...' : 'Label...', onclick: async () => { const t = await ask(v.kind === 'note' ? 'The note says:' : 'Label:', v.text || ''); if (t != null) op({ op: 'set', id, text: t }) } })
    items.push('sep')
    items.push({ label: `Turn left ${step}° (Q)`, onclick: () => op({ op: 'rotate', ids, by: -step }) })
    items.push({ label: `Turn right ${step}° (E)`, onclick: () => op({ op: 'rotate', ids, by: step }) })
    items.push({ label: v.locked ? 'Unlock' : 'Lock in place', onclick: () => op({ op: 'lock', ids, on: !v.locked }) })
    items.push({ label: 'Delete', danger: true, onclick: () => op({ op: 'delete', ids }) })
    menu.open(e, items)
  }

  function contextmenu(e) {
    const r = host.getBoundingClientRect()
    const sx = e.clientX - r.left
    const sy = e.clientY - r.top
    const id = under(sx, sy)
    if (id) objMenu(e, id)
    else tableMenu(e, world.toLocal({ x: sx, y: sy }))
  }

  function key(e) {
    if (e.target.closest?.('input, textarea')) return
    const ids = [...selected].filter((i) => objs.has(i))
    const k = e.key.toLowerCase()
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
    else if (k === 'f') op({ op: 'flip', ids: ids.filter((i) => objs.get(i).kind === 'card') })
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
        app.ticker.add(() => {
          const now = performance.now()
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
  <div class="top">
    <span class="who">At the table: {#each players as p, i (p)}{i ? ', ' : ''}<b>{name(p)}</b>{#if hands[p]} <span class="muted">({hands[p]} in hand)</span>{/if}{/each}</span>
    <button onclick={(e) => tableMenu(e)} title="Set out cards or dice, add pieces (or right-click the table)">+ Add</button>
    <button onclick={fit} title="Show everything on the table (C)">Centre</button>
    <button onclick={() => op({ op: 'undo' })} title="Undo the last move, whoever made it (Ctrl+Z)">Undo</button>
    <input type="file" accept=".json,application/json" bind:this={packInput} onchange={packChosen} hidden />
    <label class="step" title="How far Q and E (and the menu) turn things">Turn by
      <select bind:value={step}>{#each [90, 45, 30, 15, 5] as d (d)}<option value={d}>{d}°</option>{/each}</select></label>
    <span class="help muted" title="Drag things, and the table to look around. Wheel: zoom. Double-click: flip a card, draw from a deck, roll a die. Right-click: everything else. Keys: F flip, R roll, Q/E turn, Delete, WASD look around, + and - zoom, C centre. Drag a card onto a deck to put it on top, onto your hand to take it; drag from your hand to play it (hold Shift: face down). Pieces dropped on a board land on its squares; boards come locked in place (right-click to unlock and move one). Ctrl+Z: undo the last move. Game packs: + Add loads one from a file, and the room's owner can save the table as one.">?</span>
  </div>
  {#if toast}<div class="toast">{toast}</div>{/if}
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
  .top { position: absolute; top: 8px; left: 10px; right: 10px; display: flex; align-items: center; gap: 10px; pointer-events: none; font-size: 13px; }
  .top > * { pointer-events: auto; }
  .who { background: rgba(0, 0, 0, 0.45); padding: 4px 10px; border-radius: 12px; }
  .top button { padding: 3px 10px; font-size: 13px; }
  .step { background: rgba(0, 0, 0, 0.45); padding: 2px 4px 2px 10px; border-radius: 12px; display: flex; align-items: center; gap: 6px; }
  .step select { font: inherit; color: var(--text); background: var(--bg); border: 1px solid var(--border); border-radius: 8px; padding: 1px 4px; }
  .help { cursor: help; background: rgba(0, 0, 0, 0.45); border-radius: 50%; width: 22px; height: 22px; display: grid; place-items: center; }
  .toast { position: absolute; top: 44px; left: 50%; transform: translateX(-50%); background: rgba(0, 0, 0, 0.7); padding: 6px 14px; border-radius: 14px; font-size: 13px; pointer-events: none; }
  .toast.bad { background: var(--highlight); }
  .hand { display: flex; align-items: flex-end; gap: 6px; padding: 8px 12px; min-height: 118px; background: rgba(0, 0, 0, 0.35); border-top: 1px solid rgba(255, 255, 255, 0.12); overflow-x: auto; }
  .hand img { width: 70px; height: 98px; border-radius: 5px; cursor: grab; transition: transform 0.1s; user-select: none; flex: none; }
  .hand img:hover { transform: translateY(-8px); }
  .hand img.carried { opacity: 0.3; }
  .ghost { position: fixed; width: 70px; height: 98px; pointer-events: none; z-index: 30; opacity: 0.9; border-radius: 5px; box-shadow: 0 6px 18px rgba(0, 0, 0, 0.5); }
  .small { font-size: 12px; }
</style>
